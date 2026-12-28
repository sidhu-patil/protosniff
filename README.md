# Protosniff

**Read and write any protobuf or gRPC message in Go, without a `.proto` file.**

[![Go Reference](https://pkg.go.dev/badge/github.com/sidhu-patil/protosniff.svg)](https://pkg.go.dev/github.com/sidhu-patil/protosniff)
![Dependencies](https://img.shields.io/badge/dependencies-0-brightgreen)
![Protobuf](https://img.shields.io/badge/protobuf-proto2%20%7C%20proto3-blue)

Give it raw bytes and get back a Go map. Change what you like, then turn it back into bytes.

```
0a05416c696365101e   →   map[1:Alice 2:30]   →   0a05416c696365101e
```

## Why Protosniff?

- **No schema needed.** Works on payloads you have never seen before.
- **Every protobuf type.** Integers, floats, strings, bytes, messages, maps, groups and packed fields.
- **Works with gRPC.** Handles message headers, gzip and streams.
- **Edit and re-encode.** Change one field and keep the values of the rest.
- **Built for untrusted data.** Malformed input returns an error, and nesting and decompression are limited.
- **Zero dependencies.** Only the Go standard library.

## Install

```bash
go get github.com/sidhu-patil/protosniff
```

Requires Go 1.26.3 or newer.

## Quick start

```go
package main

import (
	"encoding/hex"
	"fmt"
	"log"

	"github.com/sidhu-patil/protosniff"
)

func main() {
	raw, err := hex.DecodeString("00000000200a05416c696365101e1a150a11616c696365406578616d706c652e636f6d1001")
	if err != nil {
		log.Fatal(err)
	}

	message, err := protosniff.DecodeProto(raw)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(message)

	message["1"] = "Bob"

	encoded, err := protosniff.EncodeProto(message)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(encoded)
}
```

Output:

```
map[1:Alice 2:30 3:map[1:alice@example.com 2:1]]
000000001e0a03426f62101e1a150a11616c696365406578616d706c652e636f6d1001
```

The map keys are protobuf **field numbers**, because field names are never sent in the message. The gRPC header is optional when decoding.

## Guide

### Read a nested value

```go
email, err := protosniff.GetMapValue(message, "3", "1")
```

### Get exact types

Some types look the same in the raw bytes. For example, `true` and `1` are identical. If you know a field's type, add a hint:

```go
message, err := protosniff.DecodeProtoWithTypes(raw, protosniff.Types{
	"2":   protosniff.KindInt32,
	"3.2": protosniff.KindBool,
})
```

`"3.2"` means field 2 inside field 3. Hints also unpack packed lists, and a hint that doesn't fit the data returns an error.

### Build a message from scratch

```go
encoded, err := protosniff.EncodeProto(map[string]any{
	"1": "Alice",
	"2": int32(30),
	"3": protosniff.Double(1.75),
	"4": []any{"admin", "editor"},
	"5": protosniff.Packed{int32(1), int32(2), int32(3)},
	"6": map[string]any{"1": "alice@example.com", "2": true},
})
```

### Decode a gRPC stream

```go
messages, err := protosniff.DecodeGRPCStream(raw, nil)
```

Pass `Types` instead of `nil` to use hints.

## Functions

| Function | What it does |
| --- | --- |
| `DecodeProto` | Decodes a message, with or without a gRPC header |
| `DecodeProtoWithTypes` | Same, using your type hints |
| `DecodeGRPCStream` | Decodes several gRPC messages in a row |
| `DecodeProtoHelper` | Decodes raw protobuf bytes only |
| `EncodeProto` | Encodes to a **hex string** with a gRPC header |
| `EncodeProtoHelper` | Encodes to raw protobuf **bytes** without a header |
| `AddGRPCHeader`, `RemoveGRPCHeader` | Add or remove the 5-byte gRPC header |
| `GetMapValue` | Reads a nested value by field numbers |

## Supported types

| Protobuf | Go value | Hint | Without a hint |
| --- | --- | --- | --- |
| `int32`, `enum` | `int32` | `KindInt32`, `KindEnum` | `uint64` |
| `int64` | `int64` | `KindInt64` | `uint64` |
| `uint32` | `uint32` | `KindUint32` | `uint64` |
| `uint64` | `uint64` | `KindUint64` | `uint64` |
| `sint32`, `sint64` | `Sint32`, `Sint64` | `KindSint32`, `KindSint64` | `uint64` |
| `bool` | `bool` | `KindBool` | `uint64` |
| `fixed32`, `sfixed32` | `Fixed32`, `Sfixed32` | `KindFixed32`, `KindSfixed32` | `Fixed32` |
| `fixed64`, `sfixed64` | `Fixed64`, `Sfixed64` | `KindFixed64`, `KindSfixed64` | `Fixed64` |
| `float` | `Float` | `KindFloat` | `Fixed32` |
| `double` | `Double` | `KindDouble` | `Fixed64` |
| `string` | `string` | `KindString` | Detected |
| `bytes` | `[]byte` | `KindBytes` | Detected |
| message | `map[string]any` | `KindMessage` | Detected |
| group | `Group` | `KindMessage` | `Group` |
| repeated | `[]any` | Type of the items | `[]any` if it appears more than once |
| packed repeated | `Packed` | Type of the items | Usually `[]byte` |

A `map<k, v>` field is a repeated message with the key in field `1` and the value in field `2`.

Use `Double` for a protobuf `double`. A plain Go `float64` is treated as a whole number, because that is how JSON numbers arrive.

All protobuf versions share one wire format, so you never need to say which version a message uses.

## Good to know

- **Names are not recoverable.** Field names, enum names and default values are not in the message.
- **Detection is a best guess.** A very short message can look like text. Add a hint when you need certainty.
- **Fields are written in number order.** The output bytes can differ if the original used another order.
- **Only gzip compression is supported**, up to 64 MiB after decompression.

If you have the `.proto` file, the official [Go protobuf library](https://pkg.go.dev/google.golang.org/protobuf) is the better choice.

## Use cases

- Explore undocumented gRPC APIs you are allowed to test
- Inspect and debug live gRPC traffic
- Edit messages in a proxy or middleware
- Create test payloads without generating code

## Contributing

Issues and pull requests are welcome. For large changes, please open an issue first.

```bash
git clone https://github.com/sidhu-patil/protosniff
cd protosniff
go test ./...
```

## License

[MIT](LICENSE)
