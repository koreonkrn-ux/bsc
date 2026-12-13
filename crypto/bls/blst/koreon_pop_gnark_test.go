//go:build ((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) && !blst_disabled

package blst

import (
	"bytes"
	"testing"

	gnarkbls "github.com/consensys/gnark-crypto/ecc/bls12-381"
	blstlib "github.com/supranational/blst/bindings/go"
)

// verifyKoreonPoPWithGnark is a test-only differential verifier. It must not
// be imported by consensus, EVM execution, or production validator admission.
func verifyKoreonPoPWithGnark(publicKeyBytes, proofBytes []byte) bool {
	if len(publicKeyBytes) != 48 || len(proofBytes) != 96 {
		return false
	}

	var publicKey gnarkbls.G1Affine
	n, err := publicKey.SetBytes(publicKeyBytes)
	encodedPublicKey := publicKey.Bytes()
	if err != nil || n != len(publicKeyBytes) || publicKey.IsInfinity() ||
		!publicKey.IsOnCurve() || !publicKey.IsInSubGroup() ||
		!bytes.Equal(encodedPublicKey[:], publicKeyBytes) {
		return false
	}

	var proof gnarkbls.G2Affine
	n, err = proof.SetBytes(proofBytes)
	encodedProof := proof.Bytes()
	if err != nil || n != len(proofBytes) || proof.IsInfinity() ||
		!proof.IsOnCurve() || !proof.IsInSubGroup() ||
		!bytes.Equal(encodedProof[:], proofBytes) {
		return false
	}

	hashedPublicKey, err := gnarkbls.HashToG2(publicKeyBytes, koreonPoPDST)
	if err != nil {
		return false
	}

	_, _, generator, _ := gnarkbls.Generators()
	var negativeGenerator gnarkbls.G1Affine
	negativeGenerator.Neg(&generator)

	valid, err := gnarkbls.PairingCheck(
		[]gnarkbls.G1Affine{publicKey, negativeGenerator},
		[]gnarkbls.G2Affine{hashedPublicKey, proof},
	)
	return err == nil && valid
}

func TestKoreonPoPGnarkDifferential(t *testing.T) {
	// Deterministic test-only key material. This is a cross-implementation
	// differential test, not an independently published interoperability vector.
	ikm := []byte("Koreon Gate 40 deterministic test key material - never use in production")
	sk := blstlib.KeyGen(ikm)
	if sk == nil {
		t.Fatal("blst test key generation failed")
	}
	publicKey := new(blstlib.P1Affine).From(sk)
	publicKeyBytes := publicKey.Compress()
	proof := new(blstlib.P2Affine).Sign(sk, publicKeyBytes, koreonPoPDST)
	if proof == nil {
		t.Fatal("blst test proof generation failed")
	}
	proofBytes := proof.Compress()

	if err := VerifyKoreonProofOfPossession(publicKeyBytes, proofBytes); err != nil {
		t.Fatalf("blst reference rejected generated valid PoP: %v", err)
	}
	if !verifyKoreonPoPWithGnark(publicKeyBytes, proofBytes) {
		t.Fatal("gnark test verifier rejected blst-generated valid PoP")
	}

	otherSK := blstlib.KeyGen([]byte("Koreon Gate 40 different deterministic test key material"))
	if otherSK == nil {
		t.Fatal("second blst test key generation failed")
	}
	otherPublicKey := new(blstlib.P1Affine).From(otherSK).Compress()
	if verifyKoreonPoPWithGnark(otherPublicKey, proofBytes) {
		t.Fatal("gnark test verifier accepted proof under a different public key")
	}

	mutatedProof := append([]byte(nil), proofBytes...)
	mutatedProof[len(mutatedProof)-1] ^= 1
	if verifyKoreonPoPWithGnark(publicKeyBytes, mutatedProof) {
		t.Fatal("gnark test verifier accepted a mutated proof")
	}
	if verifyKoreonPoPWithGnark(append(publicKeyBytes, 0), proofBytes) {
		t.Fatal("gnark test verifier accepted a public key with trailing bytes")
	}
	if verifyKoreonPoPWithGnark(publicKeyBytes, append(proofBytes, 0)) {
		t.Fatal("gnark test verifier accepted a proof with trailing bytes")
	}
	if verifyKoreonPoPWithGnark(make([]byte, 48), proofBytes) {
		t.Fatal("gnark test verifier accepted the infinity/zero public-key encoding")
	}
	if verifyKoreonPoPWithGnark(publicKeyBytes, make([]byte, 96)) {
		t.Fatal("gnark test verifier accepted the infinity/zero proof encoding")
	}
}


// FuzzVerifyKoreonProofOfPossession exercises both independent decoders and
// verification paths with arbitrary wire inputs. The deterministic valid seed
// ensures the fuzzer also explores the expensive valid-point/pairing path.
func FuzzVerifyKoreonProofOfPossession(f *testing.F) {
	ikm := []byte("Koreon Gate 40 deterministic fuzz seed - never use in production")
	sk := blstlib.KeyGen(ikm)
	if sk == nil {
		f.Fatal("blst fuzz seed key generation failed")
	}
	pk := new(blstlib.P1Affine).From(sk).Compress()
	proof := new(blstlib.P2Affine).Sign(sk, pk, koreonPoPDST).Compress()
	f.Add(pk, proof)
	f.Add([]byte{}, []byte{})
	f.Add(make([]byte, 48), make([]byte, 96))
	f.Add(append(append([]byte(nil), pk...), 0), proof)

	f.Fuzz(func(t *testing.T, publicKeyBytes, proofBytes []byte) {
		// Both implementations must be total over attacker-controlled input:
		// malformed data returns rejection rather than panicking.
		blstAccepts := VerifyKoreonProofOfPossession(publicKeyBytes, proofBytes) == nil
		gnarkAccepts := verifyKoreonPoPWithGnark(publicKeyBytes, proofBytes)
		if blstAccepts != gnarkAccepts {
			t.Fatalf("differential disagreement: blst=%t gnark=%t", blstAccepts, gnarkAccepts)
		}
	})
}
