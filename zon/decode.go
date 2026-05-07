package zon

import (
	"fmt"
	"strconv"
	"strings"
)

// Unmarshal parses ZON-encoded data into a Go value using the default decoder.
func Unmarshal(data []byte) (Value, error) {
	return Decode(string(data))
}

// Decode parses a ZON document string into a Go value using the default decoder.
func Decode(s string) (Value, error) {
	return (&Decoder{}).Decode(s)
}

// Decoder parses ZON text into Go values.
type Decoder struct {
	// Mode controls boolean literals: ModeCompact accepts T/F (default);
	// ModeLLMOptimized accepts true/false. Both modes accept the other form
	// for resilience when decoding unknown sources.
	Mode EncodingMode
}

// Decode parses s into a Value (map[string]any, []any, or a scalar).
func (d *Decoder) Decode(s string) (Value, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("zon: empty input")
	}
	p := &zonParser{s: s, d: d}
	return p.parseDocument()
}

type zonParser struct {
	s string
	i int
	d *Decoder
}

func (p *zonParser) parseDocument() (Value, error) {
	// Single-line root: full value, or one metadata field (key:value / key{...} / key[...])
	if !strings.Contains(p.s, "\n") {
		if isTableHeaderLine(p.s) {
			return nil, fmt.Errorf("zon: table header requires data rows")
		}
		sub := &zonParser{s: p.s, i: 0, d: p.d}
		if v, err := sub.parseValue(); err == nil {
			sub.skipSpace()
			if sub.i == len(sub.s) {
				return v, nil
			}
		}
		if k, v, err := parseMetadataLine(p.s, p.d); err == nil {
			return map[string]any{k: v}, nil
		}
		sub2 := &zonParser{s: p.s, i: 0, d: p.d}
		return sub2.parseValue()
	}

	lines := strings.Split(p.s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], "\r")
	}

	// Readable mode (indented YAML-like): not supported yet
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimLeft(ln, " "), "- ") {
			return nil, fmt.Errorf("zon: readable / list-style layout is not supported by Decode")
		}
		if len(ln) > 0 && (ln[0] == ' ' || ln[0] == '\t') {
			return nil, fmt.Errorf("zon: indented readable layout is not supported by Decode")
		}
	}

	sections := splitDoubleBlank(lines)
	if len(sections) == 0 {
		return nil, fmt.Errorf("zon: no content")
	}

	first := sections[0]
	if len(first) == 0 {
		return nil, fmt.Errorf("zon: invalid blank leading section")
	}

	// Entire document is one table (optional dict lines), single section
	if len(sections) == 1 {
		if v, ok, err := p.tryDecodeStandaloneTableSection(first); ok {
			return v, err
		} else if err != nil {
			return nil, err
		}
	}

	root := make(map[string]any)
	var pos int

	// Parse metadata from first section until we hit a table header (same section)
	for pos < len(first) {
		ln := strings.TrimSpace(first[pos])
		if ln == "" {
			pos++
			continue
		}
		if isTableHeaderLine(ln) {
			tab, err := p.parseTableParagraph(first[pos:], "", root)
			if err != nil {
				return nil, err
			}
			if err := mergeTableIntoRoot(root, tab); err != nil {
				return nil, err
			}
			pos = len(first)
			break
		}
		if isDictDefLine(ln) {
			return nil, fmt.Errorf("zon: dictionary line without table header")
		}
		k, v, err := parseMetadataLine(ln, p.d)
		if err != nil {
			return nil, err
		}
		root[k] = v
		pos++
	}

	// Remaining lines in first section after a table (should not happen if table consumed rest)
	if pos < len(first) {
		for pos < len(first) {
			ln := strings.TrimSpace(first[pos])
			if ln == "" {
				pos++
				continue
			}
			if isTableHeaderLine(ln) {
				tab, err := p.parseTableParagraph(first[pos:], "", root)
				if err != nil {
					return nil, err
				}
				if err := mergeTableIntoRoot(root, tab); err != nil {
					return nil, err
				}
				pos = len(first)
				break
			}
			k, v, err := parseMetadataLine(ln, p.d)
			if err != nil {
				return nil, err
			}
			root[k] = v
			pos++
		}
	}

	for si := 1; si < len(sections); si++ {
		sec := sections[si]
		if len(sec) == 0 {
			continue
		}
		tab, err := p.parseTableParagraph(sec, "", root)
		if err != nil {
			return nil, err
		}
		if err := mergeTableIntoRoot(root, tab); err != nil {
			return nil, err
		}
	}

	if len(root) == 0 {
		return nil, fmt.Errorf("zon: empty object")
	}
	return root, nil
}

