package protosniff

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"unicode"
	"unicode/utf8"
)

type decoder struct {
	types Types
}

func decodeVarint(data []byte, pos int) (uint64, int, error) {
	var result uint64
	for i := 0; i < binary.MaxVarintLen64; i++ {
		if pos >= len(data) {
			return 0, 0, fmt.Errorf("unexpected end of data at pos %d", pos)
		}
		b := data[pos]
		pos++
		if i == binary.MaxVarintLen64-1 && b > 1 {
			break
		}
		result |= uint64(b&0x7F) << (7 * i)
		if b&0x80 == 0 {
			return result, pos, nil
		}
	}
	return 0, 0, errors.New("varint too long")
}

func DecodeProtoHelper(data []byte) (map[string]any, error) {
	return decodeMessage(data, nil)
}

func decodeMessage(data []byte, types Types) (map[string]any, error) {
	resolved, err := types.resolve()
	if err != nil {
		return nil, err
	}
	d := decoder{types: resolved}
	m, _, err := d.fields(data, 0, "", 0, 0, false)
	return m, err
}

func (d decoder) fields(data []byte, pos int, prefix string, group uint64, depth int, strict bool) (map[string]any, int, error) {
	if depth > maxDepth {
		return nil, 0, fmt.Errorf("nesting exceeds %d levels", maxDepth)
	}
	result := map[string]any{}

	readVarint := func() (uint64, error) {
		v, next, err := decodeVarint(data, pos)
		if err != nil {
			return 0, err
		}
		if strict && next-pos > 1 && data[next-1] == 0 {
			return 0, fmt.Errorf("non-minimal varint at pos %d", pos)
		}
		pos = next
		return v, nil
	}

	for pos < len(data) {
		start := pos
		tag, err := readVarint()
		if err != nil {
			return nil, 0, fmt.Errorf("reading tag at pos %d: %w", start, err)
		}
		fieldNum := tag >> 3
		wireType := int(tag & 7)
		if fieldNum == 0 || fieldNum > maxFieldNumber {
			return nil, 0, fmt.Errorf("invalid field number %d", fieldNum)
		}
		if wireType == wireEndGroup {
			if fieldNum != group {
				return nil, 0, fmt.Errorf("field %d: unexpected end group", fieldNum)
			}
			return result, pos, nil
		}

		key := strconv.FormatUint(fieldNum, 10)
		path := prefix + key
		kind := d.types[path]
		if err := checkWireType(kind, wireType); err != nil {
			return nil, 0, fmt.Errorf("field %d: %w", fieldNum, err)
		}

		var value any
		switch wireType {
		case wireVarint:
			v, err := readVarint()
			if err != nil {
				return nil, 0, fmt.Errorf("field %d varint: %w", fieldNum, err)
			}
			value = kind.convert(v)

		case wireFixed64:
			if len(data)-pos < 8 {
				return nil, 0, fmt.Errorf("field %d: need 8 bytes for 64-bit", fieldNum)
			}
			if kind == 0 {
				kind = KindFixed64
			}
			value = kind.convert(binary.LittleEndian.Uint64(data[pos:]))
			pos += 8

		case wireFixed32:
			if len(data)-pos < 4 {
				return nil, 0, fmt.Errorf("field %d: need 4 bytes for 32-bit", fieldNum)
			}
			if kind == 0 {
				kind = KindFixed32
			}
			value = kind.convert(uint64(binary.LittleEndian.Uint32(data[pos:])))
			pos += 4

		case wireBytes:
			length, err := readVarint()
			if err != nil {
				return nil, 0, fmt.Errorf("field %d length: %w", fieldNum, err)
			}
			if length > uint64(len(data)-pos) {
				return nil, 0, fmt.Errorf("field %d: length %d exceeds data", fieldNum, length)
			}
			end := pos + int(length)
			value, err = d.lengthDelimited(data[pos:end], path, kind, depth, strict)
			if err != nil {
				return nil, 0, fmt.Errorf("field %d: %w", fieldNum, err)
			}
			pos = end

		case wireStartGroup:
			nested, next, err := d.fields(data, pos, path+".", fieldNum, depth+1, strict)
			if err != nil {
				return nil, 0, fmt.Errorf("field %d group: %w", fieldNum, err)
			}
			value = Group(nested)
			pos = next

		default:
			return nil, 0, fmt.Errorf("field %d: unknown wire type %d", fieldNum, wireType)
		}

		existing, exists := result[key]
		if !exists {
			result[key] = value
		} else if list, ok := existing.([]any); ok {
			result[key] = append(list, value)
		} else {
			result[key] = []any{existing, value}
		}
	}

	if group != 0 {
		return nil, 0, fmt.Errorf("missing end group for field %d", group)
	}
	return result, pos, nil
}

func checkWireType(kind Kind, wireType int) error {
	if kind == 0 || kind.wireType() == wireType || wireType == wireBytes {
		return nil
	}
	if kind == KindMessage && wireType == wireStartGroup {
		return nil
	}
	return fmt.Errorf("wire type %d does not match type hint %s", wireType, kind)
}

func (d decoder) lengthDelimited(raw []byte, path string, kind Kind, depth int, strict bool) (any, error) {
	switch kind {
	case 0:
		return d.guess(raw, path, depth), nil
	case KindString:
		return string(raw), nil
	case KindBytes:
		return append([]byte{}, raw...), nil
	case KindMessage:
		m, _, err := d.fields(raw, 0, path+".", 0, depth+1, strict)
		if err != nil {
			return nil, err
		}
		return m, nil
	default:
		return unpack(raw, kind)
	}
}

func unpack(raw []byte, kind Kind) (any, error) {
	values := Packed{}
	for pos := 0; pos < len(raw); {
		var v uint64
		switch kind.wireType() {
		case wireFixed32:
			if len(raw)-pos < 4 {
				return nil, fmt.Errorf("packed %s: truncated element", kind)
			}
			v = uint64(binary.LittleEndian.Uint32(raw[pos:]))
			pos += 4
		case wireFixed64:
			if len(raw)-pos < 8 {
				return nil, fmt.Errorf("packed %s: truncated element", kind)
			}
			v = binary.LittleEndian.Uint64(raw[pos:])
			pos += 8
		default:
			var err error
			v, pos, err = decodeVarint(raw, pos)
			if err != nil {
				return nil, fmt.Errorf("packed %s: %w", kind, err)
			}
		}
		values = append(values, kind.convert(v))
	}
	return values, nil
}

func (d decoder) guess(raw []byte, path string, depth int) any {
	if len(raw) == 0 {
		return ""
	}
	text := isText(raw)
	if text && raw[0] >= 0x20 {
		return string(raw)
	}
	if nested, _, err := d.fields(raw, 0, path+".", 0, depth+1, true); err == nil {
		return nested
	}
	if text {
		return string(raw)
	}
	return append([]byte{}, raw...)
}

func isText(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for _, r := range string(b) {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
			return false
		}
	}
	return true
}
