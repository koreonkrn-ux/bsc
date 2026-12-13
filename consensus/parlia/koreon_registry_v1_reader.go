package parlia

import (
	"bytes"
	"errors"
	"math/big"
	"sort"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/crypto"
)

const koreonRegistryV1SchemaVersion uint32 = 1
const koreonRegistryV1HardCandidateLimit uint64 = 256

var (
	errKoreonRegistryV1ReaderContext = errors.New("invalid Koreon registry V1 reader context")
	errKoreonRegistryV1SchemaVersion = errors.New("unsupported Koreon registry V1 schema version")
	errKoreonRegistryV1CandidateCount = errors.New("Koreon registry V1 candidate count exceeds policy or hard limit")
	errKoreonRegistryV1CommitmentMismatch = errors.New("Koreon registry V1 snapshot commitment mismatch")
	errKoreonRegistryV1DuplicateOperator = errors.New("duplicate Koreon registry V1 operator")
	errKoreonRegistryV1DuplicateSigner = errors.New("duplicate Koreon registry V1 signer")
	errKoreonRegistryV1DuplicateVoteKey = errors.New("duplicate Koreon registry V1 BLS key")
)

// KoreonValidatorRegistryV1Reader reads every consensus-facing field from
// STATICCALLs against one exact parent state. It has no RPC/latest-state path.
type KoreonValidatorRegistryV1Reader struct {
	chain core.ChainContext
}

func NewKoreonValidatorRegistryV1Reader(chain core.ChainContext) (*KoreonValidatorRegistryV1Reader, error) {
	if chain == nil || chain.Config() == nil || chain.Config().ValidateConsensusProfile() != nil || !chain.Config().IsKoreon() {
		return nil, errKoreonRegistryV1ReaderContext
	}
	return &KoreonValidatorRegistryV1Reader{chain: chain}, nil
}

func (r *KoreonValidatorRegistryV1Reader) ReadKoreonValidatorRegistrySnapshot(parent KoreonParentStateView) (KoreonValidatorRegistrySnapshot, error) {
	if r == nil || r.chain == nil || parent == nil {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryV1ReaderContext
	}
	if err := parent.Error(); err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}
	config := r.chain.Config()
	if config == nil || config.ValidateConsensusProfile() != nil || !config.IsKoreon() {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryV1ReaderContext
	}
	profile := config.KoreonConsensus
	if parent.GetCodeHash(profile.ValidatorRegistryAddress) != profile.ValidatorRegistryCodeHash {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryCodeHashMismatch
	}
	budget, err := newKoreonRegistrySnapshotGasBudget(profile)
	if err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}

	call := func(method string, index uint64) ([]byte, error) {
		input, packErr := packKoreonRegistryV1Call(method, index)
		if packErr != nil {
			return nil, packErr
		}
		return executeKoreonRegistryStaticCall(
			r.chain, nilSafeParentHeader(parent, r.chain), parent, budget,
			profile.ValidatorRegistryAddress, input,
		)
	}

	// The parent header is recovered only by the reader's exact parent-state
	// binding. A missing or inconsistent header fails closed.
	header := koreonRegistryParentHeader(parent, r.chain)
	if header == nil || header.Hash() != parent.ParentHash() ||
		header.Number == nil || !header.Number.IsUint64() ||
		header.Number.Uint64() != parent.ParentNumber() || header.Root != parent.StateRoot() {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryV1ReaderContext
	}
	call = func(method string, index uint64) ([]byte, error) {
		input, packErr := packKoreonRegistryV1Call(method, index)
		if packErr != nil {
			return nil, packErr
		}
		return executeKoreonRegistryStaticCall(r.chain, header, parent, budget, profile.ValidatorRegistryAddress, input)
	}

	schemaOutput, err := call("consensusSchemaVersion", 0)
	if err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}
	schemaVersion, err := decodeKoreonRegistryV1SchemaVersion(schemaOutput)
	if err != nil || schemaVersion != koreonRegistryV1SchemaVersion {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryV1SchemaVersion
	}

	policyOutput, err := call("consensusParameters", 0)
	if err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}
	policy, err := decodeKoreonRegistryV1ConsensusParameters(policyOutput)
	if err != nil || validateKoreonRegistryV1Policy(policy, koreonRegistryV1HardCandidateLimit) != nil {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryV1ABI
	}

	countOutput, err := call("candidateCount", 0)
	if err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}
	countValue, err := decodeKoreonRegistryV1CandidateCount(countOutput)
	if err != nil || !countValue.IsUint64() || countValue.Uint64() > koreonRegistryV1HardCandidateLimit ||
		countValue.Cmp(policy.MaximumCandidates) > 0 {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryV1CandidateCount
	}
	count := int(countValue.Uint64())
	records := make([]koreonRegistryV1CandidateRecord, 0, count)
	for i := 0; i < count; i++ {
		recordOutput, callErr := call("candidateAt", uint64(i))
		if callErr != nil {
			return KoreonValidatorRegistrySnapshot{}, callErr
		}
		record, decodeErr := decodeKoreonRegistryV1CandidateRecord(recordOutput)
		if decodeErr != nil {
			return KoreonValidatorRegistrySnapshot{}, decodeErr
		}
		records = append(records, record)
	}
	if err := validateAndSortKoreonRegistryV1Records(records); err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}

	computedCommitment, err := computeKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}
	commitmentOutput, err := call("snapshotCommitment", 0)
	if err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}
	contractCommitment, err := decodeKoreonRegistryV1SnapshotCommitment(commitmentOutput)
	if err != nil || computedCommitment != contractCommitment {
		return KoreonValidatorRegistrySnapshot{}, errKoreonRegistryV1CommitmentMismatch
	}
	if err := parent.Error(); err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}

	currentEpoch, err := (KoreonEpochSchedule{
		GenesisBlock: profile.GenesisBlock,
		EpochLength: profile.EpochLength,
	}).EpochAt(parent.ParentNumber())
	if err != nil {
		return KoreonValidatorRegistrySnapshot{}, err
	}
	candidates := make([]KoreonElectionCandidate, len(records))
	for i, record := range records {
		candidates[i] = KoreonElectionCandidate{
			Operator: record.Operator, Signer: record.SignerAddress,
			VotePubkey: append([]byte(nil), record.VotePubkey...),
			VoteProof: append([]byte(nil), record.VoteProof...),
			SelfBond: new(big.Int).Set(record.SelfBond),
			DelegatedBond: new(big.Int).Set(record.DelegatedBond),
			ExitScheduled: record.ExitScheduled,
			ActivationEpoch: record.ActivationEpoch, ExitEpoch: record.ExitEpoch,
			Jailed: record.Jailed,
		}
	}
	return KoreonValidatorRegistrySnapshot{
		ParentHash: parent.ParentHash(), ParentNumber: parent.ParentNumber(),
		Candidates: candidates,
		Config: KoreonElectionConfig{
			ActiveCount: int(policy.ActiveValidatorLimit),
			StandbyCount: int(policy.StandbyValidatorLimit),
			MaximumCandidates: policy.MaximumCandidates.Uint64(),
			MinimumSelfBond: new(big.Int).Set(policy.MinimumSelfBond),
			MinimumTotalBond: new(big.Int).Set(policy.MinimumTotalEligibleBond),
			CurrentEpoch: currentEpoch,
		},
	}, nil
}

