package parlia

import (
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/holiman/uint256"
)

const koreonRegistryStaticCallGas uint64 = 2_000_000

var (
	errKoreonStaticCallContext = errors.New("invalid Koreon registry STATICCALL context")
	errKoreonStaticCallState   = errors.New("Koreon registry STATICCALL requires an isolated parent state")
	errKoreonStaticCallCode     = errors.New("Koreon registry has no code at the pinned parent state")
	errKoreonStaticCallCodeHash = errors.New("Koreon registry code hash does not match the genesis-pinned hash")
	errKoreonStaticCallFailed   = errors.New("Koreon registry STATICCALL failed")
)

// executeKoreonRegistryStaticCall runs one bounded, read-only registry query
// against a disposable copy of the exact parent StateDB. It deliberately takes
// the validated parent header and state view rather than resolving latest state.
func executeKoreonRegistryStaticCall(
	chain core.ChainContext,
	parent *types.Header,
	parentView KoreonParentStateView,
	budget *koreonRegistrySnapshotGasBudget,
	target common.Address,
	input []byte,
) ([]byte, error) {
	if chain == nil || chain.Config() == nil || parent == nil || parent.Number == nil || !parent.Number.IsUint64() ||
		parent.Difficulty == nil || target == (common.Address{}) || parentView == nil || budget == nil {
		return nil, errKoreonStaticCallContext
	}
	if parentView.ParentHash() != parent.Hash() ||
		parentView.ParentNumber() != parent.Number.Uint64() ||
		parentView.StateRoot() != parent.Root {
		return nil, errKoreonStaticCallContext
	}
	if err := parentView.Error(); err != nil {
		return nil, fmt.Errorf("%w: %v", errKoreonStaticCallState, err)
	}
	// The address and runtime code are consensus-critical. Check both against
	// the genesis-pinned Koreon profile at this exact parent state before EVM use.
	profile := chain.Config().KoreonConsensus
	if profile == nil || profile.ValidatorRegistryAddress == (common.Address{}) ||
		profile.ValidatorRegistryCodeHash == (common.Hash{}) ||
		!budget.matchesProfileLimit(profile.RegistrySnapshotGasLimit) ||
		target != profile.ValidatorRegistryAddress ||
		parentView.GetCodeHash(target) != profile.ValidatorRegistryCodeHash {
		return nil, errKoreonStaticCallCodeHash
	}

	// Only the concrete view created by openKoreonParentStateView can expose
	// the private StateDB, and only through a deep copy.
	view, ok := parentView.(*koreonParentStateView)
	if !ok || view.state == nil {
		return nil, errKoreonStaticCallState
	}
	copyState, ok := view.state.(interface{ Copy() *state.StateDB })
	if !ok {
		return nil, errKoreonStaticCallState
	}
	isolatedState := copyState.Copy()
	if isolatedState == nil {
		return nil, errKoreonStaticCallState
	}
	if err := isolatedState.Error(); err != nil {
		return nil, fmt.Errorf("%w: %v", errKoreonStaticCallState, err)
	}
	if len(isolatedState.GetCode(target)) == 0 {
		return nil, errKoreonStaticCallCode
	}

	// An explicit zero author avoids NewEVMBlockContext calling Parlia.Author,
	// which would recursively attempt to resolve the validator registry.
	zeroAuthor := common.Address{}
	blockContext := core.NewEVMBlockContext(parent, chain, &zeroAuthor)
	blockContext.GetHash = koreonParentGetHashFn(parent, chain.GetHeader)

	evm := vm.NewEVM(blockContext, isolatedState, chain.Config(), vm.Config{})
	evm.SetTxContext(vm.TxContext{
		Origin:   common.Address{},
		GasPrice: uint256.NewInt(0),
	})

	allowance, err := budget.allowance()
	if err != nil {
		return nil, err
	}
	output, remainingGas, err := evm.StaticCall(
		common.Address{},
		target,
		append([]byte(nil), input...),
		vm.NewGasBudget(allowance),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errKoreonStaticCallFailed, err)
	}
	if _, err := budget.charge(allowance, remainingGas); err != nil {
		return nil, err
	}
	if err := isolatedState.Error(); err != nil {
		return nil, fmt.Errorf("%w: %v", errKoreonStaticCallState, err)
	}
	if err := parentView.Error(); err != nil {
		return nil, fmt.Errorf("%w: %v", errKoreonStaticCallState, err)
	}
	return append([]byte(nil), output...), nil
}
