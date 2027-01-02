package yomi

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// exporter writes one target format. Everything it cannot write goes to the report.
type exporter struct {
	*Report
	target string
	// encoding is only used for the coding cookie of SKK files.
	encoding string
	// language is the input language of entries that do not name one.
	language string
}

var writers = map[string]func(*exporter, []*Entry) string{
	"tsv-user": (*exporter).writeTsvUser, "mozc": (*exporter).writeTsvUser,
	"msime": (*exporter).writeTsvUser, "meltype-user": (*exporter).writeTsvUser,
	"mozc-system": (*exporter).writeMozcSystem, "atok": (*exporter).writeAtok,
	"skk": (*exporter).writeSkk, "anthy": (*exporter).writeAnthy,
	"macos-plist": (*exporter).writeMacosPlist, "macos-additional": (*exporter).writeMacosAdditional,
}

// defaultEncodings lists the formats that are not written as UTF-8.
var defaultEncodings = map[string]string{"msime": "utf-16le", "atok": "utf-16le"}

var (
	suppressTargets       = []string{"tsv-user", "mozc", "meltype-user"}
	suggestionOnlyTargets = []string{"tsv-user", "mozc"}
)

func isBidiControl(c rune) bool {
	return (c >= 0x202a && c <= 0x202e) || (c >= 0x2066 && c <= 0x2069)
}

func isForbidden(c rune) bool {
	return (c < 0x20 && c != '\t' && c != '\n' && c != '\r') || (c >= 0x7f && c <= 0x9f) || isBidiControl(c)
}

func isOneLineText(text string) bool {
	return !strings.ContainsFunc(text, func(c rune) bool {
		return c == '\t' || c == '\n' || c == '\r' || isForbidden(c)
	})
}

// exportRules describes what a format stores. A nil function means that the format has no special cases.
type exportRules struct {
	priority, annotation, comment, pos bool
	flags                              []string
	// carriesPos is for formats that store the part of speech under their own class names.
	carriesPos func(*Entry) bool
	carriedExt func(*Entry) []string
	unwritable func(*Entry) string
}

type wordKey struct{ reading, surface string }

func wordKeyOf(e *Entry) wordKey { return wordKey{norm.NFC.String(e.Reading), e.Surface} }

func (x *exporter) selectWritable(entries []*Entry, rules exportRules) []*Entry {
	suppressed := map[wordKey][]string{}
	for _, e := range entries {
		if e.hasFlag("suppress") {
			key := wordKeyOf(e)
			suppressed[key] = append(suppressed[key], languageOf(e, x.language))
		}
	}
	return slices.DeleteFunc(slices.Clone(entries), func(e *Entry) bool {
		isSuppressed := slices.ContainsFunc(suppressed[wordKeyOf(e)], func(language string) bool {
			return languagesOverlap(language, languageOf(e, x.language))
		})
		code, message := x.skipReason(e, isSuppressed, rules)
		if code != "" {
			x.loseFrom(e, code, "", nil, message)
		}
		return code != ""
	})
}

func (x *exporter) skipReason(e *Entry, isSuppressed bool, rules exportRules) (code, message string) {
	isSuppress := e.hasFlag("suppress")
	switch {
	case isSuppress && !slices.Contains(suppressTargets, x.target):
		return "suppress", fmt.Sprintf("{n} suppress entries skipped: %s has no way to express them", x.target)
	case isSuppress && !languagesOverlap(languageOf(e, x.language), x.language):
		return "suppress", fmt.Sprintf("{n} suppress entries for another input language skipped: %s would apply them to every language", x.target)
	case isSuppressed && !slices.Contains(suppressTargets, x.target):
		return "suppressed-entry", "{n} entries skipped: a suppress entry hides the same reading and surface"
	case !isSuppress && e.hasFlag("suggestion-only") && !slices.Contains(suggestionOnlyTargets, x.target):
		return "suggestion-only", fmt.Sprintf("{n} suggestion-only entries skipped: %s has no way to express them", x.target)
	}
	for _, text := range []string{e.Reading, e.Surface, e.Annotation, e.Comment} {
		if !isOneLineText(text) {
			return "unsafe-text", fmt.Sprintf("{n} entries skipped: a field contains tab, newline or control characters that %s cannot represent", x.target)
		}
	}
	if rules.unwritable != nil {
		if reason := rules.unwritable(e); reason != "" {
			return "unwritable-entry", fmt.Sprintf("{n} entries skipped: %s, which %s cannot represent", reason, x.target)
		}
	}
	return "", ""
}

