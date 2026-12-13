package core

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"
)

func TestKoreonGenesisToBlockEnforcesFixedSupply(t *testing.T) {
	account := common.HexToAddress("0x00000000000000000000000000000000000000a1")
	invalid := &Genesis{
		Config: &params.ChainConfig{Koreon: true},
		Alloc: types.GenesisAlloc{
			account: {Balance: new(big.Int).Sub(KoreonGenesisSupplyWei(), big.NewInt(1))},
		},
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected Koreon ToBlock to reject under-allocation")
			}
		}()
		invalid.ToBlock()
	}()

	valid := &Genesis{
		Config: &params.ChainConfig{Koreon: true},
		Alloc: types.GenesisAlloc{
			account: {Balance: KoreonGenesisSupplyWei()},
		},
	}
	if block := valid.ToBlock(); block == nil || block.Root() == (common.Hash{}) {
		t.Fatal("expected valid Koreon genesis block with non-zero state root")
	}
}

func TestNonKoreonGenesisDoesNotApplyKoreonSupplyRule(t *testing.T) {
	genesis := &Genesis{
		Config: &params.ChainConfig{ChainID: big.NewInt(999999)},
		Alloc: types.GenesisAlloc{
			common.HexToAddress("0x00000000000000000000000000000000000000a2"): {Balance: big.NewInt(1)},
		},
	}
	if block := genesis.ToBlock(); block == nil {
		t.Fatal("expected generic genesis to remain unaffected by Koreon supply rule")
	}
}