func mergeTableIntoRoot(root map[string]any, tab tableParseResult) error {
	if tab.key == "" {
		return fmt.Errorf("zon: root-level table in multi-section document is not supported")
	}
	if _, exists := root[tab.key]; exists {
		return fmt.Errorf("zon: duplicate key %q", tab.key)
	}
	root[tab.key] = tab.rows
	return nil
}

type tableParseResult struct {
	key  string
	rows []Value
}

func splitDoubleBlank(lines []string) [][]string {
	var sections [][]string
	var cur []string
	for _, ln := range lines {
		if strings.TrimSpace(ln) == "" {
			if len(cur) > 0 {
				sections = append(sections, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, ln)
	}
	if len(cur) > 0 {
		sections = append(sections, cur)
	}
	return sections
}

func isTableHeaderLine(line string) bool {
	return strings.Contains(line, "@(")
}

// Dictionary definition: col[N]:v1,v2,... (N decimal)
func isDictDefLine(line string) bool {
	i := strings.Index(line, "[")
	if i <= 0 {
		return false
	}
	j := strings.Index(line[i+1:], "]:")
	if j < 0 {
		return false
	}
	j += i + 1
	inner := line[i+1 : j]
	for _, c := range inner {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(inner) > 0 && strings.HasPrefix(line[j:], "]:")
}

func parseMetadataLine(line string, d *Decoder) (key string, val Value, err error) {
	sub := &zonParser{s: line, i: 0, d: d}
	key, err = sub.parseKeyToken()
	if err != nil {
		return "", nil, err
	}
	if sub.i >= len(sub.s) {
		return "", nil, fmt.Errorf("zon: missing value after key %q", key)
	}
	switch sub.s[sub.i] {
	case '{':
		val, err = sub.parseInlineObject()
	case '[':
		val, err = sub.parseBracketValueAfterKey()
	default:
		if sub.s[sub.i] != ':' {
			return "", nil, fmt.Errorf("zon: expected ':', '{', or '[' after key %q", key)
		}
		sub.i++
		val, err = sub.parseValue()
	}
	if err != nil {
		return "", nil, err
	}
	sub.skipSpace()
	if sub.i != len(sub.s) {
		return "", nil, fmt.Errorf("zon: trailing data after value in line")
	}
	return key, val, nil
}

// After key, positioned at '[' — decide array vs malformed dict marker
func (p *zonParser) parseBracketValueAfterKey() (Value, error) {
	bracketStart := p.i
	p.i++ // past '['
	j := bracketStart + 1
	for j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
		j++
	}
	if j < len(p.s) && p.s[j] == ']' && j+1 < len(p.s) && p.s[j+1] == ':' {
		return nil, fmt.Errorf("zon: invalid metadata line (dictionary-style after key)")
	}
	p.i = bracketStart
	return p.parseInlineArray()
}

func (p *zonParser) parseKeyToken() (string, error) {
	p.skipSpace()
	if p.i >= len(p.s) {
		return "", fmt.Errorf("zon: expected key")
	}
	if p.s[p.i] == '"' {
		return p.parseQuotedString()
	}
	start := p.i
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == ':' || c == '{' || c == '[' {
			break
		}
		if !isSafeKeyByte(c) {
			return "", fmt.Errorf("zon: invalid unquoted key byte %q", c)
		}
		p.i++
	}
	if p.i == start {
		return "", fmt.Errorf("zon: empty key")
	}
	return p.s[start:p.i], nil
}

func isSafeKeyByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
		c == '_' || c == '-' || c == '.'
}

