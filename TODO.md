# TODO

## ZON decoder (`zon.Decode` / `zon.Unmarshal`)

- [x] Design decoder structure (`Decoder` with options aligned to encoder modes where relevant)
- [x] Implement value parser (scalars: T/F/null, numbers, quoted and bare safe strings)
- [x] Implement inline object/array parser (nesting depth for `{}`, `[]`)
- [x] Implement table parser (dictionary lines, `@(N):` header, rows with comma splitting respecting quotes/brackets; delta and dictionary columns)
- [x] Implement top-level dispatch (object lines, blank-separated sections, root `[]` table vs `map` single-key table, single-line root)
- [x] Add round-trip tests: `Encode` → `Decode` → `Encode` (ZON string equality) in `zon/decode_test.go`
- [x] Add `protozon` smoke test: `Marshal` → `zon.Decode` for `Person` in `protozon_test.go`
- [ ] Run official decoder test vectors (Python/TypeScript/SPEC) when available; extend parser for any gaps found
- [ ] Decode **readable** layout (indented blocks, `- ` list lines) produced by `Encoder{Mode: ModeReadable}`
- [x] Optional: `protozon.Unmarshal` into `proto.Message` (see `unmarshal.go`; `google.protobuf.Any` without `type_url` / base64 `value` is rejected)
