package parlia

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

var (
	errKoreonRegistryReaderUnavailable = errors.New("koreon validator registry snapshot reader is unavailable")
	errKoreonRegistryParentMismatch    = errors.New("koreon validator registry snapshot does not match requested parent")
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
// across nodes and must derive AdmissionVerified from consensus state.
type KoreonValidatorRegistrySnapshotReader interface {
	ReadKoreonValidatorRegistrySnapshot(parentHash common.Hash, parentNumber uint64) (KoreonValidatorRegistrySnapshot, error)
}

// ResolveKoreonValidatorSet binds registry data and election parameters to
// the requested parent identity before running the pure deterministic
// election. It does not itself authenticate BLS keys or implement a state
// reader; those responsibilities belong to the consensus-owned reader.
func ResolveKoreonValidatorSet(reader KoreonValidatorRegistrySnapshotReader, parentHash common.Hash, parentNumber uint64) (KoreonElectionResult, error) {
	if reader == nil {
		return KoreonElectionResult{}, errKoreonRegistryReaderUnavailable
	}
	snapshot, err := reader.ReadKoreonValidatorRegistrySnapshot(parentHash, parentNumber)
	if err != nil {
		return KoreonElectionResult{}, err
	}
	if snapshot.ParentHash != parentHash || snapshot.ParentNumber != parentNumber {
		return KoreonElectionResult{}, errKoreonRegistryParentMismatch
	}
	config := KoreonElectionConfig{
		ActiveCount:      snapshot.Config.ActiveCount,
		StandbyCount:     snapshot.Config.StandbyCount,
		MinimumSelfBond:  cloneElectionBigInt(snapshot.Config.MinimumSelfBond),
		MinimumTotalBond: cloneElectionBigInt(snapshot.Config.MinimumTotalBond),
		CurrentEpoch:     snapshot.Config.CurrentEpoch,
	}
	return ElectKoreonValidators(snapshot.Candidates, config)
}

func cloneElectionBigInt(value *big.Int) *big.Int {
	if value == nil {
		return nil
	}
	return new(big.Int).Set(value)
}
