# protozon-go

**ProtoJSON for [ZON](https://zonformat.org/)** — a Go package that converts protocol buffer messages to the ZON format.

> **proto + zon = protozon**

ZON (Zero Overhead Notation) is a token-efficient serialization format designed for LLM workflows. It achieves 35–50% token reduction vs JSON through tabular encoding, single-character primitives (`T`/`F`), and colon-less nested structures.

This package is modeled after [ProtoJSON](https://protobuf.dev/programming-guides/json/), the canonical JSON mapping for Protocol Buffers. Just as ProtoJSON defines how `proto.Message` values are serialized as JSON, `protozon` defines how they are serialized as ZON.

## Features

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

## How it works

1. `protozon` walks the `proto.Message` using `protoreflect.Message.Range`.
2. Each field value is mapped to plain Go values (`string`, `int64`, `float64`, `bool`, `[]any`, `map[string]any`).
3. The resulting structure is passed to `zon.Encode`, which applies ZON-specific optimizations such as tabular arrays, colon-less nesting, and sparse encoding.

## License

MIT
