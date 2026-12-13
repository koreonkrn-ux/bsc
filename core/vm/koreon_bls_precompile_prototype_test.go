// Copyright 2026 The Koreon Network Authors
// SPDX-License-Identifier: LGPL-3.0-only

//go:build ((linux && amd64) || (linux && arm64) || (darwin && amd64) || (darwin && arm64) || (windows && amd64)) && !blst_disabled

package vm

import (
	"bytes"
	"testing"

	blstlib "github.com/supranational/blst/bindings/go"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
)

// This test-only integration probe checks that a BNB-format chain-bound
// ownership proof can be consumed by the BSC BLS signature precompile.
// It does not activate address 0x66 in any Koreon fork map.
func TestKoreonBLSPrecompileAcceptsChainBoundProof(t *testing.T) {
	ikm := bytes.Repeat([]byte{0x6b}, 32)
	sk := blstlib.KeyGen(ikm)
	if sk == nil {
		t.Fatal("failed to derive deterministic test key")
	}

	var operator [20]byte
	operator[19] = 0xa1
	var chainID [32]byte
	chainID[31] = 0x42

	pubkey := new(blstlib.P1Affine).From(sk).Compress()
	msgHash := crypto.Keccak256(operator[:], pubkey, chainID[:])
	const signatureDST = "BLS_SIG_BLS12381G2_XMD:SHA-256_SSWU_RO_POP_"
	proof := new(blstlib.P2Affine).Sign(sk, msgHash, []byte(signatureDST)).Compress()

	input := make([]byte, 0, 32+96+48)
	input = append(input, msgHash...)
	input = append(input, proof...)
	input = append(input, pubkey...)

	precompile := new(blsSignatureVerify)
	out, err := precompile.Run(input)
	if err != nil {
		t.Fatalf("valid chain-bound proof reverted: %v", err)
	}
	if !bytes.Equal(out, common.Big1.Bytes()) {
		t.Fatalf("valid chain-bound proof returned %x, want 1", out)
	}
	if got, want := precompile.RequiredGas(input), params.BlsSignatureVerifyBaseGas+params.BlsSignatureVerifyPerKeyGas; got != want {
		t.Fatalf("single-key gas = %d, want %d", got, want)
	}

	// A proof over a different operator must not verify, even with the same key.
	wrongOperator := operator
	wrongOperator[19] = 0xa2
	wrongHash := crypto.Keccak256(wrongOperator[:], pubkey, chainID[:])
	wrongInput := make([]byte, 0, len(input))
	wrongInput = append(wrongInput, wrongHash...)
	wrongInput = append(wrongInput, proof...)
	wrongInput = append(wrongInput, pubkey...)
	out, err = precompile.Run(wrongInput)
	if err != nil {
		t.Fatalf("well-formed wrong-operator proof unexpectedly reverted: %v", err)
	}
	if !bytes.Equal(out, common.Big0.Bytes()) {
		t.Fatalf("wrong-operator proof returned %x, want 0", out)
	}

	if _, err := precompile.Run(input[:len(input)-1]); err == nil {
		t.Fatal("malformed input length was accepted")
	}
}
