package parlia

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/consensus"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
	"github.com/ethereum/go-ethereum/triedb"
)

// koreonParliaIntegrationChain supplies the exact parent header and historical
// state required by the production prepareValidators/verifyValidators paths.
type koreonParliaIntegrationChain struct {
	consensus.ChainHeaderReader
	parent *types.Header
	state  *state.StateDB
	config *params.ChainConfig
}

func (c *koreonParliaIntegrationChain) Config() *params.ChainConfig { return c.config }
func (c *koreonParliaIntegrationChain) GetHeader(hash common.Hash, number uint64) *types.Header {
	if c.parent != nil && c.parent.Number.Uint64() == number && c.parent.Hash() == hash {
		return c.parent
	}
	return nil
}
func (c *koreonParliaIntegrationChain) StateAt(parent *types.Header) (*state.StateDB, error) {
	if parent == nil || c.parent == nil || parent.Hash() != c.parent.Hash() {
		return nil, errors.New("unexpected parent state request")
	}
	if c.state == nil || c.state.IntermediateRoot(false) != parent.Root {
		return nil, errors.New("parent state root does not match requested header")
	}
	return c.state, nil
}

func newKoreonParliaAdmissionFixture(t *testing.T) (*Parlia, *koreonParliaIntegrationChain, *types.Header, *koreonNthCandidatePOPVerifier) {
	t.Helper()

	profile := koreonRegistryTestConfig()
	registryCode := []byte{0x60, 0x00, 0x60, 0x00, 0xfd}
	profile.ValidatorRegistryCodeHash = crypto.Keccak256Hash(registryCode)
	chainConfig := &params.ChainConfig{Parlia: &params.ParliaConfig{}, Koreon: true, KoreonConsensus: profile}

	disk := rawdb.NewMemoryDatabase()
	trieDB := triedb.NewDatabase(disk, nil)
	t.Cleanup(func() { trieDB.Close() })
	stateDB, err := state.New(types.EmptyRootHash, state.NewDatabase(trieDB, nil))
	if err != nil {
		t.Fatalf("create parent state: %v", err)
	}
	stateDB.SetCode(profile.ValidatorRegistryAddress, registryCode, tracing.CodeChangeGenesis)
	// Bind the parent header to the root produced by this fixture state. The
	// production StateAt contract requires the historical state to match parent.Root.
	parentStateRoot := stateDB.IntermediateRoot(false)

	parent := &types.Header{Number: big.NewInt(99), Root: parentStateRoot}
	header := &types.Header{
		Number: big.NewInt(100), ParentHash: parent.Hash(),
		Extra: make([]byte, extraVanity),
	}
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parent.Hash(), ParentNumber: 99,
		Candidates: []KoreonElectionCandidate{registryCandidate()},
		Config: electionConfig(1, 0, 1, 1),
	}}
	verifier := &koreonNthCandidatePOPVerifier{failAt: 1}
	engine := &Parlia{chainConfig: chainConfig}
	engine.ConfigureKoreonValidatorRegistry(reader, verifier)
	chain := &koreonParliaIntegrationChain{parent: parent, state: stateDB, config: chainConfig}
	return engine, chain, header, verifier
}

func TestKoreonPrepareValidatorsRejectsInvalidCandidatePoP(t *testing.T) {
	engine, chain, header, verifier := newKoreonParliaAdmissionFixture(t)
	before := append([]byte(nil), header.Extra...)

	err := engine.prepareValidators(chain, header)
	if err == nil {
		t.Fatal("prepareValidators accepted a candidate with invalid PoP")
	}
	if verifier.calls != 1 {
		t.Fatalf("expected admission verifier to run once, got %d calls", verifier.calls)
	}
	if string(header.Extra) != string(before) {
		t.Fatal("prepareValidators mutated header Extra after failed admission")
	}
}

func TestKoreonVerifyValidatorsRejectsInvalidCandidatePoP(t *testing.T) {
	engine, chain, header, verifier := newKoreonParliaAdmissionFixture(t)

	err := engine.verifyValidators(chain, header)
	if err == nil {
		t.Fatal("verifyValidators accepted a candidate with invalid PoP")
	}
	if verifier.calls != 1 {
		t.Fatalf("expected admission verifier to run once, got %d calls", verifier.calls)
	}
}