func (p *zonParser) skipSpace() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

func (p *zonParser) parseValue() (Value, error) {
	p.skipSpace()
	if p.i >= len(p.s) {
		return nil, fmt.Errorf("zon: expected value")
	}
	switch p.s[p.i] {
	case '{':
		return p.parseInlineObject()
	case '[':
		return p.parseInlineArray()
	case '"':
		return p.parseQuotedStringValue()
	default:
		return p.parseBareToken()
	}
}

func (p *zonParser) parseBareToken() (Value, error) {
	start := p.i
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == ',' || c == '}' || c == ']' || c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			break
		}
		p.i++
	}
	tok := p.s[start:p.i]
	if tok == "" {
		return nil, fmt.Errorf("zon: empty token")
	}
	return parseScalarToken(tok)
}

func parseScalarToken(tok string) (Value, error) {
	switch tok {
	case "null", "none", "nil":
		return nil, nil
	case "T":
		return true, nil
	case "F":
		return false, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	if strings.Contains(tok, ".") || strings.Contains(strings.ToLower(tok), "e") {
		f, err := strconv.ParseFloat(tok, 64)
		if err == nil {
			return f, nil
		}
	}
	if n, err := strconv.ParseInt(tok, 10, 64); err == nil {
		return n, nil
	}
	if isBarewordZONString(tok) {
		return tok, nil
	}
	return nil, fmt.Errorf("zon: bad token %q", tok)
}

// isBarewordZONString reports whether tok may appear as an unquoted ZON string
// (same safety rule as Encoder.quoteString).
func isBarewordZONString(tok string) bool {
	if tok == "" {
		return false
	}
	for _, r := range tok {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	if numberRegex.MatchString(tok) {
		return false
	}
	lower := strings.ToLower(tok)
	if lower == "t" || lower == "f" || lower == "true" || lower == "false" || lower == "null" || lower == "none" || lower == "nil" {
		return false
	}
	return true
}

func (p *zonParser) parseQuotedStringValue() (string, error) {
	s, err := p.parseQuotedString()
	if err != nil {
		return "", err
	}
	return s, nil
}

func (p *zonParser) parseQuotedString() (string, error) {
	if p.i >= len(p.s) || p.s[p.i] != '"' {
		return "", fmt.Errorf("zon: expected '\"'")
	}
	p.i++
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		if c == '"' {
			p.i++
			return b.String(), nil
		}
		if c == '\\' {
			p.i++
			if p.i >= len(p.s) {
				return "", fmt.Errorf("zon: unterminated string escape")
			}
			switch p.s[p.i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '\\', '"':
				b.WriteByte(p.s[p.i])
			default:
				b.WriteByte(p.s[p.i])
			}
			p.i++
			continue
		}
		b.WriteByte(c)
		p.i++
	}
	return "", fmt.Errorf("zon: unterminated string")
}

func (p *zonParser) parseInlineObject() (Value, error) {
	if p.s[p.i] != '{' {
		return nil, fmt.Errorf("zon: expected '{'")
	}
	p.i++
	obj := make(map[string]any)
	for {
		p.skipSpace()
		if p.i < len(p.s) && p.s[p.i] == '}' {
			p.i++
			return obj, nil
		}
		key, err := p.parseKeyToken()
		if err != nil {
			return nil, err
		}
		p.skipSpace()
		if p.i < len(p.s) && p.s[p.i] == '}' {
			return nil, fmt.Errorf("zon: missing value for key %q", key)
		}
		var val Value
		switch p.s[p.i] {
		case '{':
			val, err = p.parseInlineObject()
		case '[':
			val, err = p.parseInlineArray()
		case ':':
			p.i++
			val, err = p.parseValue()
		default:
			return nil, fmt.Errorf("zon: expected ':', '{', or '[' after key %q in object", key)
		}
		if err != nil {
			return nil, err
		}
		obj[key] = val
		p.skipSpace()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
			continue
		}
		if p.i < len(p.s) && p.s[p.i] == '}' {
			p.i++
			return obj, nil
		}
		return nil, fmt.Errorf("zon: expected ',' or '}}' in object")
	}
}

