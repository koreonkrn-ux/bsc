package parlia

import (
	"errors"
	"fmt"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
)

type koreonRuntimeJumpPatch struct {
	position int
	label    string
}

type koreonRuntimeDataPatch struct {
	position int
	data     []byte
}

// buildKoreonRegistryV1Runtime creates executable EVM bytecode with selector
// dispatch and ABI-encoded return data. It is a deterministic contract-runtime
// fixture, not a production registry implementation or deployment artifact.
func buildKoreonRegistryV1Runtime(
	t *testing.T,
	policy koreonRegistryV1ConsensusParameters,
	records []koreonRegistryV1CandidateRecord,
	countOverride *big.Int,
	commitmentOverride *common.Hash,
	schemaVersion uint32,
) ([]byte, map[common.Hash]common.Hash) {
	t.Helper()
	parsed, err := parseKoreonRegistryV1ABI()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateAndSortKoreonRegistryV1Records(records); err != nil {
		t.Fatal(err)
	}
	pack := func(method string, args ...interface{}) []byte {
		t.Helper()
		output, packErr := parsed.Methods[method].Outputs.Pack(args...)
		if packErr != nil {
			t.Fatalf("pack %s output: %v", method, packErr)
		}
		return output
	}

	count := new(big.Int).SetUint64(uint64(len(records)))
	if countOverride != nil {
		count.Set(countOverride)
	}
	commitment, err := computeKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		t.Fatal(err)
	}
	if commitmentOverride != nil {
		commitment = *commitmentOverride
	}

	outputs := map[string][]byte{
		"consensusSchemaVersion": pack("consensusSchemaVersion", schemaVersion),
		"consensusParameters":    pack("consensusParameters", policy),
		"candidateCount":         pack("candidateCount", count),
		"snapshotCommitment":     pack("snapshotCommitment", [32]byte(commitment)),
	}
	candidateStorage := make(map[common.Hash]common.Hash)
	candidateOutputs := make([][]byte, len(records))
	for i := range records {
		candidateOutputs[i] = pack("candidateAt", records[i])
	}
	if len(candidateOutputs) > 0 {
		wordCount := len(candidateOutputs[0]) / 32
		for i, output := range candidateOutputs {
			if len(output)%32 != 0 || len(output) != len(candidateOutputs[0]) {
				t.Fatalf("candidate ABI output %d has inconsistent word layout", i)
			}
			for word := 0; word < wordCount; word++ {
				slot := uint64(1 + i*wordCount + word)
				key := common.BigToHash(new(big.Int).SetUint64(slot))
				value := common.BytesToHash(output[word*32 : (word+1)*32])
				candidateStorage[key] = value
			}
		}
	}

	var code []byte
	labels := make(map[string]int)
	var jumps []koreonRuntimeJumpPatch
	var dataPatches []koreonRuntimeDataPatch
	push1 := func(value byte) { code = append(code, 0x60, value) }
	push2 := func(value uint16) { code = append(code, 0x61, byte(value>>8), byte(value)) }
	jumpTo := func(label string) {
		code = append(code, 0x61, 0, 0)
		jumps = append(jumps, koreonRuntimeJumpPatch{position: len(code) - 2, label: label})
	}
	mark := func(label string) {
		labels[label] = len(code)
		code = append(code, 0x5b) // JUMPDEST
	}
	selector := func(method string) []byte { return parsed.Methods[method].ID }

	// Load the first four calldata bytes as a uint32 selector.
	push1(0)
	code = append(code, 0x35) // CALLDATALOAD
	push1(224)
	code = append(code, 0x1c) // SHR
	for _, method := range []string{
		"consensusSchemaVersion", "consensusParameters", "candidateCount",
		"candidateAt", "snapshotCommitment",
	} {
		code = append(code, 0x80, 0x63) // DUP1; PUSH4
		id := selector(method)
		code = append(code, id...)
		code = append(code, 0x14) // EQ
		if method == "candidateAt" {
			jumpTo("candidateDispatch")
		} else {
			jumpTo("return_" + method)
		}
		code = append(code, 0x57) // JUMPI
	}
	code = append(code, 0x50) // POP unmatched selector
	push1(0)
	push1(0)
	code = append(code, 0xfd) // REVERT

	// candidateAt(uint256) reads a compact storage-backed table. ABI return
	// words live in StateDB storage rather than runtime bytecode, so a full
	// 256-candidate fixture does not exceed the EVM 24 KiB code-size limit.
	mark("candidateDispatch")
	code = append(code, 0x50) // POP selector
	if len(candidateOutputs) == 0 {
		push1(0)
		push1(0)
		code = append(code, 0xfd) // REVERT: no candidate records
	} else {
		for i := 1; i < len(candidateOutputs); i++ {
			if len(candidateOutputs[i]) != len(candidateOutputs[0]) {
				t.Fatalf("candidate ABI output %d has inconsistent size", i)
			}
		}
		if len(candidateOutputs[0])%32 != 0 {
			t.Fatalf("candidate ABI output is not word aligned: %d", len(candidateOutputs[0]))
		}
		wordCount := len(candidateOutputs[0]) / 32
		if wordCount > 255 {
			t.Fatalf("candidate ABI output has too many words: %d", wordCount)
		}
		push1(4)
		code = append(code, 0x35) // CALLDATALOAD: candidate index
		push1(byte(wordCount))
		code = append(code, 0x02) // MUL
		push1(1)
		code = append(code, 0x01) // ADD: reserve slot zero for non-candidate data
		for word := 0; word < wordCount; word++ {
			code = append(code, 0x80) // DUP1: candidate's first storage slot
			if word > 0 {
				push1(byte(word))
				code = append(code, 0x01) // ADD: word offset
			}
			code = append(code, 0x54) // SLOAD
			push2(uint16(word * 32))
			code = append(code, 0x52) // MSTORE
		}
		code = append(code, 0x50) // POP base slot
		push2(uint16(len(candidateOutputs[0])))
		push1(0)
		code = append(code, 0xf3) // RETURN
	}

	addReturn := func(label string, data []byte) {
		mark(label)
		push2(uint16(len(data)))
		code = append(code, 0x61, 0, 0) // PUSH2 data offset, patched below
		dataPatches = append(dataPatches, koreonRuntimeDataPatch{position: len(code) - 2, data: data})
		push1(0)
		code = append(code, 0x39) // CODECOPY
		push2(uint16(len(data)))
		push1(0)
		code = append(code, 0xf3) // RETURN
	}
	for _, method := range []string{"consensusSchemaVersion", "consensusParameters", "candidateCount"} {
		addReturn("return_"+method, outputs[method])
	}
	addReturn("return_snapshotCommitment", outputs["snapshotCommitment"])

	for _, patch := range jumps {
		destination, ok := labels[patch.label]
		if !ok || destination > 0xffff {
			t.Fatalf("invalid runtime jump destination for %s: %d", patch.label, destination)
		}
		code[patch.position] = byte(destination >> 8)
		code[patch.position+1] = byte(destination)
	}
	for _, patch := range dataPatches {
		offset := len(code)
		if offset > 0xffff {
			t.Fatalf("runtime fixture data offset exceeds PUSH2: %d", offset)
		}
		code[patch.position] = byte(offset >> 8)
		code[patch.position+1] = byte(offset)
		code = append(code, patch.data...)
	}
	return code, candidateStorage
}

