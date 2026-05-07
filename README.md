# protozon-go

**ProtoJSON for [ZON](https://zonformat.org/)** — a Go package that converts protocol buffer messages to the ZON format.

> **proto + zon = protozon**

**Proof of concept (PoC):** This repository is experimental. The public API, ZON mapping details, and decoder coverage may change without treating every adjustment as a breaking semver event until the design is validated more broadly.

ZON (Zero Overhead Notation) is a token-efficient serialization format designed for LLM workflows. It achieves 35–50% token reduction vs JSON through tabular encoding, single-character primitives (`T`/`F`), and colon-less nested structures.

This package is modeled after [ProtoJSON](https://protobuf.dev/programming-guides/json/), the canonical JSON mapping for Protocol Buffers. Just as ProtoJSON defines how `proto.Message` values are serialized as JSON, `protozon` defines how they are serialized as ZON.

The underlying `zon` package implements **decoding** of compact ZON (`zon.Decode` / `zon.Unmarshal`) into generic Go values. **`protozon.Unmarshal`** fills a `proto.Message` from ZON using the same field naming and WKT conventions as `Marshal` (full replace: the message is reset first). Readable-mode ZON is not supported yet; see `TODO.md`.

## Features

- **ZON decode** (low-level): The `zon` package provides `Decode` / `Unmarshal` to parse ZON text into `map[string]any`, `[]any`, and JSON-compatible scalars. This matches the default compact output of `zon.Encode` (including tabular arrays with delta and dictionary columns). Readable-mode and full cross-language test-vector parity are not covered yet; see `TODO.md`.
- **Protobuf Unmarshal**: `protozon.Unmarshal` / `UnmarshalOptions` populate a `proto.Message` from compact ZON (including WKTs and tabular repeated messages).
- **Direct conversion**: Uses `google.golang.org/protobuf/reflect/protoreflect` to inspect proto messages and build ZON data structures directly.
- **Tabular optimization**: Repeated proto messages with uniform schemas are automatically encoded in ZON's compact tabular form (`key:@(N):field1,field2` with comma-delimited rows).
- **Sparse table support**: Mixed-schema arrays use ZON's optional column syntax to keep shared keys in columns while appending extra keys inline.
- **Well-known types**: Supports all 17 `google.protobuf` well-known types (Timestamp, Duration, Struct, Value, ListValue, FieldMask, Any, wrapper types, Empty).
- **Per-type default emission**: Make specific repeated row types tabular without adding noise to the entire protobuf tree.

## Installation

```bash
go get github.com/apstndb/protozon-go
```

## Usage

```go
package main

import (
    "fmt"
    "log"

    "github.com/apstndb/protozon-go/protozon"
)

func main() {
    p := &Person{Name: "Alice", Age: 30, Active: true}

    zon, err := protozon.Marshal(p)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(zon)
    // Output:
    // active:T
    // age:30
    // name:Alice
}
```

### Tabular arrays

Repeated messages with uniform schemas become tabular:

```go
company := &Company{
    Employees: []*Person{
        {Name: "Alice", Age: 30, Active: true},
        {Name: "Bob", Age: 25, Active: false},
    },
}

zon, _ := protozon.Marshal(company)
// employees:@(2):active,age,name
// T,30,Alice
// F,25,Bob
```

### Options

```go
// Emit default values for specific types (enables tabular form)
protozon.MarshalOptions{
    EmitDefaultValuesForTypes: []protoreflect.FullName{"myapp.Person"},
}.Marshal(msg)
```

### Unmarshal (ZON → protobuf)

```go
var p Person
if err := protozon.Unmarshal([]byte(zon), &p); err != nil {
    log.Fatal(err)
}
```

`UnmarshalOptions.DiscardUnknown` (default `true`) skips keys that are not protobuf fields, including `__zon_version__` from versioned ZON. Set it to `false` to reject unknown keys.

## How it works

1. `protozon` walks the `proto.Message` using `protoreflect.Message.Range`.
2. Each field value is mapped to plain Go values (`string`, `int64`, `float64`, `bool`, `[]any`, `map[string]any`).
3. The resulting structure is passed to `zon.Encode`, which applies ZON-specific optimizations such as tabular arrays, colon-less nesting, and sparse encoding.

`Unmarshal` uses `zon.Decode` and then assigns into the message by field name (`protoreflect.Name`), mirroring `Marshal`.

## License

MIT
