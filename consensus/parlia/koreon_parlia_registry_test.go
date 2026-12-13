package parlia

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/params"
)

func TestKoreonParliaResolverUsesExactParentAndPoP(t *testing.T) {
	parentHash := common.HexToHash("0x1234")
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash,
		ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{registryCandidate()},
		Config: electionConfig(1, 0, 1, 1),
	}}
	verifier := &koreonRegistryPOPVerifier{}
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true}}
	engine.ConfigureKoreonValidatorRegistry(reader, verifier)

	validators, voteKeys, err := engine.resolveCurrentValidators(parentHash, big.NewInt(42))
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

func TestKoreonParliaResolverFailsClosedWithoutDependencies(t *testing.T) {
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true}}
	_, _, err := engine.resolveCurrentValidators(common.HexToHash("0x1234"), big.NewInt(42))
	if !errors.Is(err, errKoreonRegistryReaderUnavailable) {
		t.Fatalf("expected missing registry reader error, got %v", err)
	}
}

func TestKoreonParliaResolverRejectsInvalidParentNumber(t *testing.T) {
	engine := &Parlia{chainConfig: &params.ChainConfig{Koreon: true}}
	_, _, err := engine.resolveCurrentValidators(common.Hash{}, big.NewInt(-1))
	if !errors.Is(err, errKoreonRegistryBlockNumber) {
		t.Fatalf("expected invalid parent number error, got %v", err)
	}
}
