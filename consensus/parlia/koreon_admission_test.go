package parlia

import (
	"errors"
	"testing"
)

type koreonPOPVerifierStub struct {
	err error
	calls int
}

func (v *koreonPOPVerifierStub) VerifyKoreonProofOfPossession(key, proof []byte) error {
	v.calls++
	if len(key) != 48 || len(proof) != 96 {
		return errors.New("unexpected wire length")
	}
	return v.err
}

func TestVerifyKoreonCandidateAdmissionsDerivesAdmissionFlag(t *testing.T) {
	candidate := electionCandidate(1, 2, 3, 10, 0)
	candidate.AdmissionVerified = false
	candidate.VoteProof = make([]byte, 96)
	verifier := &koreonPOPVerifierStub{}
	got, err := VerifyKoreonCandidateAdmissions([]KoreonElectionCandidate{candidate}, verifier)
	if err != nil {
		t.Fatal(err)
	}
	if verifier.calls != 1 || !got[0].AdmissionVerified {
		t.Fatalf("admission not derived from verifier: calls=%d candidate=%+v", verifier.calls, got[0])
	}
	got[0].VotePubkey[0] ^= 0xff
	got[0].VoteProof[0] ^= 0xff
	if candidate.VotePubkey[0] != 3 || candidate.VoteProof[0] != 0 {
		t.Fatal("verified result aliases registry input")
	}
}

func TestVerifyKoreonCandidateAdmissionsDoesNotTrustRegistryFlag(t *testing.T) {
	candidate := electionCandidate(1, 2, 3, 10, 0)
	candidate.AdmissionVerified = true
	candidate.VoteProof = make([]byte, 96)
	verifier := &koreonPOPVerifierStub{err: errors.New("bad proof")}
	if _, err := VerifyKoreonCandidateAdmissions([]KoreonElectionCandidate{candidate}, verifier); err == nil {
		t.Fatal("invalid proof was admitted from a pre-set registry flag")
	}
}

func TestVerifyKoreonCandidateAdmissionsFailsClosed(t *testing.T) {
	candidate := electionCandidate(1, 2, 3, 10, 0)
	candidate.VoteProof = make([]byte, 96)
	if _, err := VerifyKoreonCandidateAdmissions([]KoreonElectionCandidate{candidate}, nil); !errors.Is(err, errKoreonAdmissionVerifierUnavailable) {
		t.Fatalf("expected missing verifier error, got %v", err)
	}
	if _, err := VerifyKoreonCandidateAdmissions([]KoreonElectionCandidate{candidate}, &koreonPOPVerifierStub{}); err != nil {
		t.Fatal(err)
	}
	candidate.VoteProof = candidate.VoteProof[:95]
	if _, err := VerifyKoreonCandidateAdmissions([]KoreonElectionCandidate{candidate}, &koreonPOPVerifierStub{}); !errors.Is(err, errKoreonAdmissionInvalidProofLength) {
		t.Fatalf("expected proof length error, got %v", err)
	}
	candidate = electionCandidate(1, 2, 3, 10, 0)
	candidate.VoteProof = make([]byte, 96)
	candidate.VotePubkey = candidate.VotePubkey[:47]
	if _, err := VerifyKoreonCandidateAdmissions([]KoreonElectionCandidate{candidate}, &koreonPOPVerifierStub{}); !errors.Is(err, errKoreonAdmissionInvalidKeyLength) {
		t.Fatalf("expected key length error, got %v", err)
	}
}
