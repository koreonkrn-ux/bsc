package parlia

import (
	"errors"

	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

var (
	errKoreonRegistryGasBudget = errors.New("invalid Koreon registry snapshot gas budget")
	errKoreonRegistryStateGas = errors.New("unexpected Koreon registry state-gas consumption")
)

// koreonRegistrySnapshotGasBudget is shared by every STATICCALL in one
// complete registry snapshot read. It is created from the active chain profile.
type koreonRegistrySnapshotGasBudget struct {
	limit     uint64
	remaining uint64
}

func newKoreonRegistrySnapshotGasBudget(config *params.KoreonConsensusConfig) (*koreonRegistrySnapshotGasBudget, error) {
	if config == nil || config.Validate() != nil || config.RegistrySnapshotGasLimit == 0 {
		return nil, errKoreonRegistryGasBudget
	}
	return &koreonRegistrySnapshotGasBudget{limit: config.RegistrySnapshotGasLimit, remaining: config.RegistrySnapshotGasLimit}, nil
}

func (b *koreonRegistrySnapshotGasBudget) allowance() (uint64, error) {
	if b == nil || b.remaining == 0 {
		return 0, errKoreonRegistryGasBudget
	}
	return min(koreonRegistryStaticCallGas, b.remaining), nil
}

// charge accounts the VM's returned remaining budget. State gas is deliberately
// unsupported for this path: NewGasBudget starts it at zero, so any nonzero
// return is rejected until a separately pinned state-gas policy exists.
func (b *koreonRegistrySnapshotGasBudget) charge(initial uint64, remaining vm.GasBudget) (uint64, error) {
	if b == nil || initial == 0 || initial > koreonRegistryStaticCallGas || initial > b.remaining {
		return 0, errKoreonRegistryGasBudget
	}
	if remaining.StateGas != 0 {
		return 0, errKoreonRegistryStateGas
	}
	if remaining.RegularGas > initial {
		return 0, errKoreonRegistryGasBudget
	}
	used := initial - remaining.RegularGas
	if used > b.remaining {
		return 0, errKoreonRegistryGasBudget
	}
	b.remaining -= used
	return used, nil
}

func (b *koreonRegistrySnapshotGasBudget) matchesProfileLimit(limit uint64) bool {
	return b != nil && limit != 0 && b.limit == limit
}

func (b *koreonRegistrySnapshotGasBudget) remainingGas() uint64 {
	if b == nil {
		return 0
	}
	return b.remaining
}
