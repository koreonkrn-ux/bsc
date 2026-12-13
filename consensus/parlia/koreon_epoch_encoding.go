package parlia

import (
	"bytes"
	"errors"
	"sort"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	errKoreonEpochValidatorCount = errors.New("koreon active validator count exceeds Parlia epoch header limit")
	errKoreonEpochValidatorSet   = errors.New("invalid Koreon validator set for Parlia epoch header")
)

// BuildKoreonParliaValidatorSet converts the deterministic election result to
// the address-sorted representation expected by Parlia epoch headers. Parlia
// encodes the validator count in one byte and each Luban-era entry as
// address || 48-byte BLS vote key.
func BuildKoreonParliaValidatorSet(result KoreonElectionResult) ([]common.Address, map[common.Address]*types.BLSPublicKey, error) {
	if len(result.Active) == 0 || len(result.Active) > 255 {
		return nil, nil, errKoreonEpochValidatorCount
	}
	candidates := make([]KoreonElectionCandidate, len(result.Active))
	copy(candidates, result.Active)
	sort.Slice(candidates, func(i, j int) bool {
		return bytes.Compare(candidates[i].Signer[:], candidates[j].Signer[:]) < 0
	})
	validators := make([]common.Address, len(candidates))
	voteKeys := make(map[common.Address]*types.BLSPublicKey, len(candidates))
	seenKeys := make(map[string]struct{}, len(candidates))
	for i, candidate := range candidates {
		if candidate.Signer == (common.Address{}) || len(candidate.VotePubkey) != types.BLSPublicKeyLength {
			return nil, nil, errKoreonEpochValidatorSet
		}
		if i > 0 && candidates[i-1].Signer == candidate.Signer {
			return nil, nil, errKoreonEpochValidatorSet
		}
		if bytes.Equal(candidate.VotePubkey, make([]byte, types.BLSPublicKeyLength)) {
			return nil, nil, errKoreonEpochValidatorSet
		}
		if _, exists := seenKeys[string(candidate.VotePubkey)]; exists {
			return nil, nil, errKoreonEpochValidatorSet
		}
		seenKeys[string(candidate.VotePubkey)] = struct{}{}
		voteKey := new(types.BLSPublicKey)
		copy(voteKey[:], candidate.VotePubkey)
		validators[i] = candidate.Signer
		voteKeys[candidate.Signer] = voteKey
	}
	return validators, voteKeys, nil
}

// EncodeKoreonParliaEpochValidatorBytes emits the canonical Luban-era
// validator payload: signer address followed by its BLS vote public key.
// The count byte is encoded separately by Parlia in header.Extra.
func EncodeKoreonParliaEpochValidatorBytes(result KoreonElectionResult) ([]byte, error) {
	validators, voteKeys, err := BuildKoreonParliaValidatorSet(result)
	if err != nil {
		return nil, err
	}
	encoded := make([]byte, len(validators)*(common.AddressLength+types.BLSPublicKeyLength))
	for i, validator := range validators {
		offset := i * (common.AddressLength + types.BLSPublicKeyLength)
		copy(encoded[offset:offset+common.AddressLength], validator[:])
		voteKey := voteKeys[validator]
		copy(encoded[offset+common.AddressLength:offset+common.AddressLength+types.BLSPublicKeyLength], voteKey[:])
	}
	return encoded, nil
}
