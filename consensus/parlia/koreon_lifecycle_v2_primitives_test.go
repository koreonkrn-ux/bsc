package parlia

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

const koreonLifecycleV2PrimitiveDomain = "KOREON-LIFECYCLE-REGISTRY-V2"

var errKoreonLifecycleV2PrimitiveEncoding = errors.New("invalid Koreon lifecycle V2 primitive encoding")

func koreonLifecycleV2AppendUint16(dst []byte, value uint16) []byte {
	var encoded [2]byte
	binary.BigEndian.PutUint16(encoded[:], value)
	return append(dst, encoded[:]...)
}

func koreonLifecycleV2AppendUint32(dst []byte, value uint32) []byte {
	var encoded [4]byte
	binary.BigEndian.PutUint32(encoded[:], value)
	return append(dst, encoded[:]...)
}

func koreonLifecycleV2AppendUint64(dst []byte, value uint64) []byte {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], value)
	return append(dst, encoded[:]...)
}

// uint256 is represented as exactly 32 big-endian bytes. Keeping the fixed
// width explicit avoids lossy conversion through a native machine integer.
func koreonLifecycleV2AppendUint256(dst []byte, value [32]byte) []byte {
	return append(dst, value[:]...)
}

func koreonLifecycleV2AppendDynamic(dst, value []byte, hardBound uint32) ([]byte, error) {
	if uint64(len(value)) > uint64(hardBound) || uint64(len(value)) > uint64(^uint32(0)) {
		return nil, errKoreonLifecycleV2PrimitiveEncoding
	}
	dst = koreonLifecycleV2AppendUint32(dst, uint32(len(value)))
	return append(dst, value...), nil
}

func koreonLifecycleV2DecodeBool(encoded []byte) (bool, error) {
	if len(encoded) != 1 || (encoded[0] != 0 && encoded[0] != 1) {
		return false, errKoreonLifecycleV2PrimitiveEncoding
	}
	return encoded[0] == 1, nil
}

func koreonLifecycleV2DecodeDynamic(encoded []byte, hardBound uint32) ([]byte, error) {
	if len(encoded) < 4 {
		return nil, errKoreonLifecycleV2PrimitiveEncoding
	}
	declared := binary.BigEndian.Uint32(encoded[:4])
	if declared > hardBound || uint64(declared) != uint64(len(encoded)-4) {
		return nil, errKoreonLifecycleV2PrimitiveEncoding
	}
	return append([]byte(nil), encoded[4:]...), nil
}

func koreonLifecycleV2DecodeArrayCount(encoded []byte, hardBound uint32) (uint32, error) {
	if len(encoded) != 4 {
		return 0, errKoreonLifecycleV2PrimitiveEncoding
	}
	count := binary.BigEndian.Uint32(encoded)
	if count > hardBound {
		return 0, errKoreonLifecycleV2PrimitiveEncoding
	}
	return count, nil
}

func TestKoreonLifecycleV2PrimitiveGoldenVectors(t *testing.T) {
	domain := append([]byte(koreonLifecycleV2PrimitiveDomain), 0)
	domain = koreonLifecycleV2AppendUint32(domain, 1)
	assertHex := func(name string, got []byte, want string) {
		t.Helper()
		expected, err := hex.DecodeString(want)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, expected) {
			t.Fatalf("%s bytes mismatch: got %x want %x", name, got, expected)
		}
	}

	assertHex("domain/schema", domain, "4b4f52454f4e2d4c4946454359434c452d52454749535452592d56320000000001")
	assertHex("uint16", koreonLifecycleV2AppendUint16(nil, 258), "0102")
	assertHex("uint32", koreonLifecycleV2AppendUint32(nil, 1), "00000001")
	assertHex("uint64", koreonLifecycleV2AppendUint64(nil, 1), "0000000000000001")

	address := make([]byte, 20)
	address[19] = 1
	assertHex("address", address, "0000000000000000000000000000000000000001")
	assertHex("bytes32", make([]byte, 32), "0000000000000000000000000000000000000000000000000000000000000000")
	assertHex("bool false", []byte{0}, "00")
	assertHex("bool true", []byte{1}, "01")

	empty, err := koreonLifecycleV2AppendDynamic(nil, nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	assertHex("empty dynamic bytes", empty, "00000000")
	dynamic, err := koreonLifecycleV2AppendDynamic(nil, []byte{1, 2, 3}, 3)
	if err != nil {
		t.Fatal(err)
	}
	assertHex("dynamic bytes", dynamic, "00000003010203")
	assertHex("array count", koreonLifecycleV2AppendUint32(nil, 2), "00000002")
}

func TestKoreonLifecycleV2Uint256BigEndianGoldenVectors(t *testing.T) {
	var zero [32]byte
	assertHex := func(name string, got []byte, want string) {
		t.Helper()
		expected, err := hex.DecodeString(want)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, expected) {
			t.Fatalf("%s bytes mismatch: got %x want %x", name, got, expected)
		}
	}
	assertHex("uint256 zero", koreonLifecycleV2AppendUint256(nil, zero), "0000000000000000000000000000000000000000000000000000000000000000")
	one := zero
	one[31] = 1
	assertHex("uint256 one", koreonLifecycleV2AppendUint256(nil, one), "0000000000000000000000000000000000000000000000000000000000000001")
	max := [32]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	assertHex("uint256 max", koreonLifecycleV2AppendUint256(nil, max), "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff")
}

