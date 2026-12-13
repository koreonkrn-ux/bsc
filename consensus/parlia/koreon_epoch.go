package parlia

import "errors"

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
