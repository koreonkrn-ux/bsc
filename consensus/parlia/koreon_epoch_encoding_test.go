package parlia

import (
	"bytes"
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func epochCandidate(signer byte, keyByte byte) KoreonElectionCandidate {
	key := bytes.Repeat([]byte{keyByte}, types.BLSPublicKeyLength)
	return KoreonElectionCandidate{Signer: common.BytesToAddress([]byte{signer}), VotePubkey: key}
}

func TestBuildKoreonParliaValidatorSetSortsBySigner(t *testing.T) {
	result := KoreonElectionResult{Active: []KoreonElectionCandidate{epochCandidate(2, 0x22), epochCandidate(1, 0x11)}}
	validators, keys, err := BuildKoreonParliaValidatorSet(result)
	if err != nil {
		t.Fatal(err)
	}
	if len(validators) != 2 || validators[0] != common.BytesToAddress([]byte{1}) || validators[1] != common.BytesToAddress([]byte{2}) {
		t.Fatalf("unexpected validator ordering: %v", validators)
	}
	if keys[validators[0]] == nil || keys[validators[0]][0] != 0x11 || keys[validators[1]][0] != 0x22 {
		t.Fatal("vote public keys were not preserved with their signers")
	}
}

func TestEncodeKoreonParliaEpochValidatorBytesIsCanonical(t *testing.T) {
	a := KoreonElectionResult{Active: []KoreonElectionCandidate{epochCandidate(2, 0x22), epochCandidate(1, 0x11)}}
	b := KoreonElectionResult{Active: []KoreonElectionCandidate{epochCandidate(1, 0x11), epochCandidate(2, 0x22)}}
	encodedA, err := EncodeKoreonParliaEpochValidatorBytes(a)
	if err != nil {
		t.Fatal(err)
	}
	encodedB, err := EncodeKoreonParliaEpochValidatorBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encodedA, encodedB) {
		t.Fatal("epoch encoding depends on input order")
	}
	if len(encodedA) != 2*(common.AddressLength+types.BLSPublicKeyLength) {
		t.Fatalf("unexpected payload length: %d", len(encodedA))
	}
}

func TestBuildKoreonParliaValidatorSetRejectsInvalidSet(t *testing.T) {
	tests := []struct {
		name   string
		active []KoreonElectionCandidate
		want   error
	}{
		{name: "empty", active: nil, want: errKoreonEpochValidatorCount},
		{name: "zero signer", active: []KoreonElectionCandidate{{VotePubkey: bytes.Repeat([]byte{1}, types.BLSPublicKeyLength)}}, want: errKoreonEpochValidatorSet},
		{name: "wrong key length", active: []KoreonElectionCandidate{{Signer: common.BytesToAddress([]byte{1}), VotePubkey: []byte{1}}}, want: errKoreonEpochValidatorSet},
		{name: "zero key", active: []KoreonElectionCandidate{{Signer: common.BytesToAddress([]byte{1}), VotePubkey: make([]byte, types.BLSPublicKeyLength)}}, want: errKoreonEpochValidatorSet},
		{name: "duplicate signer", active: []KoreonElectionCandidate{epochCandidate(1, 0x11), epochCandidate(1, 0x22)}, want: errKoreonEpochValidatorSet},
		{name: "duplicate BLS key", active: []KoreonElectionCandidate{epochCandidate(1, 0x11), epochCandidate(2, 0x11)}, want: errKoreonEpochValidatorSet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := BuildKoreonParliaValidatorSet(KoreonElectionResult{Active: tt.active})
			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

func TestBuildKoreonParliaValidatorSetRejectsCountAboveUint8(t *testing.T) {
	active := make([]KoreonElectionCandidate, 256)
	for i := range active {
		active[i] = epochCandidate(byte(i%255+1), byte(i%254+1))
		active[i].Signer = common.BigToAddress(new(big.Int).SetUint64(uint64(i + 1)))
	}
	_, _, err := BuildKoreonParliaValidatorSet(KoreonElectionResult{Active: active})
	if !errors.Is(err, errKoreonEpochValidatorCount) {
		t.Fatalf("expected count bound error, got %v", err)
	}
}
