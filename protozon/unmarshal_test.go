package protozon

import (
	"testing"
	"time"

	"github.com/apstndb/protozon-go/testdata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestUnmarshalRoundTripPerson(t *testing.T) {
	want := &testdata.Person{
		Name:   "Alice",
		Age:    30,
		Active: true,
		Tags:   []string{"go", "proto"},
		Status: testdata.Status_STATUS_ACTIVE,
	}
	z, err := Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got := &testdata.Person{}
	if err := Unmarshal([]byte(z), got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !proto.Equal(want, got) {
		t.Errorf("not equal\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUnmarshalRoundTripCompany(t *testing.T) {
	want := &testdata.Company{
		Name: "Acme",
		Employees: []*testdata.Person{
			{Name: "Alice", Age: 30, Active: true, Status: testdata.Status_STATUS_ACTIVE},
			{Name: "Bob", Age: 25, Active: false, Status: testdata.Status_STATUS_INACTIVE},
		},
		Metadata: map[string]string{
			"industry": "tech",
			"size":     "small",
		},
		FoundedAt: tsFromRFC("2020-01-15T10:00:00Z"),
		Uptime:    durationpb.New(3600 * 1e9), // 1h
	}
	z, err := Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ZON:\n%s", z)
	got := &testdata.Company{}
	if err := Unmarshal([]byte(z), got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !proto.Equal(want, got) {
		t.Errorf("not equal\nwant: %#v\ngot:  %#v", want, got)
	}
}

func tsFromRFC(s string) *timestamppb.Timestamp {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return timestamppb.New(t)
}

func TestUnmarshalRoundTripNested(t *testing.T) {
	want := &testdata.Nested{
		Id: "root",
		Child: &testdata.Nested{
			Id:    "child",
			Child: &testdata.Nested{Id: "grandchild"},
		},
	}
	z, err := Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got := &testdata.Nested{}
	if err := Unmarshal([]byte(z), got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !proto.Equal(want, got) {
		t.Errorf("not equal\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUnmarshalRoundTripAllTypes(t *testing.T) {
	want := &testdata.AllTypes{
		DoubleField:   1.5,
		FloatField:    2.5,
		Int32Field:    3,
		Int64Field:    4,
		Uint32Field:   5,
		Uint64Field:   6,
		Sint32Field:   7,
		Sint64Field:   8,
		Fixed32Field:  9,
		Fixed64Field:  10,
		Sfixed32Field: 11,
		Sfixed64Field: 12,
		BoolField:     true,
		StringField:   "hello",
		BytesField:    []byte("world"),
	}
	z, err := Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got := &testdata.AllTypes{}
	if err := Unmarshal([]byte(z), got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !proto.Equal(want, got) {
		t.Errorf("not equal\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUnmarshalRoundTripWKTStruct(t *testing.T) {
	st, err := structpb.NewStruct(map[string]any{
		"key": "value",
		"num": 42.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := &testdata.WKTTest{Attributes: st}
	z, err := Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got := &testdata.WKTTest{}
	if err := Unmarshal([]byte(z), got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !proto.Equal(want, got) {
		t.Errorf("not equal\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUnmarshalNormalizeKeysRoundTrip(t *testing.T) {
	st, err := structpb.NewStruct(map[string]any{
		"key with spaces": "value",
	})
	if err != nil {
		t.Fatal(err)
	}
	in := &testdata.WKTTest{Attributes: st}
	z, err := MarshalOptions{NormalizeKeys: true}.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	got := &testdata.WKTTest{}
	if err := Unmarshal([]byte(z), got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	exp, err := structpb.NewStruct(map[string]any{"key_with_spaces": "value"})
	if err != nil {
		t.Fatal(err)
	}
	want := &testdata.WKTTest{Attributes: exp}
	if !proto.Equal(want, got) {
		t.Errorf("not equal\nwant: %#v\ngot:  %#v", want, got)
	}
}

func TestUnmarshalEnumAcceptsLegacyNumber(t *testing.T) {
	z := "name:A\nage:1\nactive:T\nstatus:1\ntags[go]\n"
	p := &testdata.Person{}
	if err := Unmarshal([]byte(z), p); err != nil {
		t.Fatal(err)
	}
	if p.GetStatus() != testdata.Status_STATUS_ACTIVE {
		t.Fatalf("status = %v", p.GetStatus())
	}
}

func TestUnmarshalEmptyInputClears(t *testing.T) {
	p := &testdata.Person{Name: "X"}
	if err := Unmarshal([]byte("   "), p); err != nil {
		t.Fatal(err)
	}
	if p.GetName() != "" {
		t.Errorf("expected cleared name, got %q", p.GetName())
	}
}

func TestUnmarshalDiscardUnknownFalse(t *testing.T) {
	z := "__zon_version__{schema_id:x,version:1}\nname:A\nage:30\n"
	p := &testdata.Person{}
	err := UnmarshalOptions{DiscardUnknown: false}.Unmarshal([]byte(z), p)
	if err == nil {
		t.Fatal("expected error for __zon_version__ when DiscardUnknown is false")
	}
}