func (p *zonParser) parseInlineArray() (Value, error) {
	if p.s[p.i] != '[' {
		return nil, fmt.Errorf("zon: expected '['")
	}
	p.i++
	var elems []Value
	for {
		p.skipSpace()
		if p.i < len(p.s) && p.s[p.i] == ']' {
			p.i++
			return elems, nil
		}
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		elems = append(elems, v)
		p.skipSpace()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
			continue
		}
		if p.i < len(p.s) && p.s[p.i] == ']' {
			p.i++
			return elems, nil
		}
		return nil, fmt.Errorf("zon: expected ',' or ']' in array")
	}
}

// --- Table parsing ---

func (p *zonParser) parseTableParagraph(lines []string, forcedKey string, root map[string]any) (tableParseResult, error) {
	var dicts map[string][]string
	var headerIdx int
	for headerIdx < len(lines) {
		ln := strings.TrimSpace(lines[headerIdx])
		if ln == "" {
			headerIdx++
			continue
		}
		if isDictDefLine(ln) {
			if dicts == nil {
				dicts = make(map[string][]string)
			}
			col, vals, err := parseDictDefLine(ln)
			if err != nil {
				return tableParseResult{}, err
			}
			dicts[col] = vals
			headerIdx++
			continue
		}
		if isTableHeaderLine(ln) {
			break
		}
		return tableParseResult{}, fmt.Errorf("zon: expected table header or dict line, got %q", ln)
	}
	if headerIdx >= len(lines) {
		return tableParseResult{}, fmt.Errorf("zon: missing table header")
	}
	header := strings.TrimSpace(lines[headerIdx])
	tkey, nRows, colPart, err := parseTableHeader(header)
	if err != nil {
		return tableParseResult{}, err
	}
	if forcedKey != "" {
		tkey = forcedKey
	}
	cols, deltaCols, err := parseColumnSpec(colPart)
	if err != nil {
		return tableParseResult{}, err
	}
	dataLines := lines[headerIdx+1:]
	if len(dataLines) < nRows {
		return tableParseResult{}, fmt.Errorf("zon: table wants %d rows, have %d", nRows, len(dataLines))
	}
	rows := make([]Value, 0, nRows)
	var prevDelta []int64 // per column absolute last value for delta decode
	if len(deltaCols) > 0 {
		prevDelta = make([]int64, len(cols))
		for i := range prevDelta {
			prevDelta[i] = 0
		}
	}
	for r := 0; r < nRows; r++ {
		rowLn := strings.TrimSpace(dataLines[r])
		if rowLn == "" {
			return tableParseResult{}, fmt.Errorf("zon: empty table row")
		}
		tokens, err := splitAtCommaDepth(rowLn)
		if err != nil {
			return tableParseResult{}, err
		}
		flat := make(map[string]any)
		ti := 0
		for ci, col := range cols {
			if ti >= len(tokens) {
				return tableParseResult{}, fmt.Errorf("zon: row %d: not enough cells", r)
			}
			tok := strings.TrimSpace(tokens[ti])
			ti++
			var cell Value
			if deltaCols[ci] {
				cell, err = decodeDeltaCell(tok, r, &prevDelta[ci])
				if err != nil {
					return tableParseResult{}, fmt.Errorf("row %d col %s: %w", r, col, err)
				}
			} else if dict, ok := dicts[col]; ok {
				cell, err = decodeDictCell(tok, dict)
				if err != nil {
					return tableParseResult{}, fmt.Errorf("row %d col %s: %w", r, col, err)
				}
			} else {
				cell, err = parseCellValue(tok, p.d)
				if err != nil {
					return tableParseResult{}, fmt.Errorf("row %d col %s: %w", r, col, err)
				}
			}
			flat[col] = cell
		}
		for ti < len(tokens) {
			opt := strings.TrimSpace(tokens[ti])
			ti++
			k, vstr, ok := splitSparseKV(opt)
			if !ok {
				return tableParseResult{}, fmt.Errorf("zon: row %d: bad sparse tail %q", r, opt)
			}
			v, err := parseCellValue(vstr, p.d)
			if err != nil {
				return tableParseResult{}, err
			}
			flat[k] = v
		}
		rows = append(rows, unflattenDotKeys(flat))
	}
	if len(dataLines) > nRows {
		// trailing blank lines ok
		for _, extra := range dataLines[nRows:] {
			if strings.TrimSpace(extra) != "" {
				return tableParseResult{}, fmt.Errorf("zon: extra data after table rows")
			}
		}
	}
	return tableParseResult{key: tkey, rows: rows}, nil
}

