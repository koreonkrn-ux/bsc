package parlia

import (
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

func registryGasTestConfig(limit uint64) *params.KoreonConsensusConfig {
	return &params.KoreonConsensusConfig{
		GenesisBlock: 0,
		EpochLength: 100,
		BlockIntervalMillis: 1000,
		TurnLength: 1,
		SnapshotVersion: 1,
		ValidatorSetActivationOffset: 0,
		ValidatorRegistryAddress: common.HexToAddress("0x1000000000000000000000000000000000000001"),
		ValidatorRegistryCodeHash: common.HexToHash("0x1234"),
		RegistrySnapshotGasLimit: limit,
	}
}

func TestKoreonRegistrySnapshotGasBudgetChargesActualUsage(t *testing.T) {
	budget, err := newKoreonRegistrySnapshotGasBudget(registryGasTestConfig(3_000_000))
	if err != nil {
		t.Fatal(err)
	}
	allowance, err := budget.allowance()
	if err != nil || allowance != koreonRegistryStaticCallGas {
		t.Fatalf("first call allowance = %d, err = %v", allowance, err)
	}
	used, err := budget.charge(allowance, vm.GasBudget{RegularGas: 1_250_000})
	if err != nil || used != 750_000 {
		t.Fatalf("first call charge = %d, err = %v", used, err)
	}
	if got := budget.remainingGas(); got != 2_250_000 {
		t.Fatalf("remaining aggregate gas = %d, want 2250000", got)
	}
	allowance, err = budget.allowance()
	if err != nil || allowance != koreonRegistryStaticCallGas {
		t.Fatalf("second call allowance = %d, err = %v", allowance, err)
	}
	used, err = budget.charge(allowance, vm.GasBudget{RegularGas: 1_900_000})
	if err != nil || used != 100_000 {
		t.Fatalf("second call charge = %d, err = %v", used, err)
	}
	if got := budget.remainingGas(); got != 2_150_000 {
		t.Fatalf("remaining aggregate gas = %d, want 2150000", got)
	}
}

func TestKoreonRegistrySnapshotGasBudgetCapsLastCallToRemaining(t *testing.T) {
	budget, err := newKoreonRegistrySnapshotGasBudget(registryGasTestConfig(2_100_000))
	if err != nil {
		t.Fatal(err)
	}
	used, err := budget.charge(koreonRegistryStaticCallGas, vm.GasBudget{RegularGas: 100_000})
	if err != nil || used != 1_900_000 {
		t.Fatalf("charge = %d, err = %v", used, err)
	}
	allowance, err := budget.allowance()
	if err != nil || allowance != 200_000 {
		t.Fatalf("last call allowance = %d, err = %v, want 200000", allowance, err)
	}
}

func TestKoreonRegistrySnapshotGasBudgetRejectsExhaustionAndInvalidAccounting(t *testing.T) {
	budget, err := newKoreonRegistrySnapshotGasBudget(registryGasTestConfig(100))
	if err != nil {
		t.Fatal(err)
	}
	if allowance, err := budget.allowance(); err != nil || allowance != 100 {
		t.Fatalf("allowance = %d, err = %v", allowance, err)
	}
	if _, err := budget.charge(100, vm.GasBudget{RegularGas: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := budget.allowance(); !errors.Is(err, errKoreonRegistryGasBudget) {
		t.Fatalf("expected exhausted budget rejection, got %v", err)
	}

	for name, remaining := range map[string]vm.GasBudget{
		"regular gas increased": {RegularGas: 101},
		"state gas consumed": {RegularGas: 99, StateGas: 1},
	} {
		t.Run(name, func(t *testing.T) {
			fresh, err := newKoreonRegistrySnapshotGasBudget(registryGasTestConfig(100))
			if err != nil {
				t.Fatal(err)
			}
			_, err = fresh.charge(100, remaining)
			if err == nil {
				t.Fatal("expected invalid gas accounting to fail closed")
			}
		})
	}
}

func TestKoreonRegistrySnapshotGasBudgetRejectsInvalidProfile(t *testing.T) {
	if _, err := newKoreonRegistrySnapshotGasBudget(nil); !errors.Is(err, errKoreonRegistryGasBudget) {
		t.Fatalf("expected nil profile rejection, got %v", err)
	}
	if _, err := newKoreonRegistrySnapshotGasBudget(registryGasTestConfig(0)); !errors.Is(err, errKoreonRegistryGasBudget) {
		t.Fatalf("expected zero limit rejection, got %v", err)
	}
}
