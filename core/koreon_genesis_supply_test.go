package core

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestValidateKoreonGenesisSupply(t *testing.T) {
	half := new(big.Int).Div(KoreonGenesisSupplyWei(), big.NewInt(2))
	tests := []struct {
		name    string
		alloc   types.GenesisAlloc
		wantErr string
	}{
		{
			name: "exact fixed supply across multiple accounts",
			alloc: types.GenesisAlloc{
				common.HexToAddress("0x0000000000000000000000000000000000000001"): {Balance: half},
				common.HexToAddress("0x0000000000000000000000000000000000000002"): {Balance: new(big.Int).Sub(KoreonGenesisSupplyWei(), half)},
			},
		},
		{name: "nil allocation", alloc: nil, wantErr: "expected exactly"},
		{name: "short allocation", alloc: types.GenesisAlloc{
			common.HexToAddress("0x0000000000000000000000000000000000000001"): {Balance: new(big.Int).Sub(KoreonGenesisSupplyWei(), big.NewInt(1))},
		}, wantErr: "expected exactly"},
		{name: "excess allocation", alloc: types.GenesisAlloc{
			common.HexToAddress("0x0000000000000000000000000000000000000001"): {Balance: new(big.Int).Add(KoreonGenesisSupplyWei(), big.NewInt(1))},
		}, wantErr: "exceeds fixed supply"},
		{name: "negative balance", alloc: types.GenesisAlloc{
			common.HexToAddress("0x0000000000000000000000000000000000000001"): {Balance: big.NewInt(-1)},
		}, wantErr: "negative native balance"},
		{name: "uint256 overflow", alloc: types.GenesisAlloc{
			common.HexToAddress("0x0000000000000000000000000000000000000001"): {Balance: new(big.Int).Lsh(big.NewInt(1), 256)},
		}, wantErr: "exceeds uint256"},
		{name: "nil balance counts as zero", alloc: types.GenesisAlloc{
			common.HexToAddress("0x0000000000000000000000000000000000000001"): {},
		}, wantErr: "expected exactly"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateKoreonGenesisSupply(tt.alloc)
			if tt.wantErr == "" {
				if err != nil { t.Fatalf("unexpected error: %v", err) }
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestKoreonGenesisSupplyWeiReturnsCopy(t *testing.T) {
	first := KoreonGenesisSupplyWei()
	first.SetInt64(1)
	if KoreonGenesisSupplyWei().Cmp(first) == 0 {
		t.Fatal("supply accessor exposed mutable package state")
	}
}
