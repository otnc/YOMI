package yomi

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var parsers = map[string]func(string) (*Dictionary, error){
	"yomi":             ParseYomi,
	"tsv-user":         infallible(ParseTsvUser),
	"mozc":             infallible(func(text string) *Dictionary { return parseTsvUser(text, "mozc") }),
	"msime":            infallible(func(text string) *Dictionary { return parseTsvUser(text, "msime") }),
	"meltype-user":     infallible(parseMeltypeUser),
	"mozc-system":      infallible(parseMozcSystem),
	"atok":             infallible(parseAtok),
	"skk":              infallible(ParseSkk),
	"anthy":            infallible(parseAnthy),
	"macos-plist":      infallible(parseMacosPlist),
	"macos-additional": infallible(parseMacosAdditional),
}

func infallible(parse func(string) *Dictionary) func(string) (*Dictionary, error) {
	return func(text string) (*Dictionary, error) { return parse(text), nil }
}

// Formats returns the supported format names in alphabetical order.
func Formats() []string { return slices.Sorted(maps.Keys(parsers)) }

var (
	yomiHeaderRe    = regexp.MustCompile(`(?m)^#\s*format:\s*yomi/`)
	plistRe         = regexp.MustCompile(`<plist[\s>]`)
	plistKeyRe      = regexp.MustCompile(`<key>(phrase|shortcut)</key>`)
	atokHeaderRe    = regexp.MustCompile(`(?im)^!+ATOK`)
	skkHeaderRe     = regexp.MustCompile(`;;\s*okuri-(ari|nasi)`)
	skkCandidatesRe = regexp.MustCompile(`^\S+\s+/.*/\s*$`)
	anthyLineRe     = regexp.MustCompile(`^\S+\s+#[A-Za-z0-9]+(\*\d+)?\s+`)
)

// DetectFormat guesses the format of decoded dictionary text. Text that matches nothing else is "tsv-user".
func DetectFormat(text string) string {
	head := text[:min(len(text), 8192)]
	switch {
	case yomiHeaderRe.MatchString(head):
		return "yomi"
	case plistRe.MatchString(head) && plistKeyRe.MatchString(text):
		return "macos-plist"
	case atokHeaderRe.MatchString(head):
		return "atok"
	case skkHeaderRe.MatchString(head):
		return "skk"
	}
	var sample []string
	for _, line := range numberedLines(text) {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, ";;") || strings.HasPrefix(line, "#") {
			continue
		}
		if sample = append(sample, line); len(sample) == 20 {
			break
		}
	}
	switch {
	case slices.ContainsFunc(sample, skkCandidatesRe.MatchString):
		return "skk"
	case slices.ContainsFunc(sample, anthyLineRe.MatchString):
		return "anthy"
	case slices.ContainsFunc(sample, func(line string) bool { return isMozcSystemRow(strings.Split(line, "\t")) }):
		return "mozc-system"
	case slices.ContainsFunc(sample, func(line string) bool {
		return !strings.Contains(line, "\t") && strings.Count(line, ",") >= 3
	}):
		return "macos-additional"
	}
	return "tsv-user"
}

// Options selects what [Convert] does. The zero value detects the input format and encoding and writes YOMI.
type Options struct {
	// From is the input format. Empty or "auto" detects it.
	From string
	// To is the output format. Empty means "yomi".
	To string
	// Name and License replace the metadata of the same name.
	Name, License string
	// MozcIDDef identifies the id.def that Mozc left/right IDs refer to. Convert fails when the dictionary was made for another one.
	MozcIDDef string
	// Encoding is the input encoding. Empty detects it.
	Encoding string
	// OutputEncoding replaces the usual encoding of the output format.
	OutputEncoding string
	// Sort writes entries in canonical order.
	Sort bool
	// Dedupe merges entries with the same identity and flags.
	Dedupe bool
}

// Result is a converted dictionary. Text is the output before encoding.
type Result struct {
	*Dictionary
	Format string
	Target string
	Text   string
	Bytes  []byte
}

