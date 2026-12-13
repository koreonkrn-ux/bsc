package parlia

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

type koreonStaticCallTestChain struct {
	config *params.ChainConfig
	header *types.Header
}

func (c *koreonStaticCallTestChain) Config() *params.ChainConfig { return c.config }
func (c *koreonStaticCallTestChain) CurrentHeader() *types.Header { return c.header }
func (c *koreonStaticCallTestChain) GetHeader(hash common.Hash, number uint64) *types.Header {
	if c.header == nil || c.header.Number == nil || !c.header.Number.IsUint64() ||
		c.header.Number.Uint64() != number || c.header.Hash() != hash {
		return nil
	}
	return c.header
}
func (c *koreonStaticCallTestChain) GetHeaderByNumber(uint64) *types.Header { return nil }
func (c *koreonStaticCallTestChain) GetHeaderByHash(common.Hash) *types.Header { return nil }
func (c *koreonStaticCallTestChain) Engine() consensus.Engine { return nil }

func TestKoreonRegistryStaticCallRejectsMissingContext(t *testing.T) {
	parent := &types.Header{Number: big.NewInt(1), Difficulty: big.NewInt(1)}
	target := common.HexToAddress("0x1001")
	if _, err := executeKoreonRegistryStaticCall(nil, parent, nil, nil, target, nil); err != errKoreonStaticCallContext {
		t.Fatalf("expected missing context error, got %v", err)
	}
}

func TestKoreonRegistryStaticCallRejectsMismatchedParentView(t *testing.T) {
	parent := &types.Header{
		Number: big.NewInt(42), Difficulty: big.NewInt(1),
		Root: common.HexToHash("0x1234"), ParentHash: common.HexToHash("0xabcd"),
	}
	view := &koreonParentStateView{
		parentHash: common.HexToHash("0xdead"),
		parentNumber: 42,
		stateRoot: parent.Root,
		state: &fakeKoreonReadOnlyState{},
	}
	target := common.HexToAddress("0x1001")
	pinnedHash := common.HexToHash("0x1234")
	chain := &koreonStaticCallTestChain{config: &params.ChainConfig{KoreonConsensus: &params.KoreonConsensusConfig{
		ValidatorRegistryAddress: target, ValidatorRegistryCodeHash: pinnedHash,
		RegistrySnapshotGasLimit: 3_000_000,
	}}}
	budget, budgetErr := newKoreonRegistrySnapshotGasBudget(&params.KoreonConsensusConfig{
		GenesisBlock: 0, EpochLength: 100, BlockIntervalMillis: 1000, TurnLength: 1,
		SnapshotVersion: 1, ValidatorSetActivationOffset: 0,
		ValidatorRegistryAddress: target, ValidatorRegistryCodeHash: common.HexToHash("0x1234"),
		RegistrySnapshotGasLimit: 3_000_000,
	})
	if budgetErr != nil { t.Fatal(budgetErr) }
	if _, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, target, nil); err != errKoreonStaticCallContext {
		t.Fatalf("expected parent identity rejection, got %v", err)
	}
}

func TestKoreonRegistryStaticCallRejectsReadOnlyViewWithoutStateDB(t *testing.T) {
	parent := &types.Header{
		Number: big.NewInt(42), Difficulty: big.NewInt(1),
		Root: common.HexToHash("0x1234"), ParentHash: common.HexToHash("0xabcd"),
	}
	target := common.HexToAddress("0x1001")
	pinnedHash := common.HexToHash("0x1234")
	view := &koreonParentStateView{
		parentHash: parent.Hash(),
		parentNumber: 42,
		stateRoot: parent.Root,
		state: &fakeKoreonReadOnlyState{code: []byte{0x00}, codeHash: pinnedHash},
	}
	chain := &koreonStaticCallTestChain{config: &params.ChainConfig{KoreonConsensus: &params.KoreonConsensusConfig{
		ValidatorRegistryAddress: target, ValidatorRegistryCodeHash: pinnedHash,
		RegistrySnapshotGasLimit: 3_000_000,
	}}}
	budget, budgetErr := newKoreonRegistrySnapshotGasBudget(&params.KoreonConsensusConfig{
		GenesisBlock: 0, EpochLength: 100, BlockIntervalMillis: 1000, TurnLength: 1,
		SnapshotVersion: 1, ValidatorSetActivationOffset: 0,
		ValidatorRegistryAddress: target, ValidatorRegistryCodeHash: pinnedHash,
		RegistrySnapshotGasLimit: 3_000_000,
	})
	if budgetErr != nil {
		t.Fatal(budgetErr)
	}
	if _, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, target, nil); err != errKoreonStaticCallState {
		t.Fatalf("expected StateDB type rejection, got %v", err)
	}
}


func TestKoreonRegistryStaticCallRejectsUnpinnedRegistryCodeHash(t *testing.T) {
	parent := &types.Header{
		Number: big.NewInt(42), Difficulty: big.NewInt(1),
		Root: common.HexToHash("0x1234"), ParentHash: common.HexToHash("0xabcd"),
	}
	registry := common.HexToAddress("0x1001")
	pinnedHash := common.HexToHash("0xaaaa")
	view := &koreonParentStateView{
		parentHash: parent.Hash(),
		parentNumber: 42,
		stateRoot: parent.Root,
		state: &fakeKoreonReadOnlyState{codeHash: common.HexToHash("0xbbbb")},
	}
	chain := &koreonStaticCallTestChain{config: &params.ChainConfig{
		KoreonConsensus: &params.KoreonConsensusConfig{
			ValidatorRegistryAddress: registry,
			ValidatorRegistryCodeHash: pinnedHash,
			RegistrySnapshotGasLimit: 3_000_000,
		},
	}}
	budget, budgetErr := newKoreonRegistrySnapshotGasBudget(&params.KoreonConsensusConfig{
		GenesisBlock: 0, EpochLength: 100, BlockIntervalMillis: 1000, TurnLength: 1,
		SnapshotVersion: 1, ValidatorSetActivationOffset: 0,
		ValidatorRegistryAddress: registry, ValidatorRegistryCodeHash: pinnedHash,
		RegistrySnapshotGasLimit: 3_000_000,
	})
	if budgetErr != nil { t.Fatal(budgetErr) }
	if _, err := executeKoreonRegistryStaticCall(chain, parent, view, budget, registry, nil); err != errKoreonStaticCallCodeHash {
		t.Fatalf("expected pinned code hash rejection, got %v", err)
	}
}
