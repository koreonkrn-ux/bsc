package parlia

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

var (
	errKoreonRegistryV1ABI = errors.New("invalid Koreon validator registry V1 ABI data")
	koreonRegistryV1ABIJSON = `[
		{"type":"function","name":"consensusSchemaVersion","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"uint32"}]},
		{"type":"function","name":"consensusParameters","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"tuple","components":[
			{"name":"minimumSelfBond","type":"uint256"},
			{"name":"minimumTotalEligibleBond","type":"uint256"},
			{"name":"maximumCandidates","type":"uint256"},
			{"name":"activeValidatorLimit","type":"uint16"},
			{"name":"standbyValidatorLimit","type":"uint16"},
			{"name":"policyHash","type":"bytes32"}
		]}]},
		{"type":"function","name":"candidateCount","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"uint256"}]},
		{"type":"function","name":"candidateAt","stateMutability":"view","inputs":[{"name":"index","type":"uint256"}],"outputs":[{"name":"","type":"tuple","components":[
			{"name":"operator","type":"address"},
			{"name":"signerAddress","type":"address"},
			{"name":"votePubkey","type":"bytes"},
			{"name":"voteProof","type":"bytes"},
			{"name":"selfBond","type":"uint256"},
			{"name":"delegatedBond","type":"uint256"},
			{"name":"activationEpoch","type":"uint64"},
			{"name":"exitScheduled","type":"bool"},
			{"name":"exitEpoch","type":"uint64"},
			{"name":"registered","type":"bool"},
			{"name":"jailed","type":"bool"}
		]}]},
		{"type":"function","name":"snapshotCommitment","stateMutability":"view","inputs":[],"outputs":[{"name":"","type":"bytes32"}]}
	]`
)

type koreonRegistryV1ConsensusParameters struct {
	MinimumSelfBond          *big.Int      `abi:"minimumSelfBond"`
	MinimumTotalEligibleBond *big.Int      `abi:"minimumTotalEligibleBond"`
	MaximumCandidates        *big.Int      `abi:"maximumCandidates"`
	ActiveValidatorLimit     uint16        `abi:"activeValidatorLimit"`
	StandbyValidatorLimit    uint16        `abi:"standbyValidatorLimit"`
	PolicyHash               common.Hash   `abi:"policyHash"`
}

type koreonRegistryV1CandidateRecord struct {
	Operator        common.Address `abi:"operator"`
	SignerAddress   common.Address `abi:"signerAddress"`
	VotePubkey      []byte         `abi:"votePubkey"`
	VoteProof       []byte         `abi:"voteProof"`
	SelfBond        *big.Int       `abi:"selfBond"`
	DelegatedBond   *big.Int       `abi:"delegatedBond"`
	ActivationEpoch uint64         `abi:"activationEpoch"`
	ExitScheduled   bool           `abi:"exitScheduled"`
	ExitEpoch       uint64         `abi:"exitEpoch"`
	Registered      bool           `abi:"registered"`
	Jailed          bool           `abi:"jailed"`
}

func parseKoreonRegistryV1ABI() (abi.ABI, error) {
	parsed, err := abi.JSON(strings.NewReader(koreonRegistryV1ABIJSON))
	if err != nil {
		return abi.ABI{}, fmt.Errorf("%w: %v", errKoreonRegistryV1ABI, err)
	}
	return parsed, nil
}

func packKoreonRegistryV1Call(method string, index uint64) ([]byte, error) {
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		return nil, err
	}
	if method == "candidateAt" {
		return parsed.Pack(method, new(big.Int).SetUint64(index))
	}
	if len(parsed.Methods[method].Inputs) != 0 {
		return nil, errKoreonRegistryV1ABI
	}
	return parsed.Pack(method)
}

// unpackKoreonRegistryV1Output rejects trailing bytes and non-canonical ABI
// encodings. The EVM reader must not accept a valid prefix with extra data.
func unpackKoreonRegistryV1Output(method string, output []byte) ([]interface{}, error) {
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		return nil, err
	}
	spec, ok := parsed.Methods[method]
	if !ok {
		return nil, errKoreonRegistryV1ABI
	}
	values, err := spec.Outputs.Unpack(output)
	if err != nil || len(values) != len(spec.Outputs) {
		return nil, errKoreonRegistryV1ABI
	}
	canonical, err := spec.Outputs.Pack(values...)
	if err != nil || !bytes.Equal(canonical, output) {
		return nil, errKoreonRegistryV1ABI
	}
	return values, nil
}

func decodeKoreonRegistryV1SchemaVersion(output []byte) (uint32, error) {
	values, err := unpackKoreonRegistryV1Output("consensusSchemaVersion", output)
	if err != nil {
		return 0, err
	}
	version, ok := values[0].(uint32)
	if !ok {
		return 0, errKoreonRegistryV1ABI
	}
	return version, nil
}

func decodeKoreonRegistryV1CandidateCount(output []byte) (*big.Int, error) {
	values, err := unpackKoreonRegistryV1Output("candidateCount", output)
	if err != nil {
		return nil, err
	}
	count, ok := values[0].(*big.Int)
	if !ok || count.Sign() < 0 || count.BitLen() > 256 {
		return nil, errKoreonRegistryV1ABI
	}
	return new(big.Int).Set(count), nil
}


