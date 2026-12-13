package parlia

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

var (
	errKoreonRegistryReaderUnavailable = errors.New("koreon validator registry snapshot reader is unavailable")
	errKoreonRegistryParentMismatch    = errors.New("koreon validator registry snapshot does not match requested parent")
	errKoreonRegistryEpochMismatch     = errors.New("koreon validator registry epoch does not match parent-derived epoch")
)

// KoreonValidatorRegistrySnapshot is a complete registry view read from one
// canonical parent state. The reader implementation is consensus-critical:
// it must resolve parentHash/parentNumber to that exact state root and must
// never substitute latest state, an external RPC result, or a local cache.
type KoreonValidatorRegistrySnapshot struct {
	ParentHash   common.Hash
	ParentNumber uint64
	Candidates   []KoreonElectionCandidate
	Config       KoreonElectionConfig
}

// KoreonValidatorRegistrySnapshotReader supplies the registry view for the
// exact parent block being processed. Implementations must be deterministic
// across nodes and return the raw VotePubkey and VoteProof bytes from that
// state. AdmissionVerified is untrusted input and is overwritten by resolver.
type KoreonValidatorRegistrySnapshotReader interface {
	ReadKoreonValidatorRegistrySnapshot(parent KoreonParentStateView) (KoreonValidatorRegistrySnapshot, error)
}

// ResolveKoreonValidatorSet binds registry data to the requested parent
// identity and a parent-derived epoch, verifies every candidate's IETF BLS POP,
// and only then runs the deterministic election. The reader cannot choose the
// epoch used to evaluate activation or exit eligibility.
func ResolveKoreonValidatorSet(reader KoreonValidatorRegistrySnapshotReader, verifier KoreonProofOfPossessionVerifier, parent KoreonParentStateView, expectedEpoch uint64) (KoreonElectionResult, error) {
	if reader == nil {
		return KoreonElectionResult{}, errKoreonRegistryReaderUnavailable
	}
	if parent == nil {
		return KoreonElectionResult{}, errKoreonParentStateUnavailable
	}
	if err := parent.Error(); err != nil {
		return KoreonElectionResult{}, err
	}
	parentHash, parentNumber := parent.ParentHash(), parent.ParentNumber()
	snapshot, err := reader.ReadKoreonValidatorRegistrySnapshot(parent)
	if err != nil {
		return KoreonElectionResult{}, err
	}
	// StateDB can record trie/database errors during reads. Check again after
	// the reader has completed all contract storage/code queries.
	if err := parent.Error(); err != nil {
		return KoreonElectionResult{}, err
	}
	if snapshot.ParentHash != parentHash || snapshot.ParentNumber != parentNumber {
		return KoreonElectionResult{}, errKoreonRegistryParentMismatch
	}
	if snapshot.Config.CurrentEpoch != expectedEpoch {
		return KoreonElectionResult{}, errKoreonRegistryEpochMismatch
	}
	// Enforce the chain-profile bound before BLS verification or any
	// candidate-sized allocations. A reader cannot force unbounded PoP work.
	if snapshot.Config.MaximumCandidates == 0 {
		return KoreonElectionResult{}, errKoreonElectionInvalidConfig
	}
	if uint64(len(snapshot.Candidates)) > snapshot.Config.MaximumCandidates {
		return KoreonElectionResult{}, errKoreonElectionCandidateLimitExceeded
	}
	verifiedCandidates, err := VerifyKoreonCandidateAdmissions(snapshot.Candidates, verifier)
	if err != nil {
		return KoreonElectionResult{}, err
	}
	config := KoreonElectionConfig{
		ActiveCount:       snapshot.Config.ActiveCount,
		StandbyCount:      snapshot.Config.StandbyCount,
		MaximumCandidates: snapshot.Config.MaximumCandidates,
		MinimumSelfBond:   cloneElectionBigInt(snapshot.Config.MinimumSelfBond),
		MinimumTotalBond:  cloneElectionBigInt(snapshot.Config.MinimumTotalBond),
		CurrentEpoch:      expectedEpoch,
	}
	return ElectKoreonValidators(verifiedCandidates, config)
}

func cloneElectionBigInt(value *big.Int) *big.Int {
	if value == nil {
		return nil
	}
	return new(big.Int).Set(value)
}
