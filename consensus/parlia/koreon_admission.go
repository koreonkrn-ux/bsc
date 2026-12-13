package parlia

import (
	"errors"
	"fmt"
)

var (
	errKoreonAdmissionVerifierUnavailable = errors.New("koreon BLS proof-of-possession verifier is unavailable")
	errKoreonAdmissionInvalidKeyLength    = errors.New("koreon BLS public key must be 48 bytes")
	errKoreonAdmissionInvalidProofLength  = errors.New("koreon BLS proof-of-possession must be 96 bytes")
)

// KoreonProofOfPossessionVerifier must implement the pinned Koreon BLS POP
// ciphersuite and reject non-canonical, infinity, and non-subgroup points.
// Production implementations must use the audited crypto/bls/blst helper.
type KoreonProofOfPossessionVerifier interface {
	VerifyKoreonProofOfPossession(publicKey, proof []byte) error
}

// VerifyKoreonCandidateAdmissions derives AdmissionVerified from each
// candidate's actual key and proof bytes. It never trusts a pre-populated
// AdmissionVerified flag from registry data. The returned candidates own
// copies of all byte slices. Any invalid candidate fails the entire snapshot
// closed so nodes cannot silently elect different subsets.
func VerifyKoreonCandidateAdmissions(
	candidates []KoreonElectionCandidate,
	verifier KoreonProofOfPossessionVerifier,
) ([]KoreonElectionCandidate, error) {
	if verifier == nil {
		return nil, errKoreonAdmissionVerifierUnavailable
	}
	verified := make([]KoreonElectionCandidate, len(candidates))
	for i := range candidates {
		candidate := cloneElectionCandidate(candidates[i])
		candidate.AdmissionVerified = false
		if len(candidate.VotePubkey) != 48 {
			return nil, fmt.Errorf("candidate %d: %w", i, errKoreonAdmissionInvalidKeyLength)
		}
		if len(candidate.VoteProof) != 96 {
			return nil, fmt.Errorf("candidate %d: %w", i, errKoreonAdmissionInvalidProofLength)
		}
		if err := verifier.VerifyKoreonProofOfPossession(candidate.VotePubkey, candidate.VoteProof); err != nil {
			return nil, fmt.Errorf("candidate %d: invalid Koreon BLS proof-of-possession: %w", i, err)
		}
		candidate.AdmissionVerified = true
		verified[i] = candidate
	}
	return verified, nil
}
