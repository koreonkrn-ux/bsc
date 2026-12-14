package parlia

import (
	"bytes"
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

func koreonRegistryTestConfig() *params.KoreonConsensusConfig {
	return &params.KoreonConsensusConfig{
		GenesisBlock: 0, EpochLength: 100, BlockIntervalMillis: 1000,
		TurnLength: 1, SnapshotVersion: 1, ValidatorSetActivationOffset: 0,
		ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"),
		ValidatorRegistryCodeHash: common.HexToHash("0x1234"),
		RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
	}
}

func TestKoreonParliaResolverUsesExactParentAndPoP(t *testing.T) {
	parent := &types.Header{Number: big.NewInt(42), Root: common.HexToHash("0xabc")}
	parentHash := parent.Hash()
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{registryCandidate()},
		Config: electionConfig(1, 0, 1, 1),
	}}
	verifier := &koreonRegistryPOPVerifier{}
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true, KoreonConsensus: koreonRegistryTestConfig()}}
	engine.ConfigureKoreonValidatorRegistry(reader, verifier)

	validators, voteKeys, err := engine.resolveCurrentValidators(nil, parent, testKoreonParentView(parentHash, 42))
	if err != nil {
		t.Fatal(err)
	}
	if reader.gotHash != parentHash || reader.gotNum != 42 {
		t.Fatal("Koreon Parlia resolver did not request exact parent state")
	}
	if verifier.calls != 1 {
		t.Fatalf("expected one PoP verification, got %d", verifier.calls)
	}
	if len(validators) != 1 || validators[0] != common.BytesToAddress([]byte{1}) {
		t.Fatalf("unexpected validators: %v", validators)
	}
	if voteKeys[validators[0]] == nil {
		t.Fatal("resolved validator is missing its BLS vote key")
	}
}


func TestKoreonParliaResolverRejectsRegistryCodeHashMismatch(t *testing.T) {
	parent := &types.Header{Number: big.NewInt(42), Root: common.HexToHash("0xabc")}
	view := testKoreonParentView(parent.Hash(), 42).(*koreonParentStateView)
	view.state.(*fakeKoreonReadOnlyState).codeHash = common.HexToHash("0xdead")
	reader := &fakeKoreonRegistryReader{}
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true, KoreonConsensus: koreonRegistryTestConfig()}}
	engine.ConfigureKoreonValidatorRegistry(reader, &koreonRegistryPOPVerifier{})
	if _, _, err := engine.resolveCurrentValidators(nil, parent, view); !errors.Is(err, errKoreonRegistryCodeHashMismatch) {
		t.Fatalf("expected registry code hash mismatch, got %v", err)
	}
	if reader.gotHash != (common.Hash{}) {
		t.Fatal("registry reader ran before code hash validation")
	}
}

func TestKoreonParliaResolverFailsClosedWithoutDependencies(t *testing.T) {
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true, KoreonConsensus: koreonRegistryTestConfig()}}
	parent := &types.Header{Number: big.NewInt(42), Root: common.HexToHash("0xabc")}
	_, _, err := engine.resolveCurrentValidators(nil, parent, testKoreonParentView(parent.Hash(), 42))
	if !errors.Is(err, errKoreonRegistryReaderUnavailable) {
		t.Fatalf("expected missing registry reader error, got %v", err)
	}
}

func TestKoreonParliaResolverRejectsInvalidParentNumber(t *testing.T) {
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true, KoreonConsensus: koreonRegistryTestConfig()}}
	_, _, err := engine.resolveCurrentValidators(nil, &types.Header{Number: big.NewInt(-1)}, nil)
	if !errors.Is(err, errKoreonRegistryBlockNumber) {
		t.Fatalf("expected invalid parent number error, got %v", err)
	}
}

func TestKoreonParliaResolverRejectsInvalidEpochProfile(t *testing.T) {
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true}}
	parent := &types.Header{Number: big.NewInt(42), Root: common.HexToHash("0xabc")}
	_, _, err := engine.resolveCurrentValidators(nil, parent, testKoreonParentView(parent.Hash(), 42))
	if !errors.Is(err, errKoreonRegistryEpochConfig) {
		t.Fatalf("expected invalid epoch profile error, got %v", err)
	}
}

type koreonNthCandidatePOPVerifier struct {
	calls  int
	failAt int
}

func (v *koreonNthCandidatePOPVerifier) VerifyKoreonProofOfPossession(key, proof []byte) error {
	v.calls++
	if len(key) != 48 || len(proof) != 96 {
		return errors.New("invalid PoP wire length")
	}
	if v.calls == v.failAt {
		return errors.New("adversarial invalid PoP fixture")
	}
	return nil
}

// This exercises the production Parlia resolver boundary: even when earlier
// candidates have valid proofs, a later invalid proof must abort the complete
// validator-set resolution. No partial active set may escape to proposal or
// verification, both of which call resolveCurrentValidators.
func TestKoreonParliaResolverRejectsWholeSnapshotOnLastInvalidPoP(t *testing.T) {
	parent := &types.Header{Number: big.NewInt(42), Root: common.HexToHash("0xabc")}
	parentHash := parent.Hash()

	first := registryCandidate()
	first.Operator = common.HexToAddress("0x01")
	first.Signer = common.HexToAddress("0x11")
	first.VotePubkey = bytes.Repeat([]byte{0x11}, 48)

	second := registryCandidate()
	second.Operator = common.HexToAddress("0x02")
	second.Signer = common.HexToAddress("0x12")
	second.VotePubkey = bytes.Repeat([]byte{0x12}, 48)

	third := registryCandidate()
	third.Operator = common.HexToAddress("0x03")
	third.Signer = common.HexToAddress("0x13")
	third.VotePubkey = bytes.Repeat([]byte{0x13}, 48)

	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash,
		ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{first, second, third},
		Config: electionConfig(1, 0, 1, 1),
	}}
	verifier := &koreonNthCandidatePOPVerifier{failAt: 3}
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true, KoreonConsensus: koreonRegistryTestConfig()}}
	engine.ConfigureKoreonValidatorRegistry(reader, verifier)

	validators, voteKeys, err := engine.resolveCurrentValidators(nil, parent, testKoreonParentView(parentHash, 42))
	if err == nil {
		t.Fatal("resolver returned a validator set despite the last candidate's invalid PoP")
	}
	if validators != nil || voteKeys != nil {
		t.Fatalf("resolver leaked a partial validator set: validators=%v voteKeys=%v", validators, voteKeys)
	}
	if verifier.calls != 3 {
		t.Fatalf("expected all candidates through the failing third proof to be checked, got %d calls", verifier.calls)
	}
	if reader.gotHash != parentHash || reader.gotNum != 42 || reader.gotRoot != parent.Root {
		t.Fatalf("registry snapshot was not read from the exact parent: hash=%s number=%d root=%s", reader.gotHash, reader.gotNum, reader.gotRoot)
	}
}

