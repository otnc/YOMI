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

// Entry is one dictionary row. Numbers in Ext are float64. Line is the input line it came from, or 0. Writing an entry panics when Ext holds a value that JSON cannot express.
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

func (e *Entry) hasFlag(flag string) bool { return slices.Contains(e.Flags, flag) }

// Dictionary is the parsed form of a dictionary file, with the warnings and losses found while reading it.
type Dictionary struct {
	Entries      []*Entry
	Metadata     map[string]string
	ExtraColumns []string
	Report
}

func newDictionary() *Dictionary { return &Dictionary{Metadata: map[string]string{}} }

func splitLines(text string) []string {
	return strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text), "\n")
}

var escapeReplacer = strings.NewReplacer(
	`\`, `\\`, "\t", `\t`, "\r", `\r`, "\n", `\n`)

func escape(s string) string { return escapeReplacer.Replace(s) }

var unescapeRe = regexp.MustCompile(`\\(.)`)

func (d *Dictionary) unescape(s string, line int) string {
	return unescapeRe.ReplaceAllStringFunc(s, func(m string) string {
		switch m[1:] {
		case "t":
			return "\t"
		case "n":
			return "\n"
		case "r":
			return "\r"
		case `\`, "#":
			return m[1:]
		}
		d.warnf("line %d: unknown escape %q, kept as %q", line, m, m[1:])
		return m[1:]
	})
}

var (
	metadataRe = regexp.MustCompile(`^#\s*([^:]+):\s*(.*)$`)
	formatRe   = regexp.MustCompile(`^yomi/(\d+)\.(\d+)$`)
	integerRe  = regexp.MustCompile(`^-?\d+$`)
)

// ParseYomi parses a YOMI file. It fails when the text is not valid UTF-8, or when the format line is unreadable or names an unsupported major version. Other problems are reported in the dictionary.
func ParseYomi(text string) (*Dictionary, error) {
	if !utf8.ValidString(text) {
		return nil, fmt.Errorf("yomi files must be UTF-8, but the input has invalid bytes")
	}
	dict := newDictionary()
	columns := Columns
	for i, line := range splitLines(text) {
		switch {
		case strings.TrimSpace(line) == "":
		case !strings.HasPrefix(line, "#"):
			dict.Entries = append(dict.Entries, dict.parseRow(line, columns, i+1))
		case len(dict.Entries) > 0:
			dict.loseLine(i+1, line, "metadata or comment after entries is ignored")
		default:
			columns = dict.parseHeaderLine(line, columns, i+1)
		}
	}
	return dict, dict.checkFormat()
}

func (d *Dictionary) loseLine(line int, value, reason string) {
	d.lose(Loss{Code: "comment-line", Line: line, Value: value}, fmt.Sprintf("line %d: %s", line, reason))
}

func (d *Dictionary) parseHeaderLine(text string, columns []string, line int) []string {
	match := metadataRe.FindStringSubmatch(text)
	if match == nil {
		d.loseLine(line, text, "free comment line is not preserved in YOMI metadata")
		return columns
	}
	key, value := strings.TrimSpace(match[1]), strings.TrimSpace(match[2])
	if key != "columns" {
		if previous, exists := d.Metadata[key]; exists {
			d.lose(Loss{Code: "duplicate-metadata", Line: line, Field: key, Value: previous},
				fmt.Sprintf("line %d: duplicate metadata %q, later value wins", line, key))
		}
		d.Metadata[key] = value
		return columns
	}
	declared := strings.Fields(value)
	d.ExtraColumns = nil
	for i, column := range declared {
		if slices.Index(declared, column) != i {
			d.warnf("line %d: duplicate columns: %s", line, column)
		} else if !slices.Contains(Columns, column) {
			d.ExtraColumns = append(d.ExtraColumns, column)
		}
	}
	for _, required := range []string{"reading", "surface"} {
		if !slices.Contains(declared, required) {
			d.warnf("line %d: columns declaration is missing required column %q", line, required)
		}
	}
	return declared
}

