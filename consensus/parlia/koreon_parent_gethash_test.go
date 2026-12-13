package parlia

import (
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"math/big"
)

func TestKoreonParentGetHashFnUsesExactParentAncestry(t *testing.T) {
	genesisHash := common.HexToHash("0x01")
	h8 := &types.Header{Number: big.NewInt(8), ParentHash: genesisHash}
	h9 := &types.Header{Number: big.NewInt(9), ParentHash: h8.Hash()}
	parent := &types.Header{Number: big.NewInt(10), ParentHash: h9.Hash()}
	lookup := func(hash common.Hash, number uint64) *types.Header {
		if number == 9 && hash == h9.Hash() { return h9 }
		if number == 8 && hash == h8.Hash() { return h8 }
		return nil
	}
	getHash := koreonParentGetHashFn(parent, lookup)
	if got := getHash(9); got != h9.Hash() { t.Fatalf("BLOCKHASH(9) = %s, want %s", got, h9.Hash()) }
	if got := getHash(8); got != h8.Hash() { t.Fatalf("BLOCKHASH(8) = %s, want %s", got, h8.Hash()) }
	if got := getHash(10); got != (common.Hash{}) { t.Fatalf("current block hash must be zero, got %s", got) }
	if got := getHash(11); got != (common.Hash{}) { t.Fatalf("future block hash must be zero, got %s", got) }
}

func TestKoreonParentGetHashFnFailsClosedWhenTargetHeaderIsMissing(t *testing.T) {
	parent := &types.Header{Number: big.NewInt(10), ParentHash: common.HexToHash("0x99")}
	getHash := koreonParentGetHashFn(parent, func(common.Hash, uint64) *types.Header {
		return nil
	})
	if got := getHash(9); got != (common.Hash{}) {
		t.Fatalf("missing target header returned nonzero hash %s", got)
	}
}

func TestKoreonParentGetHashFnFailsClosedOnBrokenAncestry(t *testing.T) {
	parent := &types.Header{Number: big.NewInt(10), ParentHash: common.HexToHash("0x99")}
	getHash := koreonParentGetHashFn(parent, func(common.Hash, uint64) *types.Header {
		return &types.Header{Number: big.NewInt(8)}
	})
	if got := getHash(8); got != (common.Hash{}) { t.Fatalf("broken ancestry returned nonzero hash %s", got) }
}

func TestKoreonParentGetHashFnEnforcesWindowAndInvalidInputs(t *testing.T) {
	parent := &types.Header{Number: big.NewInt(300), ParentHash: common.HexToHash("0x01")}
	getHash := koreonParentGetHashFn(parent, func(common.Hash, uint64) *types.Header { return nil })
	if got := getHash(43); got != (common.Hash{}) { t.Fatalf("hash outside 256-block window must be zero, got %s", got) }
	if got := koreonParentGetHashFn(nil, nil)(1); got != (common.Hash{}) { t.Fatalf("nil parent must return zero, got %s", got) }
}
