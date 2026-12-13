//go:build ((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) && !blst_disabled

package blst

import (
	"bytes"
	"testing"

	prysmbls "github.com/prysmaticlabs/prysm/v5/crypto/bls"
	blstlib "github.com/supranational/blst/bindings/go"
)

// These tests exercise same-message aggregation across independent signers.
// They are a test gate only: no validator admission or Parlia behavior changes.
func TestKoreonPrysmBlstVerifiesIndependentMultiSignerAggregate(t *testing.T) {
	var message [32]byte
	copy(message[:], []byte("Koreon multi-validator aggregate fixture"))

	const signerCount = 3
	publicKeys := make([]prysmbls.PublicKey, 0, signerCount)
	signatures := make([]*blstlib.P2Affine, 0, signerCount)

	for i := 0; i < signerCount; i++ {
		sk := testSecretKey(byte(0x80 + i))
		pk := new(blstlib.P1Affine).From(sk)
		pkBytes := pk.Compress()

		// Each signer must independently demonstrate possession of its key.
		proof, _ := prototypePoP(sk)
		if err := VerifyKoreonProofOfPossession(pkBytes, proof); err != nil {
			t.Fatalf("signer %d failed PoP validation: %v", i, err)
		}

		prysmPK, err := prysmbls.PublicKeyFromBytes(pkBytes)
		if err != nil {
			t.Fatalf("signer %d public key rejected by Prysm: %v", i, err)
		}
		publicKeys = append(publicKeys, prysmPK)
		signatures = append(signatures, new(blstlib.P2Affine).Sign(sk, message[:], koreonVoteDST))
	}

	aggregate := new(blstlib.P2Aggregate)
	if !aggregate.Aggregate(signatures, true) {
		t.Fatal("blst failed to aggregate independent signer signatures")
	}
	aggregateBytes := aggregate.ToAffine().Compress()
	prysmAggregate, err := prysmbls.SignatureFromBytes(aggregateBytes)
	if err != nil {
		t.Fatalf("Prysm rejected aggregate signature encoding: %v", err)
	}
	if !prysmAggregate.FastAggregateVerify(publicKeys, message) {
		t.Fatal("Prysm rejected valid same-message aggregate from independent signers")
	}
}

// This local prototype check documents the required duplicate-key policy.
// It is not yet connected to validator registration or consensus state.
func koreonTestHasUniquePublicKeys(keys [][]byte) bool {
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		if len(key) != 48 {
			return false
		}
		if _, exists := seen[string(key)]; exists {
			return false
		}
		seen[string(key)] = struct{}{}
	}
	return true
}

func TestKoreonValidatorKeyUniquenessPrototype(t *testing.T) {
	first := new(blstlib.P1Affine).From(testSecretKey(0x91)).Compress()
	second := new(blstlib.P1Affine).From(testSecretKey(0x92)).Compress()

	if !koreonTestHasUniquePublicKeys([][]byte{first, second}) {
		t.Fatal("distinct valid-length public keys were incorrectly treated as duplicates")
	}
	if koreonTestHasUniquePublicKeys([][]byte{first, bytes.Clone(first)}) {
		t.Fatal("duplicate public key was accepted by uniqueness prototype")
	}
	if koreonTestHasUniquePublicKeys([][]byte{first, make([]byte, 47)}) {
		t.Fatal("invalid-length public key was accepted by uniqueness prototype")
	}

// This adversarial fixture demonstrates the rogue-public-key failure mode of
// same-message FastAggregateVerify when a verifier skips proof-of-possession.
// The test is intentionally isolated and does not alter Parlia or admission.
func TestKoreonRogueKeyAttackRequiresProofOfPossession(t *testing.T) {
	var message [32]byte
	copy(message[:], []byte("Koreon rogue-key adversarial fixture"))

	victimSK := testSecretKey(0xa1)
	attackerSK := testSecretKey(0xa2)
	victimPK := new(blstlib.P1Affine).From(victimSK)
	attackerPK := new(blstlib.P1Affine).From(attackerSK)

	// roguePK = attackerPK - victimPK, so victimPK + roguePK = attackerPK.
	// The attacker knows attackerSK but does not know the discrete log of roguePK.
	roguePK := new(blstlib.P1).Add(attackerPK).Sub(victimPK).ToAffine()
	if !roguePK.KeyValidate() {
		t.Fatal("constructed rogue public key is not a valid subgroup point")
	}

	victimPrysmPK, err := prysmbls.PublicKeyFromBytes(victimPK.Compress())
	if err != nil {
		t.Fatalf("Prysm rejected victim key: %v", err)
	}
	roguePrysmPK, err := prysmbls.PublicKeyFromBytes(roguePK.Compress())
	if err != nil {
		t.Fatalf("Prysm rejected rogue key encoding: %v", err)
	}

	// The attacker signs only once, using its own secret key. Without PoP,
	// the aggregate public key collapses to attackerPK and verification passes.
	attackerSignature := new(blstlib.P2Affine).Sign(attackerSK, message[:], koreonVoteDST)
	aggregateBytes := attackerSignature.Compress()
	aggregate, err := prysmbls.SignatureFromBytes(aggregateBytes)
	if err != nil {
		t.Fatalf("Prysm rejected attacker signature encoding: %v", err)
	}
	if !aggregate.FastAggregateVerify([]prysmbls.PublicKey{victimPrysmPK, roguePrysmPK}, message) {
		t.Fatal("expected the deliberately vulnerable no-PoP aggregate fixture to demonstrate the rogue-key condition")
	}

	// The attacker's genuine PoP proves possession of attackerPK, not roguePK.
	attackerPoP, _ := prototypePoP(attackerSK)
	if err := VerifyKoreonProofOfPossession(roguePK.Compress(), attackerPoP); err == nil {
		t.Fatal("attacker's PoP was incorrectly accepted for the rogue public key")
	}
}

}