// Convert reads a dictionary in one format and writes it in another.
//
// It fails on unknown formats and encodings, and on YOMI input that is not valid UTF-8. Values that the output cannot hold do not make it fail; they are in the Losses and Warnings of the result.
//
//	result, err := yomi.Convert(data, yomi.Options{From: "skk", To: "mozc"})
func Convert(data []byte, options Options) (*Result, error) {
	target := options.To
	if target == "" {
		target = "yomi"
	}
	writer, isExport := writers[target]
	if !isExport && target != "yomi" {
		return nil, fmt.Errorf("unsupported target format: %s (supported: %s)", target, strings.Join(Formats(), ", "))
	}
	outputEncoding, err := chooseOutputEncoding(options.OutputEncoding, target)
	if err != nil {
		return nil, err
	}
	dict, format, err := read(data, options)
	if err != nil {
		return nil, err
	}
	dict.rejectUnwritableEntries()
	dict.rejectForbiddenMetadata()
	dict.warnInvalidLanguage()
	for _, e := range dict.Entries {
		dict.warnInvalidLanguageOf(e)
	}
	for _, e := range dict.Entries {
		dict.warnVerbReading(e)
	}
	if options.Dedupe {
		dict.mergeDuplicates()
	}
	if options.Sort {
		dict.SortCanonically()
	}
	if options.Name != "" {
		dict.Metadata["name"] = options.Name
	}
	if options.License != "" {
		dict.Metadata["license"] = options.License
	}
	if err := dict.checkMozcIDDef(options.MozcIDDef, format, target); err != nil {
		return nil, err
	}

	result := &Result{Dictionary: dict, Format: format, Target: target}
	if isExport {
		dict.reportLostMetadata(target)
		exporter := &exporter{Report: &dict.Report, target: target, encoding: outputEncoding, language: dict.language()}
		result.Text = writer(exporter, dict.withDictionaryPriority())
	} else {
		if format != "yomi" {
			if dict.Metadata["name"] == "" {
				dict.Metadata["name"] = "converted-dictionary"
			}
			dict.Metadata["source-format"] = format
		}
		result.Text = WriteYomi(dict)
	}
	encoded, replaced := encodeText(result.Text, outputEncoding)
	for _, cluster := range replaced {
		dict.lose(Loss{Code: "unencodable-character", Field: fmt.Sprintf("output line %d", cluster.line), Value: cluster.value},
			fmt.Sprintf(`{n} characters cannot be represented in %s and were replaced with "?"`, outputEncoding))
	}
	result.Bytes = encoded
	return result, nil
}

func chooseOutputEncoding(requested, target string) (string, error) {
	if requested == "" {
		if encoding, ok := defaultEncodings[target]; ok {
			return encoding, nil
		}
		return "utf-8", nil
	}
	encoding, err := normalizeEncoding(requested)
	if err == nil && target == "yomi" && encoding != "utf-8" {
		err = errors.New("yomi files are always UTF-8; --output-encoding cannot change that")
	}
	return encoding, err
}

func read(data []byte, options Options) (*Dictionary, string, error) {
	decoded, err := Decode(data, options.Encoding)
	if err != nil {
		return nil, "", err
	}
	format := options.From
	if format == "" || format == "auto" {
		format = DetectFormat(decoded.Text)
	}
	parse, ok := parsers[format]
	if !ok {
		return nil, "", fmt.Errorf("unsupported format: %s (supported: auto, %s)", format, strings.Join(Formats(), ", "))
	}
	if format == "yomi" && (decoded.Encoding != "utf-8" || decoded.Lossy) {
		return nil, "", errors.New("yomi files must be UTF-8, but the input is not valid UTF-8; refusing to reinterpret it, which would corrupt characters")
	}
	dict, err := parse(decoded.Text)
	if err != nil {
		return nil, "", err
	}
	if len(decoded.Warnings) > 0 {
		var report Report
		for _, warning := range decoded.Warnings {
			report.warn(warning)
		}
		report.merge(&dict.Report)
		dict.Report = report
	}
	return dict, format, nil
}

func containsForbidden(value any) bool {
	switch value := value.(type) {
	case string:
		return strings.ContainsFunc(value, isForbidden)
	case []any:
		return slices.ContainsFunc(value, containsForbidden)
	case map[string]any:
		for key, member := range value {
			if strings.ContainsFunc(key, isForbidden) || containsForbidden(member) {
				return true
			}
		}
	}
	return false
}

func (e *Entry) hasForbiddenCharacter() bool {
	for _, text := range [...]string{e.Reading, e.Surface, e.Pos, e.Annotation, e.Comment} {
		if strings.ContainsFunc(text, isForbidden) {
			return true
		}
	}
	for _, text := range e.Extra {
		if strings.ContainsFunc(text, isForbidden) {
			return true
		}
	}
	return slices.ContainsFunc(e.Flags, func(flag string) bool { return strings.ContainsFunc(flag, isForbidden) }) ||
		containsForbidden(e.Ext)
}

func (d *Dictionary) rejectUnwritableEntries() {
	d.Entries = slices.DeleteFunc(d.Entries, d.rejectUnwritable)
}

func (d *Dictionary) rejectUnwritable(e *Entry) bool {
	if strings.TrimSpace(e.Reading) == "" || e.Surface == "" {
		d.loseFrom(e, "empty-field", "", nil, "{n} entries with empty reading or surface were skipped")
		return true
	}
	if e.hasForbiddenCharacter() {
		d.loseFrom(e, "forbidden-character", "", nil,
			"{n} entries with control or bidirectional characters were skipped; YOMI forbids them")
		return true
	}
	return false
}

func (d *Dictionary) rejectForbiddenMetadata() {
	for _, key := range slices.Sorted(maps.Keys(d.Metadata)) {
		if value := d.Metadata[key]; containsForbidden(key) || containsForbidden(value) {
			delete(d.Metadata, key)
			d.lose(Loss{Code: "forbidden-character", Field: key, Value: value},
				"{n} metadata lines with control or bidirectional characters were skipped; YOMI forbids them")
		}
	}
}