func newKoreonRegistryV1ReaderEVMFixture(
	t *testing.T,
	policy koreonRegistryV1ConsensusParameters,
	records []koreonRegistryV1CandidateRecord,
	countOverride *big.Int,
	commitmentOverride *common.Hash,
	schemaVersion uint32,
	gasLimit uint64,
) (*KoreonValidatorRegistryV1Reader, *koreonParentStateView, common.Hash) {
	t.Helper()
	code, candidateStorage := buildKoreonRegistryV1Runtime(t, policy, records, countOverride, commitmentOverride, schemaVersion)
	registry := common.HexToAddress("0x1000000000000000000000000000000000000001")
	profile := registryGasTestConfig(gasLimit)
	profile.ValidatorRegistryAddress = registry
	profile.ValidatorRegistryCodeHash = crypto.Keccak256Hash(code)

	chainConfig := *params.BSCChainConfig
	chainConfig.Koreon = true
	chainConfig.KoreonConsensus = profile

	canonical, err := state.New(types.EmptyRootHash, state.NewDatabaseForTesting())
	if err != nil {
		t.Fatalf("create canonical StateDB: %v", err)
	}
	canonical.SetCode(registry, code, tracing.CodeChangeUnspecified)
	for key, value := range candidateStorage {
		canonical.SetState(registry, key, value)
	}
	root := canonical.IntermediateRoot(false)
	parent := &types.Header{
		Number: big.NewInt(42), Difficulty: big.NewInt(1),
		GasLimit: 30_000_000, Time: 1, Root: root,
	}
	chain := &koreonStaticCallTestChain{config: &chainConfig, header: parent}
	view := &koreonParentStateView{
		parentHash: parent.Hash(), parentNumber: parent.Number.Uint64(),
		stateRoot: root, state: canonical,
	}
	reader, err := NewKoreonValidatorRegistryV1Reader(chain)
	if err != nil {
		t.Fatalf("create V1 reader: %v", err)
	}
	return reader, view, root
}