// prepare drops the entries that the target cannot hold and reports every value of the others that the writer will not store.
func (x *exporter) prepare(entries []*Entry, rules exportRules) []*Entry {
	kept := x.selectWritable(entries, rules)
	for _, e := range kept {
		if !rules.priority && e.Priority != 0 {
			x.loseFrom(e, "priority", "priority", e.Priority,
				fmt.Sprintf("{n} entries have a priority that %s cannot store; values are lost", x.target))
		}
		if !rules.annotation && e.Annotation != "" {
			x.loseFrom(e, "annotation", "annotation", e.Annotation,
				fmt.Sprintf("{n} entry annotations cannot be stored in %s and are lost", x.target))
		}
		if !rules.comment && e.Comment != "" {
			x.loseFrom(e, "comment", "comment", e.Comment,
				fmt.Sprintf("{n} entry comments cannot be stored in %s and are lost", x.target))
		}
		x.reportPosAndFlags(e, rules)
		x.reportExt(e, rules)
		if len(e.Extra) == 0 {
			continue
		}
		for _, column := range slices.Sorted(maps.Keys(e.Extra)) {
			if value := e.Extra[column]; value != "" {
				x.loseFrom(e, "column", column, value,
					fmt.Sprintf("{n} entries have a value in column %q that %s cannot store", column, x.target))
			}
		}
	}
	return kept
}

func (x *exporter) reportPosAndFlags(e *Entry, rules exportRules) {
	carried := rules.flags
	if rules.pos {
		resolved := resolveTargetPos(e, x.target)
		carried = slices.Concat(carried, resolved.impliedFlags)
		if resolved.rounded {
			x.loseFrom(e, "pos-rounded", "pos", e.Pos,
				fmt.Sprintf("{n} entries have part of speech %s, written as %s", e.Pos, resolved.name))
		}
	} else if e.Pos != "unknown" && (rules.carriesPos == nil || !rules.carriesPos(e)) {
		x.loseFrom(e, "pos", "pos", e.Pos,
			fmt.Sprintf("{n} entries have a part of speech that %s cannot store", x.target))
	}
	for i, flag := range e.Flags {
		if slices.Contains(carried, flag) || slices.Index(e.Flags, flag) != i {
			continue
		}
		x.loseFrom(e, "flag", "flags", flag,
			fmt.Sprintf("{n} entries have flag %q that %s cannot store; flag is lost", flag, x.target))
	}
}

func (x *exporter) reportExt(e *Entry, rules exportRules) {
	if len(e.Ext) == 0 {
		return
	}
	var carried []string
	if rules.carriedExt != nil {
		carried = rules.carriedExt(e)
	}
	for _, key := range slices.Sorted(maps.Keys(e.Ext)) {
		if slices.Contains(carried, key) {
			continue
		}
		message := fmt.Sprintf("{n} entries have ext data %q that %s cannot store", key, x.target)
		if key == "x-original-pos" && rules.pos {
			written := resolveTargetPos(e, x.target).name
			if extString(extObject(e.Ext, key), "name") == written {
				continue
			}
			message = fmt.Sprintf("{n} original part-of-speech names come from another format or were edited; %s got the name for the current pos", x.target)
		}
		x.loseFrom(e, "ext", "ext."+key, e.Ext[key], message)
	}
}