// identity is what SPEC.md section 7 calls the identity of an entry.
type identity struct {
	wordKey
	pos, language, id string
	isSuppress        bool
}

func (d *Dictionary) identityOf(e *Entry) identity {
	return identity{wordKeyOf(e), e.Pos, languageOf(e, d.language()), extString(e.Ext, "id"), e.hasFlag("suppress")}
}

// mergeDuplicates keeps entries with different flags apart. Taking the union would let a suppress or standalone-only row restrict an ordinary one.
func (d *Dictionary) mergeDuplicates() {
	type mergeKey struct {
		identity
		flags string
	}
	merged := map[mergeKey]*Entry{}
	d.Entries = slices.DeleteFunc(d.Entries, func(e *Entry) bool {
		flags := slices.Sorted(slices.Values(e.Flags))
		key := mergeKey{d.identityOf(e), strings.Join(slices.Compact(flags), ",")}
		kept, exists := merged[key]
		if !exists {
			merged[key] = e
			return false
		}
		d.warn("merged {n} duplicate entries")
		d.mergeInto(kept, e)
		return true
	})
}

func (d *Dictionary) mergeInto(kept, e *Entry) {
	conflict := func(field string, value any) {
		d.loseFrom(e, "merge-conflict", field, value,
			fmt.Sprintf("{n} duplicate entries disagreed on %s; kept the first value", field))
	}
	mergeText := func(field string, target *string, value string) {
		if *target == "" {
			*target = value
		} else if value != "" && value != *target {
			conflict(field, value)
		}
	}
	if kept.Priority != e.Priority {
		d.loseFrom(e, "merge-conflict", "priority", min(kept.Priority, e.Priority),
			"{n} duplicate entries disagreed on priority; kept the larger value")
		kept.Priority = max(kept.Priority, e.Priority)
	}
	mergeText("annotation", &kept.Annotation, e.Annotation)
	mergeText("comment", &kept.Comment, e.Comment)
	for _, column := range slices.Sorted(maps.Keys(e.Extra)) {
		value := kept.Extra[column]
		mergeText(column, &value, e.Extra[column])
		kept.setExtra(column, value)
	}
	if kept.Ext == nil {
		kept.Ext = e.Ext
		return
	}
	mergeExt(kept.Ext, e.Ext, "ext", conflict)
}

func mergeExt(kept, added map[string]any, path string, conflict func(string, any)) {
	for _, key := range slices.Sorted(maps.Keys(added)) {
		current, exists := kept[key]
		if !exists {
			kept[key] = added[key]
			continue
		}
		currentObject, isObject := current.(map[string]any)
		addedObject, isAddedObject := added[key].(map[string]any)
		if isObject && isAddedObject {
			mergeExt(currentObject, addedObject, path+"."+key, conflict)
		} else if !bytes.Equal(appendCanonicalJSON(nil, current), appendCanonicalJSON(nil, added[key])) {
			conflict(path+"."+key, added[key])
		}
	}
}

func (d *Dictionary) checkMozcIDDef(idDef, format, target string) error {
	if idDef == "" || (format != "mozc-system" && target != "mozc-system") {
		return nil
	}
	if recorded := d.Metadata["mozc-id-def"]; recorded != "" && recorded != idDef {
		return fmt.Errorf("Mozc IDs in this dictionary refer to id.def %s, not %s", recorded, idDef)
	}
	d.Metadata["mozc-id-def"] = idDef
	return nil
}

var metadataWithoutLoss = []string{"format", "language", "source-format", "priority"}

func (d *Dictionary) reportLostMetadata(target string) {
	for _, key := range slices.Sorted(maps.Keys(d.Metadata)) {
		if slices.Contains(metadataWithoutLoss, key) {
			continue
		}
		message := fmt.Sprintf("metadata %q cannot be stored in %s", key, target)
		if key == "license" || key == "attribution" {
			message += "; distribute it separately"
		}
		d.lose(Loss{Code: "metadata", Field: key, Value: d.Metadata[key]}, message)
	}
}

// withDictionaryPriority adds the dictionary priority to copies of the entries, because other formats have no place for it.
func (d *Dictionary) withDictionaryPriority() []*Entry {
	declared := d.Metadata["priority"]
	if declared == "" {
		return d.Entries
	}
	offset, err := strconv.Atoi(declared)
	if err != nil {
		d.lose(Loss{Code: "metadata", Field: "priority", Value: declared},
			fmt.Sprintf("metadata priority %q is not an integer and was ignored", declared))
		return d.Entries
	}
	entries := make([]*Entry, len(d.Entries))
	for i, e := range d.Entries {
		shifted := *e
		shifted.Priority += offset
		entries[i] = &shifted
	}
	return entries
}
