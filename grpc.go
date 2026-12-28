package protosniff

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	grpcHeaderSize      = 5
	grpcCompressedFlag  = 0x01
	grpcTrailerFlag     = 0x80
	maxDecompressedSize = 64 << 20
)

func AddGRPCHeader(protoBytes []byte) []byte {
	header := make([]byte, grpcHeaderSize, grpcHeaderSize+len(protoBytes))
	binary.BigEndian.PutUint32(header[1:], uint32(len(protoBytes)))
	return append(header, protoBytes...)
}

func RemoveGRPCHeader(protoBytes []byte) []byte {
	if hasGRPCHeader(protoBytes) && len(protoBytes) >= grpcHeaderSize {
		msgLen := binary.BigEndian.Uint32(protoBytes[1:grpcHeaderSize])
		if uint64(msgLen) == uint64(len(protoBytes)-grpcHeaderSize) {
			return protoBytes[grpcHeaderSize:]
		}
	}
	return protoBytes
}

func DecodeGRPCStream(content []byte, types Types) ([]map[string]any, error) {
	messages := []map[string]any{}
	for i := 0; len(content) > 0; i++ {
		flag, payload, rest, err := readFrame(content)
		if err != nil {
			return nil, fmt.Errorf("message %d: %w", i, err)
		}
		content = rest
		if flag&grpcTrailerFlag != 0 {
			continue
		}
		m, err := decodeMessage(payload, types)
		if err != nil {
			return nil, fmt.Errorf("message %d: %w", i, err)
		}
		messages = append(messages, m)
	}
	return messages, nil
}

func hasGRPCHeader(content []byte) bool {
	return len(content) > 0 && content[0] <= grpcCompressedFlag
}

func unframe(content []byte) ([]byte, error) {
	if !hasGRPCHeader(content) {
		return content, nil
	}
	_, payload, rest, err := readFrame(content)
	if err != nil {
		return nil, err
	}
	if len(rest) > 0 {
		return nil, errors.New("data after the first gRPC message, use DecodeGRPCStream")
	}
	return payload, nil
}

func readFrame(content []byte) (byte, []byte, []byte, error) {
	if len(content) < grpcHeaderSize {
		return 0, nil, nil, errors.New("truncated gRPC header")
	}
	flag := content[0]
	if flag&^(grpcCompressedFlag|grpcTrailerFlag) != 0 {
		return 0, nil, nil, fmt.Errorf("invalid gRPC flag 0x%02x", flag)
	}
	length := binary.BigEndian.Uint32(content[1:grpcHeaderSize])
	content = content[grpcHeaderSize:]
	if uint64(length) > uint64(len(content)) {
		return 0, nil, nil, fmt.Errorf("gRPC message length %d exceeds data", length)
	}
	payload, rest := content[:length], content[length:]
	if flag == grpcCompressedFlag {
		var err error
		if payload, err = gunzip(payload); err != nil {
			return 0, nil, nil, err
		}
	}
	return flag, payload, rest, nil
}

func gunzip(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("compressed gRPC message is not gzip: %w", err)
	}
	out, err := io.ReadAll(io.LimitReader(r, maxDecompressedSize+1))
	if err != nil {
		return nil, fmt.Errorf("decompressing gRPC message: %w", err)
	}
	if len(out) > maxDecompressedSize {
		return nil, fmt.Errorf("decompressed gRPC message exceeds %d bytes", maxDecompressedSize)
	}
	return out, nil
}
