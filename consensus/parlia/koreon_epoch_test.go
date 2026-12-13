package parlia

import (
	"crypto/ecdsa"
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/rawdb"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/params"
)

func TestKoreonEpochScheduleUsesGenesisAnchorAndExactBoundaries(t *testing.T) {
	schedule := KoreonEpochSchedule{GenesisBlock: 100, EpochLength: 10}
	cases := []struct {
		block uint64
		epoch uint64
		start bool
	}{
		{block: 100, epoch: 0, start: true},
		{block: 101, epoch: 0, start: false},
		{block: 109, epoch: 0, start: false},
		{block: 110, epoch: 1, start: true},
		{block: 119, epoch: 1, start: false},
		{block: 120, epoch: 2, start: true},
	}
	for _, tc := range cases {
		got, err := schedule.EpochAt(tc.block)
		if err != nil || got != tc.epoch {
			t.Fatalf("EpochAt(%d) = %d, %v; want %d", tc.block, got, err, tc.epoch)
		}
		if gotStart := schedule.IsEpochStart(tc.block); gotStart != tc.start {
			t.Fatalf("IsEpochStart(%d) = %t; want %t", tc.block, gotStart, tc.start)
		}
	}
}

func TestKoreonEpochScheduleFailsClosedForInvalidInput(t *testing.T) {
	if _, err := (KoreonEpochSchedule{GenesisBlock: 10, EpochLength: 0}).EpochAt(10); !errors.Is(err, errKoreonEpochSchedule) {
		t.Fatalf("expected zero epoch length rejection, got %v", err)
	}
	if _, err := (KoreonEpochSchedule{GenesisBlock: 10, EpochLength: 5}).EpochAt(9); !errors.Is(err, errKoreonEpochSchedule) {
		t.Fatalf("expected pre-genesis parent rejection, got %v", err)
	}
	if (KoreonEpochSchedule{GenesisBlock: 10, EpochLength: 0}).IsEpochStart(10) {
		t.Fatal("zero-length schedule cannot identify an epoch boundary")
	}
}

func TestKoreonEpochScheduleDoesNotOverflowAtUint64Boundary(t *testing.T) {
	schedule := KoreonEpochSchedule{GenesisBlock: math.MaxUint64 - 3, EpochLength: 2}
	got, err := schedule.EpochAt(math.MaxUint64)
	if err != nil || got != 1 {
		t.Fatalf("EpochAt(MaxUint64) = %d, %v; want 1, nil", got, err)
	}
	if !schedule.IsEpochStart(math.MaxUint64-1) {
		t.Fatal("expected MaxUint64-1 to be epoch 1 start")
	}
}

func TestParliaReadsKoreonConsensusProfileWithoutBNBDefaults(t *testing.T) {
	config := &params.ChainConfig{
		Koreon: true,
		Parlia: &params.ParliaConfig{},
		KoreonConsensus: &params.KoreonConsensusConfig{
			GenesisBlock: 7, EpochLength: 123, BlockIntervalMillis: 875,
			TurnLength: 2, SnapshotVersion: 1, ValidatorSetActivationOffset: 0,
			ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"),
			ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000, RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
		},
	}
	engine := &Parlia{chainConfig: config}
	profile, err := engine.koreonConsensusConfig()
	if err != nil {
		t.Fatalf("valid Koreon profile rejected: %v", err)
	}
	if profile.EpochLength != 123 || profile.BlockIntervalMillis != 875 {
		t.Fatalf("unexpected Koreon profile values: %+v", profile)
	}
	if _, err := (&Parlia{chainConfig: &params.ChainConfig{Koreon: true, Parlia: &params.ParliaConfig{}}}).koreonConsensusConfig(); err == nil {
		t.Fatal("missing Koreon consensus config was accepted")
	}
	if profile, err := (&Parlia{chainConfig: &params.ChainConfig{Parlia: &params.ParliaConfig{}}}).koreonConsensusConfig(); err != nil || profile != nil {
		t.Fatalf("non-Koreon profile changed: profile=%v err=%v", profile, err)
	}
}

func TestIsEpochStartForConfigUsesKoreonGenesisAnchor(t *testing.T) {
	koreon := &params.ChainConfig{
		Koreon: true,
		KoreonConsensus: &params.KoreonConsensusConfig{
			GenesisBlock: 100, EpochLength: 10, BlockIntervalMillis: 1000,
			TurnLength: 1, SnapshotVersion: 1, ValidatorSetActivationOffset: 0,
			ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"),
			ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000, RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
		},
	}
	for _, tc := range []struct {
		block uint64
		want  bool
	}{
		{99, false}, {100, true}, {109, false}, {110, true}, {120, true},
	} {
		if got := isEpochStartForConfig(tc.block, koreon, 10); got != tc.want {
			t.Fatalf("isEpochStartForConfig(%d) = %t, want %t", tc.block, got, tc.want)
		}
	}
	bnb := &params.ChainConfig{}
	if !isEpochStartForConfig(200, bnb, 200) || isEpochStartForConfig(201, bnb, 200) {
		t.Fatal("non-Koreon modulo epoch behavior changed")
	}
}

