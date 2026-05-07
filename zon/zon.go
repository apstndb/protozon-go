// Package zon implements the ZON (Zero Overhead Notation) format encoder.
// ZON is a token-efficient serialization format designed for LLM workflows.
package zon

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Value represents any JSON-compatible value.
type Value = any

// Marshal encodes a Go value as a ZON document using the default encoder.
func Marshal(v Value) ([]byte, error) {
	s, err := Encode(v)
	if err != nil {
		return nil, err
	}
	return []byte(s), nil
}

// MarshalString encodes v as a ZON document string using the default encoder.
func MarshalString(v Value) (string, error) {
	return Encode(v)
}

// Encode encodes a Go value as a ZON string using the default encoder.
func Encode(v Value) (string, error) {
	return (&Encoder{}).Encode(v)
}

// Encoder encodes Go values as ZON.
type Encoder struct {
	// AllowQuotedKeys permits object keys that do not match the unquoted key
	// grammar to be emitted as quoted strings (e.g. "email address":value).
	// Table headers still require unquoted keys; arrays that would need quoted
	// column names are encoded as inline arrays instead.
	AllowQuotedKeys bool

	// FlattenMaxDepth is the maximum nesting depth to flatten for table rows.
	// Objects nested deeper than this are kept inline in the cell.
	// A value of 0 disables flattening. Default is 5.
	FlattenMaxDepth int
}

func (e *Encoder) maxDepth() int {
	if e.FlattenMaxDepth == 0 {
		return 5
	}
	return e.FlattenMaxDepth
}

// Encode encodes a Go value as a ZON string.
func (e *Encoder) Encode(v Value) (string, error) {
	return e.encodeRoot(v)
}

func (e *Encoder) encodeRoot(v Value) (string, error) {
	switch val := v.(type) {
	case map[string]Value:
		return e.encodeRootObject(val)
	case []Value:
		if e.isUniformObjectArray(val) {
			lines, err := e.encodeTable("", val)
			if err != nil {
				return "", err
			}
			return strings.Join(lines, "\n"), nil
		}
		s, err := e.encodeInlineValue(v)
		if err != nil {
			return "", err
		}
		return s, nil
	default:
		return encodeScalar(v)
	}
}

func (e *Encoder) encodeRootObject(obj map[string]Value) (string, error) {
	var metadataKeys []string
	var tableKeys []string

	for k, v := range obj {
		if arr, ok := v.([]Value); ok && e.isUniformObjectArray(arr) {
			// Verify table can be encoded (all column names are unquoted-safe)
			if _, err := e.encodeTable(k, arr); err == nil {
				tableKeys = append(tableKeys, k)
				continue
			}
		}
		metadataKeys = append(metadataKeys, k)
	}

	sort.Strings(metadataKeys)
	sort.Strings(tableKeys)

	var lines []string

	// Metadata
	for _, k := range metadataKeys {
		v := obj[k]
		inline, err := e.encodeInlineValue(v)
		if err != nil {
			return "", err
		}
		kQuoted, err := e.encodeKey(k)
		if err != nil {
			return "", err
		}
		// colon-less for objects/arrays
		if strings.HasPrefix(inline, "{") || strings.HasPrefix(inline, "[") {
			lines = append(lines, kQuoted+inline)
		} else {
			lines = append(lines, kQuoted+":"+inline)
		}
	}

	// Tables
	for _, k := range tableKeys {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		arr := obj[k].([]Value)
		tableLines, err := e.encodeTable(k, arr)
		if err != nil {
			return "", err
		}
		lines = append(lines, tableLines...)
	}

	return strings.Join(lines, "\n"), nil
}

func (e *Encoder) encodeKey(k string) (string, error) {
	if isSafeKey(k) {
		return k, nil
	}
	if e.AllowQuotedKeys {
		return quoteString(k), nil
	}
	return "", fmt.Errorf("zon: unsupported key %q: keys must match [a-zA-Z0-9_\\-\\.]+ (or enable AllowQuotedKeys)", k)
}

