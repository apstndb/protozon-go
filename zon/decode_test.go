package zon

import (
	"strings"
	"testing"
)

func TestDecodeScalars(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want any
	}{
		{"null", nil},
		{"T", true},
		{"F", false},
		{"42", int64(42)},
		{"3.14", 3.14},
		{`"hello"`, "hello"},
	} {
		got, err := Decode(tt.in)
		if err != nil {
			t.Fatalf("Decode(%q): %v", tt.in, err)
		}
		if !valueEqual(got, tt.want) {
			t.Errorf("Decode(%q) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}

func TestDecodeSingleLineObjectish(t *testing.T) {
	got, err := Decode("user{age:30,name:Alice}")
	if err != nil {
		t.Fatal(err)
	}
	m, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("got %T", got)
	}
	u, ok := m["user"].(map[string]any)
	if !ok {
		t.Fatalf("user: %T", m["user"])
	}
	if u["age"].(int64) != 30 || u["name"] != "Alice" {
		t.Fatalf("nested: %#v", u)
	}
}

func TestDecodeReadableRejected(t *testing.T) {
	s := "config:\n  database:\n    host:localhost\n"
	_, err := Decode(s)
	if err == nil || !strings.Contains(err.Error(), "readable") {
		t.Fatalf("expected readable rejection, got %v", err)
	}
}

func TestRoundTripDefaultEncoder(t *testing.T) {
	cases := []any{
		map[string]any{"name": "Alice", "age": int64(30), "active": true},
		map[string]any{"user": map[string]any{"name": "Alice", "age": int64(30)}},
		map[string]any{"tags": []any{"go", "proto"}},
		map[string]any{
			"users": []any{
				map[string]any{"id": int64(1), "name": "Alice", "active": true},
				map[string]any{"id": int64(2), "name": "Bob", "active": false},
			},
		},
		[]any{
			map[string]any{"id": int64(1), "name": "Alice"},
			map[string]any{"id": int64(2), "name": "Bob"},
		},
		map[string]any{
			"version": "1.0",
			"users": []any{
				map[string]any{"id": int64(1), "name": "Alice"},
			},
		},
		map[string]any{
			"users": []any{
				map[string]any{"id": int64(1), "name": "Alice"},
				map[string]any{"id": int64(2), "name": "Bob", "role": "admin"},
			},
		},
		[]any{
			map[string]any{"id": int64(1), "metadata": map[string]any{"tags": []any{"a", "b"}, "count": int64(5)}},
			map[string]any{"id": int64(2), "metadata": map[string]any{"tags": []any{"c"}, "count": int64(3)}},
		},
		[]any{
			map[string]any{"id": int64(1), "name": "Alice"},
			map[string]any{"id": int64(2), "name": "Bob"},
			map[string]any{"id": int64(3), "name": "Carol"},
			map[string]any{"id": int64(4), "name": "David"},
			map[string]any{"id": int64(5), "name": "Eve"},
		},
	}
	for i, v := range cases {
		z1, err := Encode(v)
		if err != nil {
			t.Fatalf("case %d Encode: %v", i, err)
		}
		dec, err := Decode(z1)
		if err != nil {
			t.Fatalf("case %d Decode: %v\n%s", i, err, z1)
		}
		z2, err := Encode(dec)
		if err != nil {
			t.Fatalf("case %d re-Encode: %v", i, err)
		}
		if z1 != z2 {
			t.Errorf("case %d round-trip ZON mismatch\nfirst:\n%s\nsecond:\n%s", i, z1, z2)
		}
	}
}

func TestRoundTripLLMMode(t *testing.T) {
	enc := &Encoder{Mode: ModeLLMOptimized}
	v := map[string]any{"active": true, "name": "Alice"}
	z1, err := enc.Encode(v)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(z1)
	if err != nil {
		t.Fatal(err)
	}
	z2, err := enc.Encode(dec)
	if err != nil {
		t.Fatal(err)
	}
	if z1 != z2 {
		t.Errorf("round-trip\n%s\n!=\n%s", z1, z2)
	}
}

func TestRoundTripDictionaryTable(t *testing.T) {
	v := []any{
		map[string]any{"id": int64(1), "name": "Alice", "status": "active"},
		map[string]any{"id": int64(2), "name": "Bob", "status": "inactive"},
		map[string]any{"id": int64(3), "name": "Carol", "status": "active"},
		map[string]any{"id": int64(4), "name": "David", "status": "pending"},
		map[string]any{"id": int64(5), "name": "Eve", "status": "active"},
		map[string]any{"id": int64(6), "name": "Frank", "status": "inactive"},
		map[string]any{"id": int64(7), "name": "Grace", "status": "active"},
		map[string]any{"id": int64(8), "name": "Henry", "status": "pending"},
		map[string]any{"id": int64(9), "name": "Ivy", "status": "active"},
		map[string]any{"id": int64(10), "name": "Jack", "status": "inactive"},
	}
	z1, err := Encode(v)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(z1)
	if err != nil {
		t.Fatalf("Decode: %v\n%s", err, z1)
	}
	z2, err := Encode(dec)
	if err != nil {
		t.Fatal(err)
	}
	if z1 != z2 {
		t.Errorf("dictionary round-trip\n%s\n!=\n%s", z1, z2)
	}
}

func TestRoundTripVersioned(t *testing.T) {
	enc := &Encoder{Version: "1.0.0", SchemaID: "user-schema"}
	v := map[string]any{"name": "Alice", "age": int64(30)}
	z1, err := enc.Encode(v)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decode(z1)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	z2, err := enc.Encode(dec)
	if err != nil {
		t.Fatal(err)
	}
	if z1 != z2 {
		t.Errorf("version round-trip\n%s\n!=\n%s", z1, z2)
	}
}

func valueEqual(a, b any) bool {
	switch av := a.(type) {
	case nil:
		return b == nil
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case int64:
		switch bv := b.(type) {
		case int64:
			return av == bv
		case int:
			return av == int64(bv)
		case int32:
			return av == int64(bv)
		default:
			return false
		}
	case float64:
		bv, ok := b.(float64)
		return ok && av == bv
	default:
		return false
	}
}
