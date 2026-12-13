package parlia

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

func TestKoreonRegistryV1ABICallSelectorsAndArguments(t *testing.T) {
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"consensusSchemaVersion", "consensusParameters", "candidateCount", "candidateAt", "snapshotCommitment"} {
		if _, ok := parsed.Methods[method]; !ok {
			t.Fatalf("missing V1 ABI method %q", method)
		}
	}
	call, err := packKoreonRegistryV1Call("candidateAt", 7)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := parsed.Pack("candidateAt", big.NewInt(7))
	if err != nil {
		t.Fatal(err)
	}
	if string(call) != string(expected) {
		t.Fatal("candidateAt call does not match canonical ABI encoding")
	}
}

func TestDecodeKoreonRegistryV1SchemaVersion(t *testing.T) {
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		t.Fatal(err)
	}
	output, err := parsed.Methods["consensusSchemaVersion"].Outputs.Pack(uint32(1))
	if err != nil {
		t.Fatal(err)
	}
	version, err := decodeKoreonRegistryV1SchemaVersion(output)
	if err != nil || version != 1 {
		t.Fatalf("unexpected schema decode: version=%d err=%v", version, err)
	}
	if _, err := decodeKoreonRegistryV1SchemaVersion(append(output, 0)); err == nil {
		t.Fatal("schema decoder accepted trailing ABI data")
	}
	if _, err := decodeKoreonRegistryV1SchemaVersion(output[:31]); err == nil {
		t.Fatal("schema decoder accepted truncated ABI data")
	}
}

func TestDecodeKoreonRegistryV1CandidateCount(t *testing.T) {
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		t.Fatal(err)
	}
	want := new(big.Int).SetUint64(256)
	output, err := parsed.Methods["candidateCount"].Outputs.Pack(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeKoreonRegistryV1CandidateCount(output)
	if err != nil || got.Cmp(want) != 0 {
		t.Fatalf("unexpected candidate count: got=%v err=%v", got, err)
	}
	if _, err := decodeKoreonRegistryV1CandidateCount(append(output, 0)); err == nil {
		t.Fatal("candidate count decoder accepted trailing ABI data")
	}
}

// Compile-time check that the codec's ABI package dependency remains explicit.
var _ abi.ABI
