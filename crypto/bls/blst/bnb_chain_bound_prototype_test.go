//go:build ((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) && !blst_disabled

package blst

import (
	"bytes"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	blstlib "github.com/supranational/blst/bindings/go"
)

// This test-only prototype mirrors BNB's chain-bound vote-key ownership proof:
// keccak256(operatorAddress || compressedVotePubkey || uint256(chainID)), then
// a normal BLS signature over that 32-byte digest using the signature DST.
// It does not activate or call the BSC-specific 0x66 precompile.
var koreonBNBSignatureDST = []byte("BLS_SIG_BLS12381G2_XMD:SHA-256_SSWU_RO_POP_")

func prototypeBNBProofMessage(operator [20]byte, pubkey []byte, chainID [32]byte) ([]byte, bool) {
	if len(pubkey) != 48 {
		return nil, false
	}
	return crypto.Keccak256(operator[:], pubkey, chainID[:]), true
}

func prototypeBNBCreateProof(sk *blstlib.SecretKey, operator [20]byte, chainID [32]byte) ([]byte, []byte) {
	pk := new(blstlib.P1Affine).From(sk).Compress()
	msg, ok := prototypeBNBProofMessage(operator, pk, chainID)
	if !ok {
		return nil, nil
	}
	sig := new(blstlib.P2Affine).Sign(sk, msg, koreonBNBSignatureDST)
	return pk, sig.Compress()
}

func prototypeBNBVerifyProof(operator [20]byte, pubkey, proof []byte, chainID [32]byte) bool {
	if len(pubkey) != 48 || len(proof) != 96 {
		return false
	}
	pk := new(blstlib.P1Affine).Uncompress(pubkey)
	if pk == nil || !pk.KeyValidate() || !bytes.Equal(pk.Compress(), pubkey) {
		return false
	}
	sig := new(blstlib.P2Affine).Uncompress(proof)
	if sig == nil || !sig.SigValidate(true) {
		return false
	}
	msg, ok := prototypeBNBProofMessage(operator, pubkey, chainID)
	if !ok {
		return false
	}
	return sig.Verify(true, pk, true, msg, koreonBNBSignatureDST)
}

func TestKoreonBNBChainBoundPrototypeAcceptsCorrectBinding(t *testing.T) {
	sk := testSecretKey(0x61)
	var operator [20]byte
	operator[19] = 0xA1
	var chainID [32]byte
	chainID[31] = 0x42

	pubkey, proof := prototypeBNBCreateProof(sk, operator, chainID)
	if !prototypeBNBVerifyProof(operator, pubkey, proof, chainID) {
		t.Fatal("valid operator/key/chain-bound proof was rejected")
	}
}

func TestKoreonBNBChainBoundPrototypeRejectsWrongOperator(t *testing.T) {
	sk := testSecretKey(0x62)
	var operator [20]byte
	operator[19] = 0xA1
	var wrongOperator [20]byte
	wrongOperator[19] = 0xA2
	var chainID [32]byte
	chainID[31] = 0x42

	pubkey, proof := prototypeBNBCreateProof(sk, operator, chainID)
	if prototypeBNBVerifyProof(wrongOperator, pubkey, proof, chainID) {
		t.Fatal("proof was replayed for a different operator")
	}
}

func TestKoreonBNBChainBoundPrototypeRejectsWrongChainID(t *testing.T) {
	sk := testSecretKey(0x63)
	var operator [20]byte
	operator[19] = 0xA1
	var chainID [32]byte
	chainID[31] = 0x42
	var wrongChainID [32]byte
	wrongChainID[31] = 0x43

	pubkey, proof := prototypeBNBCreateProof(sk, operator, chainID)
	if prototypeBNBVerifyProof(operator, pubkey, proof, wrongChainID) {
		t.Fatal("proof was replayed on a different chain ID")
	}
}

func TestKoreonBNBChainBoundPrototypeRejectsWrongVoteKey(t *testing.T) {
	sk := testSecretKey(0x64)
	var operator [20]byte
	operator[19] = 0xA1
	var chainID [32]byte
	chainID[31] = 0x42

	_, proof := prototypeBNBCreateProof(sk, operator, chainID)
	otherPubkey := new(blstlib.P1Affine).From(testSecretKey(0x65)).Compress()
	if prototypeBNBVerifyProof(operator, otherPubkey, proof, chainID) {
		t.Fatal("proof was accepted for a different vote public key")
	}
}

func TestKoreonBNBChainBoundPrototypeRejectsMalformedInputs(t *testing.T) {
	var operator [20]byte
	var chainID [32]byte
	if prototypeBNBVerifyProof(operator, make([]byte, 47), make([]byte, 96), chainID) {
		t.Fatal("47-byte vote public key was accepted")
	}
	if prototypeBNBVerifyProof(operator, make([]byte, 48), make([]byte, 95), chainID) {
		t.Fatal("95-byte proof was accepted")
	}
}


// TestKoreonBNBCrossLanguageVectorPrint emits a deterministic wire vector for
// the Solidity/Foundry parity test. The seed and values are public test fixtures;
// they must never be used for validator keys.
func TestKoreonBNBCrossLanguageVectorPrint(t *testing.T) {
	sk := testSecretKey(0x71)
	var operator [20]byte
	operator[19] = 0xa1
	var chainID [32]byte
	chainID[31] = 0x42

	pubkey := new(blstlib.P1Affine).From(sk).Compress()
	digest, ok := prototypeBNBProofMessage(operator, pubkey, chainID)
	if !ok {
		t.Fatal("failed to construct cross-language test vector")
	}
	t.Logf("KOREON_VECTOR_OPERATOR=%x", operator)
	t.Logf("KOREON_VECTOR_PUBKEY=%x", pubkey)
	t.Logf("KOREON_VECTOR_CHAIN_ID=%x", chainID)
	t.Logf("KOREON_VECTOR_DIGEST=%x", digest)
}
