package parlia

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	errKoreonRegistryBlockNumber = errors.New("invalid Koreon registry parent number")
	errKoreonRegistryEpochConfig = errors.New("invalid Koreon registry epoch configuration")
	errKoreonRegistryCodeHashMismatch = errors.New("Koreon validator registry code hash does not match genesis pin")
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
func (p *Parlia) resolveCurrentValidators(chain core.ChainContext, parent *types.Header, parentState KoreonParentStateView) ([]common.Address, map[common.Address]*types.BLSPublicKey, error) {
	if !p.chainConfig.IsKoreon() {
		if parent == nil || parent.Number == nil {
			return nil, nil, errKoreonRegistryBlockNumber
		}
		return p.getCurrentValidators(parent.Hash(), new(big.Int).Set(parent.Number))
	}
	if parent == nil || parent.Number == nil || parent.Number.Sign() < 0 || !parent.Number.IsUint64() {
		return nil, nil, errKoreonRegistryBlockNumber
	}
	if parentState == nil || parentState.ParentHash() != parent.Hash() || parentState.ParentNumber() != parent.Number.Uint64() || parentState.StateRoot() != parent.Root {
		return nil, nil, errKoreonParentStateUnavailable
	}
	if err := parentState.Error(); err != nil {
		return nil, nil, err
	}
	profile := p.chainConfig.KoreonConsensus
	if profile == nil || profile.Validate() != nil {
		return nil, nil, errKoreonRegistryEpochConfig
	}
	// Verify the registry bytecode against the genesis-pinned hash in the exact
	// parent state before any reader can interpret contract storage.
	if got := parentState.GetCodeHash(profile.ValidatorRegistryAddress); got != profile.ValidatorRegistryCodeHash {
		return nil, nil, errKoreonRegistryCodeHashMismatch
	}
	if err := parentState.Error(); err != nil {
		return nil, nil, err
	}
	parentNumberUint64 := parent.Number.Uint64()
	currentEpoch, err := (KoreonEpochSchedule{
		GenesisBlock: profile.GenesisBlock,
		EpochLength:  profile.EpochLength,
	}).EpochAt(parentNumberUint64)
	if err != nil {
		return nil, nil, err
	}
	reader := p.koreonRegistryReader
	if reader == nil {
		if chain == nil {
			return nil, nil, errKoreonRegistryReaderUnavailable
		}
		reader, err = NewKoreonValidatorRegistryV1Reader(chain)
		if err != nil {
			return nil, nil, err
		}
	}
	result, err := ResolveKoreonValidatorSet(
		reader,
		p.koreonPOPVerifier,
		parentState,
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
