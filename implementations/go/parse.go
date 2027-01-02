package yomi

import (
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

func (d *Dictionary) add(entry Entry) *Entry {
	e := d.allocate()
	*e = entry
	e.Pos = cmp.Or(e.Pos, "unknown")
	d.Entries = append(d.Entries, e)
	return e
}

func (d *Dictionary) skipLine(line int, text, reason string) {
	d.lose(Loss{Code: "invalid-line", Line: line, Value: text},
		fmt.Sprintf("line %d: skipped, %s", line, reason))
}

func (d *Dictionary) skipComment(line int, text string) {
	d.lose(Loss{Code: "comment-line", Line: line, Value: text},
		"{n} comment lines are not carried over; check them for a license or attribution")
}

// ParseTsvUser parses a Mozc, Google Japanese Input or Microsoft IME user dictionary: reading, surface, part of speech and an optional comment, which these IMEs show in the candidate list.
func ParseTsvUser(text string) *Dictionary { return parseTsvUser(text, "tsv-user") }

func parseTsvUser(text, format string) *Dictionary {
	dict := newDictionary()
	for number, line := range numberedLines(text) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			dict.skipComment(number, line)
			continue
		}
		cells := strings.Split(line, "\t")
		if len(cells) < 2 {
			if cells = strings.Fields(line); len(cells) >= 2 {
				dict.warnf("line %d: no tab found, split on whitespace (surfaces containing spaces will be mis-split)", number)
			}
		}
		dict.addUserRow(cells, line, format, number)
	}
	return dict
}

func (d *Dictionary) addUserRow(cells []string, text, format string, line int) {
	if len(cells) < 2 {
		d.skipLine(line, text, "fewer than 2 columns")
		return
	}
	e := d.add(Entry{Reading: cells[0], Surface: cells[1], Line: line})
	if len(cells) > 2 {
		d.setOriginalPos(e, cells[2], format)
		e.Annotation = strings.Join(cells[3:], "\t")
	}
}

func parseMeltypeUser(text string) *Dictionary {
	dict := parseTsvUser(text, "meltype-user")
	for _, e := range dict.Entries {
		if e.Annotation != "" {
			e.setExt("category", e.Annotation)
			e.Annotation = ""
		}
	}
	return dict
}

func isMozcSystemRow(cells []string) bool {
	return len(cells) >= 5 && isDigits(cells[1]) && isDigits(cells[2]) && isDigits(strings.TrimPrefix(cells[3], "-"))
}

func isDigits(text string) bool {
	return text != "" && !strings.ContainsFunc(text, func(c rune) bool { return c < '0' || c > '9' })
}

func parseMozcSystem(text string) *Dictionary {
	dict := newDictionary()
	dict.parseChunks(splitChunks(text, 1, minChunkSize), func(part *Dictionary, _ int, c chunk) { part.addMozcSystemRows(c) })
	if len(dict.Entries) > 0 {
		dict.warn("Mozc left/right IDs need id.def to resolve into parts of speech; preserved in ext, pos left as unknown")
	}
	return dict
}

func (d *Dictionary) addMozcSystemRows(c chunk) {
	for number, line := range c.lines() {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			d.skipComment(number, line)
			continue
		}
		cells := strings.Split(line, "\t")
		if !isMozcSystemRow(cells) {
			d.skipLine(number, line, "not a Mozc system dictionary line")
			continue
		}
		var numbers [3]int
		var errs error
		for n := range numbers {
			value, err := strconv.Atoi(cells[n+1])
			numbers[n], errs = value, errors.Join(errs, err)
		}
		if errs != nil {
			d.skipLine(number, line, "a Mozc ID or cost is out of range")
			continue
		}
		mozc := map[string]any{"left_id": float64(numbers[0]), "right_id": float64(numbers[1]), "cost": float64(numbers[2])}
		if len(cells) > 5 {
			extra := make([]any, len(cells)-5)
			for n, cell := range cells[5:] {
				extra[n] = cell
			}
			mozc["extra_columns"] = extra
			d.warn("{n} lines have extra columns, kept in ext")
		}
		d.add(Entry{Reading: cells[0], Surface: cells[4], Line: number,
			Priority: mozcCostToPriority(numbers[2]), Ext: map[string]any{"x-mozc": mozc}})
	}
}

