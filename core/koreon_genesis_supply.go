// Copyright 2026 Koreon Labs
//
// Koreon genesis supply validation. This helper is intentionally isolated
// until the Koreon chain profile is explicitly selected by genesis config.
package core

import (
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	koreonNativeSupply = new(big.Int).Mul(big.NewInt(21_000_000), new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil))
	koreonMaxUint256   = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
)

// ValidateKoreonGenesisSupply checks that the sum of native balances in a
// proposed Koreon genesis allocation is exactly 21 million KRN (18 decimals).
// Nil balances represent zero. This function does not inspect token storage,
// contract code, or balances created later by EVM execution.
func ValidateKoreonGenesisSupply(alloc types.GenesisAlloc) error {
	total := new(big.Int)
	for address, account := range alloc {
		if account.Balance == nil {
			continue
		}
		if account.Balance.Sign() < 0 {
			return fmt.Errorf("Koreon genesis: negative native balance at %s", address.Hex())
		}
		if account.Balance.Cmp(koreonMaxUint256) > 0 {
			return fmt.Errorf("Koreon genesis: native balance exceeds uint256 at %s", address.Hex())
		}
		total.Add(total, account.Balance)
		if total.Cmp(koreonNativeSupply) > 0 {
			return fmt.Errorf("Koreon genesis: native allocation exceeds fixed supply of %s wei", koreonNativeSupply)
		}
	}
	if total.Cmp(koreonNativeSupply) != 0 {
		return fmt.Errorf("Koreon genesis: native allocation is %s wei; expected exactly %s wei", total, koreonNativeSupply)
	}
	return nil
}

// KoreonGenesisSupplyWei returns a defensive copy of the fixed native supply.
func KoreonGenesisSupplyWei() *big.Int {
	return new(big.Int).Set(koreonNativeSupply)
}

// KoreonGenesisSupplyAddress is reserved for deterministic test fixtures only;
// production reserve addresses must be confirmed in the genesis specification.
var KoreonGenesisSupplyAddress = common.Address{}