func isSafeKey(k string) bool {
	if k == "" {
		return false
	}
	for _, r := range k {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

func (e *Encoder) isUniformObjectArray(arr []Value) bool {
	if len(arr) == 0 {
		return false
	}
	for _, item := range arr {
		if _, ok := item.(map[string]Value); !ok {
			return false
		}
	}
	return true
}

// flatten expands a nested object into dot-notation keys up to maxDepth.
// Arrays are never flattened; they are kept as values.
// currentDepth is the depth of the current object (0 for root).
// A child object is flattened only if currentDepth < maxDepth.
func (e *Encoder) flatten(v Value, parent string, sep string, maxDepth int, currentDepth int) map[string]Value {
	result := make(map[string]Value)
	obj, ok := v.(map[string]Value)
	if !ok || obj == nil {
		if parent != "" {
			result[parent] = v
		}
		return result
	}
	for k, val := range obj {
		newKey := k
		if parent != "" {
			newKey = parent + sep + k
		}
		if childObj, isObj := val.(map[string]Value); isObj && childObj != nil {
			if currentDepth < maxDepth {
				child := e.flatten(val, newKey, sep, maxDepth, currentDepth+1)
				for ck, cv := range child {
					result[ck] = cv
				}
			} else {
				result[newKey] = val
			}
		} else {
			result[newKey] = val
		}
	}
	return result
}

func (e *Encoder) encodeTable(key string, arr []Value) ([]string, error) {
	if len(arr) == 0 {
		return nil, nil
	}

	maxDepth := e.maxDepth()
	flatRows := make([]map[string]Value, len(arr))
	for i, item := range arr {
		obj, ok := item.(map[string]Value)
		if !ok || obj == nil {
			return nil, fmt.Errorf("zon: table row %d is not an object", i)
		}
		flatRows[i] = e.flatten(obj, "", ".", maxDepth, 0)
	}

	// Collect all keys from all flattened rows
	allKeysSet := make(map[string]struct{})
	for _, row := range flatRows {
		for k := range row {
			allKeysSet[k] = struct{}{}
		}
	}
	cols := make([]string, 0, len(allKeysSet))
	for k := range allKeysSet {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	// Validate that all column names are safe (tables use comma separators)
	for _, col := range cols {
		if !isSafeKey(col) {
			return nil, fmt.Errorf("zon: table column %q is not a safe key (enable AllowQuotedKeys to encode as inline array)", col)
		}
	}

	// Determine core columns (present in >= 70% rows)
	coreCols := make([]string, 0)
	optionalCols := make([]string, 0)
	for _, col := range cols {
		presence := 0
		for _, row := range flatRows {
			if _, ok := row[col]; ok {
				presence++
			}
		}
		if float64(presence)/float64(len(arr)) >= 0.7 {
			coreCols = append(coreCols, col)
		} else {
			optionalCols = append(optionalCols, col)
		}
	}

	var lines []string
	var header string
	if key != "" {
		header = key + ":"
	}
	header += fmt.Sprintf("@(%d):%s", len(arr), strings.Join(coreCols, ","))
	lines = append(lines, header)

	for _, row := range flatRows {
		tokens := make([]string, len(coreCols))
		for i, col := range coreCols {
			val, ok := row[col]
			if !ok {
				tokens[i] = "null"
			} else {
				s, err := e.encodeTableCell(val)
				if err != nil {
					return nil, err
				}
				tokens[i] = s
			}
		}
		for _, col := range optionalCols {
			if val, ok := row[col]; ok {
				s, err := e.encodeTableCell(val)
				if err != nil {
					return nil, err
				}
				tokens = append(tokens, col+":"+s)
			}
		}
		lines = append(lines, strings.Join(tokens, ","))
	}

	return lines, nil
}

func (e *Encoder) encodeTableCell(v Value) (string, error) {
	if isScalar(v) {
		return encodeScalar(v)
	}
	// Non-scalar: format as inline ZON node.
	// The decoder tracks brace/bracket depth, so commas inside {}/[]
	// are correctly treated as part of the cell value.
	return e.encodeInlineValue(v)
}

func isScalar(v Value) bool {
	if v == nil {
		return true
	}
	switch v.(type) {
	case string, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, bool:
		return true
	}
	return false
}

func (e *Encoder) encodeInlineValue(v Value) (string, error) {
	switch val := v.(type) {
	case map[string]Value:
		return e.encodeInlineObject(val)
	case []Value:
		return e.encodeInlineArray(val)
	default:
		return encodeScalar(v)
	}
}

func (e *Encoder) encodeInlineObject(obj map[string]Value) (string, error) {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	items := make([]string, 0, len(keys))
	for _, k := range keys {
		v := obj[k]
		s, err := e.encodeInlineValue(v)
		if err != nil {
			return "", err
		}
		kQuoted, err := e.encodeKey(k)
		if err != nil {
			return "", err
		}
		// colon-less for nested objects/arrays
		if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
			items = append(items, kQuoted+s)
		} else {
			items = append(items, kQuoted+":"+s)
		}
	}
	return "{" + strings.Join(items, ",") + "}", nil
}

func (e *Encoder) encodeInlineArray(arr []Value) (string, error) {
	items := make([]string, 0, len(arr))
	for _, v := range arr {
		s, err := e.encodeInlineValue(v)
		if err != nil {
			return "", err
		}
		items = append(items, s)
	}
	return "[" + strings.Join(items, ",") + "]", nil
}

func encodeScalar(v Value) (string, error) {
	switch val := v.(type) {
	case nil:
		return "null", nil
	case bool:
		if val {
			return "T", nil
		}
		return "F", nil
	case int:
		return strconv.FormatInt(int64(val), 10), nil
	case int8:
		return strconv.FormatInt(int64(val), 10), nil
	case int16:
		return strconv.FormatInt(int64(val), 10), nil
	case int32:
		return strconv.FormatInt(int64(val), 10), nil
	case int64:
		return strconv.FormatInt(val, 10), nil
	case uint:
		return strconv.FormatUint(uint64(val), 10), nil
	case uint8:
		return strconv.FormatUint(uint64(val), 10), nil
	case uint16:
		return strconv.FormatUint(uint64(val), 10), nil
	case uint32:
		return strconv.FormatUint(uint64(val), 10), nil
	case uint64:
		return strconv.FormatUint(val, 10), nil
	case float32:
		if math.IsNaN(float64(val)) || math.IsInf(float64(val), 0) {
			return "null", nil
		}
		s := strconv.FormatFloat(float64(val), 'f', -1, 32)
		return s, nil
	case float64:
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return "null", nil
		}
		s := strconv.FormatFloat(val, 'f', -1, 64)
		return s, nil
	case string:
		return quoteString(val), nil
	default:
		return "", fmt.Errorf("zon: unsupported scalar type %T", v)
	}
}

var numberRegex = regexp.MustCompile(`^-?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

func quoteString(s string) string {
	if s == "" {
		return `""`
	}

	// Check if safe (unquoted string pattern: [a-zA-Z0-9_\-\.]+)
	safe := true
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			safe = false
			break
		}
	}

	// Check if it looks like a pure number
	if numberRegex.MatchString(s) {
		safe = false
	}

	// Check if it's a keyword
	lower := strings.ToLower(s)
	if lower == "t" || lower == "f" || lower == "true" || lower == "false" || lower == "null" || lower == "none" || lower == "nil" {
		safe = false
	}

	if safe {
		return s
	}

	// Escape and quote
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			sb.WriteString(`\\`)
		case '"':
			sb.WriteString(`\"`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			sb.WriteRune(r)
		}
	}
	sb.WriteByte('"')
	return sb.String()
}