func splitDelimited(line, delimiters string) []string {
	var cells []string
	var cell strings.Builder
	quoted := false
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == '"' && quoted && i+1 < len(runes) && runes[i+1] == '"':
			cell.WriteRune(c)
			i++
		case c == '"':
			quoted = !quoted
		case !quoted && strings.ContainsRune(delimiters, c):
			cells = append(cells, cell.String())
			cell.Reset()
		default:
			cell.WriteRune(c)
		}
	}
	return append(cells, cell.String())
}

// parseAtok reads the current tab separated word files and the older comma separated ones.
func parseAtok(text string) *Dictionary {
	dict := newDictionary()
	for number, line := range numberedLines(text) {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "!") || strings.HasPrefix(line, "！") {
			continue
		}
		cells := strings.Split(line, "\t")
		if len(cells) < 2 {
			cells = splitDelimited(line, ",、")
		}
		dict.addUserRow(cells, line, "atok", number)
	}
	return dict
}

var (
	skkConcatRe  = regexp.MustCompile(`^\(concat\s+((?:"(?:\\.|[^"\\])*"\s*)+)\)$`)
	lispStringRe = regexp.MustCompile(`"((?:\\.|[^"\\])*)"`)
	lispEscapeRe = regexp.MustCompile(`\\(?:([0-7]{1,3})|x\{([0-9a-fA-F]{1,6})\}|x([0-9a-fA-F]{1,6})|(.))`)
	lispCallRe   = regexp.MustCompile(`^\([a-zA-Z][\w-]*(\s|\))`)
)

var lispControlEscapes = map[string]string{"n": "\n", "t": "\t", "r": "\r"}

// evaluateSkkConcat returns the text of a (concat "literal"...) candidate. It fails on every other expression, and on octal escapes above \177, which are raw bytes in Emacs rather than characters.
func evaluateSkkConcat(expression string) (string, bool) {
	if !strings.HasPrefix(expression, "(") {
		return "", false
	}
	match := skkConcatRe.FindStringSubmatch(expression)
	if match == nil {
		return "", false
	}
	valid := true
	var text strings.Builder
	for _, literal := range lispStringRe.FindAllStringSubmatch(match[1], -1) {
		text.WriteString(lispEscapeRe.ReplaceAllStringFunc(literal[1], func(escape string) string {
			parts := lispEscapeRe.FindStringSubmatch(escape)
			if char := parts[4]; char != "" {
				if control, ok := lispControlEscapes[char]; ok {
					return control
				}
				return char
			}
			digits, base, limit := parts[2]+parts[3], 16, uint64(0x10ffff)
			if parts[1] != "" {
				digits, base, limit = parts[1], 8, 0x7f
			}
			code, err := strconv.ParseUint(digits, base, 32)
			if err != nil || code > limit || (code >= 0xd800 && code <= 0xdfff) {
				valid = false
			}
			return string(rune(code))
		}))
	}
	return text.String(), valid
}

// scanSkk calls visit for each byte outside quotes and parentheses until visit returns false.
func scanSkk(text string, visit func(i int, c byte) bool) {
	quoted, depth := false, 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth == 0 && !visit(i, c):
			return
		}
	}
}

func splitSkkCandidates(body string) []string {
	candidates := make([]string, 0, strings.Count(body, "/")+1)
	start := 0
	scanSkk(body, func(i int, c byte) bool {
		if c == '/' {
			candidates = append(candidates, body[start:i])
			start = i + 1
		}
		return true
	})
	candidates = append(candidates, body[start:])
	return slices.DeleteFunc(candidates, func(s string) bool { return s == "" })
}

