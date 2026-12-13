package parlia

import (
	"errors"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/types"
)

var (
	errKoreonParentStateUnavailable = errors.New("koreon parent state is unavailable")
	errKoreonParentHeaderMissing    = errors.New("koreon parent header is missing")
)

// koreonStateAtProvider is implemented by the canonical blockchain state layer.
// StateAt must open the historical state identified by parent.Root, not current head.
type koreonStateAtProvider interface {
	StateAt(parent *types.Header) (*state.StateDB, error)
}

// koreonReadOnlyState deliberately exposes only state queries. The mutable
// StateDB remains private to koreonParentStateView.
type koreonReadOnlyState interface {
	Exist(address common.Address) bool
	GetCode(address common.Address) []byte
	GetCodeHash(address common.Address) common.Hash
	GetNonce(address common.Address) uint64
	GetState(address common.Address, slot common.Hash) common.Hash
	Error() error
}

// KoreonParentStateView exposes read-only state anchored to one exact parent.
// Implementations must not redirect reads to the current head or an external RPC.
type KoreonParentStateView interface {
	ParentHash() common.Hash
	ParentNumber() uint64
	StateRoot() common.Hash
	Exist(address common.Address) bool
	GetCode(address common.Address) []byte
	GetCodeHash(address common.Address) common.Hash
	GetNonce(address common.Address) uint64
	GetState(address common.Address, slot common.Hash) common.Hash
	Error() error
}

// koreonParentStateView binds read-only access to one exact parent identity.
type koreonParentStateView struct {
	parentHash   common.Hash
	parentNumber uint64
	stateRoot    common.Hash
	state        koreonReadOnlyState
}

func openKoreonParentStateView(provider interface{}, parent *types.Header) (*koreonParentStateView, error) {
	if parent == nil || parent.Number == nil || !parent.Number.IsUint64() {
		return nil, errKoreonParentHeaderMissing
	}
	stateProvider, ok := provider.(koreonStateAtProvider)
	if !ok || stateProvider == nil {
		return nil, errKoreonParentStateUnavailable
	}
	statedb, err := stateProvider.StateAt(parent)
	if err != nil {
		return nil, err
	}
	if statedb == nil {
		return nil, errKoreonParentStateUnavailable
	}
	return &koreonParentStateView{
		parentHash:   parent.Hash(),
		parentNumber: parent.Number.Uint64(),
		stateRoot:    parent.Root,
		state:        statedb,
	}, nil
}

func (v *koreonParentStateView) ParentHash() common.Hash {
	return v.parentHash
}

func (v *koreonParentStateView) ParentNumber() uint64 {
	return v.parentNumber
}

func (v *koreonParentStateView) StateRoot() common.Hash {
	return v.stateRoot
}

func (v *koreonParentStateView) Exist(address common.Address) bool {
	return v.state.Exist(address)
}

func (v *koreonParentStateView) GetCode(address common.Address) []byte {
	return append([]byte(nil), v.state.GetCode(address)...)
}

func (v *koreonParentStateView) GetCodeHash(address common.Address) common.Hash {
	return v.state.GetCodeHash(address)
}

func (v *koreonParentStateView) GetNonce(address common.Address) uint64 {
	return v.state.GetNonce(address)
}

func (v *koreonParentStateView) GetState(address common.Address, slot common.Hash) common.Hash {
	return v.state.GetState(address, slot)
}

func (v *koreonParentStateView) Error() error {
	return v.state.Error()
}


// koreonParentGetHashFn resolves BLOCKHASH relative to the exact parent header.
// It never consults CurrentHeader and rejects broken or mismatched ancestry.
// The EVM's 256-block BLOCKHASH window is enforced here.
func koreonParentGetHashFn(parent *types.Header, getHeader func(common.Hash, uint64) *types.Header) func(uint64) common.Hash {
	return func(number uint64) common.Hash {
		if parent == nil || parent.Number == nil || !parent.Number.IsUint64() || getHeader == nil {
			return common.Hash{}
		}
		parentNumber := parent.Number.Uint64()
		if number >= parentNumber || parentNumber-number > 256 {
			return common.Hash{}
		}
		cursor := parent
		for cursor.Number.Uint64() > number {
			wantNumber := cursor.Number.Uint64() - 1
			wantHash := cursor.ParentHash
			next := getHeader(wantHash, wantNumber)
			if next == nil || next.Number == nil || !next.Number.IsUint64() ||
				next.Number.Uint64() != wantNumber || next.Hash() != wantHash {
				return common.Hash{}
			}
			if wantNumber == number {
				return next.Hash()
			}
			cursor = next
		}
		return common.Hash{}
	}
}
