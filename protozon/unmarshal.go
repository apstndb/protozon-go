package protozon

import (
	"encoding/base64"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/apstndb/protozon-go/zon"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// UnmarshalOptions configures ZON → proto unmarshaling.
type UnmarshalOptions struct {
	// DiscardUnknown skips map keys that do not correspond to a known field
	// (including "__zon_version__"). When false, an unknown key returns an error.
	DiscardUnknown bool
}

// Unmarshal parses ZON-encoded data into the given proto.Message.
// The message is cleared first, then populated from the document (full replace).
// Empty or whitespace-only input clears m to its default state and returns nil.
func Unmarshal(data []byte, m proto.Message) error {
	return UnmarshalOptions{DiscardUnknown: true}.Unmarshal(data, m)
}

// Unmarshal parses ZON into m using these options.
func (o UnmarshalOptions) Unmarshal(data []byte, m proto.Message) error {
	if m == nil {
		return nil
	}
	s := strings.TrimSpace(string(data))
	if s == "" {
		proto.Reset(m)
		return nil
	}
	v, err := zon.Unmarshal(data)
	if err != nil {
		return err
	}
	proto.Reset(m)
	pm := m.ProtoReflect()
	return o.unmarshalRoot(pm, v)
}

func (o UnmarshalOptions) unmarshalRoot(pm protoreflect.Message, v any) error {
	if ok, err := o.tryUnmarshalWellKnownScalar(pm, v); ok {
		return err
	}
	src, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("protozon: expected object at root, got %T", v)
	}
	if !o.DiscardUnknown {
		if err := o.checkUnknownKeys(pm.Descriptor(), src); err != nil {
			return err
		}
	}
	return o.unmarshalMessage(pm, src)
}

func (o UnmarshalOptions) tryUnmarshalWellKnownScalar(pm protoreflect.Message, v any) (bool, error) {
	switch pm.Descriptor().FullName() {
	case "google.protobuf.Timestamp":
		s, ok := v.(string)
		if !ok {
			return true, fmt.Errorf("protozon: Timestamp expects string, got %T", v)
		}
		t, err := parseRFC3339Flexible(s)
		if err != nil {
			return true, err
		}
		proto.Merge(pm.Interface(), timestamppb.New(t))
		return true, nil
	case "google.protobuf.Duration":
		str, ok := v.(string)
		if !ok {
			return true, fmt.Errorf("protozon: Duration expects string, got %T", v)
		}
		d, err := time.ParseDuration(str)
		if err != nil {
			return true, fmt.Errorf("protozon: Duration: %w", err)
		}
		dpb := durationpb.New(d)
		proto.Merge(pm.Interface().(proto.Message), dpb)
		return true, nil
	case "google.protobuf.BoolValue", "google.protobuf.Int32Value", "google.protobuf.Int64Value",
		"google.protobuf.UInt32Value", "google.protobuf.UInt64Value",
		"google.protobuf.FloatValue", "google.protobuf.DoubleValue",
		"google.protobuf.StringValue", "google.protobuf.BytesValue":
		return true, o.unmarshalWrapper(pm, v)
	case "google.protobuf.Value":
		pv, err := anyToStructpbValue(v)
		if err != nil {
			return true, err
		}
		proto.Merge(pm.Interface(), pv)
		return true, nil
	}
	return false, nil
}

func parseRFC3339Flexible(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}

func (o UnmarshalOptions) unmarshalWrapper(pm protoreflect.Message, v any) error {
	fd := pm.Descriptor().Fields().ByName("value")
	if fd == nil {
		return fmt.Errorf("protozon: wrapper missing value field")
	}
	val, err := o.coerceSingular(fd, v)
	if err != nil {
		return err
	}
	pm.Set(fd, val)
	return nil
}