func cutSkkAnnotation(candidate string) (surface, annotation string) {
	surface = candidate
	scanSkk(candidate, func(i int, c byte) bool {
		if c != ';' {
			return true
		}
		surface, annotation = candidate[:i], candidate[i+1:]
		return false
	})
	return surface, annotation
}

// ParseSkk parses an SKK-JISYO dictionary. Okuri-ari readings lose the letter that SKK appends, which is kept in ext.
func ParseSkk(text string) *Dictionary {
	dict := newDictionary()
	chunks := splitChunks(text, 1, minChunkSize)
	startsInOkuriAri := make([]bool, len(chunks))
	for i, c := range chunks[:len(chunks)-1] {
		startsInOkuriAri[i+1] = endsInOkuriAri(c.text, startsInOkuriAri[i])
	}
	dict.parseChunks(chunks, func(part *Dictionary, i int, c chunk) { part.addSkkLines(c, startsInOkuriAri[i]) })
	if len(dict.Entries) > 0 {
		dict.warn("SKK dictionaries carry no part of speech; pos left as unknown")
	}
	return dict
}

// okuriSection reports whether the line starts a section, and whether that is the okuri-ari one.
func okuriSection(line string) (isOkuriAri, ok bool) {
	if !strings.HasPrefix(line, ";") {
		return false, false
	}
	isOkuriAri = strings.Contains(line, "okuri-ari")
	return isOkuriAri, isOkuriAri || strings.Contains(line, "okuri-nasi")
}

// endsInOkuriAri finds the section in effect after text by looking for the last line that starts one.
func endsInOkuriAri(text string, startsInOkuriAri bool) bool {
	for end := len(text); ; {
		marker := strings.LastIndex(text[:end], "okuri-")
		if marker < 0 {
			return startsInOkuriAri
		}
		start := strings.LastIndexAny(text[:marker], "\r\n") + 1
		line := text[start:]
		if length := strings.IndexAny(line, "\r\n"); length >= 0 {
			line = line[:length]
		}
		if isOkuriAri, ok := okuriSection(line); ok {
			return isOkuriAri
		}
		end = start
	}
}

func (d *Dictionary) addSkkLines(c chunk, inOkuriAri bool) {
	for number, line := range c.lines() {
		isOkuriAri, isSection := okuriSection(line)
		switch {
		case strings.TrimSpace(line) == "":
		case isSection:
			inOkuriAri = isOkuriAri
		case strings.HasPrefix(line, ";") && strings.Contains(line, "-*-"):
		case strings.HasPrefix(line, ";;"):
			d.skipComment(number, line)
		default:
			d.addSkkLine(line, inOkuriAri, number)
		}
	}
}

// cutSkkLine splits a line such as "かんじ /漢字/感じ/" into the reading and the text between the outer slashes.
func cutSkkLine(line string) (reading, candidates string, ok bool) {
	end := strings.IndexFunc(line, isASCIISpace)
	if end <= 0 {
		return "", "", false
	}
	body := strings.TrimFunc(line[end:], isASCIISpace)
	if len(body) < 2 || body[0] != '/' || body[len(body)-1] != '/' {
		return "", "", false
	}
	return line[:end], body[1 : len(body)-1], true
}

// cutSkkOkuri splits off the letter that SKK appends to an okuri-ari reading. A reading that is ASCII throughout has none.
func cutSkkOkuri(reading string) (stem, okuri string, ok bool) {
	last := len(reading) - 1
	if last < 1 || reading[last] < 'a' || reading[last] > 'z' || reading[last-1] < utf8.RuneSelf {
		return "", "", false
	}
	return reading[:last], reading[last:], true
}

