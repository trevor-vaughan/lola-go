package fsx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

// TOMLRefusal is a TOML file whose tables lola cannot edit without rewriting bytes it did not
// write; Reason says what it found and what lola edits.
type TOMLRefusal struct{ Reason string }

func (e *TOMLRefusal) Error() string { return e.Reason }

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// IsTOML reports whether p names a TOML file: a keyed artifact or server map in one is a table,
// not a JSON member.
func IsTOML(p string) bool { return strings.EqualFold(filepath.Ext(p), ".toml") }

// tomlSpan is the bytes of one table: from its header's line start to the end of the line of
// its last key, offsets into the whole file (BOM included). Comment and blank lines after that
// belong to what follows.
type tomlSpan struct{ start, end int }

// tomlLayout is where each table under one map of tables lives in a file, and the file decoded.
type tomlLayout struct {
	names []string              // in order of first appearance
	spans map[string][]tomlSpan // name → its table and subtables, in file order
	body  int                   // the length of a leading UTF-8 BOM, else 0
	eol   string                // "\r\n" when the file's first line ends so, else "\n"
	doc   map[string]any
}

// locate reads b's tables under mapPath (each [<mapPath>.<name>] and its subtables). It refuses
// (TOMLRefusal) a layout it cannot edit by splicing whole tables: the map or a server written
// inline, dotted keys reaching into it, an array of tables over it, a server header written twice.
func locate(b []byte, mapPath []string) (*tomlLayout, error) {
	l := &tomlLayout{spans: map[string][]tomlSpan{}, eol: "\n", doc: map[string]any{}}
	body := b
	if bytes.HasPrefix(b, utf8BOM) {
		l.body, body = len(utf8BOM), b[len(utf8BOM):]
	}
	if i := bytes.IndexByte(body, '\n'); i > 0 && body[i-1] == '\r' {
		l.eol = "\r\n"
	}
	m := tomlPath(mapPath)
	refuse := func(format string, args ...any) error {
		return &TOMLRefusal{Reason: fmt.Sprintf(format, args...) + "; lola edits only [" + m + ".<name>] tables with plain keys"}
	}
	lineEnd := func(from int) int {
		if i := bytes.IndexByte(body[from:], '\n'); i >= 0 {
			return from + i + 1
		}
		return len(body)
	}
	var p unstable.Parser
	p.Reset(body)
	var table []string // the path of the current [table] or [[array]], nil at the root
	open := ""         // the server whose table the current keys extend, "" for none
	headers := map[string]bool{}
	for p.NextExpression() {
		e := p.Expression()
		var parts []string
		start, end := -1, 0
		for it := e.Key(); it.Next(); {
			k := it.Node()
			if start < 0 {
				start = int(k.Raw.Offset)
			}
			end = int(k.Raw.Offset + k.Raw.Length)
			parts = append(parts, string(k.Data))
		}
		switch e.Kind {
		case unstable.Table:
			table, open = parts, ""
			if !hasPrefix(parts, mapPath) || len(parts) == len(mapPath) {
				continue
			}
			name := parts[len(mapPath)]
			if len(parts) == len(mapPath)+1 {
				if headers[name] {
					return nil, refuse("server %s is defined twice", shownKey(name))
				}
				headers[name] = true
			}
			if _, seen := l.spans[name]; !seen {
				l.names = append(l.names, name)
			}
			open = name
			s := tomlSpan{start: l.body + bytes.LastIndexByte(body[:start], '\n') + 1, end: l.body + lineEnd(end)}
			l.spans[name] = append(l.spans[name], s)
		case unstable.ArrayTable:
			table, open = parts, ""
			if hasPrefix(parts, mapPath) || hasPrefix(mapPath, parts) {
				return nil, refuse("[[%s]] makes %s an array of tables", untrusted.Text(tomlPath(parts), untrusted.MaxName), m)
			}
		case unstable.KeyValue:
			full := slices.Concat(table, parts)
			switch {
			case hasPrefix(mapPath, full):
				return nil, refuse("%s is written as an inline value", untrusted.Text(tomlPath(full), untrusted.MaxName))
			case !hasPrefix(full, mapPath):
			case open != "" && len(parts) == 1:
				spans := l.spans[open]
				spans[len(spans)-1].end = l.body + lineEnd(int(e.Raw.Offset+e.Raw.Length))
			case len(table) == len(mapPath) && len(parts) == 1:
				return nil, refuse("server %s is written inline in [%s]", shownKey(parts[0]), m)
			default:
				return nil, refuse("dotted key %s defines part of %s", untrusted.Text(tomlPath(parts), untrusted.MaxName), m)
			}
		}
	}
	if err := p.Error(); err != nil {
		return nil, fmt.Errorf("does not parse as TOML: %w", err)
	}
	if _, err := toml.Decode(string(b), &l.doc); err != nil {
		return nil, fmt.Errorf("does not parse as TOML: %w", err)
	}
	return l, nil
}

func hasPrefix(s, prefix []string) bool {
	return len(s) >= len(prefix) && slices.Equal(s[:len(prefix)], prefix)
}