func splitSparseKV(s string) (key, val string, ok bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			depth := 0
			inStr := false
			esc := false
			for j := 0; j < i; j++ {
				c := s[j]
				if inStr {
					if esc {
						esc = false
						continue
					}
					if c == '\\' {
						esc = true
						continue
					}
					if c == '"' {
						inStr = false
					}
					continue
				}
				switch c {
				case '"':
					inStr = true
				case '{', '[':
					depth++
				case '}', ']':
					depth--
				}
			}
			if depth == 0 && !inStr {
				return s[:i], s[i+1:], true
			}
		}
	}
	return "", "", false
}

func decodeDeltaCell(tok string, rowIdx int, prev *int64) (Value, error) {
	if tok == "null" {
		return nil, nil
	}
	if rowIdx == 0 {
		n, err := strconv.ParseInt(tok, 10, 64)
		if err != nil {
			return nil, err
		}
		*prev = n
		return n, nil
	}
	if strings.HasPrefix(tok, "+") {
		d, err := strconv.ParseInt(tok[1:], 10, 64)
		if err != nil {
			return nil, err
		}
		*prev += d
		return *prev, nil
	}
	if len(tok) > 0 && tok[0] == '-' {
		d, err := strconv.ParseInt(tok, 10, 64)
		if err != nil {
			return nil, err
		}
		*prev += d
		return *prev, nil
	}
	n, err := strconv.ParseInt(tok, 10, 64)
	if err != nil {
		return nil, err
	}
	*prev = n
	return n, nil
}

func decodeDictCell(tok string, dict []string) (Value, error) {
	if tok == "null" {
		return nil, nil
	}
	idx, err := strconv.Atoi(tok)
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= len(dict) {
		return nil, fmt.Errorf("dict index %d out of range", idx)
	}
	return dict[idx], nil
}

func parseCellValue(s string, d *Decoder) (Value, error) {
	sub := &zonParser{s: strings.TrimSpace(s), i: 0, d: d}
	return sub.parseValue()
}

func parseDictDefLine(line string) (col string, vals []string, err error) {
	i := strings.Index(line, "[")
	if i <= 0 {
		return "", nil, fmt.Errorf("zon: bad dict line")
	}
	j := strings.Index(line[i:], "]:")
	if j < 0 {
		return "", nil, fmt.Errorf("zon: bad dict line")
	}
	j += i
	col = line[:i]
	rest := line[j+2:]
	vals, err = splitCommaListStrings(rest)
	if err != nil {
		return "", nil, err
	}
	return col, vals, nil
}