func TestKoreonValidatorSetActivationUsesGenesisAnchorAndOffset(t *testing.T) {
	profile := &params.KoreonConsensusConfig{GenesisBlock: 100, EpochLength: 10, BlockIntervalMillis: 1000, TurnLength: 1, SnapshotVersion: 1, ValidatorSetActivationOffset: 3, ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"), ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000}
	for _, tc := range []struct{ block uint64; want bool }{{99,false},{100,false},{102,false},{103,true},{112,false},{113,true}} {
		if got := isKoreonValidatorSetActivationBlock(tc.block, profile); got != tc.want { t.Fatalf("activation(%d)=%t want %t",tc.block,got,tc.want) }
	}
	profile.ValidatorSetActivationOffset = 0
	if !isKoreonValidatorSetActivationBlock(100, profile) || isKoreonValidatorSetActivationBlock(103, profile) { t.Fatal("zero offset must activate only at epoch starts") }
}

func TestKoreonSnapshotProfileValidationFailsClosed(t *testing.T) {
	chain := &params.ChainConfig{Koreon:true,Parlia:&params.ParliaConfig{},KoreonConsensus:&params.KoreonConsensusConfig{
		GenesisBlock:100,EpochLength:10,BlockIntervalMillis:1000,TurnLength:2,SnapshotVersion:3,ValidatorSetActivationOffset:4,
		ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"), ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000, RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
	}}
	snap := &Snapshot{EpochLength:10,BlockInterval:1000,TurnLength:2,KoreonSnapshotVersion:3,KoreonGenesisBlock:100,KoreonActivationOffset:4}
	if err:=validateSnapshotProfile(snap,chain); err!=nil { t.Fatalf("valid snapshot rejected: %v",err) }
	cases:=[]struct{name string; mutate func(*Snapshot)}{
		{"missing version",func(s *Snapshot){s.KoreonSnapshotVersion=0}},
		{"wrong version",func(s *Snapshot){s.KoreonSnapshotVersion=4}},
		{"wrong genesis",func(s *Snapshot){s.KoreonGenesisBlock=99}},
		{"wrong activation offset",func(s *Snapshot){s.KoreonActivationOffset=0}},
		{"wrong epoch length",func(s *Snapshot){s.EpochLength=20}},
		{"wrong interval",func(s *Snapshot){s.BlockInterval=750}},
		{"wrong turn length",func(s *Snapshot){s.TurnLength=1}},
	}
	for _,tc:=range cases { t.Run(tc.name,func(t *testing.T){ candidate:=*snap;tc.mutate(&candidate);if err:=validateSnapshotProfile(&candidate,chain);err==nil{t.Fatal("incompatible snapshot accepted")} }) }
}

func TestKoreonSnapshotNextValidatorChangeUsesActivationOffset(t *testing.T) {
	snap := &Snapshot{Number:101,EpochLength:10,KoreonSnapshotVersion:1,KoreonGenesisBlock:100,KoreonActivationOffset:3}
	if got:=snap.nexValidatorsChangeBlock(); got!=103 { t.Fatalf("next activation=%d want 103",got) }
	snap.Number=103
	if got:=snap.nexValidatorsChangeBlock(); got!=113 { t.Fatalf("next activation after transition=%d want 113",got) }
	snap.Number=99
	if got:=snap.nexValidatorsChangeBlock(); got!=103 { t.Fatalf("pre-anchor next activation=%d want 103",got) }
	snap.KoreonActivationOffset=0
	snap.Number=110
	if got:=snap.nexValidatorsChangeBlock(); got!=120 { t.Fatalf("zero-offset next activation=%d want 120",got) }
}

func TestKoreonSnapshotInitializationUsesConsensusProfile(t *testing.T) {
	chain := &params.ChainConfig{Koreon:true,Parlia:&params.ParliaConfig{},KoreonConsensus:&params.KoreonConsensusConfig{
		GenesisBlock:0,EpochLength:64,BlockIntervalMillis:875,TurnLength:2,SnapshotVersion:7,ValidatorSetActivationOffset:5,
		ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"), ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000, RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
	}}
	snap:=newSnapshot(nil,nil,0,common.Hash{},[]common.Address{common.HexToAddress("0x0000000000000000000000000000000000000001")},nil,nil,chain)
	if snap.EpochLength!=64 || snap.BlockInterval!=875 || snap.TurnLength!=2 || snap.KoreonSnapshotVersion!=7 || snap.KoreonGenesisBlock!=0 || snap.KoreonActivationOffset!=5 {
		t.Fatalf("Koreon snapshot did not retain genesis-pinned parameters: %+v",snap)
	}
	copy:=snap.copy()
	if copy.KoreonSnapshotVersion!=7 || copy.KoreonGenesisBlock!=0 || copy.KoreonActivationOffset!=5 {
		t.Fatalf("snapshot copy lost Koreon metadata: %+v",copy)
	}
}

func TestKoreonRecentSignersSurviveValidatorSetTransition(t *testing.T) {
	a:=common.HexToAddress("0x0000000000000000000000000000000000000001")
	recents:=map[uint64]common.Address{10:a,11:a,12:a,13:a,14:a,15:a}
	pruneKoreonRecentSigners(recents,15,6,3)
	for _,block:=range []uint64{10,11,12} { if _,ok:=recents[block];ok { t.Fatalf("old recent block %d was not pruned",block) } }
	for _,block:=range []uint64{13,14,15} { if _,ok:=recents[block];!ok { t.Fatalf("recent block %d was lost",block) } }
	recents=map[uint64]common.Address{13:a,14:a,15:a}
	pruneKoreonRecentSigners(recents,15,3,6)
	if len(recents)!=3 { t.Fatal("increased history window must not clear existing recents") }
}

func TestKoreonValidatorPayloadCheckpointUsesActivationOffset(t *testing.T) {
	chain:=&params.ChainConfig{Koreon:true,Parlia:&params.ParliaConfig{},KoreonConsensus:&params.KoreonConsensusConfig{
		GenesisBlock:100,EpochLength:10,BlockIntervalMillis:1000,TurnLength:1,SnapshotVersion:1,ValidatorSetActivationOffset:3,
		ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"), ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000, RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
	}}
	for _,tc:=range []struct{block uint64;want bool}{{0,true},{100,false},{103,true},{110,false},{113,true}} {
		if got:=isValidatorSetCheckpointForConfig(tc.block,chain,10);got!=tc.want { t.Fatalf("checkpoint(%d)=%t want %t",tc.block,got,tc.want) }
	}
	bnb:=&params.ChainConfig{}
	for _,tc:=range []struct{block uint64;want bool}{{0,true},{100,true},{103,false},{110,true}} {
		if got:=isValidatorSetCheckpointForConfig(tc.block,bnb,10);got!=tc.want { t.Fatalf("BNB checkpoint(%d)=%t want %t",tc.block,got,tc.want) }
	}
}


func TestKoreonSnapshotPersistenceRoundTripPreservesConsensusAndRecentState(t *testing.T) {
	chain := &params.ChainConfig{Koreon: true, Parlia: &params.ParliaConfig{}, KoreonConsensus: &params.KoreonConsensusConfig{
		GenesisBlock: 100, EpochLength: 10, BlockIntervalMillis: 875, TurnLength: 2,
		SnapshotVersion: 3, ValidatorSetActivationOffset: 4,
		ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"), ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000, RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
	}}
	validator := common.HexToAddress("0x0000000000000000000000000000000000000001")
	snap := newSnapshot(nil, nil, 117, common.HexToHash("0x1234"), []common.Address{validator}, nil, nil, chain)
	snap.Recents[115] = validator
	snap.Recents[116] = common.HexToAddress("0x0000000000000000000000000000000000000002")
	snap.RecentForkHashes[116] = "aabbcc"
	snap.Attestation = &types.VoteData{SourceNumber: 110, SourceHash: common.HexToHash("0x1111"), TargetNumber: 116, TargetHash: common.HexToHash("0x2222")}

	db := rawdb.NewMemoryDatabase()
	if err := snap.store(db); err != nil {
		t.Fatalf("store snapshot in database: %v", err)
	}
	restored, err := loadSnapshot(nil, nil, db, snap.Hash, nil, chain)
	if err != nil {
		t.Fatalf("load persisted snapshot through Parlia loader: %v", err)
	}
	if restored.Number != snap.Number || restored.Hash != snap.Hash {
		t.Fatalf("snapshot identity changed: number/hash=%d/%s want %d/%s", restored.Number, restored.Hash, snap.Number, snap.Hash)
	}
	if restored.Recents[115] != validator || restored.Recents[116] == (common.Address{}) {
		t.Fatalf("recent signer history not preserved: %#v", restored.Recents)
	}
	if restored.RecentForkHashes[116] != "aabbcc" {
		t.Fatalf("recent fork hashes not preserved: %#v", restored.RecentForkHashes)
	}
	if restored.Attestation == nil || restored.Attestation.SourceNumber != 110 || restored.Attestation.TargetNumber != 116 {
		t.Fatalf("attestation not preserved: %+v", restored.Attestation)
	}
	otherProfile := *chain.KoreonConsensus
	otherProfile.ValidatorSetActivationOffset = 5
	otherChain := *chain
	otherChain.KoreonConsensus = &otherProfile
	if err := validateSnapshotProfile(restored, &otherChain); err == nil {
		t.Fatal("snapshot from a different activation schedule was accepted after restart")
	}
}


func TestKoreonSignedBlockActivatesNewValidatorSetForNextBlock(t *testing.T) {
	oldKey, err := crypto.GenerateKey()
	if err != nil { t.Fatalf("generate outgoing validator key: %v", err) }
	newKey, err := crypto.GenerateKey()
	if err != nil { t.Fatalf("generate incoming validator key: %v", err) }
	oldValidator := crypto.PubkeyToAddress(oldKey.PublicKey)
	newValidator := crypto.PubkeyToAddress(newKey.PublicKey)
	if oldValidator == newValidator { t.Fatal("generated validator keys unexpectedly match") }

	config := &params.ChainConfig{
		ChainID: big.NewInt(999999),
		LubanBlock: big.NewInt(0),
		Koreon: true,
		Parlia: &params.ParliaConfig{},
		KoreonConsensus: &params.KoreonConsensusConfig{
			GenesisBlock: 0, EpochLength: 2, BlockIntervalMillis: 1000,
			TurnLength: 1, SnapshotVersion: 1, ValidatorSetActivationOffset: 1,
			ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"),
			ValidatorRegistryCodeHash: common.HexToHash("0x1234"), RegistrySnapshotGasLimit: 25_000_000, RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
		},
	}
	parent := &types.Header{Number: big.NewInt(0), GasLimit: 30_000_000, Time: 1}
	engine := New(config, nil, nil, parent.Hash())
	snap := newSnapshot(config.Parlia, engine.signatures, 0, parent.Hash(), []common.Address{oldValidator}, nil, nil, config)

	makeSignedHeader := func(number uint64, parentHash common.Hash, key *ecdsa.PrivateKey, validatorPayload []byte) *types.Header {
		extra := make([]byte, extraVanity+len(validatorPayload)+extraSeal)
		copy(extra[extraVanity:], validatorPayload)
		header := &types.Header{
			ParentHash: parentHash, Number: new(big.Int).SetUint64(number),
			Coinbase: crypto.PubkeyToAddress(key.PublicKey), UncleHash: types.EmptyUncleHash,
			Difficulty: new(big.Int).Set(diffInTurn), GasLimit: parent.GasLimit,
			Time: number + 1, Extra: extra,
		}
		hash := types.SealHash(header, config.ChainID)
		sig, signErr := crypto.Sign(hash[:], key)
		if signErr != nil { t.Fatalf("sign block %d: %v", number, signErr) }
		copy(header.Extra[len(header.Extra)-extraSeal:], sig)
		return header
	}

	// The activation header is signed by the outgoing set and carries the
	// Luban-format signer + BLS vote key. The new set applies only after it.
	voteKey := make([]byte, types.BLSPublicKeyLength)
	for i := range voteKey { voteKey[i] = byte(i + 1) }
	validatorPayload := append([]byte{1}, newValidator.Bytes()...)
	validatorPayload = append(validatorPayload, voteKey...)
	activation := makeSignedHeader(1, parent.Hash(), oldKey, validatorPayload)
	activated, err := snap.apply([]*types.Header{activation}, nil, nil, config)
	if err != nil { t.Fatalf("outgoing validator could not sign activation block: %v", err) }
	if _, ok := activated.Validators[newValidator]; !ok || len(activated.Validators) != 1 {
		t.Fatalf("activation did not install exactly the incoming validator: %#v", activated.Validators)
	}
	if _, ok := activated.Validators[oldValidator]; ok {
		t.Fatal("outgoing validator remained authorized after activation")
	}
	if got := activated.Validators[newValidator].VoteAddress; string(got[:]) != string(voteKey) {
		t.Fatalf("activation did not preserve incoming BLS vote key: got %x want %x", got, voteKey)
	}

	// The next block must accept the incoming key and reject the outgoing key.
	oldSignedNext := makeSignedHeader(2, activation.Hash(), oldKey, nil)
	if _, err := activated.apply([]*types.Header{oldSignedNext}, nil, nil, config); err == nil || !strings.Contains(err.Error(), "unauthorized validator") {
		t.Fatalf("old validator should be unauthorized after activation, got %v", err)
	}
	newSignedNext := makeSignedHeader(2, activation.Hash(), newKey, nil)
	if _, err := activated.apply([]*types.Header{newSignedNext}, nil, nil, config); err != nil {
		t.Fatalf("incoming validator could not sign first post-activation block: %v", err)
	}
}
