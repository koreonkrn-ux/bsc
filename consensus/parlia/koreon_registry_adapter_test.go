package parlia

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

type koreonRegistryPOPVerifier struct {
	calls int
	err   error
}

func (v *koreonRegistryPOPVerifier) VerifyKoreonProofOfPossession(key, proof []byte) error {
	v.calls++
	if len(key) != 48 || len(proof) != 96 {
		return errors.New("unexpected proof wire length")
	}
	return v.err
}

func registryCandidate() KoreonElectionCandidate {
	candidate := electionCandidate(1, 1, 11, 10, 0)
	candidate.VoteProof = make([]byte, 96)
	candidate.AdmissionVerified = false
	return candidate
}

type fakeKoreonRegistryReader struct {
	snapshot KoreonValidatorRegistrySnapshot
	err      error
	gotHash  common.Hash
	gotNum   uint64
	gotRoot  common.Hash
}

func (r *fakeKoreonRegistryReader) ReadKoreonValidatorRegistrySnapshot(parent KoreonParentStateView) (KoreonValidatorRegistrySnapshot, error) {
	r.gotHash, r.gotNum, r.gotRoot = parent.ParentHash(), parent.ParentNumber(), parent.StateRoot()
	return r.snapshot, r.err
}

func testKoreonParentView(hash common.Hash, number uint64) KoreonParentStateView {
	return &koreonParentStateView{
		parentHash: hash, parentNumber: number, stateRoot: common.HexToHash("0xabc"),
		state: &fakeKoreonReadOnlyState{codeHash: common.HexToHash("0x1234"), slots: map[common.Hash]common.Hash{}},
	}
}

func TestResolveKoreonValidatorSetBindsSnapshotToExactParent(t *testing.T) {
	parentHash := common.HexToHash("0x1234")
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{registryCandidate()},
		Config: electionConfig(1, 0, 1, 1),
	}}
	verifier := &koreonRegistryPOPVerifier{}
	result, err := ResolveKoreonValidatorSet(reader, verifier, testKoreonParentView(parentHash, 42), 0)
	if err != nil {
		t.Fatal(err)
	}
	if verifier.calls != 1 {
		t.Fatalf("expected exactly one PoP verification, got %d", verifier.calls)
	}
	if reader.gotHash != parentHash || reader.gotNum != 42 || reader.gotRoot != common.HexToHash("0xabc") {
		t.Fatal("reader was not asked for the exact parent")
	}
	if len(result.Active) != 1 || result.Active[0].Signer != common.BytesToAddress([]byte{1}) {
		t.Fatalf("unexpected active set: %+v", result.Active)
	}
}

func TestResolveKoreonValidatorSetPreservesPendingExitEpochSemantics(t *testing.T) {
	parentHash := common.HexToHash("0x4567")
	candidate := registryCandidate()
	candidate.Retiring = true
	candidate.ExitEpoch = 12
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 77,
		Candidates: []KoreonElectionCandidate{candidate},
		Config: func() KoreonElectionConfig {
			config := electionConfig(1, 0, 1, 1)
			config.CurrentEpoch = 11
			return config
		}(),
	}}
	verifier := &koreonRegistryPOPVerifier{}
	result, err := ResolveKoreonValidatorSet(reader, verifier, testKoreonParentView(parentHash, 77), 11)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Active) != 1 || result.Active[0].ExitEpoch != 12 || !result.Active[0].Retiring {
		t.Fatalf("resolver did not preserve exit-pending lifecycle: %+v", result)
	}

	reader.snapshot.ParentNumber = 84
	reader.snapshot.Config.CurrentEpoch = 12
	if _, err := ResolveKoreonValidatorSet(reader, verifier, testKoreonParentView(parentHash, 84), 12); !errors.Is(err, errKoreonElectionInsufficientCandidates) {
		t.Fatalf("resolver did not apply effective exit at epoch 12: %v", err)
	}
}

func TestResolveKoreonValidatorSetRejectsPendingExitWithoutEffectiveEpoch(t *testing.T) {
	parentHash := common.HexToHash("0x4567")
	candidate := registryCandidate()
	candidate.Retiring = true
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 77,
		Candidates: []KoreonElectionCandidate{candidate},
		Config: electionConfig(1, 0, 1, 1),
	}}
	verifier := &koreonRegistryPOPVerifier{}
	if _, err := ResolveKoreonValidatorSet(reader, verifier, testKoreonParentView(parentHash, 77), 0); !errors.Is(err, errKoreonElectionInvalidCandidate) {
		t.Fatalf("expected missing effective exit epoch to fail closed, got %v", err)
	}
}

func TestResolveKoreonValidatorSetRejectsReaderSuppliedEpoch(t *testing.T) {
	parentHash := common.HexToHash("0x4567")
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 77,
		Candidates: []KoreonElectionCandidate{registryCandidate()},
		Config: func() KoreonElectionConfig {
			config := electionConfig(1, 0, 1, 1)
			config.CurrentEpoch = 99
			return config
		}(),
	}}
	verifier := &koreonRegistryPOPVerifier{}
	if _, err := ResolveKoreonValidatorSet(reader, verifier, testKoreonParentView(parentHash, 77), 11); !errors.Is(err, errKoreonRegistryEpochMismatch) {
		t.Fatalf("expected reader-supplied epoch mismatch, got %v", err)
	}
	if verifier.calls != 0 {
		t.Fatalf("epoch mismatch must be rejected before BLS work, got %d calls", verifier.calls)
	}
}

