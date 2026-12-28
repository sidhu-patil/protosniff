package protosniff

import (
	"encoding/hex"
	"fmt"
)

func DecodeProto(content []byte) (map[string]any, error) {
	return DecodeProtoWithTypes(content, nil)
}

func DecodeProtoWithTypes(content []byte, types Types) (map[string]any, error) {
	payload, err := unframe(content)
	if err != nil {
		return map[string]any{}, err
	}
	m, err := decodeMessage(payload, types)
	if err != nil {
		return map[string]any{}, err
	}
	return m, nil
}

func EncodeProto(m map[string]any) (string, error) {
	protoBytes, err := EncodeProtoHelper(m)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(AddGRPCHeader(protoBytes)), nil
}

func GetMapValue(m map[string]any, keys ...string) (any, error) {
	var cur any = m

	for _, key := range keys {
		var obj map[string]any
		switch v := cur.(type) {
		case map[string]any:
			obj = v
		case Group:
			obj = v
		default:
			return nil, fmt.Errorf("'%s': not a map", key)
		}

		val, exists := obj[key]
		if !exists {
			return nil, fmt.Errorf("key '%s' not found", key)
		}

		cur = val
	}

	return cur, nil
}
