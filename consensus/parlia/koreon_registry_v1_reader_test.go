package parlia

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func registryV1CommitmentFixture() (koreonRegistryV1ConsensusParameters, []koreonRegistryV1CandidateRecord) {
	policy := koreonRegistryV1ConsensusParameters{
		MinimumSelfBond: big.NewInt(10),
		MinimumTotalEligibleBond: big.NewInt(20),
		MaximumCandidates: big.NewInt(8),
		ActiveValidatorLimit: 2,
		StandbyValidatorLimit: 1,
	}
	policy.PolicyHash, _ = computeKoreonRegistryV1PolicyHash(policy)
	records := []koreonRegistryV1CandidateRecord{
		{
			Operator: common.HexToAddress("0x02"), SignerAddress: common.HexToAddress("0x12"),
			VotePubkey: bytes.Repeat([]byte{2}, 48), VoteProof: bytes.Repeat([]byte{3}, 96),
			SelfBond: big.NewInt(11), DelegatedBond: big.NewInt(12), Registered: true,
		},
		{
			Operator: common.HexToAddress("0x01"), SignerAddress: common.HexToAddress("0x11"),
			VotePubkey: bytes.Repeat([]byte{1}, 48), VoteProof: bytes.Repeat([]byte{4}, 96),
			SelfBond: big.NewInt(13), DelegatedBond: big.NewInt(14), ExitScheduled: true,
			ExitEpoch: 7, Registered: true, Jailed: true,
		},
	}
	return policy, records
}

func TestKoreonRegistryV1SnapshotCommitmentUsesCanonicalOperatorOrder(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	if err := validateAndSortKoreonRegistryV1Records(records); err != nil {
		t.Fatal(err)
	}
	first, err := computeKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		t.Fatalf("encode canonical snapshot: %v", err)
	}
	if first == (common.Hash{}) {
		t.Fatal("snapshot commitment must not be zero")
	}

	_, reversed := registryV1CommitmentFixture()
	if err := validateAndSortKoreonRegistryV1Records(reversed); err != nil {
		t.Fatal(err)
	}
	second, err := computeKoreonRegistryV1SnapshotCommitment(policy, reversed)
	if err != nil {
		t.Fatalf("encode reordered snapshot: %v", err)
	}
	if first != second {
		t.Fatalf("canonical order changed commitment: %s != %s", first, second)
	}
}

func TestKoreonRegistryV1SnapshotCommitmentRejectsDuplicateIdentities(t *testing.T) {
	_, records := registryV1CommitmentFixture()
	records[1].SignerAddress = records[0].SignerAddress
	if err := validateAndSortKoreonRegistryV1Records(records); err != errKoreonRegistryV1DuplicateSigner {
		t.Fatalf("expected duplicate signer rejection, got %v", err)
	}

	_, records = registryV1CommitmentFixture()
	records[1].VotePubkey = append([]byte(nil), records[0].VotePubkey...)
	if err := validateAndSortKoreonRegistryV1Records(records); err != errKoreonRegistryV1DuplicateVoteKey {
		t.Fatalf("expected duplicate BLS key rejection, got %v", err)
	}

	_, records = registryV1CommitmentFixture()
	records[1].Operator = records[0].Operator
	if err := validateAndSortKoreonRegistryV1Records(records); err != errKoreonRegistryV1DuplicateOperator {
		t.Fatalf("expected duplicate operator rejection, got %v", err)
	}
}

func TestKoreonRegistryV1SnapshotCommitmentEncodingMatchesKeccak(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	if err := validateAndSortKoreonRegistryV1Records(records); err != nil {
		t.Fatal(err)
	}
	encoded, err := packKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		t.Fatalf("ABI encode Solidity snapshot payload: %v", err)
	}
	got, err := computeKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		t.Fatal(err)
	}
	if want := crypto.Keccak256Hash(encoded); got != want {
		t.Fatalf("commitment mismatch: have %s want %s", got, want)
	}
}


func TestKoreonRegistryV1SnapshotCommitmentGoldenVector(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	if err := validateAndSortKoreonRegistryV1Records(records); err != nil {
		t.Fatal(err)
	}
	encoded, err := packKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		t.Fatal(err)
	}
	expectedBytes, err := hex.DecodeString("0000000000000000000000000000000000000000000000000000000000000001000000000000000000000000000000000000000000000000000000000000000a0000000000000000000000000000000000000000000000000000000000000014000000000000000000000000000000000000000000000000000000000000000800000000000000000000000000000000000000000000000000000000000000020000000000000000000000000000000000000000000000000000000000000001c28a8d9b07661f6a2a89578f7d6ace0bea813c9f431ffbe16cded4b1103c3193000000000000000000000000000000000000000000000000000000000000010000000000000000000000000000000000000000000000000000000000000000020000000000000000000000000000000000000000000000000000000000000040000000000000000000000000000000000000000000000000000000000000028000000000000000000000000000000000000000000000000000000000000000010000000000000000000000000000000000000000000000000000000000000011000000000000000000000000000000000000000000000000000000000000016000000000000000000000000000000000000000000000000000000000000001c0000000000000000000000000000000000000000000000000000000000000000d000000000000000000000000000000000000000000000000000000000000000e00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000001000000000000000000000000000000000000000000000000000000000000000700000000000000000000000000000000000000000000000000000000000000010000000000000000000000000000000000000000000000000000000000000001000000000000000000000000000000000000000000000000000000000000003001010101010101010101010101010101010101010101010101010101010101010101010101010101010101010101010100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000006004040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040404040400000000000000000000000000000000000000000000000000000000000000020000000000000000000000000000000000000000000000000000000000000012000000000000000000000000000000000000000000000000000000000000016000000000000000000000000000000000000000000000000000000000000001c0000000000000000000000000000000000000000000000000000000000000000b000000000000000000000000000000000000000000000000000000000000000c000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000100000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000030020202020202020202020202020202020202020202020202020202020202020202020202020202020202020202020202000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000060030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303030303")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, expectedBytes) {
		t.Fatalf("Solidity golden ABI bytes differ: have %x want %x", encoded, expectedBytes)
	}
	if got, want := policy.PolicyHash, common.HexToHash("0xc28a8d9b07661f6a2a89578f7d6ace0bea813c9f431ffbe16cded4b1103c3193"); got != want {
		t.Fatalf("policy hash differs: have %s want %s", got.Hex(), want.Hex())
	}
	got, err := computeKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		t.Fatal(err)
	}
	if want := common.HexToHash("0x084cf57cf30d29fc41496ea6c9d6326db3d609ff93bc2a7180ced955e2b0017d"); got != want {
		t.Fatalf("snapshot commitment differs: have %s want %s", got.Hex(), want.Hex())
	}
}
