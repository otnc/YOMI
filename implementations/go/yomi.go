// Package yomi is the reference implementation of YOMI, the Open IME Dictionary Format (draft 0.2). It reads and writes YOMI files and converts between them and existing dictionary formats. Values that an output cannot hold are reported, never dropped without notice. See ../../SPEC.md.
//
// Use [Convert] for whole files:
//
//	result, err := yomi.Convert(data, yomi.Options{To: "mozc"})
//	if err != nil {
//		return err
//	}
//	os.WriteFile("mozc-user.txt", result.Bytes, 0o644)
package yomi

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	currentMinor  = 2
	currentFormat = "yomi/0.2"
)

// Columns are the standard columns in canonical order.
var Columns = []string{"reading", "surface", "pos", "priority", "flags",
	"annotation", "comment", "ext"}

var metadataOrder = []string{"format", "name", "description", "version", "language",
	"license", "attribution", "source-format", "source", "updated", "priority"}

// Entry is one dictionary row. Numbers in Ext are float64. Line is the input line it came from, or 0. Ext and Extra are nil when they are empty, so create the map before adding a key. Writing an entry panics when Ext holds a value that JSON cannot express.
type Entry struct {
	Reading    string
	Surface    string
	Pos        string
	Priority   int
	Flags      []string
	Annotation string
	Comment    string
	Ext        map[string]any
	Extra      map[string]string
	Line       int
}

func (e *Entry) setExt(key string, value any) {
	if e.Ext == nil {
		e.Ext = map[string]any{}
	}
	e.Ext[key] = value
}

func (e *Entry) setExtra(column, value string) {
	if e.Extra == nil {
		e.Extra = map[string]string{}
	}
	e.Extra[column] = value
}

func (e *Entry) hasFlag(flag string) bool { return slices.Contains(e.Flags, flag) }

// Dictionary is the parsed form of a dictionary file, with the warnings and losses found while reading it.
type Dictionary struct {
	Entries      []*Entry
	Metadata     map[string]string
	ExtraColumns []string
	Report
	// spare holds entries that were allocated together and are not used yet.
	spare []Entry
}

// allocate returns an empty entry. It allocates many at a time, because one allocation per entry is a large part of the cost of reading.
func (d *Dictionary) allocate() *Entry {
	if len(d.spare) == 0 {
		d.spare = make([]Entry, 256)
	}
	e := &d.spare[0]
	d.spare = d.spare[1:]
	return e
}

func newDictionary() *Dictionary { return &Dictionary{Metadata: map[string]string{}} }