func TestKoreonRegistryV1ReaderExecutesCompleteSnapshotAgainstStateDB(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	reader, parent, root := newKoreonRegistryV1ReaderEVMFixture(
		t, policy, records, nil, nil, koreonRegistryV1SchemaVersion, 3_000_000,
	)
	snapshot, err := reader.ReadKoreonValidatorRegistrySnapshot(parent)
	if err != nil {
		t.Fatalf("read complete V1 snapshot: %v", err)
	}
	if len(snapshot.Candidates) != 2 {
		t.Fatalf("candidate count = %d, want 2", len(snapshot.Candidates))
	}
	if snapshot.Candidates[0].Operator != common.HexToAddress("0x01") ||
		snapshot.Candidates[1].Operator != common.HexToAddress("0x02") {
		t.Fatal("reader did not canonicalize candidates by operator")
	}
	if snapshot.Config.ActiveCount != 2 || snapshot.Config.StandbyCount != 1 ||
		snapshot.Config.CurrentEpoch != 0 {
		t.Fatalf("unexpected decoded consensus config: %+v", snapshot.Config)
	}
	if parent.StateRoot() != root || parent.state.(*state.StateDB).IntermediateRoot(false) != root {
		t.Fatal("registry STATICCALL mutated the canonical parent state")
	}
}


func TestKoreonRegistryV1ReaderReadsMaximumCandidatePopulation(t *testing.T) {
	policy, _ := registryV1CommitmentFixture()
	policy.MaximumCandidates = big.NewInt(256)
	policy.ActiveValidatorLimit = 21
	policy.StandbyValidatorLimit = 10
	policy.PolicyHash = common.Hash{}
	policyHash, err := computeKoreonRegistryV1PolicyHash(policy)
	if err != nil {
		t.Fatalf("compute max-population policy hash: %v", err)
	}
	policy.PolicyHash = policyHash

	records := make([]koreonRegistryV1CandidateRecord, 256)
	for i := range records {
		pubkey := make([]byte, 48)
		pubkey[0] = byte((i + 1) >> 8)
		pubkey[1] = byte(i + 1)
		proof := make([]byte, 96)
		for j := range proof {
			proof[j] = byte(i + j + 1)
		}
		records[i] = koreonRegistryV1CandidateRecord{
			Operator: common.BigToAddress(big.NewInt(int64(i + 1))),
			SignerAddress: common.BigToAddress(big.NewInt(int64(i + 1001))),
			VotePubkey: pubkey,
			VoteProof: proof,
			SelfBond: big.NewInt(100),
			DelegatedBond: big.NewInt(200),
			Registered: true,
		}
	}
	reader, parent, _ := newKoreonRegistryV1ReaderEVMFixture(
		t, policy, records, nil, nil, koreonRegistryV1SchemaVersion, 30_000_000,
	)
	snapshot, err := reader.ReadKoreonValidatorRegistrySnapshot(parent)
	if err != nil {
		t.Fatalf("read maximum-size V1 snapshot: %v", err)
	}
	if len(snapshot.Candidates) != 256 {
		t.Fatalf("candidate count = %d, want 256", len(snapshot.Candidates))
	}
	if snapshot.Candidates[0].Operator != common.BigToAddress(big.NewInt(1)) ||
		snapshot.Candidates[255].Operator != common.BigToAddress(big.NewInt(256)) {
		t.Fatal("maximum-size snapshot was not returned in canonical operator order")
	}
}

