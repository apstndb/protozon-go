package protozon

import (
	"strings"
	"testing"

	"github.com/apstndb/protozon-go/testdata"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestMarshalPerson(t *testing.T) {
	p := &testdata.Person{
		Name:   "Alice",
		Age:    30,
		Active: true,
		Tags:   []string{"go", "proto"},
		Status: testdata.Status_STATUS_ACTIVE,
	}

	got, err := Marshal(p)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	t.Logf("ZON:\n%s", got)

	if !strings.Contains(got, "name:Alice") {
		t.Errorf("expected name field")
	}
	if !strings.Contains(got, "age:30") {
		t.Errorf("expected age field")
	}
	if !strings.Contains(got, "active:T") {
		t.Errorf("expected active as T")
	}
	if !strings.Contains(got, "tags[go,proto]") {
		t.Errorf("expected tags array")
	}
	if !strings.Contains(got, "status:STATUS_ACTIVE") {
		t.Errorf("expected protojson-style enum name in ZON, got %q", got)
	}

	dec := &testdata.Person{}
	if err := Unmarshal([]byte(got), dec); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if dec.GetName() != "Alice" {
		t.Errorf("name = %v", dec.GetName())
	}
	if dec.GetAge() != 30 {
		t.Errorf("age = %v", dec.GetAge())
	}
	if !dec.GetActive() {
		t.Errorf("active = %v", dec.GetActive())
	}
	if len(dec.GetTags()) != 2 || dec.GetTags()[0] != "go" || dec.GetTags()[1] != "proto" {
		t.Fatalf("tags = %v", dec.GetTags())
	}
}

func TestMarshalCompany(t *testing.T) {
	c := &testdata.Company{
		Name: "Acme",
		Employees: []*testdata.Person{
			{Name: "Alice", Age: 30, Active: true, Status: testdata.Status_STATUS_ACTIVE},
			{Name: "Bob", Age: 25, Active: false, Status: testdata.Status_STATUS_INACTIVE},
		},
		Metadata: map[string]string{
			"industry": "tech",
			"size":     "small",
		},
	}

	got, err := Marshal(c)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	t.Logf("ZON:\n%s", got)

	if !strings.Contains(got, "name:Acme") {
		t.Errorf("expected company name")
	}
	if !strings.Contains(got, "employees:@(2):") {
		t.Errorf("expected employees table")
	}
	if !strings.Contains(got, "industry:tech") {
		t.Errorf("expected metadata industry")
	}
}

func TestMarshalEmpty(t *testing.T) {
	got, err := Marshal(&testdata.Person{})
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	if got != "" {
		t.Errorf("expected empty output for empty message, got %q", got)
	}
}

func TestMarshalNested(t *testing.T) {
	n := &testdata.Nested{
		Id: "root",
		Child: &testdata.Nested{
			Id:    "child",
			Child: &testdata.Nested{Id: "grandchild"},
		},
	}

	got, err := Marshal(n)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	t.Logf("ZON:\n%s", got)

	if !strings.Contains(got, "id:root") {
		t.Errorf("expected root id")
	}
	if !strings.Contains(got, "child{") {
		t.Errorf("expected nested child object")
	}
}

func TestMarshalStruct(t *testing.T) {
	s, err := structpb.NewStruct(map[string]any{
		"key": "value",
		"num": 42.0,
	})
	if err != nil {
		t.Fatalf("NewStruct failed: %v", err)
	}

	wkt := &testdata.WKTTest{
		Attributes: s,
	}

	got, err := Marshal(wkt)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	t.Logf("ZON:\n%s", got)

	if !strings.Contains(got, "key:value") {
		t.Errorf("expected struct key field")
	}
	if !strings.Contains(got, "num:42") {
		t.Errorf("expected struct num field")
	}
}

func TestMarshalAllTypes(t *testing.T) {
	msg := &testdata.AllTypes{
		DoubleField:  1.5,
		FloatField:   2.5,
		Int32Field:   3,
		Int64Field:   4,
		Uint32Field:  5,
		Uint64Field:  6,
		Sint32Field:  7,
		Sint64Field:  8,
		Fixed32Field: 9,
		Fixed64Field: 10,
		Sfixed32Field: 11,
		Sfixed64Field: 12,
		BoolField:    true,
		StringField:  "hello",
		BytesField:   []byte("world"),
	}

	got, err := Marshal(msg)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	t.Logf("ZON:\n%s", got)

	if !strings.Contains(got, "bool_field:T") {
		t.Errorf("expected bool_field")
	}
	if !strings.Contains(got, "string_field:hello") {
		t.Errorf("expected string_field")
	}
	if !strings.Contains(got, "bytes_field:") {
		t.Errorf("expected bytes_field")
	}
}

func TestMarshalNormalizeKeys(t *testing.T) {
	p := &testdata.Person{
		Name: "Alice",
	}

	// structpb with invalid ZON key
	s, err := structpb.NewStruct(map[string]any{
		"key with spaces": "value",
	})
	if err != nil {
		t.Fatalf("NewStruct failed: %v", err)
	}

	wkt := &testdata.WKTTest{Attributes: s}

	// Without normalization, should error
	_, err = Marshal(wkt)
	if err == nil {
		t.Fatalf("expected error for invalid key without normalization")
	}

	// With normalization, should succeed
	got, err := MarshalOptions{NormalizeKeys: true}.Marshal(wkt)
	if err != nil {
		t.Fatalf("Marshal with NormalizeKeys failed: %v", err)
	}
	if !strings.Contains(got, "key_with_spaces:value") {
		t.Errorf("expected normalized key, got %q", got)
	}

	_ = p
}

func TestMarshalAllowQuotedKeys(t *testing.T) {
	// structpb with invalid ZON key
	s, err := structpb.NewStruct(map[string]any{
		"key with spaces": "value",
		"num":             42.0,
	})
	if err != nil {
		t.Fatalf("NewStruct failed: %v", err)
	}

	wkt := &testdata.WKTTest{Attributes: s}

	// With AllowQuotedKeys, should succeed without normalization
	got, err := MarshalOptions{AllowQuotedKeys: true}.Marshal(wkt)
	if err != nil {
		t.Fatalf("Marshal with AllowQuotedKeys failed: %v", err)
	}
	if !strings.Contains(got, `"key with spaces":value`) {
		t.Errorf("expected quoted key, got %q", got)
	}
	if !strings.Contains(got, "num:42") {
		t.Errorf("expected num field, got %q", got)
	}
}