var escapeReplacer = strings.NewReplacer(
	`\`, `\\`, "\t", `\t`, "\r", `\r`, "\n", `\n`)

func (d *Dictionary) unescape(s string, line int) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for {
		before, after, found := strings.Cut(s, `\`)
		b.WriteString(before)
		if !found {
			return b.String()
		}
		if after == "" {
			b.WriteByte('\\')
			return b.String()
		}
		_, size := utf8.DecodeRuneInString(after)
		escaped := after[:size]
		switch escaped {
		case "t":
			b.WriteByte('\t')
		case "n":
			b.WriteByte('\n')
		case "r":
			b.WriteByte('\r')
		case `\`, "#":
			b.WriteString(escaped)
		default:
			d.warnf("line %d: unknown escape %q, kept as %q", line, `\`+escaped, escaped)
			b.WriteString(escaped)
		}
		s = after[size:]
	}
}

var (
	formatRe  = regexp.MustCompile(`^yomi/(\d+)\.(\d+)$`)
	integerRe = regexp.MustCompile(`^-?\d+$`)
)

// ParseYomi parses a YOMI file. It fails when the text is not valid UTF-8, or when the format line is unreadable or names an unsupported major version. Other problems are reported in the dictionary.
func ParseYomi(text string) (*Dictionary, error) {
	if !utf8.ValidString(text) {
		return nil, fmt.Errorf("yomi files must be UTF-8, but the input has invalid bytes")
	}
	dict := newDictionary()
	parser := newYomiParser(dict)
	body := parser.parseHeader(text)
	dict.parseChunks(splitChunks(body.text, body.firstLine, minChunkSize), func(part *Dictionary, _ int, c chunk) {
		rows := &yomiParser{Dictionary: part, columns: parser.columns, sawRow: true}
		for number, line := range c.lines() {
			if rows.isRow(line, number) {
				e := part.allocate()
				rows.parseRow(e, line, number)
				part.Entries = append(part.Entries, e)
			}
		}
	})
	return dict, dict.checkFormat()
}

// parseHeader reads the lines before the first row and returns the rest.
func (p *yomiParser) parseHeader(text string) chunk {
	rest := chunk{text, 1}
	for number, line := range rest.lines() {
		if p.isRow(line, number) {
			break
		}
		// A line break is one or two bytes, and the last line has none.
		rest.text = rest.text[len(line):]
		if after, isCRLF := strings.CutPrefix(rest.text, "\r\n"); isCRLF {
			rest.text = after
		} else if rest.text != "" {
			rest.text = rest.text[1:]
		}
		rest.firstLine = number + 1
	}
	return rest
}

// yomiParser reads the lines of a YOMI file in order.
type yomiParser struct {
	*Dictionary
	columns []column
	ext     extParser
	sawRow  bool
}

// column says where the cells of a declared column go. A standard column has its index in Columns, and the others have standard == -1.
type column struct {
	name     string
	standard int
	// repeated marks a column that an earlier one of the same name hides.
	repeated bool
}

func newYomiParser(d *Dictionary) *yomiParser {
	return &yomiParser{Dictionary: d, columns: layOutColumns(Columns)}
}

func layOutColumns(names []string) []column {
	columns := make([]column, len(names))
	for i, name := range names {
		columns[i] = column{name, slices.Index(Columns, name), slices.Index(names, name) != i}
	}
	return columns
}

// isRow reports whether the line holds an entry. It handles every other kind of line itself.
func (p *yomiParser) isRow(line string, number int) bool {
	switch {
	case strings.TrimSpace(line) == "":
	case !strings.HasPrefix(line, "#"):
		p.sawRow = true
		return true
	case p.sawRow:
		p.loseLine(number, line, "metadata or comment after entries is ignored")
	default:
		p.parseHeaderLine(line, number)
	}
	return false
}

func (d *Dictionary) loseLine(line int, value, reason string) {
	d.lose(Loss{Code: "comment-line", Line: line, Value: value}, fmt.Sprintf("line %d: %s", line, reason))
}

func (p *yomiParser) parseHeaderLine(text string, line int) {
	key, value, found := strings.Cut(strings.TrimPrefix(text, "#"), ":")
	if !found || key == "" {
		p.loseLine(line, text, "free comment line is not preserved in YOMI metadata")
		return
	}
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	if key != "columns" {
		if previous, exists := p.Metadata[key]; exists {
			p.lose(Loss{Code: "duplicate-metadata", Line: line, Field: key, Value: previous},
				fmt.Sprintf("line %d: duplicate metadata %q, later value wins", line, key))
		}
		p.Metadata[key] = value
		return
	}
	declared := strings.Fields(value)
	p.columns = layOutColumns(declared)
	p.ExtraColumns = nil
	for _, column := range p.columns {
		if column.repeated {
			p.warnf("line %d: duplicate columns: %s", line, column.name)
		} else if column.standard < 0 {
			p.ExtraColumns = append(p.ExtraColumns, column.name)
		}
	}
	for _, required := range []string{"reading", "surface"} {
		if !slices.Contains(declared, required) {
			p.warnf("line %d: columns declaration is missing required column %q", line, required)
		}
	}
}

// parseRow fills e, which must be empty.
func (p *yomiParser) parseRow(e *Entry, text string, line int) {
	var row [8]string
	e.Line = line
	index := -1
	for cell := range strings.SplitSeq(text, "\t") {
		index++
		if index >= len(p.columns) {
			name := fmt.Sprintf("x-extra-%d", index-len(p.columns)+1)
			if !slices.Contains(p.ExtraColumns, name) {
				p.ExtraColumns = append(p.ExtraColumns, name)
			}
			p.warnf("{n} fields beyond the declared columns were kept in %s", name)
			e.setExtra(name, p.unescape(cell, line))
			continue
		}
		switch column := p.columns[index]; {
		case column.repeated:
			if cell != "" {
				p.lose(Loss{Code: "duplicate-column", Line: line, Field: column.name, Value: cell},
					fmt.Sprintf("{n} values in the repeated column %q are ignored", column.name))
			}
		case column.standard >= 0:
			row[column.standard] = cell
		default:
			e.setExtra(column.name, p.unescape(cell, line))
		}
	}
	reading, surface, pos, priority, flags, annotation, comment, ext := row[0], row[1], row[2], row[3], row[4], row[5], row[6], row[7]
	e.Reading = p.unescape(reading, line)
	e.Surface = p.unescape(surface, line)
	e.Annotation = p.unescape(annotation, line)
	e.Comment = p.unescape(comment, line)
	e.Pos = cmp.Or(pos, "unknown")
	if !norm.NFC.IsNormalString(e.Reading) {
		p.warnf("line %d: reading is not NFC; kept as is", line)
	}
	if !isRegisteredPos(e.Pos) && !strings.HasPrefix(e.Pos, "x-") {
		p.warnf("line %d: unknown part of speech %q (kept)", line, e.Pos)
	}
	for flag := range strings.SplitSeq(flags, ",") {
		if flag == "" {
			continue
		}
		e.Flags = append(e.Flags, flag)
		if !slices.Contains(flagRegistry, flag) && !strings.HasPrefix(flag, "x-") {
			p.warnf("line %d: unknown flag %q (kept; use x- prefix for private flags)", line, flag)
		}
	}
	e.Priority = p.parsePriority(priority, line)
	if ext != "" {
		parsed, err := p.ext.parse(ext)
		if err != nil {
			p.warnf("line %d: %s, kept as raw text", line, err)
			parsed = map[string]any{"x-raw-ext": ext}
		}
		e.Ext = parsed
	}
}

func (d *Dictionary) parsePriority(raw string, line int) int {
	if raw == "" || raw == "0" {
		return 0
	}
	priority, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || !integerRe.MatchString(raw) || max(priority, -priority) > maxSafeInteger {
		d.lose(Loss{Code: "invalid-priority", Line: line, Field: "priority", Value: raw},
			fmt.Sprintf("line %d: priority must be an integer, got %q, treated as 0", line, raw))
		return 0
	}
	return int(priority)
}

func (d *Dictionary) checkFormat() error {
	declared := d.Metadata["format"]
	if declared == "" {
		d.warn("format declaration is missing; read as " + currentFormat)
		return nil
	}
	version := formatRe.FindStringSubmatch(declared)
	if version == nil {
		return fmt.Errorf("unrecognized format declaration %q", declared)
	}
	if version[1] != "0" {
		return fmt.Errorf("unsupported YOMI major version %s (this converter supports yomi/0.x)", version[1])
	}
	if minor, err := strconv.Atoi(version[2]); err != nil || minor > currentMinor {
		d.warnf("%s is newer than this converter (%s); unknown elements are preserved", declared, currentFormat)
	}
	return nil
}

// appendEntry writes the row of an entry without its line break. columns must start with Columns.
func appendEntry(row []byte, e *Entry, columns []string) []byte {
	if strings.HasPrefix(e.Reading, "#") {
		row = append(row, '\\')
	}
	row = appendEscaped(row, e.Reading)
	row = append(row, '\t')
	row = appendEscaped(row, e.Surface)
	row = append(row, '\t')
	row = append(row, cmp.Or(e.Pos, "unknown")...)
	row = append(row, '\t')
	row = strconv.AppendInt(row, int64(e.Priority), 10)
	// Empty fields at the end of a row are left out, so the tabs wait until a later field has a value.
	tabs := 0
	startField := func() {
		for range tabs {
			row = append(row, '\t')
		}
		tabs = 0
	}
	appendText := func(text string) {
		tabs++
		if text != "" {
			startField()
			row = appendEscaped(row, text)
		}
	}
	tabs++
	if len(e.Flags) > 0 {
		if flags := canonicalFlags(e.Flags); flags != "" {
			startField()
			row = append(row, flags...)
		}
	}
	appendText(e.Annotation)
	appendText(e.Comment)
	tabs++
	if len(e.Ext) > 0 {
		startField()
		row = appendCanonicalJSON(row, e.Ext)
	}
	for _, column := range columns[len(Columns):] {
		appendText(e.Extra[column])
	}
	return row
}

func appendEscaped(row []byte, text string) []byte {
	if !strings.ContainsAny(text, "\\\t\r\n") {
		return append(row, text...)
	}
	return append(row, escapeReplacer.Replace(text)...)
}

func canonicalFlags(flags []string) string {
	if len(flags) == 1 {
		return flags[0]
	}
	return strings.Join(slices.Compact(slices.Sorted(slices.Values(flags))), ",")
}

// SortCanonically orders the entries as SPEC.md section 12 defines. Go compares strings by UTF-8 bytes, which equals code point order.
func (d *Dictionary) SortCanonically() {
	columns := slices.Concat(Columns, d.ExtraColumns)
	compare := func(a, b *Entry) int { return compareCanonically(a, b, columns) }
	if !slices.IsSortedFunc(d.Entries, compare) {
		slices.SortStableFunc(d.Entries, compare)
	}
}

// compareCanonically writes the rows only for entries that the sort fields leave equal, which is rare.
func compareCanonically(a, b *Entry, columns []string) int {
	if order := compareEntries(a, b); order != 0 {
		return order
	}
	return bytes.Compare(appendEntry(nil, a, columns), appendEntry(nil, b, columns))
}

// compareEntries leaves entries that differ only in other fields equal. Callers compare their rows next.
func compareEntries(a, b *Entry) int {
	return cmp.Or(
		cmp.Compare(a.Reading, b.Reading),
		cmp.Compare(b.Priority, a.Priority),
		cmp.Compare(a.Surface, b.Surface))
}

func withDefaultMetadata(metadata map[string]string) map[string]string {
	complete := map[string]string{"format": currentFormat, "language": "ja"}
	maps.Copy(complete, metadata)
	if !strings.HasPrefix(complete["format"], "yomi/0.") {
		complete["format"] = currentFormat
	}
	return complete
}

// metadataKeys returns the keys in canonical order. Keys that the metadata lacks may be included.
func metadataKeys(metadata map[string]string) []string {
	others := slices.DeleteFunc(slices.Sorted(maps.Keys(metadata)), func(key string) bool {
		return slices.Contains(metadataOrder, key)
	})
	return slices.Concat(metadataOrder, others)
}

func metadataLine(key, value string) string {
	value = strings.Join(strings.FieldsFunc(value, func(c rune) bool { return c == '\r' || c == '\n' }), " ")
	if value == "" {
		return ""
	}
	return fmt.Sprintf("# %s: %s\n", key, strings.TrimSpace(value))
}

func columnsLine(columns []string) string {
	return fmt.Sprintf("# columns: %s\n", strings.Join(columns, " "))
}

func yomiHeader(d *Dictionary) string {
	metadata := withDefaultMetadata(d.Metadata)
	var header strings.Builder
	for _, key := range metadataKeys(metadata) {
		header.WriteString(metadataLine(key, metadata[key]))
	}
	header.WriteString(columnsLine(slices.Concat(Columns, d.ExtraColumns)))
	return header.String()
}

// WriteYomi writes the dictionary in its current entry order. Call [Dictionary.SortCanonically] first to get the canonical form.
func WriteYomi(d *Dictionary) string {
	columns := slices.Concat(Columns, d.ExtraColumns)
	var text strings.Builder
	text.WriteString(yomiHeader(d))
	var row []byte
	for _, e := range d.Entries {
		row = append(appendEntry(row[:0], e, columns), '\n')
		text.Write(row)
	}
	return text.String()
}