func (o UnmarshalOptions) unmarshalMessage(pm protoreflect.Message, src map[string]any) error {
	if ok, err := o.unmarshalWellKnownMessage(pm, src); ok {
		return err
	}
	if err := o.validateOneofs(pm.Descriptor(), src); err != nil {
		return err
	}
	keys := sortedMapKeys(src)
	for _, key := range keys {
		if key == "__zon_version__" {
			continue
		}
		fd := pm.Descriptor().Fields().ByName(protoreflect.Name(key))
		if fd == nil {
			if o.DiscardUnknown {
				continue
			}
			return fmt.Errorf("protozon: unknown field %q", key)
		}
		v := src[key]
		if v == nil {
			pm.Clear(fd)
			continue
		}
		if err := o.unmarshalField(pm, fd, v); err != nil {
			return fmt.Errorf("protozon: field %q: %w", key, err)
		}
	}
	return nil
}

func (o UnmarshalOptions) checkUnknownKeys(md protoreflect.MessageDescriptor, src map[string]any) error {
	for k := range src {
		if md.Fields().ByName(protoreflect.Name(k)) == nil {
			return fmt.Errorf("protozon: unknown field %q", k)
		}
	}
	return nil
}

func (o UnmarshalOptions) validateOneofs(md protoreflect.MessageDescriptor, src map[string]any) error {
	oneofs := md.Oneofs()
	for i := 0; i < oneofs.Len(); i++ {
		od := oneofs.Get(i)
		var n int
		for j := 0; j < od.Fields().Len(); j++ {
			fd := od.Fields().Get(j)
			if val, ok := src[string(fd.Name())]; ok && val != nil {
				n++
			}
		}
		if n > 1 {
			return fmt.Errorf("protozon: multiple fields set for oneof %q", od.Name())
		}
	}
	return nil
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (o UnmarshalOptions) unmarshalField(pm protoreflect.Message, fd protoreflect.FieldDescriptor, v any) error {
	switch {
	case fd.IsList():
		arr, ok := v.([]any)
		if !ok {
			return fmt.Errorf("expected array, got %T", v)
		}
		list := pm.Mutable(fd).List()
		list.Truncate(0)
		for idx, item := range arr {
			if item == nil {
				return fmt.Errorf("protozon: list index %d is null", idx)
			}
			val, err := o.coerceSingular(fd, item)
			if err != nil {
				return fmt.Errorf("index %d: %w", idx, err)
			}
			list.Append(val)
		}
		return nil
	case fd.IsMap():
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("expected object, got %T", v)
		}
		pmap := pm.Mutable(fd).Map()
		keyFD := fd.MapKey()
		valFD := fd.MapValue()
		for _, mk := range sortedMapKeys(m) {
			mv := m[mk]
			if mv == nil {
				continue
			}
			mapKey, err := o.parseMapKey(keyFD, mk)
			if err != nil {
				return fmt.Errorf("map key %q: %w", mk, err)
			}
			mapVal, err := o.coerceSingular(valFD, mv)
			if err != nil {
				return fmt.Errorf("map key %q: %w", mk, err)
			}
			pmap.Set(mapKey, mapVal)
		}
		return nil
	default:
		val, err := o.coerceSingular(fd, v)
		if err != nil {
			return err
		}
		pm.Set(fd, val)
		return nil
	}
}

func (o UnmarshalOptions) parseMapKey(fd protoreflect.FieldDescriptor, s string) (protoreflect.MapKey, error) {
	switch fd.Kind() {
	case protoreflect.StringKind:
		return protoreflect.ValueOfString(s).MapKey(), nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return protoreflect.MapKey{}, err
		}
		return protoreflect.ValueOfInt32(int32(n)).MapKey(), nil
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return protoreflect.MapKey{}, err
		}
		return protoreflect.ValueOfInt64(n).MapKey(), nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return protoreflect.MapKey{}, err
		}
		return protoreflect.ValueOfUint32(uint32(n)).MapKey(), nil
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return protoreflect.MapKey{}, err
		}
		return protoreflect.ValueOfUint64(n).MapKey(), nil
	case protoreflect.BoolKind:
		b, err := parseBool(s)
		if err != nil {
			return protoreflect.MapKey{}, err
		}
		return protoreflect.ValueOfBool(b).MapKey(), nil
	default:
		return protoreflect.MapKey{}, fmt.Errorf("protozon: unsupported map key kind %v", fd.Kind())
	}
}

