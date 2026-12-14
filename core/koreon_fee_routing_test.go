package core

import (
	"testing"

	"github.com/ethereum/go-ethereum/params"
)

func TestKoreonFeesDoNotUseBNBSystemAddressAccumulator(t *testing.T) {
	if useBSCSystemAddressForFees(nil) {
		t.Fatal("nil chain config must not select BNB fee routing")
	}
	if useBSCSystemAddressForFees(&params.ChainConfig{Koreon: true, Parlia: &params.ParliaConfig{}}) {
		t.Fatal("Koreon must route collected priority fees through its normal coinbase path")
	}
	if !useBSCSystemAddressForFees(&params.ChainConfig{Parlia: &params.ParliaConfig{}}) {
		t.Fatal("upstream BSC Parlia fee routing must remain unchanged")
	}
}
