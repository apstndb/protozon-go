# protozon-go

## Overview

Go package that converts `proto.Message` to the ZON (Zero Overhead Notation) format without an intermediate JSON representation.

## Architecture

```
proto.Message
    |
    v
protoreflect (direct traversal)
    |
    v
map[string]any / []any (plain Go values)
    |
    v
zon.Encode (ZON-specific formatting)
    |
    v
ZON text
```

Decode (reverse of the last stage for compact ZON):

```
ZON text
    |
    v
zon.Decode → map[string]any / []any / scalars
    |
    v
protoreflect (populate fields)
    |
    v
proto.Message
```

`google.protobuf.Any` in ZON must use the `{type_url, value}` object form (base64 `value`); the embedded-only encoding produced by `Marshal` for known inner types cannot be unmarshaled back into `Any` without extra type information.

## Directory Layout

```
.
├── go.mod                    # Module: github.com/apstndb/protozon-go
├── zon/                      # Low-level ZON encoder and decoder
│   ├── zon.go                # Core encoding logic
│   ├── decode.go             # Decode / Unmarshal (compact ZON → Go values)
│   ├── zon_test.go           # Encoder tests
│   └── decode_test.go        # Decoder and round-trip tests
├── protozon/                 # Protobuf ↔ ZON
│   ├── protozon.go           # Marshal, MarshalOptions, WKT support
│   ├── unmarshal.go          # Unmarshal, UnmarshalOptions
│   ├── protozon_test.go      # Marshal tests
│   └── unmarshal_test.go     # Unmarshal round-trip tests
├── testdata/                 # Protobuf test fixtures
│   └── example.proto         # Shared test protos
└── README.md                 # Public-facing documentation
```

## Key Design Decisions

### ZON Key Grammar Compliance

The ZON spec allows a broad range of unquoted keys (`[a-zA-Z0-9_\-\.]+`).
Protobbuf sources that may contain arbitrary string keys (`structpb.Struct`,
`map<string, ...>`) **must be normalized** before passing to `zon.Encode`.
This normalization is the responsibility of the `protozon` package, not `zon`.

Key handling behavior (`validateKey` / `normalizeKey` in `protozon.go`):
- By default, invalid keys result in an error to avoid silent data collisions.
- When `MarshalOptions.NormalizeKeys` is true:
  - First character: letters, digits, `_` are preserved; everything else becomes `_`
  - Subsequent characters: letters, digits, `_`, `-` are preserved; everything else becomes `_`

### No JSON Intermediate

Like `protolean-go` and `protoon-go`, this package walks `protoreflect.Message` directly and builds
plain Go values (`string`, `int64`, `float64`, `bool`, `[]any`, `map[string]any`).

### Well-Known Types

All 17 `google.protobuf` WKTs are supported with ZON-appropriate representations:
- `Timestamp` → RFC 3339 string
- `Duration` → duration string
- `Struct`/`Value`/`ListValue` → nested maps/arrays (keys normalized)
- `FieldMask` → paths array
- `Any` → unmarshal + recurse, or base64 fallback
- Wrapper types → unwrapped scalar
- `Empty` → `{}`

### Per-Type Default Value Emission

`EmitDefaultValuesForTypes` and `EmitDefaultValuesForMessage` allow making specific
repeated row types tabular without adding noise to the entire protobuf tree.

## Build & Test

```bash
go test ./...
```

## Dependencies

- `google.golang.org/protobuf` (direct)
- Standard library only otherwise

## Release History

- **v0.1.1** — Bug fix: emit enums as symbolic names (ProtoJSON default mapping per [JSON mapping](https://protobuf.dev/programming-guides/json/)); `Unmarshal` accepts names and legacy numeric values.
- **v0.1.0** — Proof-of-concept release: `protozon.Marshal` / `Unmarshal`, `zon.Encode` / `Decode` (compact ZON), tabular/sparse arrays with delta/dictionary columns, colon-less nesting, WKT handling, and key normalization for `structpb.Struct` and `map<string, ...>` fields. See README for PoC status.

## Related Projects

- [protolean-go](https://github.com/apstndb/protolean-go) — Same architecture for LEAN format
- [protoon-go](https://github.com/apstndb/protoon-go) — Same architecture for TOON format
- [ZON spec](https://github.com/ZON-Format/ZON)
