package parlia

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type fakeKoreonReadOnlyState struct {
	exists bool
	code   []byte
	codeHash common.Hash
	nonce  uint64
	slots  map[common.Hash]common.Hash
	err    error
}

func (s *fakeKoreonReadOnlyState) Exist(common.Address) bool { return s.exists }
func (s *fakeKoreonReadOnlyState) GetCode(common.Address) []byte { return s.code }
func (s *fakeKoreonReadOnlyState) GetCodeHash(common.Address) common.Hash { return s.codeHash }
func (s *fakeKoreonReadOnlyState) GetNonce(common.Address) uint64 { return s.nonce }
func (s *fakeKoreonReadOnlyState) GetState(_ common.Address, slot common.Hash) common.Hash {
	return s.slots[slot]
}
func (s *fakeKoreonReadOnlyState) Error() error { return s.err }

func TestKoreonParentStateViewBindsExactParentIdentity(t *testing.T) {
	parent := &types.Header{
		Number:  big.NewInt(42),
		Root:    common.HexToHash("0x123456"),
		ParentHash: common.HexToHash("0xabcd"),
	}
	state := &fakeKoreonReadOnlyState{slots: map[common.Hash]common.Hash{}}
	view := &koreonParentStateView{
		parentHash: parent.Hash(), parentNumber: parent.Number.Uint64(),
		stateRoot: parent.Root, state: state,
	}
	if view.ParentHash() != parent.Hash() || view.ParentNumber() != parent.Number.Uint64() || view.StateRoot() != parent.Root {
		t.Fatal("parent state view identity mismatch")
	}
}

func TestKoreonParentStateViewExposesOnlyReadOperations(t *testing.T) {
	address := common.HexToAddress("0x1234")
	slot := common.HexToHash("0x99")
	wantCode := []byte{1, 2, 3}
	wantValue := common.HexToHash("0x456")
	state := &fakeKoreonReadOnlyState{
		exists: true, code: wantCode, codeHash: common.HexToHash("0xdeadbeef"), nonce: 7,
		slots: map[common.Hash]common.Hash{slot: wantValue},
	}
	view := &koreonParentStateView{state: state}
	if !view.Exist(address) || view.GetNonce(address) != 7 || view.GetState(address, slot) != wantValue || view.GetCodeHash(address) != common.HexToHash("0xdeadbeef") {
		t.Fatal("read-only state query returned unexpected data")
	}
	code := view.GetCode(address)
	if string(code) != string(wantCode) {
		t.Fatalf("unexpected code: %x", code)
	}
	code[0] = 0xff
	if state.code[0] == 0xff {
		t.Fatal("returned code aliases underlying state")
	}
}

func TestOpenKoreonParentStateViewFailsClosed(t *testing.T) {
	if _, err := openKoreonParentStateView(nil, nil); !errors.Is(err, errKoreonParentHeaderMissing) {
		t.Fatalf("expected missing parent error, got %v", err)
	}
	parent := &types.Header{Number: big.NewInt(1)}
	if _, err := openKoreonParentStateView(struct{}{}, parent); !errors.Is(err, errKoreonParentStateUnavailable) {
		t.Fatalf("expected unavailable state provider error, got %v", err)
	}

	tooLarge := new(big.Int).Lsh(big.NewInt(1), 64)
	if _, err := openKoreonParentStateView(struct{}{}, &types.Header{Number: tooLarge}); !errors.Is(err, errKoreonParentHeaderMissing) {
		t.Fatalf("expected invalid parent number error, got %v", err)
	}
}

func TestKoreonParentStateViewPropagatesStateReadError(t *testing.T) {
	want := errors.New("trie read failed")
	view := &koreonParentStateView{state: &fakeKoreonReadOnlyState{err: want}}
	if !errors.Is(view.Error(), want) {
		t.Fatalf("expected state error, got %v", view.Error())
	}
}