func (x *exporter) loseExtValue(e *Entry, object, key string) {
	x.loseFrom(e, "ext", "ext."+object+"."+key, extObject(e.Ext, object)[key],
		fmt.Sprintf("{n} %s.%s values are unsafe or no longer match the entry and were not written", object, key))
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func rejectCommentReading(prefixes ...string) func(*Entry) string {
	return func(e *Entry) string {
		for _, prefix := range prefixes {
			if strings.HasPrefix(e.Reading, prefix) {
				return fmt.Sprintf("reading starts with %s and reads as a comment", prefix)
			}
		}
		return ""
	}
}

func oneLineExt(e *Entry, key string) string {
	if text := extString(e.Ext, key); isOneLineText(text) {
		return text
	}
	return ""
}

// mozcFieldLimit is the UTF-8 size above which Mozc refuses to register a user dictionary entry.
const mozcFieldLimit = 300

func rejectMozcUnwritable(e *Entry) string {
	if len(e.Reading) > mozcFieldLimit || len(e.Surface) > mozcFieldLimit {
		return fmt.Sprintf("reading or surface is longer than %d bytes", mozcFieldLimit)
	}
	return rejectCommentReading("#")(e)
}

func (x *exporter) writeTsvUser(entries []*Entry) string {
	isMeltype := x.target == "meltype-user"
	rules := exportRules{annotation: !isMeltype, pos: true, unwritable: rejectCommentReading("#")}
	hasMozcLimit := x.target == "mozc" || x.target == "tsv-user"
	if hasMozcLimit {
		rules.unwritable = rejectMozcUnwritable
	}
	if isMeltype {
		rules.carriedExt = func(e *Entry) []string {
			if oneLineExt(e, "category") == "" {
				return nil
			}
			return []string{"category"}
		}
	}
	var lines []string
	for _, e := range x.prepare(entries, rules) {
		cells := []string{e.Reading, e.Surface, resolveTargetPos(e, x.target).name}
		fourth := e.Annotation
		if isMeltype {
			fourth = oneLineExt(e, "category")
		}
		if hasMozcLimit && len(fourth) > mozcFieldLimit {
			x.loseFrom(e, "annotation", "annotation", fourth,
				fmt.Sprintf("{n} annotations are longer than %d bytes, which %s refuses, and are lost", mozcFieldLimit, x.target))
			fourth = ""
		}
		if fourth != "" {
			cells = append(cells, fourth)
		}
		lines = append(lines, strings.Join(cells, "\t"))
	}
	return joinLines(lines)
}

func (x *exporter) writeAtok(entries []*Entry) string {
	lines := []string{"!ATOK_TANGO_TEXT_HEADER_1"}
	for _, e := range x.prepare(entries, exportRules{pos: true, unwritable: rejectCommentReading("!", "！")}) {
		lines = append(lines, strings.Join([]string{e.Reading, e.Surface, resolveTargetPos(e, x.target).name}, "\t"))
	}
	return joinLines(lines)
}

var okuriLetterRe = regexp.MustCompile(`^[a-z]$`)

func skkOkuri(e *Entry) string {
	if !e.hasFlag("okurigana-stem") {
		return ""
	}
	for _, okuri := range []string{extString(extObject(e.Ext, "x-skk"), "okuri"), extString(e.Ext, "okuri")} {
		if okuriLetterRe.MatchString(okuri) {
			return okuri
		}
	}
	return ""
}

// lispLiteralEscaper writes / and ; as octal because many readers split candidates on them without parsing Lisp.
var lispLiteralEscaper = strings.NewReplacer(`"`, `\"`, `\`, `\\`, "/", `\057`, ";", `\073`)

// skkCandidate writes an expression from ext only when it is a literal that still spells the surface. ext is untrusted, and some SKK implementations evaluate candidates as Lisp.
func skkCandidate(e *Entry) string {
	expression := extString(extObject(e.Ext, "x-skk"), "expression")
	if text, ok := evaluateSkkConcat(expression); ok && text == e.Surface && isOneLineText(expression) {
		return expression
	}
	if strings.ContainsAny(e.Surface, "/;") || lispCallRe.MatchString(e.Surface) {
		return `(concat "` + lispLiteralEscaper.Replace(e.Surface) + `")`
	}
	return e.Surface
}

var emacsCodings = map[string]string{
	"utf-8": "utf-8", "euc-jp": "euc-jp", "shift_jis": "shift_jis",
	"utf-16le": "utf-16le-with-signature", "utf-16be": "utf-16be-with-signature",
}

type skkGroup struct {
	reading, okuri string
	items          []*Entry
}

func (x *exporter) writeSkk(entries []*Entry) string {
	kept := x.prepare(entries, exportRules{
		priority: true, annotation: true, flags: []string{"okurigana-stem"},
		carriedExt: func(e *Entry) []string {
			if okuri := skkOkuri(e); okuri != "" && okuri == extString(e.Ext, "okuri") {
				return []string{"x-skk", "okuri"}
			}
			return []string{"x-skk"}
		},
		unwritable: func(e *Entry) string {
			if strings.ContainsFunc(e.Reading, isSeparator) || strings.HasPrefix(e.Reading, ";") {
				return "reading contains whitespace or starts with ;"
			}
			if e.hasFlag("okurigana-stem") && skkOkuri(e) == "" {
				return "okurigana-stem has no okuri letter"
			}
			return ""
		},
	})
	groups := map[[2]string]*skkGroup{}
	for _, e := range kept {
		key := [2]string{e.Reading, skkOkuri(e)}
		if groups[key] == nil {
			groups[key] = &skkGroup{reading: key[0], okuri: key[1]}
		}
		groups[key].items = append(groups[key].items, e)
	}
	var okuriAri, okuriNasi []string
	for _, group := range slices.SortedFunc(maps.Values(groups), func(a, b *skkGroup) int {
		return cmp.Or(cmp.Compare(a.reading, b.reading), cmp.Compare(a.okuri, b.okuri))
	}) {
		if group.okuri != "" {
			okuriAri = append(okuriAri, x.renderSkkGroup(group))
		} else {
			okuriNasi = append(okuriNasi, x.renderSkkGroup(group))
		}
	}
	return joinLines(slices.Concat(
		[]string{fmt.Sprintf(";; -*- mode: fundamental; coding: %s -*-", emacsCodings[x.encoding]), ";; okuri-ari entries."},
		okuriAri, []string{";; okuri-nasi entries."}, okuriNasi))
}

var skkAnnotationReplacer = strings.NewReplacer("/", " ", ";", " ")

func (x *exporter) renderSkkGroup(group *skkGroup) string {
	slices.SortStableFunc(group.items, func(a, b *Entry) int { return cmp.Compare(b.Priority, a.Priority) })
	var line strings.Builder
	line.WriteString(group.reading + group.okuri + " /")
	for rank, e := range group.items {
		if e.Priority != skkRankToPriority(rank) {
			x.loseFrom(e, "priority", "priority", e.Priority,
				"{n} entries have a priority that skk stores only as candidate order; values are lost")
		}
		skk, candidate := extObject(e.Ext, "x-skk"), skkCandidate(e)
		if expression, ok := skk["expression"]; ok && expression != candidate {
			x.loseExtValue(e, "x-skk", "expression")
		}
		if okuri, ok := skk["okuri"]; ok && okuri != group.okuri {
			x.loseExtValue(e, "x-skk", "okuri")
		}
		line.WriteString(candidate)
		if annotation := skkAnnotationReplacer.Replace(e.Annotation); annotation != "" {
			if annotation != e.Annotation {
				x.loseFrom(e, "annotation-rewritten", "annotation", e.Annotation,
					"{n} annotations contained / or ; and were rewritten with spaces for SKK")
			}
			line.WriteString(";" + annotation)
		}
		line.WriteString("/")
	}
	return line.String()
}

var anthyClassOfPos = map[string]string{
	"noun": "T35", "noun.suru": "T35", "noun.adjectival": "T35",
	"proper-noun": "T35", "proper-noun.person": "JN", "proper-noun.place": "CN",
	"noun.single-kanji": "KJ", "adjective.i": "KY", "verb.ichidan": "KS",
	"unknown": "T35", "none": "T35",
}

var (
	anthyClassNameRe = regexp.MustCompile(`^[A-Za-z0-9]+$`)
	anthyCompoundRe  = regexp.MustCompile(`^#_\S+$`)
)

func anthyClass(e *Entry) string {
	original := extString(extObject(e.Ext, "x-anthy"), "class")
	if anthyClassNameRe.MatchString(original) && cmp.Or(anthyClassPos[original], "unknown") == e.Pos {
		return original
	}
	return cmp.Or(anthyClassOfPos[e.Pos], "T35")
}

func anthyCompound(e *Entry) string {
	compound := extString(extObject(e.Ext, "x-anthy"), "compound")
	if anthyCompoundRe.MatchString(compound) && isOneLineText(compound) && anthyCompoundSurface(compound) == e.Surface {
		return compound
	}
	return ""
}

// anthyFrequency prefers the original frequency until someone edits the priority that was derived from it.
func anthyFrequency(e *Entry) (frequency float64, ok bool) {
	original, hasOriginal := e.Ext["frequency"].(float64)
	_, isFromAnthy := e.Ext["x-anthy"]
	if hasOriginal && original >= 0 && (!isFromAnthy || anthyFrequencyToPriority(original) == e.Priority) {
		return original, true
	}
	if !hasOriginal && e.Priority == 0 {
		return 0, false
	}
	return priorityToAnthyFrequency(e.Priority), true
}

func (x *exporter) writeAnthy(entries []*Entry) string {
	kept := x.prepare(entries, exportRules{
		priority:   true,
		carriesPos: func(e *Entry) bool { return anthyClassPos[anthyClass(e)] == e.Pos },
		carriedExt: func(e *Entry) []string {
			carried := []string{"x-anthy"}
			if frequency, ok := anthyFrequency(e); ok && e.Ext["frequency"] == frequency {
				carried = append(carried, "frequency")
			}
			if anthyCompound(e) != "" {
				carried = append(carried, "segments")
			}
			return carried
		},
		unwritable: func(e *Entry) string {
			if strings.ContainsFunc(e.Reading, isSeparator) || strings.HasPrefix(e.Reading, "#") {
				return "reading contains whitespace or starts with #"
			}
			if strings.ContainsFunc(e.Surface, isSeparator) || (strings.HasPrefix(e.Surface, "#") && anthyCompound(e) == "") {
				return "surface contains whitespace or starts with #"
			}
			return ""
		},
	})
	var readings []string
	words := map[string][]string{}
	lastClass := map[string]string{}
	for _, e := range kept {
		class, compound := anthyClass(e), anthyCompound(e)
		original := extObject(e.Ext, "x-anthy")
		if value, ok := original["class"]; ok && value != class {
			x.loseExtValue(e, "x-anthy", "class")
		}
		if value, ok := original["compound"]; ok && value != compound {
			x.loseExtValue(e, "x-anthy", "compound")
		}
		token := "#" + class
		if exact, ok := anthyFrequency(e); ok {
			frequency := max(1, min(maxAnthyFrequency, math.Round(exact)))
			if frequency != exact {
				x.loseFrom(e, "frequency-adjusted", "frequency", exact,
					fmt.Sprintf("{n} entries had their frequency adjusted to an integer in 1..%d for Anthy", maxAnthyFrequency))
			}
			token += "*" + strconv.Itoa(int(frequency))
		}
		if _, seen := words[e.Reading]; !seen {
			readings = append(readings, e.Reading)
		}
		if lastClass[e.Reading] != token {
			words[e.Reading] = append(words[e.Reading], token)
			lastClass[e.Reading] = token
		}
		words[e.Reading] = append(words[e.Reading], cmp.Or(compound, e.Surface))
	}
	lines := make([]string, len(readings))
	for i, reading := range readings {
		lines[i] = reading + " " + strings.Join(words[reading], " ")
	}
	return joinLines(lines)
}

func (x *exporter) writeMozcSystem(entries []*Entry) string {
	kept := x.prepare(entries, exportRules{
		priority: true, unwritable: rejectCommentReading("#"),
		carriedExt: func(*Entry) []string { return []string{"x-mozc"} },
	})
	lines := make([]string, len(kept))
	for i, e := range kept {
		mozc := extObject(e.Ext, "x-mozc")
		cells := []string{e.Reading, x.mozcID(e, "left_id"), x.mozcID(e, "right_id")}
		cost, ok := extInteger(mozc, "cost")
		if !ok || mozcCostToPriority(cost) != e.Priority {
			if _, exists := mozc["cost"]; exists {
				x.loseExtValue(e, "x-mozc", "cost")
			}
			cost = priorityToMozcCost(e.Priority)
		}
		cells = append(cells, strconv.Itoa(cost), e.Surface)
		if extra, exists := mozc["extra_columns"]; exists {
			if columns, ok := oneLineStrings(extra); ok {
				cells = append(cells, columns...)
			} else {
				x.loseExtValue(e, "x-mozc", "extra_columns")
			}
		}
		lines[i] = strings.Join(cells, "\t")
	}
	return joinLines(lines)
}

func (x *exporter) mozcID(e *Entry, key string) string {
	mozc := extObject(e.Ext, "x-mozc")
	id, ok := extInteger(mozc, key)
	if ok && id >= 0 {
		return strconv.Itoa(id)
	}
	if _, exists := mozc[key]; exists {
		x.loseExtValue(e, "x-mozc", key)
	}
	x.warn("{n} Mozc left/right IDs are missing in ext; written as 0, which needs id.def based assignment before use")
	return "0"
}

func oneLineStrings(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	texts := make([]string, len(items))
	for i, item := range items {
		if texts[i], ok = item.(string); !ok || !isOneLineText(texts[i]) {
			return nil, false
		}
	}
	return texts, true
}

var xmlTextEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func (x *exporter) writeMacosPlist(entries []*Entry) string {
	lines := []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">`,
		`<plist version="1.0">`, "<array>",
	}
	for _, e := range x.prepare(entries, exportRules{flags: []string{"abbreviation"}}) {
		lines = append(lines, "\t<dict>",
			"\t\t<key>phrase</key>", "\t\t<string>"+xmlTextEscaper.Replace(e.Surface)+"</string>",
			"\t\t<key>shortcut</key>", "\t\t<string>"+xmlTextEscaper.Replace(e.Reading)+"</string>",
			"\t</dict>")
	}
	return joinLines(append(lines, "</array>", "</plist>"))
}

func quoteCSV(cell string) string {
	if !strings.ContainsAny(cell, `",`) {
		return cell
	}
	return `"` + strings.ReplaceAll(cell, `"`, `""`) + `"`
}

func (x *exporter) writeMacosAdditional(entries []*Entry) string {
	var lines []string
	for _, e := range x.prepare(entries, exportRules{comment: true, pos: true,
		carriedExt: func(e *Entry) []string {
			if oneLineExt(e, "x-macos-col4") == "" {
				return nil
			}
			return []string{"x-macos-col4"}
		}}) {
		cells := []string{e.Reading, e.Surface, resolveTargetPos(e, x.target).name, oneLineExt(e, "x-macos-col4"), e.Comment}
		for i, cell := range cells {
			cells[i] = quoteCSV(cell)
		}
		lines = append(lines, strings.Join(cells, ","))
	}
	return joinLines(lines)
}