func decodeKoreonRegistryV1ConsensusParameters(output []byte) (koreonRegistryV1ConsensusParameters, error) {
	values, err := unpackKoreonRegistryV1Output("consensusParameters", output)
	if err != nil {
		return koreonRegistryV1ConsensusParameters{}, err
	}
	policy, ok := abi.ConvertType(values[0], new(koreonRegistryV1ConsensusParameters)).(*koreonRegistryV1ConsensusParameters)
	if !ok || policy.MinimumSelfBond == nil || policy.MinimumTotalEligibleBond == nil ||
		policy.MaximumCandidates == nil || policy.MinimumSelfBond.Sign() < 0 ||
		policy.MinimumTotalEligibleBond.Sign() < 0 || policy.MaximumCandidates.Sign() < 0 ||
		policy.MinimumSelfBond.BitLen() > 256 || policy.MinimumTotalEligibleBond.BitLen() > 256 ||
		policy.MaximumCandidates.BitLen() > 256 {
		return koreonRegistryV1ConsensusParameters{}, errKoreonRegistryV1ABI
	}
	policy.MinimumSelfBond = new(big.Int).Set(policy.MinimumSelfBond)
	policy.MinimumTotalEligibleBond = new(big.Int).Set(policy.MinimumTotalEligibleBond)
	policy.MaximumCandidates = new(big.Int).Set(policy.MaximumCandidates)
	return *policy, nil
}

func decodeKoreonRegistryV1CandidateRecord(output []byte) (koreonRegistryV1CandidateRecord, error) {
	values, err := unpackKoreonRegistryV1Output("candidateAt", output)
	if err != nil {
		return koreonRegistryV1CandidateRecord{}, err
	}
	record, ok := abi.ConvertType(values[0], new(koreonRegistryV1CandidateRecord)).(*koreonRegistryV1CandidateRecord)
	if !ok || record.SelfBond == nil || record.DelegatedBond == nil ||
		record.SelfBond.Sign() < 0 || record.DelegatedBond.Sign() < 0 ||
		record.SelfBond.BitLen() > 256 || record.DelegatedBond.BitLen() > 256 ||
		len(record.VotePubkey) != 48 || len(record.VoteProof) != 96 ||
		record.Operator == (common.Address{}) || record.SignerAddress == (common.Address{}) ||
		(!record.ExitScheduled && record.ExitEpoch != 0) || !record.Registered {
		return koreonRegistryV1CandidateRecord{}, errKoreonRegistryV1ABI
	}
	record.VotePubkey = append([]byte(nil), record.VotePubkey...)
	record.VoteProof = append([]byte(nil), record.VoteProof...)
	record.SelfBond = new(big.Int).Set(record.SelfBond)
	record.DelegatedBond = new(big.Int).Set(record.DelegatedBond)
	return *record, nil
}

func decodeKoreonRegistryV1SnapshotCommitment(output []byte) (common.Hash, error) {
	values, err := unpackKoreonRegistryV1Output("snapshotCommitment", output)
	if err != nil {
		return common.Hash{}, err
	}
	commitment, ok := values[0].([32]byte)
	if !ok || commitment == ([32]byte{}) {
		return common.Hash{}, errKoreonRegistryV1ABI
	}
	return common.BytesToHash(commitment[:]), nil
}


// computeKoreonRegistryV1PolicyHash mirrors Solidity keccak256(abi.encode(...))
// for the five policy fields, each encoded as a 32-byte ABI word.
func computeKoreonRegistryV1PolicyHash(policy koreonRegistryV1ConsensusParameters) (common.Hash, error) {
	if policy.MinimumSelfBond == nil || policy.MinimumTotalEligibleBond == nil ||
		policy.MaximumCandidates == nil || policy.MinimumSelfBond.Sign() < 0 ||
		policy.MinimumTotalEligibleBond.Sign() < 0 || policy.MaximumCandidates.Sign() <= 0 ||
		policy.MinimumSelfBond.BitLen() > 256 || policy.MinimumTotalEligibleBond.BitLen() > 256 ||
		policy.MaximumCandidates.BitLen() > 256 || policy.ActiveValidatorLimit == 0 {
		return common.Hash{}, errKoreonRegistryV1ABI
	}
	words := make([]byte, 5*32)
	policy.MinimumSelfBond.FillBytes(words[0:32])
	policy.MinimumTotalEligibleBond.FillBytes(words[32:64])
	policy.MaximumCandidates.FillBytes(words[64:96])
	new(big.Int).SetUint64(uint64(policy.ActiveValidatorLimit)).FillBytes(words[96:128])
	new(big.Int).SetUint64(uint64(policy.StandbyValidatorLimit)).FillBytes(words[128:160])
	return crypto.Keccak256Hash(words), nil
}

func validateKoreonRegistryV1Policy(policy koreonRegistryV1ConsensusParameters, hardCandidateLimit uint64) error {
	if hardCandidateLimit == 0 || policy.MaximumCandidates == nil ||
		!policy.MaximumCandidates.IsUint64() || policy.MaximumCandidates.Uint64() > hardCandidateLimit ||
		policy.ActiveValidatorLimit == 0 {
		return errKoreonRegistryV1ABI
	}
	maximumCandidates := policy.MaximumCandidates.Uint64()
	activeLimit := uint64(policy.ActiveValidatorLimit)
	standbyLimit := uint64(policy.StandbyValidatorLimit)
	if activeLimit > maximumCandidates || standbyLimit > maximumCandidates-activeLimit {
		return errKoreonRegistryV1ABI
	}
	hash, err := computeKoreonRegistryV1PolicyHash(policy)
	if err != nil || hash != policy.PolicyHash {
		return errKoreonRegistryV1ABI
	}
	return nil
}
