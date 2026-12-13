//go:build !((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) || blst_disabled

package parlia

func newKoreonProofOfPossessionVerifier() KoreonProofOfPossessionVerifier {
	return unavailableKoreonPOPVerifier{}
}

type unavailableKoreonPOPVerifier struct{}

func (unavailableKoreonPOPVerifier) VerifyKoreonProofOfPossession(publicKey, proof []byte) error {
	return errKoreonAdmissionVerifierUnavailable
}