func (d *Dictionary) parseRow(text string, columns []string, line int) *Entry {
	row := map[string]string{}
	e := &Entry{Ext: map[string]any{}, Extra: map[string]string{}, Line: line}
	for i, cell := range strings.Split(text, "\t") {
		switch {
		case i >= len(columns):
			name := fmt.Sprintf("x-extra-%d", i-len(columns)+1)
			if !slices.Contains(d.ExtraColumns, name) {
				d.ExtraColumns = append(d.ExtraColumns, name)
			}
			d.warnf("{n} fields beyond the declared columns were kept in %s", name)
			e.Extra[name] = d.unescape(cell, line)
		case slices.Index(columns, columns[i]) != i:
			if cell != "" {
				d.lose(Loss{Code: "duplicate-column", Line: line, Field: columns[i], Value: cell},
					fmt.Sprintf("{n} values in the repeated column %q are ignored", columns[i]))
			}
		case slices.Contains(Columns, columns[i]):
			row[columns[i]] = cell
		default:
			e.Extra[columns[i]] = d.unescape(cell, line)
		}
	}
	e.Reading = d.unescape(row["reading"], line)
	e.Surface = d.unescape(row["surface"], line)
	e.Annotation = d.unescape(row["annotation"], line)
	e.Comment = d.unescape(row["comment"], line)
	e.Pos = cmp.Or(row["pos"], "unknown")
	if !norm.NFC.IsNormalString(e.Reading) {
		d.warnf("line %d: reading is not NFC; kept as is", line)
	}
	if !isRegisteredPos(e.Pos) && !strings.HasPrefix(e.Pos, "x-") {
		d.warnf("line %d: unknown part of speech %q (kept)", line, e.Pos)
	}
	for flag := range strings.SplitSeq(row["flags"], ",") {
		if flag == "" {
			continue
		}
		e.Flags = append(e.Flags, flag)
		if !slices.Contains(flagRegistry, flag) && !strings.HasPrefix(flag, "x-") {
			d.warnf("line %d: unknown flag %q (kept; use x- prefix for private flags)", line, flag)
		}
	}
	if raw := row["priority"]; raw != "" {
		priority, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || !integerRe.MatchString(raw) || max(priority, -priority) > maxSafeInteger {
			d.lose(Loss{Code: "invalid-priority", Line: line, Field: "priority", Value: raw},
				fmt.Sprintf("line %d: priority must be an integer, got %q, treated as 0", line, raw))
			priority = 0
		}
		e.Priority = int(priority)
	}
	if raw := row["ext"]; raw != "" {
		ext, err := parseExt(raw)
		if err != nil {
			d.warnf("line %d: %s, kept as raw text", line, err)
			ext = map[string]any{"x-raw-ext": raw}
		}
		e.Ext = ext
	}
	return e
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

func serializeEntry(e *Entry, columns []string) string {
	reading := escape(e.Reading)
	if strings.HasPrefix(reading, "#") {
		reading = `\` + reading
	}
	flags := slices.Clone(e.Flags)
	slices.Sort(flags)
	ext := ""
	if len(e.Ext) > 0 {
		ext = canonicalJSON(e.Ext)
	}
	row := map[string]string{
		"reading": reading, "surface": escape(e.Surface),
		"pos": cmp.Or(e.Pos, "unknown"), "priority": strconv.Itoa(e.Priority),
		"flags":      strings.Join(slices.Compact(flags), ","),
		"annotation": escape(e.Annotation), "comment": escape(e.Comment), "ext": ext,
	}
	cells := make([]string, len(columns))
	for i, column := range columns {
		if value, ok := row[column]; ok {
			cells[i] = value
		} else {
			cells[i] = escape(e.Extra[column])
		}
	}
	for len(cells) > 4 && cells[len(cells)-1] == "" {
		cells = cells[:len(cells)-1]
	}
	return strings.Join(cells, "\t")
}

// SortCanonically orders the entries as SPEC.md section 12 defines. Go compares strings by UTF-8 bytes, which equals code point order.
func (d *Dictionary) SortCanonically() {
	columns := slices.Concat(Columns, d.ExtraColumns)
	lines := make(map[*Entry]string, len(d.Entries))
	for _, e := range d.Entries {
		lines[e] = serializeEntry(e, columns)
	}
	slices.SortStableFunc(d.Entries, func(a, b *Entry) int {
		return cmp.Or(compareEntries(a, b), cmp.Compare(lines[a], lines[b]))
	})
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

// WriteYomi writes the dictionary in its current entry order. Call [Dictionary.SortCanonically] first to get the canonical form.
func WriteYomi(d *Dictionary) string {
	metadata := withDefaultMetadata(d.Metadata)
	var b strings.Builder
	for _, key := range metadataKeys(metadata) {
		b.WriteString(metadataLine(key, metadata[key]))
	}
	columns := slices.Concat(Columns, d.ExtraColumns)
	b.WriteString(columnsLine(columns))
	for _, e := range d.Entries {
		b.WriteString(serializeEntry(e, columns) + "\n")
	}
	return b.String()
}
