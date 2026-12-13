package parlia

import (
	"bytes"
	"errors"
	"math/big"
	"sort"

	"github.com/ethereum/go-ethereum/common"
)

var (
	errKoreonElectionInvalidConfig         = errors.New("invalid koreon election configuration")
	errKoreonElectionInvalidCandidate      = errors.New("invalid koreon validator candidate")
	errKoreonElectionDuplicateSigner       = errors.New("duplicate koreon validator signer")
	errKoreonElectionDuplicateOperator     = errors.New("duplicate koreon validator operator")
	errKoreonElectionDuplicateVoteKey      = errors.New("duplicate koreon validator BLS key")
	errKoreonElectionInsufficientCandidates = errors.New("insufficient eligible koreon validator candidates")
	errKoreonElectionCandidateLimitExceeded = errors.New("koreon candidate population exceeds configured maximum")
)

// KoreonElectionCandidate is an immutable view of candidate data read from one
// canonical parent-state snapshot. VoteProof is the standardized 96-byte
// proof-of-possession submitted with VotePubkey. AdmissionVerified is derived
// by VerifyKoreonCandidateAdmissions, never trusted from registry input.
type KoreonElectionCandidate struct {
	Operator          common.Address
	Signer            common.Address
	VotePubkey        []byte
	VoteProof         []byte
	SelfBond          *big.Int
	DelegatedBond     *big.Int
	AdmissionVerified bool
	Jailed            bool
	Retiring          bool // Legacy alias for pre-V1 callers; new readers set ExitScheduled.
	ExitScheduled     bool
	ActivationEpoch   uint64
	ExitEpoch         uint64 // zero means no scheduled exit
}

// KoreonElectionConfig contains protocol parameters. No economic defaults are
// supplied: callers must pass the parameters selected by the chain profile.
type KoreonElectionConfig struct {
	ActiveCount      int
	StandbyCount     int
	MaximumCandidates uint64
	MinimumSelfBond  *big.Int
	MinimumTotalBond *big.Int
	CurrentEpoch     uint64
}

// KoreonElectionResult is ordered by stake descending, then signer ascending.
type KoreonElectionResult struct {
	Active  []KoreonElectionCandidate
	Standby []KoreonElectionCandidate
}

func cloneElectionCandidate(candidate KoreonElectionCandidate) KoreonElectionCandidate {
	candidate.VotePubkey = append([]byte(nil), candidate.VotePubkey...)
	candidate.VoteProof = append([]byte(nil), candidate.VoteProof...)
	if candidate.SelfBond != nil {
		candidate.SelfBond = new(big.Int).Set(candidate.SelfBond)
	}
	if candidate.DelegatedBond != nil {
		candidate.DelegatedBond = new(big.Int).Set(candidate.DelegatedBond)
	}
	return candidate
}

func electionBond(candidate KoreonElectionCandidate) *big.Int {
	total := new(big.Int)
	total.Add(total, candidate.SelfBond)
	total.Add(total, candidate.DelegatedBond)
	return total
}

