package protosniff

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
)

func encodeTag(fieldNum int, wireType int) []byte {
	return binary.AppendUvarint(nil, uint64(fieldNum)<<3|uint64(wireType))
}

func EncodeProtoHelper(m map[string]any) ([]byte, error) {
	keys := make([]int, 0, len(m))
	for k := range m {
		n, err := parseFieldNumber(k)
		if err != nil {
			return nil, err
		}
		keys = append(keys, n)
	}
	sort.Ints(keys)

	var out []byte
	for _, fieldNum := range keys {
		encoded, err := encodeField(fieldNum, m[strconv.Itoa(fieldNum)])
		if err != nil {
			return nil, fmt.Errorf("field %d: %w", fieldNum, err)
		}
		out = append(out, encoded...)
	}
	return out, nil
}

func encodeField(fieldNum int, val any) ([]byte, error) {
	switch v := val.(type) {
	case nil:
		return lengthDelimited(fieldNum, nil), nil

	case string:
		return lengthDelimited(fieldNum, []byte(v)), nil

	case []byte:
		return lengthDelimited(fieldNum, v), nil

	case map[string]any:
		nested, err := EncodeProtoHelper(v)
		if err != nil {
			return nil, err
		}
		return lengthDelimited(fieldNum, nested), nil

	case Group:
		nested, err := EncodeProtoHelper(v)
		if err != nil {
			return nil, err
		}
		out := append(encodeTag(fieldNum, wireStartGroup), nested...)
		return append(out, encodeTag(fieldNum, wireEndGroup)...), nil

	case Packed:
		payload, err := encodePacked(v)
		if err != nil {
			return nil, err
		}
		return lengthDelimited(fieldNum, payload), nil

	case []any:
		var out []byte
		for i, elem := range v {
			b, err := encodeField(fieldNum, elem)
			if err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
			out = append(out, b...)
		}
		return out, nil

	default:
		wireType, payload, err := encodeScalar(val)
		if err != nil {
			return nil, err
		}
		return append(encodeTag(fieldNum, wireType), payload...), nil
	}
}

func encodePacked(values Packed) ([]byte, error) {
	var out []byte
	first := 0
	for i, elem := range values {
		wireType, payload, err := encodeScalar(elem)
		if err != nil {
			return nil, fmt.Errorf("packed [%d]: %w", i, err)
		}
		if i == 0 {
			first = wireType
		} else if wireType != first {
			return nil, fmt.Errorf("packed [%d]: %T does not match the other elements", i, elem)
		}
		out = append(out, payload...)
	}
	return out, nil
}

func encodeScalar(val any) (int, []byte, error) {
	varint := func(v uint64) (int, []byte, error) {
		return wireVarint, binary.AppendUvarint(nil, v), nil
	}
	fixed32 := func(v uint32) (int, []byte, error) {
		return wireFixed32, binary.LittleEndian.AppendUint32(nil, v), nil
	}
	fixed64 := func(v uint64) (int, []byte, error) {
		return wireFixed64, binary.LittleEndian.AppendUint64(nil, v), nil
	}

	switch v := val.(type) {
	case bool:
		if v {
			return varint(1)
		}
		return varint(0)
	case int:
		return varint(uint64(v))
	case int32:
		return varint(uint64(v))
	case int64:
		return varint(uint64(v))
	case uint:
		return varint(uint64(v))
	case uint32:
		return varint(uint64(v))
	case uint64:
		return varint(v)
	case Sint32:
		return varint(uint64(uint32(v)<<1 ^ uint32(v>>31)))
	case Sint64:
		return varint(uint64(v)<<1 ^ uint64(v>>63))
	case Fixed32:
		return fixed32(uint32(v))
	case Sfixed32:
		return fixed32(uint32(v))
	case Float:
		return fixed32(math.Float32bits(float32(v)))
	case float32:
		return fixed32(math.Float32bits(v))
	case Fixed64:
		return fixed64(uint64(v))
	case Sfixed64:
		return fixed64(uint64(v))
	case Double:
		return fixed64(math.Float64bits(float64(v)))
	case float64:
		if v != math.Trunc(v) || v < -(1<<63) || v >= 1<<64 {
			return 0, nil, errors.New("float64 is not a whole 64-bit number, use Double or Float")
		}
		if v < 0 {
			return varint(uint64(int64(v)))
		}
		return varint(uint64(v))
	default:
		return 0, nil, fmt.Errorf("unsupported type %T", val)
	}
}

func lengthDelimited(fieldNum int, payload []byte) []byte {
	out := encodeTag(fieldNum, wireBytes)
	out = binary.AppendUvarint(out, uint64(len(payload)))
	return append(out, payload...)
}