// tomlPointer splits ptr into the path of a map of tables and one name in it.
func tomlPointer(ptr string) ([]string, string, error) {
	toks, err := JSONPointerTokens(ptr)
	if err != nil {
		return nil, "", err
	}
	if len(toks) < 2 {
		return nil, "", fmt.Errorf("%q names no table under a table", ptr)
	}
	return toks[:len(toks)-1], toks[len(toks)-1], nil
}

// tomlLookup is the value at path in a decoded document.
func tomlLookup(doc map[string]any, path []string) (any, bool) {
	var cur any = doc
	for _, k := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[k]; !ok {
			return nil, false
		}
	}
	return cur, true
}

// tomlJSON is a decoded TOML value as canonical JSON, the form hashes and comparisons use.
func tomlJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return CanonicalJSON(raw)
}

// TOMLGet returns the canonical JSON of the table at ptr (/<map>/<name>), with its subtables.
func TOMLGet(b []byte, ptr string) ([]byte, bool, error) {
	mapPath, name, err := tomlPointer(ptr)
	if err != nil {
		return nil, false, err
	}
	l, err := locate(b, mapPath)
	if err != nil {
		return nil, false, err
	}
	v, found := tomlLookup(l.doc, slices.Concat(mapPath, []string{name}))
	if !found {
		return nil, false, nil
	}
	c, err := tomlJSON(v)
	return c, err == nil, err
}

// TOMLMembers lists the tables under the table at ptr in the order they first appear, each
// value canonical JSON.
func TOMLMembers(b []byte, ptr string) ([]JSONMember, error) {
	mapPath, err := JSONPointerTokens(ptr)
	if err != nil {
		return nil, err
	}
	l, err := locate(b, mapPath)
	if err != nil {
		return nil, err
	}
	var out []JSONMember
	for _, name := range l.names {
		v, found := tomlLookup(l.doc, slices.Concat(mapPath, []string{name}))
		if !found {
			return nil, fmt.Errorf("server %s has a table but does not decode as one", shownKey(name))
		}
		c, err := tomlJSON(v)
		if err != nil {
			return nil, err
		}
		out = append(out, JSONMember{Name: name, Value: c})
	}
	return out, nil
}

// bareKey is a TOML key that needs no quotes.
func bareKey(k string) bool {
	return k != "" && strings.IndexFunc(k, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-'
	}) < 0
}

// tomlKey is k as a TOML key: bare when it can be, else a basic string.
func tomlKey(k string) string {
	if bareKey(k) {
		return k
	}
	return tomlString(k)
}

// tomlPath is a dotted TOML key.
func tomlPath(parts []string) string {
	keys := make([]string, len(parts))
	for i, p := range parts {
		keys[i] = tomlKey(p)
	}
	return strings.Join(keys, ".")
}

// shownKey is a key from a file as a message shows it.
func shownKey(k string) string { return untrusted.Text(tomlKey(k), untrusted.MaxName) }

// tomlString is s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				b.WriteString(`\u` + fmt.Sprintf("%04X", r))
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// TOMLSet writes the table at ptr (/<map>/<name>) from value, a JSON object: in place of the
// name's first table, removing its other parts, or appended after a blank line. Keys are sorted;
// objects inside become inline tables. Every byte outside the edited spans is kept; the result
// must read back as value at ptr and as the same document everywhere else.
func TOMLSet(b []byte, ptr string, value []byte) ([]byte, error) {
	mapPath, name, err := tomlPointer(ptr)
	if err != nil {
		return nil, err
	}
	l, err := locate(b, mapPath)
	if err != nil {
		return nil, err
	}
	table, err := renderTOMLTable(slices.Concat(mapPath, []string{name}), value, l.eol)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(b)
	spans := l.spans[name]
	if len(spans) == 0 {
		if len(out) > l.body {
			if !bytes.HasSuffix(out, []byte("\n")) {
				out = append(out, l.eol...)
			}
			out = append(out, l.eol...)
		}
		out = append(out, table...)
	} else {
		for i := len(spans) - 1; i > 0; i-- {
			out = cut(out, spans[i], l.body)
		}
		out = slices.Concat(out[:spans[0].start], table, out[spans[0].end:])
	}
	return verifyTOML(l, out, mapPath, name, table)
}

// TOMLDelete removes every part of the table at ptr, last first. A missing table is not an error.
func TOMLDelete(b []byte, ptr string) ([]byte, error) {
	mapPath, name, err := tomlPointer(ptr)
	if err != nil {
		return nil, err
	}
	l, err := locate(b, mapPath)
	if err != nil {
		return nil, err
	}
	spans := l.spans[name]
	if len(spans) == 0 {
		return b, nil
	}
	out := slices.Clone(b)
	for _, s := range slices.Backward(spans) {
		out = cut(out, s, l.body)
	}
	return verifyTOML(l, out, mapPath, name, nil)
}

