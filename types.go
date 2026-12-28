package protosniff

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const (
	wireVarint     = 0
	wireFixed64    = 1
	wireBytes      = 2
	wireStartGroup = 3
	wireEndGroup   = 4
	wireFixed32    = 5

	maxFieldNumber = 1<<29 - 1
	maxDepth       = 100
)

type (
	Sint32   int32
	Sint64   int64
	Fixed32  uint32
	Fixed64  uint64
	Sfixed32 int32
	Sfixed64 int64
	Float    float32
	Double   float64
	Packed   []any
	Group    map[string]any
)

type Kind int

const (
	KindInt32 Kind = iota + 1
	KindInt64
	KindUint32
	KindUint64
	KindSint32
	KindSint64
	KindBool
	KindEnum
	KindFixed32
	KindFixed64
	KindSfixed32
	KindSfixed64
	KindFloat
	KindDouble
	KindString
	KindBytes
	KindMessage
)

var kindNames = map[Kind]string{
	KindInt32:    "int32",
	KindInt64:    "int64",
	KindUint32:   "uint32",
	KindUint64:   "uint64",
	KindSint32:   "sint32",
	KindSint64:   "sint64",
	KindBool:     "bool",
	KindEnum:     "enum",
	KindFixed32:  "fixed32",
	KindFixed64:  "fixed64",
	KindSfixed32: "sfixed32",
	KindSfixed64: "sfixed64",
	KindFloat:    "float",
	KindDouble:   "double",
	KindString:   "string",
	KindBytes:    "bytes",
	KindMessage:  "message",
}

func (k Kind) String() string {
	if name, ok := kindNames[k]; ok {
		return name
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

func (k Kind) wireType() int {
	switch k {
	case KindFixed32, KindSfixed32, KindFloat:
		return wireFixed32
	case KindFixed64, KindSfixed64, KindDouble:
		return wireFixed64
	case KindString, KindBytes, KindMessage:
		return wireBytes
	default:
		return wireVarint
	}
}

func (k Kind) convert(v uint64) any {
	switch k {
	case KindInt32, KindEnum:
		return int32(v)
	case KindInt64:
		return int64(v)
	case KindUint32:
		return uint32(v)
	case KindSint32:
		u := uint32(v)
		return Sint32(int32(u>>1) ^ -int32(u&1))
	case KindSint64:
		return Sint64(int64(v>>1) ^ -int64(v&1))
	case KindBool:
		return v != 0
	case KindFixed32:
		return Fixed32(v)
	case KindFixed64:
		return Fixed64(v)
	case KindSfixed32:
		return Sfixed32(v)
	case KindSfixed64:
		return Sfixed64(v)
	case KindFloat:
		return Float(math.Float32frombits(uint32(v)))
	case KindDouble:
		return Double(math.Float64frombits(v))
	default:
		return v
	}
}

type Types map[string]Kind

func (t Types) resolve() (Types, error) {
	resolved := make(Types, len(t))
	for path, kind := range t {
		if _, ok := kindNames[kind]; !ok {
			return nil, fmt.Errorf("type hint %q: unknown kind %d", path, int(kind))
		}
		for _, part := range strings.Split(path, ".") {
			if _, err := parseFieldNumber(part); err != nil {
				return nil, fmt.Errorf("type hint %q: %w", path, err)
			}
		}
		resolved[path] = kind
	}
	for path := range t {
		for i, c := range path {
			if c != '.' {
				continue
			}
			parent := path[:i]
			if kind, ok := resolved[parent]; ok && kind != KindMessage {
				return nil, fmt.Errorf("type hint %q: parent %q is %s, not message", path, parent, kind)
			}
			resolved[parent] = KindMessage
		}
	}
	return resolved, nil
}

func parseFieldNumber(key string) (int, error) {
	n, err := strconv.Atoi(key)
	if err != nil || strconv.Itoa(n) != key {
		return 0, fmt.Errorf("non-numeric field key %q", key)
	}
	if n < 1 || n > maxFieldNumber {
		return 0, fmt.Errorf("field number %d out of range", n)
	}
	return n, nil
}
