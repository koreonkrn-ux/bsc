package parlia

import (
	"errors"

	"github.com/ethereum/go-ethereum/params"
)

var errKoreonEpochSchedule = errors.New("invalid Koreon epoch schedule")

// KoreonEpochSchedule is the chain-profile epoch anchor. It must be pinned in
// genesis/chain configuration and must never inherit BNB snapshot defaults.
// Epoch zero begins at GenesisBlock; each subsequent epoch begins after exactly
// EpochLength blocks. Callers must derive the epoch from the exact parent block.
type KoreonEpochSchedule struct {
	GenesisBlock uint64
	EpochLength  uint64
}

// EpochAt returns the epoch containing parentBlock. The subtraction-first
// calculation avoids overflow even when the schedule anchor is non-zero.
func (s KoreonEpochSchedule) EpochAt(parentBlock uint64) (uint64, error) {
	if s.EpochLength == 0 || parentBlock < s.GenesisBlock {
		return 0, errKoreonEpochSchedule
	}
	return (parentBlock - s.GenesisBlock) / s.EpochLength, nil
}

// IsEpochStart reports whether block is the first block of an epoch.
func (s KoreonEpochSchedule) IsEpochStart(block uint64) bool {
	return s.EpochLength != 0 && block >= s.GenesisBlock &&
		(block-s.GenesisBlock)%s.EpochLength == 0
}


// isKoreonValidatorSetActivationBlock evaluates the activation offset relative
// to the configured genesis anchor without adding values that could overflow.
func isKoreonValidatorSetActivationBlock(number uint64, profile *params.KoreonConsensusConfig) bool {
	if profile == nil || profile.Validate() != nil || number < profile.GenesisBlock {
		return false
	}
	return (number-profile.GenesisBlock)%profile.EpochLength == profile.ValidatorSetActivationOffset
}


// isValidatorSetCheckpointForConfig identifies the block that carries the
// validator-set payload. Koreon uses its configured activation offset; BNB
// retains its epoch-start encoding.
func isValidatorSetCheckpointForConfig(block uint64, chainConfig *params.ChainConfig, epochLength uint64) bool {
	if chainConfig != nil && chainConfig.IsKoreon() {
		// Genesis carries the initial validator set even when later transitions
		// use a non-zero activation offset.
		return block == 0 || isKoreonValidatorSetActivationBlock(block, chainConfig.KoreonConsensus)
	}
	return isEpochStartForConfig(block, chainConfig, epochLength)
}

// isEpochStartForConfig applies the Koreon genesis anchor when the chain profile
// selects Koreon. Other Parlia networks retain the upstream modulo rule.
func isEpochStartForConfig(block uint64, chainConfig *params.ChainConfig, epochLength uint64) bool {
	if chainConfig != nil && chainConfig.IsKoreon() {
		if chainConfig.KoreonConsensus == nil || chainConfig.KoreonConsensus.Validate() != nil {
			return false
		}
		schedule := KoreonEpochSchedule{
			GenesisBlock: chainConfig.KoreonConsensus.GenesisBlock,
			EpochLength:  chainConfig.KoreonConsensus.EpochLength,
		}
		return schedule.IsEpochStart(block)
	}
	return epochLength != 0 && block%epochLength == 0
}
