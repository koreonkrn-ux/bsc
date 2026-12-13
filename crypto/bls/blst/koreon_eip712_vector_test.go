package blst

import (
	"encoding/hex"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

func padAddress(address []byte) []byte {
	word := make([]byte, 32)
	copy(word[32-len(address):], address)
	return word
}

func wordUint64(value uint64) []byte {
	word := make([]byte, 32)
	for i := 0; i < 8; i++ {
		word[31-i] = byte(value >> (8 * i))
	}
	return word
}

// TestKoreonEIP712CandidateAuthorizationVector pins the EIP-712 wire encoding.
// All addresses, chain ID, nonce, and deadline are test fixtures, not production values.
func TestKoreonEIP712CandidateAuthorizationVector(t *testing.T) {
	operator := make([]byte, 20)
	operator[19] = 0xa1
	signer := make([]byte, 20)
	signer[19] = 0xb2
	votePubkey := make([]byte, 48)
	for i := range votePubkey {
		votePubkey[i] = 0x11
	}

	domainTypeHash := crypto.Keccak256([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"))
	nameHash := crypto.Keccak256([]byte("KoreonStakingEscrow"))
	versionHash := crypto.Keccak256([]byte("1"))
	authTypeHash := crypto.Keccak256([]byte("CandidateAuthorization(address operator,address signerAddress,bytes32 votePubkeyHash,uint256 nonce,uint256 deadline)"))
	votePubkeyHash := crypto.Keccak256(votePubkey)

	domainEncoded := append([]byte{}, domainTypeHash...)
	domainEncoded = append(domainEncoded, nameHash...)
	domainEncoded = append(domainEncoded, versionHash...)
	domainEncoded = append(domainEncoded, wordUint64(0x42)...)
	domainEncoded = append(domainEncoded, padAddress([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xc3})...)
	domainSeparator := crypto.Keccak256(domainEncoded)

	structEncoded := append([]byte{}, authTypeHash...)
	structEncoded = append(structEncoded, padAddress(operator)...)
	structEncoded = append(structEncoded, padAddress(signer)...)
	structEncoded = append(structEncoded, votePubkeyHash...)
	structEncoded = append(structEncoded, wordUint64(7)...)
	structEncoded = append(structEncoded, wordUint64(1700000000)...)
	structHash := crypto.Keccak256(structEncoded)

	digest := crypto.Keccak256([]byte{0x19, 0x01}, domainSeparator, structHash)
	t.Logf("Koreon EIP-712 vector: domain=%s struct=%s digest=%s", hex.EncodeToString(domainSeparator), hex.EncodeToString(structHash), hex.EncodeToString(digest))
	if got := hex.EncodeToString(domainSeparator); got != "e656ca164a994d6b57f2af168b06f14346cad5d0a03a6ad1d1806a33737a2ece" {
		t.Fatalf("domain separator mismatch: %s", got)
	}
	if got := hex.EncodeToString(structHash); got != "f6c8a504278ac3feb58f310979fb7e7b70dbe02e8b3affa1d08bd5b4cedf23c1" {
		t.Fatalf("struct hash mismatch: %s", got)
	}
	if got := hex.EncodeToString(digest); got != "3a20db388e6037088593d7277b2fde5a1bbbb5dc3e05f2fd9ac7f3eb0ca2c265" {
		t.Fatalf("EIP-712 digest mismatch: %s", got)
	}
	if len(domainEncoded) != 160 || len(structEncoded) != 192 || len(digest) != 32 {
		t.Fatal("unexpected EIP-712 encoded lengths")
	}
}

func TestKoreonEIP712AuthorizationSignatureRecovery(t *testing.T) {
	privateKey, err := crypto.HexToECDSA("0000000000000000000000000000000000000000000000000000000000000001")
	if err != nil {
		t.Fatal(err)
	}

	domainSeparator, _ := hex.DecodeString("e656ca164a994d6b57f2af168b06f14346cad5d0a03a6ad1d1806a33737a2ece")
	structHash, _ := hex.DecodeString("f6c8a504278ac3feb58f310979fb7e7b70dbe02e8b3affa1d08bd5b4cedf23c1")
	digest := crypto.Keccak256([]byte{0x19, 0x01}, domainSeparator, structHash)

	signature, err := crypto.Sign(digest, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := crypto.SigToPub(digest, signature)
	if err != nil {
		t.Fatal(err)
	}

	expected := crypto.PubkeyToAddress(privateKey.PublicKey)
	if got := crypto.PubkeyToAddress(*recovered); got != expected {
		t.Fatalf("recovered signer mismatch: got %s want %s", got.Hex(), expected.Hex())
	}
	if signature[64] > 1 {
		t.Fatalf("signature recovery id is not canonical: %d", signature[64])
	}
	t.Logf("Koreon EIP-712 signature vector: signer=%s signature=%s", expected.Hex(), hex.EncodeToString(signature))
}


func TestKoreonEIP712AuthorizationRejectsWrongSignerAndAlteredDigest(t *testing.T) {
	privateKey, err := crypto.HexToECDSA("0000000000000000000000000000000000000000000000000000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	domainSeparator, _ := hex.DecodeString("e656ca164a994d6b57f2af168b06f14346cad5d0a03a6ad1d1806a33737a2ece")
	structHash, _ := hex.DecodeString("f6c8a504278ac3feb58f310979fb7e7b70dbe02e8b3affa1d08bd5b4cedf23c1")
	digest := crypto.Keccak256([]byte{0x19, 0x01}, domainSeparator, structHash)

	signature, err := crypto.Sign(digest, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := crypto.SigToPub(digest, signature)
	if err != nil {
		t.Fatal(err)
	}
	expected := crypto.PubkeyToAddress(privateKey.PublicKey)
	if got := crypto.PubkeyToAddress(*recovered); got != expected {
		t.Fatalf("valid signature recovered %s, want %s", got.Hex(), expected.Hex())
	}

	wrongSigner := crypto.PubkeyToAddress(crypto.ToECDSAUnsafe(commonTestPrivateKeyBytes()).PublicKey)
	if expected == wrongSigner {
		t.Fatal("test fixture unexpectedly produced identical signer addresses")
	}
	if got := crypto.PubkeyToAddress(*recovered); got == wrongSigner {
		t.Fatal("signature unexpectedly authorized wrong signer")
	}

	alteredDigest := append([]byte(nil), digest...)
	alteredDigest[0] ^= 0x01
	alteredRecovered, err := crypto.SigToPub(alteredDigest, signature)
	if err == nil && crypto.PubkeyToAddress(*alteredRecovered) == expected {
		t.Fatal("signature unexpectedly valid for altered authorization digest")
	}
}

// commonTestPrivateKeyBytes returns a second deterministic, test-only ECDSA key.
func commonTestPrivateKeyBytes() []byte {
	key := make([]byte, 32)
	key[31] = 2
	return key
}
