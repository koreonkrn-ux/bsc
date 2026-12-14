package parlia

import (
	"bytes"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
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



func TestDecodeKoreonRegistryV1ConsensusParameters(t *testing.T) {
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		t.Fatal(err)
	}
	want := koreonRegistryV1ConsensusParameters{
		MinimumSelfBond: big.NewInt(10),
		MinimumTotalEligibleBond: big.NewInt(20),
		MaximumCandidates: big.NewInt(256),
		ActiveValidatorLimit: 21,
		StandbyValidatorLimit: 10,
		PolicyHash: [32]byte{1, 2, 3},
	}
	output, err := parsed.Methods["consensusParameters"].Outputs.Pack(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeKoreonRegistryV1ConsensusParameters(output)
	if err != nil || got.MinimumSelfBond.Cmp(want.MinimumSelfBond) != 0 ||
		got.MinimumTotalEligibleBond.Cmp(want.MinimumTotalEligibleBond) != 0 ||
		got.MaximumCandidates.Cmp(want.MaximumCandidates) != 0 ||
		got.ActiveValidatorLimit != want.ActiveValidatorLimit ||
		got.StandbyValidatorLimit != want.StandbyValidatorLimit ||
		got.PolicyHash != want.PolicyHash {
		t.Fatalf("unexpected policy decode: got=%+v err=%v", got, err)
	}
	if _, err := decodeKoreonRegistryV1ConsensusParameters(output[:len(output)-1]); err == nil {
		t.Fatal("consensus parameters decoder accepted truncated ABI data")
	}
	if _, err := decodeKoreonRegistryV1ConsensusParameters(append(append([]byte(nil), output...), 0)); err == nil {
		t.Fatal("consensus parameters decoder accepted trailing ABI data")
	}
}

func TestDecodeKoreonRegistryV1CandidateRecord(t *testing.T) {
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		t.Fatal(err)
	}
	want := koreonRegistryV1CandidateRecord{
		Operator: common.HexToAddress("0x100"),
		SignerAddress: common.HexToAddress("0x101"),
		VotePubkey: bytes.Repeat([]byte{0x11}, 48),
		VoteProof: bytes.Repeat([]byte{0x22}, 96),
		SelfBond: big.NewInt(100),
		DelegatedBond: big.NewInt(200),
		ActivationEpoch: 7,
		ExitScheduled: true,
		ExitEpoch: 9,
		Registered: true,
		Jailed: false,
	}
	output, err := parsed.Methods["candidateAt"].Outputs.Pack(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeKoreonRegistryV1CandidateRecord(output)
	if err != nil || got.Operator != want.Operator || got.SignerAddress != want.SignerAddress ||
		!bytes.Equal(got.VotePubkey, want.VotePubkey) || !bytes.Equal(got.VoteProof, want.VoteProof) ||
		got.SelfBond.Cmp(want.SelfBond) != 0 || got.DelegatedBond.Cmp(want.DelegatedBond) != 0 ||
		got.ActivationEpoch != want.ActivationEpoch || got.ExitScheduled != want.ExitScheduled ||
		got.ExitEpoch != want.ExitEpoch || got.Registered != want.Registered || got.Jailed != want.Jailed {
		t.Fatalf("unexpected candidate decode: got=%+v err=%v", got, err)
	}

	if _, err := decodeKoreonRegistryV1CandidateRecord(append(append([]byte(nil), output...), 0)); err == nil {
		t.Fatal("candidate decoder accepted trailing ABI data")
	}
	if _, err := decodeKoreonRegistryV1CandidateRecord(output[:len(output)-1]); err == nil {
		t.Fatal("candidate decoder accepted truncated ABI data")
	}
	if _, err := decodeKoreonRegistryV1SnapshotCommitment(make([]byte, 31)); err == nil {
		t.Fatal("snapshot commitment decoder accepted truncated ABI data")
	}
	if _, err := decodeKoreonRegistryV1SnapshotCommitment(make([]byte, 32)); err == nil {
		t.Fatal("snapshot commitment decoder accepted zero commitment")
	}
}


func TestKoreonRegistryV1PolicyHashMatchesABIEncoding(t *testing.T) {
	policy := koreonRegistryV1ConsensusParameters{
		MinimumSelfBond: big.NewInt(10),
		MinimumTotalEligibleBond: big.NewInt(20),
		MaximumCandidates: big.NewInt(256),
		ActiveValidatorLimit: 21,
		StandbyValidatorLimit: 10,
	}
	hash, err := computeKoreonRegistryV1PolicyHash(policy)
	if err != nil {
		t.Fatal(err)
	}

	// Build the expected encoding independently through go-ethereum's ABI type
	// system, rather than duplicating the production word-packing implementation.
	uint256Type, err := abi.NewType("uint256", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	uint16Type, err := abi.NewType("uint16", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	arguments := abi.Arguments{
		{Type: uint256Type},
		{Type: uint256Type},
		{Type: uint256Type},
		{Type: uint16Type},
		{Type: uint16Type},
	}
	encoded, err := arguments.Pack(
		policy.MinimumSelfBond,
		policy.MinimumTotalEligibleBond,
		policy.MaximumCandidates,
		policy.ActiveValidatorLimit,
		policy.StandbyValidatorLimit,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := crypto.Keccak256Hash(encoded)
	if hash != want {
		t.Fatalf("policy hash mismatch: got %s want %s", hash, want)
	}
	policy.PolicyHash = want
	if err := validateKoreonRegistryV1Policy(policy, 256); err != nil {
		t.Fatalf("valid policy rejected: %v", err)
	}
	policy.PolicyHash[0] ^= 0xff
	if err := validateKoreonRegistryV1Policy(policy, 256); err == nil {
		t.Fatal("policy hash mismatch accepted")
	}
}



func TestKoreonRegistryV1PolicyRejectsActiveAndStandbyAboveConfiguredMaximum(t *testing.T) {
	policy := koreonRegistryV1ConsensusParameters{
		MinimumSelfBond: big.NewInt(10),
		MinimumTotalEligibleBond: big.NewInt(20),
		MaximumCandidates: big.NewInt(30),
		ActiveValidatorLimit: 21,
		StandbyValidatorLimit: 10,
	}
	hash, err := computeKoreonRegistryV1PolicyHash(policy)
	if err != nil {
		t.Fatal(err)
	}
	policy.PolicyHash = hash
	if err := validateKoreonRegistryV1Policy(policy, 256); err == nil {
		t.Fatal("active plus standby above configured maximum accepted")
	}
}

func TestKoreonRegistryV1PolicyRejectsActiveLimitAboveConfiguredMaximum(t *testing.T) {
	policy := koreonRegistryV1ConsensusParameters{
		MinimumSelfBond: big.NewInt(10),
		MinimumTotalEligibleBond: big.NewInt(20),
		MaximumCandidates: big.NewInt(20),
		ActiveValidatorLimit: 21,
		StandbyValidatorLimit: 0,
	}
	hash, err := computeKoreonRegistryV1PolicyHash(policy)
	if err != nil {
		t.Fatal(err)
	}
	policy.PolicyHash = hash
	if err := validateKoreonRegistryV1Policy(policy, 256); err == nil {
		t.Fatal("active limit above configured maximum accepted")
	}
}

func TestKoreonRegistryV1PolicyAllowsExactConfiguredCapacity(t *testing.T) {
	policy := koreonRegistryV1ConsensusParameters{
		MinimumSelfBond: big.NewInt(10),
		MinimumTotalEligibleBond: big.NewInt(20),
		MaximumCandidates: big.NewInt(31),
		ActiveValidatorLimit: 21,
		StandbyValidatorLimit: 10,
	}
	hash, err := computeKoreonRegistryV1PolicyHash(policy)
	if err != nil {
		t.Fatal(err)
	}
	policy.PolicyHash = hash
	if err := validateKoreonRegistryV1Policy(policy, 256); err != nil {
		t.Fatalf("exact configured capacity rejected: %v", err)
	}
}

func TestKoreonRegistryV1RejectsDuplicateCandidateIdentities(t *testing.T) {
	tests := []struct {
		name string
		mutate func([]koreonRegistryV1CandidateRecord)
		want error
	}{
		{
			name: "operator",
			mutate: func(records []koreonRegistryV1CandidateRecord) {
				records[1].Operator = records[0].Operator
			},
			want: errKoreonRegistryV1DuplicateOperator,
		},
		{
			name: "signer",
			mutate: func(records []koreonRegistryV1CandidateRecord) {
				records[1].SignerAddress = records[0].SignerAddress
			},
			want: errKoreonRegistryV1DuplicateSigner,
		},
		{
			name: "BLS vote key",
			mutate: func(records []koreonRegistryV1CandidateRecord) {
				records[1].VotePubkey = append([]byte(nil), records[0].VotePubkey...)
			},
			want: errKoreonRegistryV1DuplicateVoteKey,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, records := registryV1CommitmentFixture()
			test.mutate(records)
			if err := validateAndSortKoreonRegistryV1Records(records); err != test.want {
				t.Fatalf("duplicate identity error = %v, want %v", err, test.want)
			}
		})
	}
}