func TestKoreonRegistryV1ReaderAcceptsEmptySnapshot(t *testing.T) {
	policy, _ := registryV1CommitmentFixture()
	reader, parent, _ := newKoreonRegistryV1ReaderEVMFixture(
		t, policy, nil, nil, nil, koreonRegistryV1SchemaVersion, 3_000_000,
	)
	snapshot, err := reader.ReadKoreonValidatorRegistrySnapshot(parent)
	if err != nil {
		t.Fatalf("read empty V1 snapshot: %v", err)
	}
	if len(snapshot.Candidates) != 0 {
		t.Fatalf("empty snapshot returned %d candidates", len(snapshot.Candidates))
	}
}

func TestKoreonRegistryV1ReaderRejectsCountAbovePolicyAndHardLimit(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	counts := []*big.Int{
		big.NewInt(9),   // Above the on-chain policy maximum.
		big.NewInt(257), // Above the protocol hard limit.
		new(big.Int).Lsh(big.NewInt(1), 64), // Cannot be represented as uint64.
	}
	for _, count := range counts {
		reader, parent, _ := newKoreonRegistryV1ReaderEVMFixture(
			t, policy, records, count, nil, koreonRegistryV1SchemaVersion, 3_000_000,
		)
		if _, err := reader.ReadKoreonValidatorRegistrySnapshot(parent); err != errKoreonRegistryV1CandidateCount {
			t.Fatalf("count %s: expected bounded-count rejection, got %v", count, err)
		}
	}
}

func TestKoreonRegistryV1ReaderRejectsCommitmentMismatch(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	wrong := common.HexToHash("0xdead")
	reader, parent, _ := newKoreonRegistryV1ReaderEVMFixture(
		t, policy, records, nil, &wrong, koreonRegistryV1SchemaVersion, 3_000_000,
	)
	if _, err := reader.ReadKoreonValidatorRegistrySnapshot(parent); err != errKoreonRegistryV1CommitmentMismatch {
		t.Fatalf("expected commitment mismatch rejection, got %v", err)
	}
}

func TestKoreonRegistryV1ReaderRejectsAggregateGasExhaustion(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	reader, parent, _ := newKoreonRegistryV1ReaderEVMFixture(
		t, policy, records, nil, nil, koreonRegistryV1SchemaVersion, 1,
	)
	if _, err := reader.ReadKoreonValidatorRegistrySnapshot(parent); !errors.Is(err, errKoreonStaticCallFailed) {
		t.Fatalf("expected bounded STATICCALL gas exhaustion rejection, got %v", err)
	}
}

func TestKoreonRegistryV1ReaderRejectsUnsupportedSchemaVersion(t *testing.T) {
	policy, records := registryV1CommitmentFixture()
	reader, parent, _ := newKoreonRegistryV1ReaderEVMFixture(
		t, policy, records, nil, nil, koreonRegistryV1SchemaVersion+1, 3_000_000,
	)
	if _, err := reader.ReadKoreonValidatorRegistrySnapshot(parent); err != errKoreonRegistryV1SchemaVersion {
		t.Fatalf("expected unsupported schema rejection, got %v", err)
	}
}


