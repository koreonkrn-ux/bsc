//go:build ((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) && !blst_disabled

// Package blst contains Koreon BLS helpers built on the pinned blst binding.
// Parlia uses this helper for Koreon candidate proof-of-possession admission.
package blst

import (
	"errors"

	blstlib "github.com/supranational/blst/bindings/go"
)

var (
	// ErrKoreonPoPInvalidLength is returned when a key or proof has a non-wire length.
	ErrKoreonPoPInvalidLength = errors.New("Koreon BLS proof-of-possession: invalid length")
	// ErrKoreonPoPInvalidPublicKey is returned for malformed, non-canonical,
	// non-subgroup, or infinity public-key encodings.
	ErrKoreonPoPInvalidPublicKey = errors.New("Koreon BLS proof-of-possession: invalid public key")
	// ErrKoreonPoPInvalidProof is returned when the proof is malformed or invalid.
	ErrKoreonPoPInvalidProof = errors.New("Koreon BLS proof-of-possession: invalid proof")
)

var koreonPoPDST = []byte("BLS_POP_BLS12381G2_XMD:SHA-256_SSWU_RO_POP_")

// VerifyKoreonProofOfPossession validates a minimal-public-key-size BLS12-381
// proof of possession (48-byte public key, 96-byte proof) using the dedicated
// POP ciphersuite DST. It rejects malformed/non-canonical points, points that
// fail subgroup/infinity validation, and proofs that do not verify.
//
// Parlia uses this helper as the cryptographic check within candidate
// admission. A successful proof check alone is not candidate authorization:
// operator/signer/key uniqueness and canonical-parent-state eligibility are
// enforced separately by the registry admission and election pipeline.
func VerifyKoreonProofOfPossession(publicKeyBytes, proofBytes []byte) error {
	if len(publicKeyBytes) != 48 || len(proofBytes) != 96 {
		return ErrKoreonPoPInvalidLength
	}

	publicKey := new(blstlib.P1Affine).Uncompress(publicKeyBytes)
	if publicKey == nil || !publicKey.KeyValidate() {
		return ErrKoreonPoPInvalidPublicKey
	}
	if !equalBytes(publicKey.Compress(), publicKeyBytes) {
		return ErrKoreonPoPInvalidPublicKey
	}

	proof := new(blstlib.P2Affine).Uncompress(proofBytes)
	if proof == nil || !proof.SigValidate(true) {
		return ErrKoreonPoPInvalidProof
	}
	if !proof.Verify(true, publicKey, true, publicKeyBytes, koreonPoPDST) {
		return ErrKoreonPoPInvalidProof
	}
	return nil
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