// cut removes span s from b, with the blank line before it when a blank line or the end of the
// file follows it: the separator TOMLSet put before an appended table.
func cut(b []byte, s tomlSpan, body int) []byte {
	start, rest := s.start, b[s.end:]
	if len(rest) == 0 || rest[0] == '\n' || bytes.HasPrefix(rest, []byte("\r\n")) {
		start -= blankBefore(b[body:start])
	}
	return slices.Concat(b[:start], rest)
}

// blankBefore is the length of the line break that closes an empty last line of b, else 0.
func blankBefore(b []byte) int {
	for _, eol := range []string{"\r\n", "\n"} {
		if line, ok := bytes.CutSuffix(b, []byte(eol)); ok && bytes.HasSuffix(line, []byte("\n")) {
			return len(eol)
		}
	}
	return 0
}

// verifyTOML reads out again: it must parse in a layout lola can edit, hold at name a table that
// renders as table byte for byte (or no table there when table is nil), and otherwise encode
// exactly as before did. Comparing renderings and encodings, not decoded values, keeps every
// integer exact and a nan equal to itself.
func verifyTOML(before *tomlLayout, out []byte, mapPath []string, name string, table []byte) ([]byte, error) {
	full := slices.Concat(mapPath, []string{name})
	unchanged := func(err error) error {
		return errs.WithHints(err,
			"lola did not change the file; edit ["+untrusted.Text(tomlPath(full), untrusted.MaxName)+"] in it by hand",
			"this is a bug in lola, not in your file: please report it, with the file's layout and the server's keys (leave out secrets)")
	}
	after, err := locate(out, mapPath)
	if err != nil {
		return nil, unchanged(fmt.Errorf("the edited file would not read back: %w", err))
	}
	got, found := tomlLookup(after.doc, full)
	switch {
	case table == nil && found:
		return nil, unchanged(errors.New("the edit would leave server " + shownKey(name) + " in place"))
	case table != nil:
		raw, err := json.Marshal(got)
		var again []byte
		if found && err == nil {
			again, err = renderTOMLTable(full, raw, before.eol)
		}
		if !found || err != nil || !bytes.Equal(again, table) {
			return nil, unchanged(errors.New("server " + shownKey(name) + " would not read back as written"))
		}
	}
	without(before.doc, full)
	without(after.doc, full)
	var was, is bytes.Buffer
	if err := toml.NewEncoder(&was).Encode(before.doc); err != nil {
		return nil, unchanged(fmt.Errorf("the settings outside server %s would not encode: %w", shownKey(name), err))
	}
	if err := toml.NewEncoder(&is).Encode(after.doc); err != nil {
		return nil, unchanged(fmt.Errorf("the edited settings outside server %s would not encode: %w", shownKey(name), err))
	}
	if !bytes.Equal(was.Bytes(), is.Bytes()) {
		return nil, unchanged(errors.New("the edit would change settings outside server " + shownKey(name)))
	}
	return out, nil
}

// without deletes path from doc, then each table along it left empty, deepest first: the
// document as it would read had path never been written.
func without(doc map[string]any, path []string) {
	if len(path) == 1 {
		delete(doc, path[0])
		return
	}
	sub, ok := doc[path[0]].(map[string]any)
	if !ok {
		return
	}
	without(sub, path[1:])
	if len(sub) == 0 {
		delete(doc, path[0])
	}
}

// renderTOMLTable is the table at path written from value, a JSON object, with eol line breaks.
func renderTOMLTable(path []string, value []byte, eol string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(value))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("a TOML table is written from one JSON object, with nothing after it")
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("a TOML table is written from a JSON object")
	}
	var b strings.Builder
	b.WriteString("[" + tomlPath(path) + "]" + eol)
	for _, k := range slices.Sorted(maps.Keys(obj)) {
		s, err := tomlValue(obj[k])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", untrusted.Text(k, untrusted.MaxName), err)
		}
		b.WriteString(tomlKey(k) + " = " + s + eol)
	}
	return []byte(b.String()), nil
}

// tomlValue is one JSON value (decoded with UseNumber) as a TOML value on one line.
func tomlValue(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return tomlString(x), nil
	case bool:
		return strconv.FormatBool(x), nil
	case json.Number:
		n, err := x.Int64()
		if err != nil {
			return "", fmt.Errorf("%s is not an integer TOML holds; lola writes to TOML only integers within 64 bits, with no fraction or exponent", x)
		}
		return strconv.FormatInt(n, 10), nil
	case []any:
		items := make([]string, len(x))
		for i, e := range x {
			s, err := tomlValue(e)
			if err != nil {
				return "", err
			}
			items[i] = s
		}
		return "[" + strings.Join(items, ", ") + "]", nil
	case map[string]any:
		if len(x) == 0 {
			return "{}", nil
		}
		var items []string
		for _, k := range slices.Sorted(maps.Keys(x)) {
			s, err := tomlValue(x[k])
			if err != nil {
				return "", err
			}
			items = append(items, tomlKey(k)+" = "+s)
		}
		return "{ " + strings.Join(items, ", ") + " }", nil
	}
	return "", errors.New("TOML has no null")
}