func TestResolveKoreonValidatorSetRejectsMismatchedParent(t *testing.T) {
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: common.HexToHash("0x9999"), ParentNumber: 42,
		Config: electionConfig(1, 0, 1, 1),
	}}
	_, err := ResolveKoreonValidatorSet(reader, &koreonRegistryPOPVerifier{}, testKoreonParentView(common.HexToHash("0x1234"), 42), 0)
	if !errors.Is(err, errKoreonRegistryParentMismatch) {
		t.Fatalf("expected parent mismatch, got %v", err)
	}
}

func TestResolveKoreonValidatorSetFailsClosedWithoutReader(t *testing.T) {
	_, err := ResolveKoreonValidatorSet(nil, &koreonRegistryPOPVerifier{}, testKoreonParentView(common.HexToHash("0x1234"), 42), 0)
	if !errors.Is(err, errKoreonRegistryReaderUnavailable) {
		t.Fatalf("expected missing reader error, got %v", err)
	}
}

func TestResolveKoreonValidatorSetPropagatesReaderError(t *testing.T) {
	want := errors.New("parent state unavailable")
	reader := &fakeKoreonRegistryReader{err: want}
	_, err := ResolveKoreonValidatorSet(reader, &koreonRegistryPOPVerifier{}, testKoreonParentView(common.HexToHash("0x1234"), 42), 0)
	if !errors.Is(err, want) {
		t.Fatalf("expected reader error, got %v", err)
	}
}

func TestResolveKoreonValidatorSetClonesElectionParameters(t *testing.T) {
	parentHash := common.HexToHash("0x1234")
	minimumSelf := big.NewInt(1)
	minimumTotal := big.NewInt(1)
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{registryCandidate()},
		Config: KoreonElectionConfig{ActiveCount: 1, MaximumCandidates: 1000, MinimumSelfBond: minimumSelf, MinimumTotalBond: minimumTotal},
	}}
	if _, err := ResolveKoreonValidatorSet(reader, &koreonRegistryPOPVerifier{}, testKoreonParentView(parentHash, 42), 0); err != nil {
		t.Fatal(err)
	}
	minimumSelf.SetInt64(999)
	minimumTotal.SetInt64(999)
	if reader.snapshot.Config.MinimumSelfBond.Int64() != 999 || reader.snapshot.Config.MinimumTotalBond.Int64() != 999 {
		t.Fatal("test fixture did not retain its own parameter references")
	}
}

func TestResolveKoreonValidatorSetRejectsForgedAdmissionFlag(t *testing.T) {
	parentHash := common.HexToHash("0x1234")
	candidate := registryCandidate()
	candidate.AdmissionVerified = true // Untrusted registry field must be ignored.
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{candidate},
		Config: electionConfig(1, 0, 1, 1),
	}}
	verifier := &koreonRegistryPOPVerifier{err: errors.New("invalid proof")}
	if _, err := ResolveKoreonValidatorSet(reader, verifier, testKoreonParentView(parentHash, 42), 0); err == nil {
		t.Fatal("resolver trusted a forged admission flag")
	}
	if verifier.calls != 1 {
		t.Fatalf("expected proof verifier call, got %d", verifier.calls)
	}
}

func TestResolveKoreonValidatorSetFailsClosedWithoutPOPVerifier(t *testing.T) {
	parentHash := common.HexToHash("0x1234")
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{registryCandidate()},
		Config: electionConfig(1, 0, 1, 1),
	}}
	if _, err := ResolveKoreonValidatorSet(reader, nil, testKoreonParentView(parentHash, 42), 0); !errors.Is(err, errKoreonAdmissionVerifierUnavailable) {
		t.Fatalf("expected missing PoP verifier error, got %v", err)
	}
}

func TestResolveKoreonValidatorSetEnforcesConfiguredCandidateLimit(t *testing.T) {
	parentHash := common.HexToHash("0x1234")
	first := registryCandidate()
	second := electionCandidate(2, 2, 12, 10, 0)
	second.VoteProof = make([]byte, 96)
	reader := &fakeKoreonRegistryReader{snapshot: KoreonValidatorRegistrySnapshot{
		ParentHash: parentHash, ParentNumber: 42,
		Candidates: []KoreonElectionCandidate{first, second},
		Config: KoreonElectionConfig{
			ActiveCount: 1, MaximumCandidates: 1,
			MinimumSelfBond: big.NewInt(1), MinimumTotalBond: big.NewInt(1),
		},
	}}
	verifier := &koreonRegistryPOPVerifier{}
	_, err := ResolveKoreonValidatorSet(reader, verifier, testKoreonParentView(parentHash, 42), 0)
	if !errors.Is(err, errKoreonElectionCandidateLimitExceeded) {
		t.Fatalf("expected candidate population limit error, got %v", err)
	}
	if verifier.calls != 0 {
		t.Fatalf("candidate cap must be enforced before BLS work, got %d verifier calls", verifier.calls)
	}
}

func TestResolveKoreonValidatorSetRejectsUnavailableParentState(t *testing.T) {
	reader := &fakeKoreonRegistryReader{}
	_, err := ResolveKoreonValidatorSet(reader, &koreonRegistryPOPVerifier{}, nil, 0)
	if !errors.Is(err, errKoreonParentStateUnavailable) {
		t.Fatalf("expected unavailable parent state error, got %v", err)
	}
}
