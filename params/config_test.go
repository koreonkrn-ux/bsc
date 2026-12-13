// Copyright 2017 The go-ethereum Authors
// This file is part of the go-ethereum library.
//
// The go-ethereum library is free software: you can redistribute it and/or modify
// it under the terms of the GNU Lesser General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// The go-ethereum library is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see <http://www.gnu.org/licenses/>.

package params

import (
	"encoding/json"
	"math"
	"math/big"
	"reflect"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/stretchr/testify/require"
)

func TestCheckCompatible(t *testing.T) {
	type test struct {
		stored, new   *ChainConfig
		headBlock     uint64
		headTimestamp uint64
		wantErr       *ConfigCompatError
	}
	tests := []test{
		{stored: AllEthashProtocolChanges, new: AllEthashProtocolChanges, headBlock: 0, headTimestamp: 0, wantErr: nil},
		{stored: AllEthashProtocolChanges, new: AllEthashProtocolChanges, headBlock: 0, headTimestamp: uint64(time.Now().Unix()), wantErr: nil},
		{stored: AllEthashProtocolChanges, new: AllEthashProtocolChanges, headBlock: 100, wantErr: nil},
		{
			stored:    &ChainConfig{EIP150Block: big.NewInt(10)},
			new:       &ChainConfig{EIP150Block: big.NewInt(20)},
			headBlock: 9,
			wantErr:   nil,
		},
		{
			stored:    AllEthashProtocolChanges,
			new:       &ChainConfig{HomesteadBlock: nil},
			headBlock: 3,
			wantErr: &ConfigCompatError{
				What:          "Homestead fork block",
				StoredBlock:   big.NewInt(0),
				NewBlock:      nil,
				RewindToBlock: 0,
			},
		},
		{
			stored:    AllEthashProtocolChanges,
			new:       &ChainConfig{HomesteadBlock: big.NewInt(1)},
			headBlock: 3,
			wantErr: &ConfigCompatError{
				What:          "Homestead fork block",
				StoredBlock:   big.NewInt(0),
				NewBlock:      big.NewInt(1),
				RewindToBlock: 0,
			},
		},
		{
			stored:    &ChainConfig{HomesteadBlock: big.NewInt(30), EIP150Block: big.NewInt(10)},
			new:       &ChainConfig{HomesteadBlock: big.NewInt(25), EIP150Block: big.NewInt(20)},
			headBlock: 25,
			wantErr: &ConfigCompatError{
				What:          "EIP150 fork block",
				StoredBlock:   big.NewInt(10),
				NewBlock:      big.NewInt(20),
				RewindToBlock: 9,
			},
		},
		{
			stored:    &ChainConfig{ConstantinopleBlock: big.NewInt(30)},
			new:       &ChainConfig{ConstantinopleBlock: big.NewInt(30), PetersburgBlock: big.NewInt(30)},
			headBlock: 40,
			wantErr:   nil,
		},
		{
			stored:    &ChainConfig{ConstantinopleBlock: big.NewInt(30)},
			new:       &ChainConfig{ConstantinopleBlock: big.NewInt(30), PetersburgBlock: big.NewInt(31)},
			headBlock: 40,
			wantErr: &ConfigCompatError{
				What:          "Petersburg fork block",
				StoredBlock:   nil,
				NewBlock:      big.NewInt(31),
				RewindToBlock: 30,
			},
		},
		{
			stored:        &ChainConfig{ShanghaiTime: newUint64(10)},
			new:           &ChainConfig{ShanghaiTime: newUint64(20)},
			headTimestamp: 9,
			wantErr:       nil,
		},
		{
			stored:        &ChainConfig{ShanghaiTime: newUint64(10)},
			new:           &ChainConfig{ShanghaiTime: newUint64(20)},
			headTimestamp: 25,
			wantErr: &ConfigCompatError{
				What:         "Shanghai fork timestamp",
				StoredTime:   newUint64(10),
				NewTime:      newUint64(20),
				RewindToTime: 9,
			},
		},
	}

	for _, test := range tests {
		err := test.stored.CheckCompatible(test.new, test.headBlock, test.headTimestamp)
		if !reflect.DeepEqual(err, test.wantErr) {
			t.Errorf("error mismatch:\nstored: %v\nnew: %v\nheadBlock: %v\nheadTimestamp: %v\nerr: %v\nwant: %v", test.stored, test.new, test.headBlock, test.headTimestamp, err, test.wantErr)
		}
	}
}

func TestConfigRules(t *testing.T) {
	c := &ChainConfig{
		LondonBlock:  new(big.Int),
		ShanghaiTime: newUint64(500),
	}
	var stamp uint64
	if r := c.Rules(big.NewInt(0), true, stamp); r.IsShanghai {
		t.Errorf("expected %v to not be shanghai", stamp)
	}
	stamp = 500
	if r := c.Rules(big.NewInt(0), true, stamp); !r.IsShanghai {
		t.Errorf("expected %v to be shanghai", stamp)
	}
	stamp = math.MaxInt64
	if r := c.Rules(big.NewInt(0), true, stamp); !r.IsShanghai {
		t.Errorf("expected %v to be shanghai", stamp)
	}
}