func parseBool(s string) (bool, error) {
	switch strings.ToLower(s) {
	case "true", "t":
		return true, nil
	case "false", "f":
		return false, nil
	default:
		return false, fmt.Errorf("protozon: bad bool %q", s)
	}
}

func (o UnmarshalOptions) coerceSingular(fd protoreflect.FieldDescriptor, v any) (protoreflect.Value, error) {
	switch fd.Kind() {
	case protoreflect.BoolKind:
		b, err := toBool(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		return protoreflect.ValueOfBool(b), nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		n, err := toInt64(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		if n < math.MinInt32 || n > math.MaxInt32 {
			return protoreflect.Value{}, fmt.Errorf("value %d out of range for int32", n)
		}
		return protoreflect.ValueOfInt32(int32(n)), nil
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		n, err := toInt64(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		return protoreflect.ValueOfInt64(n), nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		n, err := toUint64(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		if n > math.MaxUint32 {
			return protoreflect.Value{}, fmt.Errorf("value out of range for uint32")
		}
		return protoreflect.ValueOfUint32(uint32(n)), nil
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		n, err := toUint64(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		return protoreflect.ValueOfUint64(n), nil
	case protoreflect.FloatKind:
		f, err := toFloat64(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		return protoreflect.ValueOfFloat32(float32(f)), nil
	case protoreflect.DoubleKind:
		f, err := toFloat64(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		return protoreflect.ValueOfFloat64(f), nil
	case protoreflect.StringKind:
		s, err := toString(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		return protoreflect.ValueOfString(s), nil
	case protoreflect.BytesKind:
		s, err := toString(v)
		if err != nil {
			return protoreflect.Value{}, err
		}
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return protoreflect.Value{}, fmt.Errorf("bytes: %w", err)
		}
		return protoreflect.ValueOfBytes(b), nil
	case protoreflect.EnumKind:
		// ProtoJSON: enum values are strings (names). Numbers are still accepted for decoding.
		switch x := v.(type) {
		case string:
			ed := fd.Enum().Values().ByName(protoreflect.Name(x))
			if ed == nil {
				return protoreflect.Value{}, fmt.Errorf("invalid enum name %q for %s", x, fd.Enum().FullName())
			}
			return protoreflect.ValueOfEnum(ed.Number()), nil
		default:
			num, err := toInt64(v)
			if err != nil {
				return protoreflect.Value{}, fmt.Errorf("enum: want name string or integer, got %T", v)
			}
			ed := fd.Enum().Values().ByNumber(protoreflect.EnumNumber(num))
			if ed == nil {
				return protoreflect.Value{}, fmt.Errorf("invalid enum number %d for %s", num, fd.Enum().FullName())
			}
			return protoreflect.ValueOfEnum(ed.Number()), nil
		}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		nm := fd.Message()
		sub, err := newMutableMessage(nm)
		if err != nil {
			return protoreflect.Value{}, err
		}
		if isWellKnownMessage(nm) {
			if err := o.unmarshalWellKnownSingularMessage(sub, v); err != nil {
				return protoreflect.Value{}, err
			}
			return protoreflect.ValueOfMessage(sub), nil
		}
		m, ok := v.(map[string]any)
		if !ok {
			return protoreflect.Value{}, fmt.Errorf("expected object, got %T", v)
		}
		if err := o.unmarshalMessage(sub, m); err != nil {
			return protoreflect.Value{}, err
		}
		return protoreflect.ValueOfMessage(sub), nil
	default:
		return protoreflect.Value{}, fmt.Errorf("protozon: unsupported field kind %v", fd.Kind())
	}
}

func isWellKnownMessage(md protoreflect.MessageDescriptor) bool {
	switch md.FullName() {
	case "google.protobuf.Timestamp", "google.protobuf.Duration",
		"google.protobuf.Struct", "google.protobuf.Value", "google.protobuf.ListValue",
		"google.protobuf.FieldMask", "google.protobuf.Any", "google.protobuf.Empty",
		"google.protobuf.BoolValue", "google.protobuf.Int32Value", "google.protobuf.Int64Value",
		"google.protobuf.UInt32Value", "google.protobuf.UInt64Value",
		"google.protobuf.FloatValue", "google.protobuf.DoubleValue",
		"google.protobuf.StringValue", "google.protobuf.BytesValue":
		return true
	default:
		return false
	}
}

func newMutableMessage(md protoreflect.MessageDescriptor) (protoreflect.Message, error) {
	mt, err := protoregistry.GlobalTypes.FindMessageByName(md.FullName())
	if err != nil {
		return nil, fmt.Errorf("lookup %s: %w", md.FullName(), err)
	}
	return mt.New(), nil
}

func (o UnmarshalOptions) unmarshalWellKnownSingularMessage(pm protoreflect.Message, v any) error {
	switch pm.Descriptor().FullName() {
	case "google.protobuf.Timestamp":
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("expected string, got %T", v)
		}
		t, err := parseRFC3339Flexible(s)
		if err != nil {
			return err
		}
		ts := timestamppb.New(t)
		proto.Merge(pm.Interface().(proto.Message), ts)
		return nil
	case "google.protobuf.Duration":
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("expected string, got %T", v)
		}
		d, err := time.ParseDuration(s)
		if err != nil {
			return err
		}
		proto.Merge(pm.Interface().(proto.Message), durationpb.New(d))
		return nil
	case "google.protobuf.Struct":
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("expected object, got %T", v)
		}
		st, err := mapToStructpb(m)
		if err != nil {
			return err
		}
		proto.Merge(pm.Interface().(proto.Message), st)
		return nil
	case "google.protobuf.Value":
		pv, err := anyToStructpbValue(v)
		if err != nil {
			return err
		}
		proto.Merge(pm.Interface().(proto.Message), pv)
		return nil
	case "google.protobuf.ListValue":
		arr, ok := v.([]any)
		if !ok {
			return fmt.Errorf("expected array, got %T", v)
		}
		lv := &structpb.ListValue{}
		for _, item := range arr {
			pv, err := anyToStructpbValue(item)
			if err != nil {
				return err
			}
			lv.Values = append(lv.Values, pv)
		}
		proto.Merge(pm.Interface().(proto.Message), lv)
		return nil
	case "google.protobuf.FieldMask":
		arr, ok := v.([]any)
		if !ok {
			return fmt.Errorf("expected array, got %T", v)
		}
		paths := make([]string, 0, len(arr))
		for i, item := range arr {
			s, err := toString(item)
			if err != nil {
				return fmt.Errorf("paths[%d]: %w", i, err)
			}
			paths = append(paths, s)
		}
		proto.Merge(pm.Interface().(proto.Message), &fieldmaskpb.FieldMask{Paths: paths})
		return nil
	case "google.protobuf.Empty":
		if m, ok := v.(map[string]any); ok && len(m) == 0 {
			return nil
		}
		return fmt.Errorf("google.protobuf.Empty expects {}, got %T", v)
	case "google.protobuf.Any":
		return o.unmarshalAny(pm, v)
	case "google.protobuf.BoolValue", "google.protobuf.Int32Value", "google.protobuf.Int64Value",
		"google.protobuf.UInt32Value", "google.protobuf.UInt64Value",
		"google.protobuf.FloatValue", "google.protobuf.DoubleValue",
		"google.protobuf.StringValue", "google.protobuf.BytesValue":
		return o.unmarshalWrapper(pm, v)
	default:
		return fmt.Errorf("protozon: unsupported WKT %s", pm.Descriptor().FullName())
	}
}

func (o UnmarshalOptions) unmarshalAny(pm protoreflect.Message, v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("google.protobuf.Any expects object, got %T", v)
	}
	tu, _ := m["type_url"].(string)
	valStr, _ := m["value"].(string)
	if tu != "" && valStr != "" {
		b, err := base64.StdEncoding.DecodeString(valStr)
		if err != nil {
			return fmt.Errorf("Any.value: %w", err)
		}
		anyMsg := pm.Interface().(*anypb.Any)
		anyMsg.TypeUrl = tu
		anyMsg.Value = b
		return nil
	}
	return fmt.Errorf("protozon: google.protobuf.Any requires type_url and base64 value fields in ZON")
}

func (o UnmarshalOptions) unmarshalWellKnownMessage(pm protoreflect.Message, src map[string]any) (bool, error) {
	switch pm.Descriptor().FullName() {
	case "google.protobuf.Struct":
		st, err := mapToStructpb(src)
		if err != nil {
			return true, err
		}
		proto.Merge(pm.Interface().(proto.Message), st)
		return true, nil
	default:
		return false, nil
	}
}

func mapToStructpb(m map[string]any) (*structpb.Struct, error) {
	conv := make(map[string]any, len(m))
	for k, v := range m {
		cv, err := normalizeForStructpb(v)
		if err != nil {
			return nil, fmt.Errorf("struct field %q: %w", k, err)
		}
		conv[k] = cv
	}
	return structpb.NewStruct(conv)
}

func normalizeForStructpb(v any) (any, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case bool, string:
		return x, nil
	case int:
		return float64(x), nil
	case int32:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case uint, uint32, uint64:
		u, err := toUint64(v)
		if err != nil {
			return nil, err
		}
		return float64(u), nil
	case float32:
		return float64(x), nil
	case float64:
		return x, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, vv := range x {
			nv, err := normalizeForStructpb(vv)
			if err != nil {
				return nil, err
			}
			out[k] = nv
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, vv := range x {
			nv, err := normalizeForStructpb(vv)
			if err != nil {
				return nil, err
			}
			out[i] = nv
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported structpb value type %T", v)
	}
}

func anyToStructpbValue(v any) (*structpb.Value, error) {
	nv, err := normalizeForStructpb(v)
	if err != nil {
		return nil, err
	}
	return structpb.NewValue(nv)
}

func toBool(v any) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case string:
		return parseBool(x)
	default:
		return false, fmt.Errorf("expected bool, got %T", v)
	}
}

func toInt64(v any) (int64, error) {
	switch x := v.(type) {
	case int64:
		return x, nil
	case int:
		return int64(x), nil
	case int32:
		return int64(x), nil
	case uint32:
		return int64(x), nil
	case uint64:
		if x > math.MaxInt64 {
			return 0, fmt.Errorf("overflow")
		}
		return int64(x), nil
	case float64:
		if math.Trunc(x) != x || math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, fmt.Errorf("expected integer number, got %v", x)
		}
		return int64(x), nil
	default:
		return 0, fmt.Errorf("expected number, got %T", v)
	}
}

func toUint64(v any) (uint64, error) {
	switch x := v.(type) {
	case uint64:
		return x, nil
	case uint32:
		return uint64(x), nil
	case int64:
		if x < 0 {
			return 0, fmt.Errorf("negative for unsigned")
		}
		return uint64(x), nil
	case int:
		if x < 0 {
			return 0, fmt.Errorf("negative for unsigned")
		}
		return uint64(x), nil
	case float64:
		if math.Trunc(x) != x || x < 0 || math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, fmt.Errorf("expected non-negative integer number, got %v", x)
		}
		return uint64(x), nil
	default:
		return 0, fmt.Errorf("expected number, got %T", v)
	}
}

func toFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case int:
		return float64(x), nil
	case uint64:
		return float64(x), nil
	default:
		return 0, fmt.Errorf("expected number, got %T", v)
	}
}

func toString(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	default:
		return "", fmt.Errorf("expected string, got %T", v)
	}
}
