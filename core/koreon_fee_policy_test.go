package core

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/params"
)

func TestFeeRoutingIsNetworkProfileSpecific(t *testing.T) {
	bsc := &params.ChainConfig{ChainID: big.NewInt(56), Parlia: &params.ParliaConfig{}}
	if !bsc.IsBNBNetwork() || !useBSCSystemAddressForFees(bsc) {
		t.Fatal("expected BNB Parlia profile to retain system-address fee routing")
	}
	koreon := &params.ChainConfig{ChainID: big.NewInt(999999), Parlia: &params.ParliaConfig{}, Koreon: true}
	if koreon.IsBNBNetwork() || useBSCSystemAddressForFees(koreon) {
		t.Fatal("Koreon must not route fees into the BNB system address")
	}
	ethereum := &params.ChainConfig{ChainID: big.NewInt(1)}
	if useBSCSystemAddressForFees(ethereum) {
		t.Fatal("Ethereum profile must not use the BNB system address")
	}
	if useBSCSystemAddressForFees(nil) {
		t.Fatal("nil chain config must fail closed")
	}
}

func TestBSCDataAvailabilityChecksAreNetworkSpecific(t *testing.T) {
	bnb := &params.ChainConfig{ChainID: big.NewInt(56), Parlia: &params.ParliaConfig{}}
	koreon := &params.ChainConfig{ChainID: big.NewInt(999999), Parlia: &params.ParliaConfig{}, Koreon: true}
	ethereum := &params.ChainConfig{ChainID: big.NewInt(1)}

	if !useBSCDataAvailabilityChecks(bnb) {
		t.Fatal("BNB network must retain its batch data-availability checks")
	}
	if useBSCDataAvailabilityChecks(koreon) {
		t.Fatal("Koreon must not inherit BNB batch data-availability checks")
	}
	if useBSCDataAvailabilityChecks(ethereum) || useBSCDataAvailabilityChecks(nil) {
		t.Fatal("non-BNB and nil configurations must not enable BNB data-availability checks")
	}
}