func (d *Dictionary) addSkkLine(text string, inOkuriAri bool, line int) {
	reading, candidates, ok := cutSkkLine(text)
	if !ok {
		d.skipLine(line, text, "not an SKK dictionary line")
		return
	}
	okuri, affix := "", ""
	if stem, letter, hasOkuri := cutSkkOkuri(reading); inOkuriAri && hasOkuri {
		reading, okuri = stem, letter
	}
	if strings.HasPrefix(reading, ">") {
		affix = "suffix"
	} else if strings.HasSuffix(reading, ">") {
		affix = "prefix"
	}
	for rank, candidate := range splitSkkCandidates(candidates) {
		raw, annotation := cutSkkAnnotation(candidate)
		surface, isLiteral := evaluateSkkConcat(raw)
		expression := ""
		if isLiteral {
			expression = raw
		} else if lispCallRe.MatchString(raw) {
			d.lose(Loss{Code: "dynamic-candidate", Line: line, Reading: reading, Field: "surface", Value: candidate},
				fmt.Sprintf("line %d: dynamic SKK candidate expression not carried over: %s", line, raw))
			continue
		} else {
			surface = raw
		}
		e := d.add(Entry{Reading: reading, Surface: surface, Annotation: annotation,
			Priority: skkRankToPriority(rank), Line: line})
		if okuri != "" {
			e.Flags = []string{"okurigana-stem"}
		}
		if okuri != "" || affix != "" || expression != "" {
			skk := map[string]any{}
			for key, value := range map[string]string{"okuri": okuri, "affix_marker": affix, "expression": expression} {
				if value != "" {
					skk[key] = value
				}
			}
			e.setExt("x-skk", skk)
		}
	}
}

var anthyClassPos = map[string]string{
	"T35": "noun", "T30": "noun", "JN": "proper-noun.person", "CN": "proper-noun.place",
	"KJ": "noun.single-kanji", "KY": "adjective.i", "KS": "verb.ichidan",
}

var (
	anthyClassRe    = regexp.MustCompile(`^#([A-Za-z0-9]+)(?:\*(\d+))?$`)
	anthySegmentRe  = regexp.MustCompile(`^(\d+)(.*)$`)
	anthyBoundaryRe = regexp.MustCompile(`_\d+`)
)

func anthyCompoundSurface(compound string) string {
	return anthyBoundaryRe.ReplaceAllString(strings.TrimPrefix(compound, "#"), "")
}

func anthySegments(compound string) []any {
	var segments []any
	for part := range strings.SplitSeq(strings.TrimPrefix(compound, "#"), "_") {
		if part == "" {
			continue
		}
		segment := map[string]any{"surface": part}
		if match := anthySegmentRe.FindStringSubmatch(part); match != nil {
			length, _ := strconv.ParseFloat(match[1], 64)
			segment = map[string]any{"reading_length": length, "surface": match[2]}
		}
		segments = append(segments, segment)
	}
	return segments
}

// isSeparator leaves out U+3000, which is a legitimate surface character.
func isSeparator(c rune) bool { return c == ' ' || (c >= '\t' && c <= '\r') }

