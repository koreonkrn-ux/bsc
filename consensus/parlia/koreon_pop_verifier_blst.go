//go:build ((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) && !blst_disabled

package parlia

import blstcrypto "github.com/ethereum/go-ethereum/crypto/bls/blst"

type koreonBlstPOPVerifier struct{}

func (koreonBlstPOPVerifier) VerifyKoreonProofOfPossession(publicKey, proof []byte) error {
	return blstcrypto.VerifyKoreonProofOfPossession(publicKey, proof)
}

func newKoreonProofOfPossessionVerifier() KoreonProofOfPossessionVerifier {
	return koreonBlstPOPVerifier{}
}
