package parlia

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
)

// newKoreonEVMStaticCallFixture builds a real StateDB and deploys executable
// bytecode at the genesis-pinned registry address. The parent view retains the
// canonical StateDB; executeKoreonRegistryStaticCall must execute only on Copy().
func newKoreonEVMStaticCallFixture(t *testing.T, code []byte) (*koreonStaticCallTestChain, *types.Header, *koreonParentStateView, *koreonRegistrySnapshotGasBudget, common.Address, common.Hash) {
	t.Helper()

	registry := common.HexToAddress("0x1000000000000000000000000000000000000001")
	profile := registryGasTestConfig(3_000_000)
	profile.ValidatorRegistryAddress = registry

	chainConfig := *params.BSCChainConfig
	chainConfig.KoreonConsensus = profile
	chain := &koreonStaticCallTestChain{config: &chainConfig}

	canonical, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	if err != nil {
		t.Fatalf("create StateDB: %v", err)
	}
	canonical.SetCode(registry, append([]byte(nil), code...), tracing.CodeChangeUnspecified)
	root := canonical.IntermediateRoot(false)
	codeHash := crypto.Keccak256Hash(code)
	profile.ValidatorRegistryCodeHash = codeHash

	parent := &types.Header{
		Number: big.NewInt(42), Difficulty: big.NewInt(1),
		GasLimit: 30_000_000, Time: 1, Root: root,
	}
	view := &koreonParentStateView{
		parentHash: parent.Hash(), parentNumber: parent.Number.Uint64(),
		stateRoot: root, state: canonical,
	}
	budget, err := newKoreonRegistrySnapshotGasBudget(profile)
	if err != nil {
		t.Fatalf("create aggregate gas budget: %v", err)
	}
	return chain, parent, view, budget, registry, root
}

func TestKoreonRegistryStaticCallExecutesAgainstRealStateDB(t *testing.T) {
	// Return the ABI-sized word 42.
	code := common.FromHex("0x602a60005260206000f3")
	chain, parent, view, budget, registry, originalRoot := newKoreonEVMStaticCallFixture(t, code)

	output, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, registry, nil)
	if err != nil {
		t.Fatalf("STATICCALL failed: %v", err)
	}
	if len(output) != 32 || common.BytesToHash(output) != common.HexToHash("0x2a") {
		t.Fatalf("unexpected STATICCALL output: %x", output)
	}
	if view.StateRoot() != originalRoot {
		t.Fatal("canonical parent view root changed")
	}
	if got := view.GetCodeHash(registry); got != crypto.Keccak256Hash(code) {
		t.Fatalf("canonical registry code hash changed: %s", got)
	}
	if got := view.state.(*state.StateDB).IntermediateRoot(false); got != originalRoot {
		t.Fatalf("canonical StateDB root changed: have %s want %s", got, originalRoot)
	}
}

func TestKoreonRegistryStaticCallRejectsStorageWriteAndPreservesParent(t *testing.T) {
	// SSTORE(0, 1); STOP. STATICCALL must reject the write.
	code := common.FromHex("0x600160005500")
	chain, parent, view, budget, registry, originalRoot := newKoreonEVMStaticCallFixture(t, code)

	_, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, registry, nil)
	if !errors.Is(err, errKoreonStaticCallFailed) {
		t.Fatalf("expected STATICCALL write protection failure, got %v", err)
	}
	if got := view.GetState(registry, common.Hash{}); got != (common.Hash{}) {
		t.Fatalf("write leaked into canonical parent storage: %s", got)
	}
	if got := view.state.(*state.StateDB).IntermediateRoot(false); got != originalRoot {
		t.Fatalf("canonical StateDB root changed after rejected write: have %s want %s", got, originalRoot)
	}
}

func TestKoreonRegistryStaticCallRejectsRevertAndPreservesParent(t *testing.T) {
	// REVERT(0, 0).
	code := common.FromHex("0x60006000fd")
	chain, parent, view, budget, registry, originalRoot := newKoreonEVMStaticCallFixture(t, code)

	if _, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, registry, nil); !errors.Is(err, errKoreonStaticCallFailed) {
		t.Fatalf("expected revert failure, got %v", err)
	}
	if got := view.state.(*state.StateDB).IntermediateRoot(false); got != originalRoot {
		t.Fatalf("canonical StateDB root changed after revert: have %s want %s", got, originalRoot)
	}
}

func TestKoreonRegistryStaticCallRejectsOutOfGasAndPreservesParent(t *testing.T) {
	// Infinite loop: JUMPDEST; PUSH1 0; JUMP.
	code := common.FromHex("0x5b600056")
	chain, parent, view, budget, registry, originalRoot := newKoreonEVMStaticCallFixture(t, code)

	if _, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, registry, nil); !errors.Is(err, errKoreonStaticCallFailed) {
		t.Fatalf("expected out-of-gas failure, got %v", err)
	}
	if got := view.state.(*state.StateDB).IntermediateRoot(false); got != originalRoot {
		t.Fatalf("canonical StateDB root changed after out-of-gas: have %s want %s", got, originalRoot)
	}
}

func TestKoreonRegistryStaticCallReturnsMalformedBytesForStrictABIDecoder(t *testing.T) {
	// RETURN one byte. The executor returns raw EVM bytes; the V1 ABI decoder
	// is responsible for rejecting this non-canonical output.
	code := common.FromHex("0x60016000f3")
	chain, parent, view, budget, registry, _ := newKoreonEVMStaticCallFixture(t, code)

	output, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, registry, nil)
	if err != nil {
		t.Fatalf("STATICCALL execution failed: %v", err)
	}
	if len(output) != 1 {
		t.Fatalf("malformed fixture output length = %d, want 1", len(output))
	}
	if _, err := decodeKoreonRegistryV1SchemaVersion(output); !errors.Is(err, errKoreonRegistryV1ABI) {
		t.Fatalf("strict ABI decoder accepted malformed output: %v", err)
	}
}