func validateAndSortKoreonRegistryV1Records(records []koreonRegistryV1CandidateRecord) error {
	operators := make(map[common.Address]struct{}, len(records))
	signers := make(map[common.Address]struct{}, len(records))
	voteKeys := make(map[[48]byte]struct{}, len(records))
	for _, record := range records {
		if record.Operator == (common.Address{}) || record.SignerAddress == (common.Address{}) ||
			len(record.VotePubkey) != 48 || len(record.VoteProof) != 96 ||
			record.SelfBond == nil || record.DelegatedBond == nil ||
			(!record.ExitScheduled && record.ExitEpoch != 0) || !record.Registered {
			return errKoreonRegistryV1ABI
		}
		if _, ok := operators[record.Operator]; ok {
			return errKoreonRegistryV1DuplicateOperator
		}
		if _, ok := signers[record.SignerAddress]; ok {
			return errKoreonRegistryV1DuplicateSigner
		}
		var key [48]byte
		copy(key[:], record.VotePubkey)
		if _, ok := voteKeys[key]; ok {
			return errKoreonRegistryV1DuplicateVoteKey
		}
		operators[record.Operator] = struct{}{}
		signers[record.SignerAddress] = struct{}{}
		voteKeys[key] = struct{}{}
	}
	sort.Slice(records, func(i, j int) bool {
		return bytes.Compare(records[i].Operator[:], records[j].Operator[:]) < 0
	})
	return nil
}

// Keep a direct reference to the exact header through the canonical header
// lookup. The helper rejects stale or mismatched ancestry rather than falling
// back to the current head.
func koreonRegistryParentHeader(parent KoreonParentStateView, chain core.ChainContext) *types.Header {
	if parent == nil || chain == nil {
		return nil
	}
	return chain.GetHeader(parent.ParentHash(), parent.ParentNumber())
}

// nilSafeParentHeader is intentionally never a fallback; it exists only to
// make accidental use of a missing header return nil and fail closed.
func nilSafeParentHeader(parent KoreonParentStateView, chain core.ChainContext) *types.Header {
	return koreonRegistryParentHeader(parent, chain)
}

func computeKoreonRegistryV1SnapshotCommitment(policy koreonRegistryV1ConsensusParameters, records []koreonRegistryV1CandidateRecord) (common.Hash, error) {
	encoded, err := packKoreonRegistryV1SnapshotCommitment(policy, records)
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(encoded), nil
}