func parseAnthy(text string) *Dictionary {
	dict := newDictionary()
	unmapped := map[string]bool{}
	for number, line := range numberedLines(text) {
		tokens := strings.FieldsFunc(line, isSeparator)
		if len(tokens) == 0 {
			continue
		}
		if strings.HasPrefix(line, "#") {
			dict.skipComment(number, line)
			continue
		}
		class := ""
		var frequency *float64
		for _, token := range tokens[1:] {
			if match := anthyClassRe.FindStringSubmatch(token); match != nil {
				class, frequency = match[1], nil
				if value, err := strconv.ParseFloat(match[2], 64); err == nil {
					frequency = new(min(value, maxSafeInteger))
				}
				continue
			}
			if class == "" {
				dict.lose(Loss{Code: "invalid-line", Line: number, Reading: tokens[0], Field: "surface", Value: token},
					fmt.Sprintf("line %d: surface %q without a class, skipped", number, token))
				continue
			}
			anthy := map[string]any{"class": class}
			e := dict.add(Entry{Reading: tokens[0], Surface: token, Pos: anthyClassPos[class], Line: number})
			e.setExt("x-anthy", anthy)
			if strings.HasPrefix(token, "#_") {
				e.Surface = anthyCompoundSurface(token)
				anthy["compound"] = token
				e.setExt("segments", anthySegments(token))
			}
			if frequency != nil {
				e.setExt("frequency", *frequency)
				e.Priority = anthyFrequencyToPriority(*frequency)
			}
			if e.Pos == "unknown" {
				unmapped[class] = true
			}
		}
	}
	if len(unmapped) > 0 {
		dict.warnf("Anthy classes not mapped to a common POS yet: %s (preserved in ext)",
			strings.Join(slices.Sorted(maps.Keys(unmapped)), ", "))
	}
	return dict
}

type plistDict struct {
	Items []struct {
		XMLName xml.Name
		Text    string `xml:",chardata"`
	} `xml:",any"`
}

func parseMacosPlist(text string) *Dictionary {
	dict := newDictionary()
	decoder := xml.NewDecoder(strings.NewReader(text))
	// The text is already UTF-8, whatever the XML declaration says.
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			dict.lose(Loss{Code: "invalid-line", Field: "plist"}, fmt.Sprintf("plist is not valid XML, the rest was skipped: %v", err))
			break
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "dict" {
			continue
		}
		line, _ := decoder.InputPos()
		var item plistDict
		if err := decoder.DecodeElement(&item, &start); err != nil {
			continue
		}
		dict.addPlistItem(item, line)
	}
	if len(dict.Entries) == 0 {
		dict.warn("no phrase/shortcut pairs found in plist")
	} else {
		dict.warn("macOS user dictionary carries no part of speech; pos left as unknown, entries flagged as abbreviation")
	}
	return dict
}

func (d *Dictionary) addPlistItem(item plistDict, line int) {
	fields := map[string]string{}
	for i := 0; i+1 < len(item.Items); i += 2 {
		fields[item.Items[i].Text] = item.Items[i+1].Text
	}
	shortcut, phrase := fields["shortcut"], fields["phrase"]
	if shortcut == "" || phrase == "" {
		d.lose(Loss{Code: "empty-field", Line: line, Reading: shortcut, Surface: phrase},
			"{n} plist entries with empty phrase or shortcut were skipped")
		return
	}
	if uniseg.GraphemeClusterCount(shortcut) > 32 || uniseg.GraphemeClusterCount(phrase) > 64 {
		d.warn("{n} entries exceed macOS limits (reading 32, phrase 64 characters); macOS may reject them on import")
	}
	d.add(Entry{Reading: shortcut, Surface: phrase, Flags: []string{"abbreviation"}, Line: line})
}

// parseMacosAdditional reads reading,surface,pos,,memo. macOS does not register the memo, so it is a comment.
func parseMacosAdditional(text string) *Dictionary {
	dict := newDictionary()
	for number, line := range numberedLines(text) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		cells := splitDelimited(line, ",")
		if len(cells) < 2 {
			dict.skipLine(number, line, "fewer than 2 columns")
			continue
		}
		if len(cells) > 5 {
			dict.lose(Loss{Code: "column", Line: number, Reading: cells[0], Surface: cells[1], Value: strings.Join(cells[5:], ",")},
				"{n} lines have more than 5 columns; the rest is lost")
		}
		cells = append(cells, "", "", "")
		e := dict.add(Entry{Reading: cells[0], Surface: cells[1], Comment: cells[4], Line: number})
		dict.setOriginalPos(e, cells[2], "macos-additional")
		if cells[3] != "" {
			e.setExt("x-macos-col4", cells[3])
		}
	}
	return dict
}