func TestTimestampCompatError(t *testing.T) {
	require.Equal(t, new(ConfigCompatError).Error(), "")

	errWhat := "Shanghai fork timestamp"
	require.Equal(t, newTimestampCompatError(errWhat, nil, newUint64(1681338455)).Error(),
		"mismatching Shanghai fork timestamp in database (have timestamp nil, want timestamp 1681338455, rewindto timestamp 1681338454)")

	require.Equal(t, newTimestampCompatError(errWhat, newUint64(1681338455), nil).Error(),
		"mismatching Shanghai fork timestamp in database (have timestamp 1681338455, want timestamp nil, rewindto timestamp 1681338454)")

	require.Equal(t, newTimestampCompatError(errWhat, newUint64(1681338455), newUint64(600624000)).Error(),
		"mismatching Shanghai fork timestamp in database (have timestamp 1681338455, want timestamp 600624000, rewindto timestamp 600623999)")

	require.Equal(t, newTimestampCompatError(errWhat, newUint64(0), newUint64(1681338455)).Error(),
		"mismatching Shanghai fork timestamp in database (have timestamp 0, want timestamp 1681338455, rewindto timestamp 0)")
}

func TestRulesSeparateKoreonFromBNBNetworkPrecompiles(t *testing.T) {
	bnb := &ChainConfig{
		ChainID: big.NewInt(56),
		Parlia:  &ParliaConfig{},
	}
	koreon := &ChainConfig{
		ChainID: big.NewInt(999999),
		Parlia:  &ParliaConfig{},
		Koreon:  true,
	}

	if !bnb.Rules(big.NewInt(1), false, 0).IsInBSC {
		t.Fatal("BNB Parlia rules must retain BNB precompile profile")
	}
	if koreon.Rules(big.NewInt(1), false, 0).IsInBSC {
		t.Fatal("Koreon rules must not select BNB-only precompiles")
	}
	if !koreon.IsInBSC() {
		t.Fatal("Koreon must retain Parlia consensus capability")
	}
}


func validKoreonConsensusConfig() *KoreonConsensusConfig {
	return &KoreonConsensusConfig{
		GenesisBlock:                 0,
		EpochLength:                  100,
		BlockIntervalMillis:          1000,
		TurnLength:                   1,
		SnapshotVersion:              1,
		ValidatorSetActivationOffset: 0,
		ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"),
		ValidatorRegistryCodeHash: common.HexToHash("0x1234"),
		RegistrySnapshotGasLimit: 25_000_000, // Test fixture only; not a selected network parameter.
	}
}

func TestKoreonConsensusConfigValidation(t *testing.T) {
	valid := validKoreonConsensusConfig()
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid Koreon consensus config rejected: %v", err)
	}
	cases := []struct {
		name string
		edit func(*KoreonConsensusConfig)
	}{
		{"zero epoch length", func(c *KoreonConsensusConfig) { c.EpochLength = 0 }},
		{"zero block interval", func(c *KoreonConsensusConfig) { c.BlockIntervalMillis = 0 }},
		{"zero turn length", func(c *KoreonConsensusConfig) { c.TurnLength = 0 }},
		{"zero snapshot version", func(c *KoreonConsensusConfig) { c.SnapshotVersion = 0 }},
		{"activation offset outside epoch", func(c *KoreonConsensusConfig) { c.ValidatorSetActivationOffset = c.EpochLength }},
		{"missing registry address", func(c *KoreonConsensusConfig) { c.ValidatorRegistryAddress = common.Address{} }},
		{"missing registry code hash", func(c *KoreonConsensusConfig) { c.ValidatorRegistryCodeHash = common.Hash{} }},
		{"zero aggregate registry gas limit", func(c *KoreonConsensusConfig) { c.RegistrySnapshotGasLimit = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := *valid
			tc.edit(&cfg)
			require.Error(t, cfg.Validate())
		})
	}
	require.Error(t, (*KoreonConsensusConfig)(nil).Validate())
}

func TestKoreonConsensusProfileValidation(t *testing.T) {
	base := &ChainConfig{ChainID: big.NewInt(999999), Parlia: &ParliaConfig{}, Koreon: true}
	require.Error(t, base.ValidateConsensusProfile(), "Koreon must not inherit BNB defaults")
	base.KoreonConsensus = validKoreonConsensusConfig()
	require.NoError(t, base.ValidateConsensusProfile())
	base.Koreon = false
	require.Error(t, base.ValidateConsensusProfile(), "Koreon parameters without Koreon profile must fail")
	bnb := &ChainConfig{ChainID: big.NewInt(56), Parlia: &ParliaConfig{}}
	require.NoError(t, bnb.ValidateConsensusProfile(), "BNB profile remains unaffected")
}


func TestKoreonConsensusConfigJSONRoundTripPreservesRegistryGasLimit(t *testing.T) {
	original := validKoreonConsensusConfig()
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded KoreonConsensusConfig
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, &decoded) {
		t.Fatalf("Koreon consensus config JSON round trip changed fields: original=%+v decoded=%+v", original, &decoded)
	}
	if decoded.RegistrySnapshotGasLimit != original.RegistrySnapshotGasLimit {
		t.Fatalf("registry snapshot gas limit = %d, want %d", decoded.RegistrySnapshotGasLimit, original.RegistrySnapshotGasLimit)
	}
}

func TestKoreonConsensusConfigCompatibility(t *testing.T) {
	stored := &ChainConfig{ChainID: big.NewInt(999999), Parlia: &ParliaConfig{}, Koreon: true, KoreonConsensus: validKoreonConsensusConfig()}
	identical := &ChainConfig{ChainID: big.NewInt(999999), Parlia: &ParliaConfig{}, Koreon: true, KoreonConsensus: validKoreonConsensusConfig()}
	require.Nil(t, stored.CheckCompatible(identical, 1000, 0))
	changed := *validKoreonConsensusConfig()
	changed.RegistrySnapshotGasLimit++
	updated := &ChainConfig{ChainID: big.NewInt(999999), Parlia: &ParliaConfig{}, Koreon: true, KoreonConsensus: &changed}
	err := stored.CheckCompatible(updated, 1000, 0)
	require.Error(t, err)
	require.Equal(t, "Koreon consensus configuration", err.What)
	require.Equal(t, uint64(0), err.RewindToBlock)
}
