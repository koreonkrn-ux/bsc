//go:build ((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) && !blst_disabled

package blst

import (
	"testing"

	prysmbls "github.com/prysmaticlabs/prysm/v5/crypto/bls"
	blstlib "github.com/supranational/blst/bindings/go"
)

var koreonVoteDST = []byte("BLS_SIG_BLS12381G2_XMD:SHA-256_SSWU_RO_POP_")

// This is a compatibility gate between the exact Prysm API used by Parlia
// and the isolated blst PoP helper. It deliberately does not modify Parlia.
func TestKoreonPrysmBlstPublicKeyAndVoteSignatureCompatibility(t *testing.T) {
	sk := testSecretKey(0x71)
	pk := new(blstlib.P1Affine).From(sk)
	pkBytes := pk.Compress()

	prysmPK, err := prysmbls.PublicKeyFromBytes(pkBytes)
	if err != nil {
		t.Fatalf("Parlia's Prysm public-key parser rejected blst key: %v", err)
	}

	var message [32]byte
	copy(message[:], []byte("Koreon cross-library vote compatibility fixture"))
	signature := new(blstlib.P2Affine).Sign(sk, message[:], koreonVoteDST)
	signatureBytes := signature.Compress()

	prysmSignature, err := prysmbls.SignatureFromBytes(signatureBytes)
	if err != nil {
		t.Fatalf("Parlia's Prysm signature parser rejected blst signature: %v", err)
	}
	if !prysmSignature.FastAggregateVerify([]prysmbls.PublicKey{prysmPK}, message) {
		t.Fatal("Prysm FastAggregateVerify rejected a valid blst vote signature")
	}
}

func TestKoreonPrysmBlstRejectsPoPAsVoteSignature(t *testing.T) {
	sk := testSecretKey(0x72)
	pk := new(blstlib.P1Affine).From(sk)
	pkBytes := pk.Compress()
	proof, _ := prototypePoP(sk)

	prysmPK, err := prysmbls.PublicKeyFromBytes(pkBytes)
	if err != nil {
		t.Fatalf("Prysm public-key parser rejected valid blst key: %v", err)
	}
	prysmProof, err := prysmbls.SignatureFromBytes(proof)
	if err != nil {
		t.Fatalf("Prysm signature parser rejected valid compressed PoP point: %v", err)
	}
	var voteMessage [32]byte
	copy(voteMessage[:], pkBytes)
	if prysmProof.FastAggregateVerify([]prysmbls.PublicKey{prysmPK}, voteMessage) {
		t.Fatal("dedicated-DST PoP was accepted as an ordinary Parlia vote signature")
	}
}

func TestKoreonPrysmBlstRejectsVoteSignatureAsPoP(t *testing.T) {
	sk := testSecretKey(0x73)
	pk := new(blstlib.P1Affine).From(sk)
	pkBytes := pk.Compress()
	vote := new(blstlib.P2Affine).Sign(sk, pkBytes, koreonVoteDST).Compress()

	if len(vote) != 96 {
		t.Fatalf("unexpected vote signature length: %d bytes", len(vote))
	}
	if err := VerifyKoreonProofOfPossession(pkBytes, vote); err == nil {
		t.Fatal("ordinary Parlia vote signature was accepted as dedicated-DST PoP")
	}
}
