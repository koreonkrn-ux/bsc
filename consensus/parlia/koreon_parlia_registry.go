package parlia

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	errKoreonRegistryBlockNumber = errors.New("invalid Koreon registry parent number")
	errKoreonRegistryEpochConfig = errors.New("invalid Koreon registry epoch configuration")
)

// ConfigureKoreonValidatorRegistry installs the consensus-owned Koreon state
// reader and IETF proof-of-possession verifier. Call this before the Parlia
// engine is started. Passing nil keeps the engine fail-closed.
func (p *Parlia) ConfigureKoreonValidatorRegistry(reader KoreonValidatorRegistrySnapshotReader, verifier KoreonProofOfPossessionVerifier) {
	p.koreonRegistryReader = reader
	p.koreonPOPVerifier = verifier
}

// resolveCurrentValidators is shared by epoch proposal and epoch verification.
// BNB retains the original contract-backed path; Koreon uses only its exact
// parent-state registry snapshot and mandatory BLS PoP admission.
func (p *Parlia) resolveCurrentValidators(parentHash common.Hash, parentNumber *big.Int) ([]common.Address, map[common.Address]*types.BLSPublicKey, error) {
	if !p.chainConfig.IsKoreon() {
		return p.getCurrentValidators(parentHash, parentNumber)
	}
	if parentNumber == nil || parentNumber.Sign() < 0 || !parentNumber.IsUint64() {
		return nil, nil, errKoreonRegistryBlockNumber
	}
	profile := p.chainConfig.KoreonConsensus
	if profile == nil || profile.Validate() != nil {
		return nil, nil, errKoreonRegistryEpochConfig
	}
	parentNumberUint64 := parentNumber.Uint64()
	currentEpoch, err := (KoreonEpochSchedule{
		GenesisBlock: profile.GenesisBlock,
		EpochLength:  profile.EpochLength,
	}).EpochAt(parentNumberUint64)
	if err != nil {
		return nil, nil, err
	}
	result, err := ResolveKoreonValidatorSet(
		p.koreonRegistryReader,
		p.koreonPOPVerifier,
		parentHash,
		parentNumberUint64,
		currentEpoch,
	)
	if err != nil {
		return nil, nil, err
	}
	validators, voteKeys, err := BuildKoreonParliaValidatorSet(result)
	if err != nil {
		return nil, nil, err
	}
	return validators, voteKeys, nil
}