// measureKoreonRegistryV1RuntimeSnapshotGas measures the aggregate EVM gas
// consumed by the exact bounded STATICCALL sequence used by the V1 reader.
// It uses the deterministic StateDB-backed test runtime, not a production
// registry deployment.
func measureKoreonRegistryV1RuntimeSnapshotGas(
	reader *KoreonValidatorRegistryV1Reader,
	parent KoreonParentStateView,
	candidateCount int,
) (uint64, error) {
	if reader == nil || reader.chain == nil || parent == nil {
		return 0, errKoreonRegistryV1ReaderContext
	}
	profile := reader.chain.Config().KoreonConsensus
	budget, err := newKoreonRegistrySnapshotGasBudget(profile)
	if err != nil {
		return 0, err
	}
	header := reader.chain.GetHeader(parent.ParentHash(), parent.ParentNumber())
	if header == nil {
		return 0, errKoreonStaticCallContext
	}
	call := func(method string, index uint64) error {
		input, packErr := packKoreonRegistryV1Call(method, index)
		if packErr != nil {
			return packErr
		}
		_, callErr := executeKoreonRegistryStaticCall(
			reader.chain, header, parent, budget, profile.ValidatorRegistryAddress, input,
		)
		return callErr
	}
	for _, method := range []string{"consensusSchemaVersion", "consensusParameters", "candidateCount"} {
		if err := call(method, 0); err != nil {
			return 0, err
		}
	}
	for i := 0; i < candidateCount; i++ {
		if err := call("candidateAt", uint64(i)); err != nil {
			return 0, err
		}
	}
	if err := call("snapshotCommitment", 0); err != nil {
		return 0, err
	}
	return profile.RegistrySnapshotGasLimit - budget.remainingGas(), nil
}

func TestKoreonRegistryV1RuntimeGasAtEmptyTypicalAndMaximumPopulations(t *testing.T) {
	for _, population := range []int{0, 21, 256} {
		t.Run(fmt.Sprintf("candidates_%d", population), func(t *testing.T) {
			policy, _ := registryV1CommitmentFixture()
			policy.MaximumCandidates = big.NewInt(256)
			policy.ActiveValidatorLimit = 21
			policy.StandbyValidatorLimit = 10
			policy.PolicyHash = common.Hash{}
			policy.PolicyHash, _ = computeKoreonRegistryV1PolicyHash(policy)

			records := make([]koreonRegistryV1CandidateRecord, population)
			for i := range records {
				pubkey := make([]byte, 48)
				pubkey[0] = byte((i + 1) >> 8)
				pubkey[1] = byte(i + 1)
				proof := make([]byte, 96)
				for j := range proof {
					proof[j] = byte(i + j + 1)
				}
				records[i] = koreonRegistryV1CandidateRecord{
					Operator: common.BigToAddress(big.NewInt(int64(i + 1))),
					SignerAddress: common.BigToAddress(big.NewInt(int64(i + 1001))),
					VotePubkey: pubkey,
					VoteProof: proof,
					SelfBond: big.NewInt(100),
					DelegatedBond: big.NewInt(200),
					Registered: true,
				}
			}
			reader, parent, _ := newKoreonRegistryV1ReaderEVMFixture(
				t, policy, records, nil, nil, koreonRegistryV1SchemaVersion, 30_000_000,
			)
			if _, err := reader.ReadKoreonValidatorRegistrySnapshot(parent); err != nil {
				t.Fatalf("read %d-candidate snapshot: %v", population, err)
			}
			used, err := measureKoreonRegistryV1RuntimeSnapshotGas(reader, parent, population)
			if err != nil {
				t.Fatalf("measure %d-candidate runtime gas: %v", population, err)
			}
			if used == 0 || used > reader.chain.Config().KoreonConsensus.RegistrySnapshotGasLimit {
				t.Fatalf("unexpected aggregate runtime gas: %d", used)
			}
			t.Logf("StateDB-backed test runtime: candidates=%d aggregate_STATICCALL_gas=%d", population, used)
		})
	}
}
