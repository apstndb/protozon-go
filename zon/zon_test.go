package zon

import (
	"strings"
	"testing"
)

func TestEncodeScalar(t *testing.T) {
	tests := []struct {
		name  string
		input any
		want  string
	}{
		{"null", nil, "null"},
		{"true", true, "T"},
		{"false", false, "F"},
		{"int", 42, "42"},
		{"float", 3.14, "3.14"},
		{"string", "hello", "hello"},
		{"empty string", "", `""`},
		{"keyword T", "T", `"T"`},
		{"keyword null", "null", `"null"`},
		{"number string", "123", `"123"`},
		{"with comma", "a,b", `"a,b"`},
		{"with quote", `a"b`, `"a\"b"`},
		{"with space", "a b", `"a b"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Encode(tt.input)
			if err != nil {
				t.Fatalf("Encode failed: %v", err)
			}
			if got != tt.want {
				t.Errorf("Encode(%v) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestEncodeObject(t *testing.T) {
	input := map[string]any{
		"name": "Alice",
		"age":  30,
		"active": true,
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	// Keys are sorted alphabetically
	wantLines := []string{
		"active:T",
		"age:30",
		"name:Alice",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(object) = %q, want %q", got, want)
	}
}

func TestEncodeNestedObject(t *testing.T) {
	input := map[string]any{
		"user": map[string]any{
			"name": "Alice",
			"age":  30,
		},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	// colon-less for nested objects
	want := "user{age:30,name:Alice}"
	if got != want {
		t.Errorf("Encode(nested) = %q, want %q", got, want)
	}
}

func TestEncodeArray(t *testing.T) {
	input := map[string]any{
		"tags": []any{"go", "proto"},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	want := "tags[go,proto]"
	if got != want {
		t.Errorf("Encode(array) = %q, want %q", got, want)
	}
}

func TestEncodeTable(t *testing.T) {
	input := map[string]any{
		"users": []any{
			map[string]any{"id": 1, "name": "Alice", "active": true},
			map[string]any{"id": 2, "name": "Bob", "active": false},
		},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	wantLines := []string{
		"users:@(2):active,id,name",
		"T,1,Alice",
		"F,2,Bob",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(table) = %q, want %q", got, want)
	}
}

func TestEncodeRootTable(t *testing.T) {
	input := []any{
		map[string]any{"id": 1, "name": "Alice"},
		map[string]any{"id": 2, "name": "Bob"},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	wantLines := []string{
		"@(2):id,name",
		"1,Alice",
		"2,Bob",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(root table) = %q, want %q", got, want)
	}
}

func TestEncodeMixed(t *testing.T) {
	input := map[string]any{
		"version": "1.0",
		"users": []any{
			map[string]any{"id": 1, "name": "Alice"},
		},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	wantLines := []string{
		"version:\"1.0\"",
		"",
		"users:@(1):id,name",
		"1,Alice",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(mixed) = %q, want %q", got, want)
	}
}

func TestEncodeSparseTable(t *testing.T) {
	input := map[string]any{
		"users": []any{
			map[string]any{"id": 1, "name": "Alice"},
			map[string]any{"id": 2, "name": "Bob", "role": "admin"},
		},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	// id and name are present in 100% of rows, role in 50%
	wantLines := []string{
		"users:@(2):id,name",
		"1,Alice",
		"2,Bob,role:admin",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(sparse) = %q, want %q", got, want)
	}
}

func TestEncodeQuotedKeys(t *testing.T) {
	input := map[string]any{
		"email address": "alice@example.com",
		"foo,bar":       1,
	}

	// Without AllowQuotedKeys: should error
	_, err := Encode(input)
	if err == nil {
		t.Fatalf("expected error for invalid key without AllowQuotedKeys")
	}

	// With AllowQuotedKeys: should succeed
	enc := &Encoder{AllowQuotedKeys: true}
	got, err := enc.Encode(input)
	if err != nil {
		t.Fatalf("Encode with AllowQuotedKeys failed: %v", err)
	}
	wantLines := []string{
		`"email address":"alice@example.com"`,
		`"foo,bar":1`,
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(quoted keys) = %q, want %q", got, want)
	}
}

func TestEncodeQuotedKeysNested(t *testing.T) {
	input := map[string]any{
		"top level": map[string]any{
			"nested key": "value",
		},
	}
	enc := &Encoder{AllowQuotedKeys: true}
	got, err := enc.Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	want := `"top level"{"nested key":value}`
	if got != want {
		t.Errorf("Encode(quoted nested) = %q, want %q", got, want)
	}
}

func TestEncodeQuotedKeysTableFallback(t *testing.T) {
	// Array with quoted keys cannot be a table, falls back to inline array
	input := map[string]any{
		"items": []any{
			map[string]any{"id": 1, "name": "Alice"},
			map[string]any{"id": 2, "name": "Bob", "bad key": "x"},
		},
	}
	enc := &Encoder{AllowQuotedKeys: true}
	got, err := enc.Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	// Falls back to inline array because "bad key" is not table-safe
	want := `items[{id:1,name:Alice},{"bad key":x,id:2,name:Bob}]`
	if got != want {
		t.Errorf("Encode(table fallback) = %q, want %q", got, want)
	}
}

func TestEncodeFlattenTable(t *testing.T) {
	// Nested object within table rows should be flattened
	input := []any{
		map[string]any{"id": 1, "metadata": map[string]any{"tags": []any{"a", "b"}, "count": 5}},
		map[string]any{"id": 2, "metadata": map[string]any{"tags": []any{"c"}, "count": 3}},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	wantLines := []string{
		"@(2):id,metadata.count,metadata.tags",
		"1,5,[a,b]",
		"2,3,[c]",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(flatten table) = %q, want %q", got, want)
	}
}

func TestEncodeFlattenMaxDepth(t *testing.T) {
	// Object at depth 5 (e) is NOT flattened further; kept as a single value
	input := []any{
		map[string]any{
			"id": 1,
			"deep": map[string]any{
				"a": map[string]any{
					"b": map[string]any{
						"c": map[string]any{
							"d": map[string]any{
								"e": map[string]any{
									"x": 1, "y": 2, "z": 3,
								},
							},
						},
					},
				},
			},
		},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	// depth 5 object e is kept as a single column value
	wantLines := []string{
		"@(1):deep.a.b.c.d.e,id",
		"{x:1,y:2,z:3},1",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(depth5 flatten) = %q, want %q", got, want)
	}
}

func TestEncodeFlattenExceedsMaxDepth(t *testing.T) {
	// Object at depth 6 (f) exceeds FlattenMaxDepth=5, kept inline
	input := []any{
		map[string]any{
			"id": 1,
			"deep": map[string]any{
				"a": map[string]any{
					"b": map[string]any{
						"c": map[string]any{
							"d": map[string]any{
								"e": map[string]any{
									"f": map[string]any{
										"x": 1, "y": 2, "z": 3,
									},
								},
							},
						},
					},
				},
			},
		},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	// depth 6: f is kept inline inside the e cell
	wantLines := []string{
		"@(1):deep.a.b.c.d.e,id",
		`{f{x:1,y:2,z:3}},1`,
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(depth6 inline) = %q, want %q", got, want)
	}
}

func TestEncodeDeltaEncoding(t *testing.T) {
	// Sequential integer column should use delta encoding
	input := []any{
		map[string]any{"id": 1, "name": "Alice"},
		map[string]any{"id": 2, "name": "Bob"},
		map[string]any{"id": 3, "name": "Carol"},
		map[string]any{"id": 4, "name": "David"},
		map[string]any{"id": 5, "name": "Eve"},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	wantLines := []string{
		"@(5):id:delta,name",
		"1,Alice",
		"+1,Bob",
		"+1,Carol",
		"+1,David",
		"+1,Eve",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(delta) = %q, want %q", got, want)
	}
}

func TestEncodeDictionaryCompression(t *testing.T) {
	// Repeated string column should use dictionary compression
	input := []any{
		map[string]any{"id": 1, "name": "Alice", "status": "active"},
		map[string]any{"id": 2, "name": "Bob", "status": "inactive"},
		map[string]any{"id": 3, "name": "Carol", "status": "active"},
		map[string]any{"id": 4, "name": "David", "status": "pending"},
		map[string]any{"id": 5, "name": "Eve", "status": "active"},
		map[string]any{"id": 6, "name": "Frank", "status": "inactive"},
		map[string]any{"id": 7, "name": "Grace", "status": "active"},
		map[string]any{"id": 8, "name": "Henry", "status": "pending"},
		map[string]any{"id": 9, "name": "Ivy", "status": "active"},
		map[string]any{"id": 10, "name": "Jack", "status": "inactive"},
	}
	got, err := Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	// Dictionary definition should appear before table header
	// Values should be replaced with indices
	if !strings.Contains(got, "status[3]:") {
		t.Errorf("expected dictionary definition, got %q", got)
	}
	if !strings.Contains(got, "@(10):") {
		t.Errorf("expected table header, got %q", got)
	}
	t.Logf("Dictionary compressed:\n%s", got)
}

func TestEncodeLLMOptimizedMode(t *testing.T) {
	input := map[string]any{
		"active": true,
		"name":   "Alice",
	}
	enc := &Encoder{Mode: ModeLLMOptimized}
	got, err := enc.Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	wantLines := []string{
		"active:true",
		"name:Alice",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(llm-optimized) = %q, want %q", got, want)
	}
}

func TestEncodeReadableMode(t *testing.T) {
	input := map[string]any{
		"config": map[string]any{
			"database": map[string]any{
				"host": "localhost",
				"port": 5432,
			},
		},
	}
	enc := &Encoder{Mode: ModeReadable}
	got, err := enc.Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	wantLines := []string{
		"config:",
		"  database:",
		"    host:localhost",
		"    port:5432",
	}
	want := strings.Join(wantLines, "\n")
	if got != want {
		t.Errorf("Encode(readable) = %q, want %q", got, want)
	}
}

func TestEncodeVersioning(t *testing.T) {
	input := map[string]any{
		"name": "Alice",
		"age":  30,
	}
	enc := &Encoder{Version: "1.0.0", SchemaID: "user-schema"}
	got, err := enc.Encode(input)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	if !strings.Contains(got, "__zon_version__") {
		t.Errorf("expected __zon_version__ in output, got %q", got)
	}
	if !strings.Contains(got, "version:1.0.0") {
		t.Errorf("expected version 1.0.0 in output, got %q", got)
	}
	if !strings.Contains(got, "schema_id:user-schema") {
		t.Errorf("expected schema_id in output, got %q", got)
	}
	t.Logf("Versioned output:\n%s", got)
}