func splitCommaListStrings(rest string) ([]string, error) {
	parts, err := splitAtCommaDepth(rest)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s, err := parseDictElementString(strings.TrimSpace(p))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func parseDictElementString(s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("zon: empty dictionary entry")
	}
	if s[0] == '"' {
		z := &zonParser{s: s, i: 0, d: nil}
		return z.parseQuotedString()
	}
	return s, nil
}

func parseTableHeader(line string) (tableKey string, n int, colPart string, err error) {
	idx := strings.Index(line, "@(")
	if idx < 0 {
		return "", 0, "", fmt.Errorf("zon: not a table header")
	}
	prefix := line[:idx]
	if strings.HasSuffix(prefix, ":") {
		tableKey = strings.TrimSuffix(prefix, ":")
	} else if prefix != "" {
		return "", 0, "", fmt.Errorf("zon: bad prefix before @(")
	}
	rest := line[idx+2:]
	closep := strings.Index(rest, ")")
	if closep < 0 {
		return "", 0, "", fmt.Errorf("zon: unclosed @(")
	}
	nStr := rest[:closep]
	n, err = strconv.Atoi(strings.TrimSpace(nStr))
	if err != nil {
		return "", 0, "", fmt.Errorf("zon: bad row count: %w", err)
	}
	after := rest[closep+1:]
	if !strings.HasPrefix(after, ":") {
		return "", 0, "", fmt.Errorf("zon: expected ':' after @(%d)", n)
	}
	colPart = strings.TrimSpace(after[1:])
	return tableKey, n, colPart, nil
}

func parseColumnSpec(colPart string) (cols []string, delta []bool, err error) {
	if colPart == "" {
		return nil, nil, fmt.Errorf("zon: empty column list")
	}
	parts, err := splitAtCommaDepth(colPart)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if strings.HasSuffix(p, ":delta") {
			cols = append(cols, strings.TrimSuffix(p, ":delta"))
			delta = append(delta, true)
		} else {
			cols = append(cols, p)
			delta = append(delta, false)
		}
	}
	return cols, delta, nil
}

func splitAtCommaDepth(s string) ([]string, error) {
	var out []string
	depth := 0
	inStr := false
	esc := false
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if c == '\\' {
				esc = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return nil, fmt.Errorf("zon: unmatched closing bracket")
			}
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	if depth != 0 {
		return nil, fmt.Errorf("zon: unclosed bracket in %q", s)
	}
	return out, nil
}

func unflattenDotKeys(flat map[string]any) map[string]any {
	root := make(map[string]any)
	for k, v := range flat {
		if !strings.Contains(k, ".") {
			root[k] = v
			continue
		}
		parts := strings.Split(k, ".")
		cur := root
		for i := 0; i < len(parts)-1; i++ {
			p := parts[i]
			nxt, ok := cur[p].(map[string]any)
			if !ok {
				nxt = make(map[string]any)
				cur[p] = nxt
			}
			cur = nxt
		}
		cur[parts[len(parts)-1]] = v
	}
	return root
}

// tryDecodeStandaloneTableSection reports whether lines are only optional dictionary
// definitions followed by one ZON table (no other metadata). The returned value is
// either a root []any (anonymous table) or map[string]any with a single table key.
func (p *zonParser) tryDecodeStandaloneTableSection(lines []string) (v Value, ok bool, err error) {
	for _, ln := range lines {
		s := strings.TrimSpace(ln)
		if s == "" {
			continue
		}
		if isDictDefLine(s) {
			continue
		}
		if isTableHeaderLine(s) {
			res, err := p.parseTableParagraph(lines, "", nil)
			if err != nil {
				return nil, true, err
			}
			if res.key == "" {
				return res.rows, true, nil
			}
			return map[string]any{res.key: res.rows}, true, nil
		}
		return nil, false, nil
	}
	return nil, false, nil
}