// ElectKoreonValidators deterministically partitions a canonical candidate
// snapshot into active and standby sets. It performs structural checks and
// identity uniqueness checks, but deliberately does not perform BLS PoP
// verification or read chain state. The caller must supply candidates and
// parameters derived from the same canonical parent state.
func ElectKoreonValidators(candidates []KoreonElectionCandidate, config KoreonElectionConfig) (KoreonElectionResult, error) {
	if config.ActiveCount <= 0 || config.StandbyCount < 0 || config.MaximumCandidates == 0 ||
		config.MinimumSelfBond == nil || config.MinimumTotalBond == nil ||
		config.MinimumSelfBond.Sign() < 0 || config.MinimumTotalBond.Sign() < 0 {
		return KoreonElectionResult{}, errKoreonElectionInvalidConfig
	}
	// Bound the candidate population before allocating maps or iterating over
	// registry data. The maximum is an explicit chain-profile parameter.
	if uint64(len(candidates)) > config.MaximumCandidates {
		return KoreonElectionResult{}, errKoreonElectionCandidateLimitExceeded
	}
	// Bound counts before addition/allocation to avoid integer overflow and
	// allocations larger than the supplied canonical candidate population.
	if config.ActiveCount > len(candidates) ||
		config.StandbyCount > len(candidates)-config.ActiveCount {
		return KoreonElectionResult{}, errKoreonElectionInsufficientCandidates
	}

	seenOperators := make(map[common.Address]struct{}, len(candidates))
	seenSigners := make(map[common.Address]struct{}, len(candidates))
	seenVoteKeys := make(map[[48]byte]struct{}, len(candidates))
	eligible := make([]KoreonElectionCandidate, 0, len(candidates))

	for _, candidate := range candidates {
		if candidate.Operator == (common.Address{}) || candidate.Signer == (common.Address{}) ||
			len(candidate.VotePubkey) != 48 || candidate.SelfBond == nil ||
			candidate.DelegatedBond == nil || candidate.SelfBond.Sign() < 0 ||
			candidate.DelegatedBond.Sign() < 0 || candidate.SelfBond.BitLen() > 256 ||
			candidate.DelegatedBond.BitLen() > 256 ||
			(candidate.ExitEpoch != 0 && candidate.ExitEpoch <= candidate.ActivationEpoch) ||
			((candidate.Retiring || candidate.ExitScheduled) && candidate.ExitEpoch != 0 && candidate.ExitEpoch <= candidate.ActivationEpoch) ||
			(candidate.ExitEpoch != 0 && !(candidate.Retiring || candidate.ExitScheduled)) ||
			(candidate.Retiring && candidate.ExitEpoch == 0 && !candidate.ExitScheduled) {
			return KoreonElectionResult{}, errKoreonElectionInvalidCandidate
		}

		var voteKey [48]byte
		copy(voteKey[:], candidate.VotePubkey)
		if voteKey == ([48]byte{}) {
			return KoreonElectionResult{}, errKoreonElectionInvalidCandidate
		}
		if _, exists := seenOperators[candidate.Operator]; exists {
			return KoreonElectionResult{}, errKoreonElectionDuplicateOperator
		}
		if _, exists := seenSigners[candidate.Signer]; exists {
			return KoreonElectionResult{}, errKoreonElectionDuplicateSigner
		}
		if _, exists := seenVoteKeys[voteKey]; exists {
			return KoreonElectionResult{}, errKoreonElectionDuplicateVoteKey
		}
		seenOperators[candidate.Operator] = struct{}{}
		seenSigners[candidate.Signer] = struct{}{}
		seenVoteKeys[voteKey] = struct{}{}

		if !candidate.AdmissionVerified || candidate.Jailed ||
			candidate.ActivationEpoch > config.CurrentEpoch ||
			((candidate.Retiring || candidate.ExitScheduled) && config.CurrentEpoch >= candidate.ExitEpoch) ||
			candidate.SelfBond.Cmp(config.MinimumSelfBond) < 0 ||
			electionBond(candidate).Cmp(config.MinimumTotalBond) < 0 {
			continue
		}
		eligible = append(eligible, cloneElectionCandidate(candidate))
	}

	sort.Slice(eligible, func(i, j int) bool {
		left, right := electionBond(eligible[i]), electionBond(eligible[j])
		if cmp := left.Cmp(right); cmp != 0 {
			return cmp > 0
		}
		return bytes.Compare(eligible[i].Signer[:], eligible[j].Signer[:]) < 0
	})

	required := config.ActiveCount + config.StandbyCount
	if len(eligible) < required {
		return KoreonElectionResult{}, errKoreonElectionInsufficientCandidates
	}
	result := KoreonElectionResult{
		Active:  make([]KoreonElectionCandidate, config.ActiveCount),
		Standby: make([]KoreonElectionCandidate, config.StandbyCount),
	}
	for i := range result.Active {
		result.Active[i] = cloneElectionCandidate(eligible[i])
	}
	for i := range result.Standby {
		result.Standby[i] = cloneElectionCandidate(eligible[config.ActiveCount+i])
	}
	return result, nil
}