func TestKoreonLifecycleV2PrimitiveRejectsMalformedInputs(t *testing.T) {
	for _, test := range []struct {
		name string
		data []byte
		want bool
	}{
		{name: "false", data: []byte{0}, want: false},
		{name: "true", data: []byte{1}, want: true},
		{name: "empty", data: nil},
		{name: "noncanonical", data: []byte{2}},
		{name: "wide", data: []byte{0, 1}},
	} {
		got, err := koreonLifecycleV2DecodeBool(test.data)
		if test.name == "false" || test.name == "true" {
			if err != nil || got != test.want {
				t.Fatalf("%s bool: got %v, err %v", test.name, got, err)
			}
		} else if err == nil {
			t.Fatalf("%s bool unexpectedly accepted", test.name)
		}
	}

	if _, err := koreonLifecycleV2DecodeDynamic([]byte{0, 0, 0}, 3); err == nil {
		t.Fatal("truncated dynamic length accepted")
	}
	if _, err := koreonLifecycleV2DecodeDynamic([]byte{0, 0, 0, 3, 1, 2}, 3); err == nil {
		t.Fatal("truncated dynamic payload accepted")
	}
	if _, err := koreonLifecycleV2DecodeDynamic([]byte{0, 0, 0, 4, 1, 2, 3, 4}, 3); err == nil {
		t.Fatal("over-bound dynamic payload accepted")
	}
	if got, err := koreonLifecycleV2DecodeDynamic([]byte{0, 0, 0, 3, 1, 2, 3}, 3); err != nil || !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Fatalf("valid dynamic payload rejected: %x, %v", got, err)
	}

	if count, err := koreonLifecycleV2DecodeArrayCount([]byte{0, 0, 0, 2}, 2); err != nil || count != 2 {
		t.Fatalf("valid array count rejected: %d, %v", count, err)
	}
	if _, err := koreonLifecycleV2DecodeArrayCount([]byte{0, 0, 0, 3}, 2); err == nil {
		t.Fatal("over-bound array count accepted")
	}
	if _, err := koreonLifecycleV2DecodeArrayCount([]byte{0, 0, 2}, 2); err == nil {
		t.Fatal("truncated array count accepted")
	}
	if _, err := koreonLifecycleV2AppendDynamic(nil, []byte{1, 2, 3, 4}, 3); err == nil {
		t.Fatal("over-bound dynamic encoder input accepted")
	}
}

func TestKoreonLifecycleV2EthereumKeccak256EmptyKnownAnswer(t *testing.T) {
	const expected = "c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470"
	if got := crypto.Keccak256Hash(nil).Hex()[2:]; got != expected {
		t.Fatalf("Keccak-256 empty digest mismatch: got %s want %s", got, expected)
	}
}


func TestKoreonLifecycleV2ProposedHeaderFieldOrderVector(t *testing.T) {
    encoded := append([]byte(koreonLifecycleV2PrimitiveDomain), 0)
    encoded = koreonLifecycleV2AppendUint32(encoded, 1)
    encoded = koreonLifecycleV2AppendUint32(encoded, 0x01020304)
    encoded = append(encoded, bytes.Repeat([]byte{0x11}, 32)...)
    encoded = append(encoded, bytes.Repeat([]byte{0x22}, 32)...)
    encoded = append(encoded, bytes.Repeat([]byte{0x33}, 32)...)
    encoded = koreonLifecycleV2AppendUint64(encoded, 0x0102030405060708)
    encoded = append(encoded, bytes.Repeat([]byte{0x44}, 32)...)
    encoded = append(encoded, bytes.Repeat([]byte{0x55}, 32)...)
    encoded = koreonLifecycleV2AppendUint64(encoded, 0x1112131415161718)
    encoded = koreonLifecycleV2AppendUint32(encoded, 2)
    encoded = koreonLifecycleV2AppendUint16(encoded, 0x0304)
    encoded = koreonLifecycleV2AppendUint16(encoded, 0x0506)
    encoded = koreonLifecycleV2AppendUint16(encoded, 0x0708)
    encoded = koreonLifecycleV2AppendUint32(encoded, 0x090a0b0c)

    const expected = "4b4f52454f4e2d4c4946454359434c452d52454749535452592d563200000000010102030411111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222222223333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333333301020304050607084444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444444455555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555555111213141516171800000002030405060708090a0b0c"
    want, err := hex.DecodeString(expected)
    if err != nil {
        t.Fatal(err)
    }
    if !bytes.Equal(encoded, want) {
        t.Fatalf("proposed header bytes mismatch:\\ngot  %x\\nwant %x", encoded, want)
    }
}
