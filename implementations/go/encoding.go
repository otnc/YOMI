package yomi

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
)

var encodingAliases = map[string]string{
	"utf-8": "utf-8", "utf8": "utf-8",
	"utf-16le": "utf-16le", "utf-16": "utf-16le", "utf-16be": "utf-16be",
	"euc-jp": "euc-jp", "eucjp": "euc-jp",
	"shift-jis": "shift_jis", "sjis": "shift_jis", "windows-31j": "shift_jis", "cp932": "shift_jis",
}

func normalizeEncoding(label string) (string, error) {
	name, ok := encodingAliases[strings.ReplaceAll(strings.ToLower(label), "_", "-")]
	if !ok {
		return "", fmt.Errorf("unsupported encoding: %s (supported: utf-8, utf-16le, utf-16be, euc-jp, shift_jis)", label)
	}
	return name, nil
}

var legacyEncodings = map[string]encoding.Encoding{
	"euc-jp": japanese.EUCJP, "shift_jis": japanese.ShiftJIS,
}

// Decoded is text read from dictionary bytes. Lossy is true when some bytes were invalid and became U+FFFD.
type Decoded struct {
	Text     string
	Encoding string
	Lossy    bool
	Warnings []string
}

var byteOrderMarks = []struct {
	encoding string
	mark     []byte
}{
	{"utf-8", []byte{0xef, 0xbb, 0xbf}},
	{"utf-16le", []byte{0xff, 0xfe}},
	{"utf-16be", []byte{0xfe, 0xff}},
}

// Decode reads dictionary bytes. An empty label makes it guess between UTF-8, UTF-16, EUC-JP and Shift_JIS.
//
//	decoded, err := yomi.Decode(data, "")
func Decode(data []byte, label string) (*Decoded, error) {
	if label != "" {
		name, err := normalizeEncoding(label)
		if err != nil {
			return nil, err
		}
		return decodeAs(data, name), nil
	}
	for _, bom := range byteOrderMarks {
		if bytes.HasPrefix(data, bom.mark) {
			return decodeAs(data, bom.encoding), nil
		}
	}
	if name := guessUTF16(data); name != "" {
		decoded := decodeAs(data, name)
		decoded.Warnings = slices.Insert(decoded.Warnings, 0,
			fmt.Sprintf("no BOM found; detected %s from NUL byte pattern", strings.ToUpper(name)))
		return decoded, nil
	}
	if !utf8.Valid(data) {
		if decoded := decodeBySample(data); decoded != nil {
			return decoded, nil
		}
		return decodeByScore(data), nil
	}
	decoded := decodeAs(data, "utf-8")
	if strings.Contains(decoded.Text, "\x00") {
		decoded.Warnings = append(decoded.Warnings,
			"decoded text contains NUL characters; the encoding may be wrong (try --encoding)")
	}
	return decoded, nil
}

func decodeAs(data []byte, name string) *Decoded {
	for _, bom := range byteOrderMarks {
		if bom.encoding == name {
			data = bytes.TrimPrefix(data, bom.mark)
		}
	}
	decoded := &Decoded{Encoding: name}
	switch name {
	case "utf-8":
		decoded.Lossy = !utf8.Valid(data)
		decoded.Text = strings.ToValidUTF8(string(data), "\uFFFD")
	case "utf-16le", "utf-16be":
		decoded.Text, decoded.Lossy = decodeUTF16(data, name == "utf-16le")
	default:
		// The decoder returns no error for invalid bytes. Neither encoding can hold U+FFFD, so finding it always means invalid input.
		text, _ := legacyEncodings[name].NewDecoder().Bytes(data)
		decoded.Text = string(text)
		decoded.Lossy = strings.ContainsRune(decoded.Text, '\uFFFD')
	}
	if decoded.Lossy {
		decoded.Warnings = []string{fmt.Sprintf(
			"decoded text contains %d replacement characters (U+FFFD); some bytes could not be decoded, the encoding may be wrong (try --encoding)",
			strings.Count(decoded.Text, "\uFFFD"))}
	}
	return decoded
}

func decodeUTF16(data []byte, littleEndian bool) (text string, lossy bool) {
	var order binary.ByteOrder = binary.BigEndian
	if littleEndian {
		order = binary.LittleEndian
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[i*2:])
	}
	runes := utf16.Decode(units)
	lossy = !slices.Equal(utf16.Encode(runes), units)
	if len(data)%2 != 0 {
		runes, lossy = append(runes, '\uFFFD'), true
	}
	return string(runes), lossy
}

// guessUTF16 finds UTF-16 without a BOM, which some Microsoft IME exports use. ASCII and line breaks leave a NUL in one half of each pair.
func guessUTF16(data []byte) string {
	if len(data) < 4 || len(data)%2 != 0 {
		return ""
	}
	sample := data[:min(len(data), 4096)]
	evenNULs, oddNULs := 0, 0
	for i := 0; i < len(sample); i += 2 {
		if sample[i] == 0 {
			evenNULs++
		}
		if sample[i+1] == 0 {
			oddNULs++
		}
	}
	threshold := float64(len(sample)/2) * 0.3
	switch {
	case evenNULs == 0 && float64(oddNULs) > threshold:
		return "utf-16le"
	case oddNULs == 0 && float64(evenNULs) > threshold:
		return "utf-16be"
	}
	return ""
}

const encodingSampleSize = 64 << 10

// decodeBySample decodes the whole input only once, in the encoding that fits its first lines. It returns nil when the sample leaves any doubt: when the scores are close, or when some byte of the whole input is invalid in the chosen encoding.
func decodeBySample(data []byte) *Decoded {
	if len(data) <= encodingSampleSize || bytes.IndexByte(data, 0) >= 0 {
		return nil
	}
	// In UTF-8, EUC-JP and Shift_JIS, LF is never a part of another character, so a sample that ends there has no cut character.
	end := bytes.LastIndexByte(data[:encodingSampleSize], '\n') + 1
	sample := decodeByScore(data[:end])
	if len(sample.Warnings) > 0 {
		return nil
	}
	decoded := decodeAs(data, sample.Encoding)
	if decoded.Lossy {
		return nil
	}
	return decoded
}

// decodeByScore keeps UTF-8 as a candidate: a few damaged bytes must not turn the whole file into Shift_JIS mojibake.
func decodeByScore(data []byte) *Decoded {
	candidates := []*Decoded{decodeAs(data, "utf-8"), decodeAs(data, "euc-jp"), decodeAs(data, "shift_jis")}
	if bytes.Contains(data, []byte{0}) && len(data)%2 == 0 {
		candidates = append(candidates, decodeAs(data, "utf-16le"), decodeAs(data, "utf-16be"))
	}
	scores := map[*Decoded]int{}
	for _, candidate := range candidates {
		scores[candidate] = japaneseScore(candidate.Text)
	}
	slices.SortStableFunc(candidates, func(a, b *Decoded) int { return scores[b] - scores[a] })
	best := candidates[0]
	margin := float64(scores[best] - scores[candidates[1]])
	warning := ""
	if strings.HasPrefix(best.Encoding, "utf-16") {
		warning = fmt.Sprintf("no BOM found; detected %s by decoding score", strings.ToUpper(best.Encoding))
	} else if margin < max(10, float64(utf8.RuneCountInString(best.Text))*0.05) {
		details := make([]string, len(candidates))
		for i, candidate := range candidates {
			details[i] = fmt.Sprintf("%s: %d", candidate.Encoding, scores[candidate])
		}
		warning = fmt.Sprintf("encoding detection is ambiguous (%s); chose %s. Use --encoding to override",
			strings.Join(details, ", "), best.Encoding)
	}
	if warning != "" {
		best.Warnings = slices.Insert(best.Warnings, 0, warning)
	}
	return best
}

func japaneseScore(text string) int {
	score := 0
	for _, c := range text {
		switch {
		case c == '\uFFFD':
			score -= 20
		case c >= 0x3040 && c <= 0x30ff:
			score += 3
		case c >= 0x4e00 && c <= 0x9fff:
			score += 2
		case c >= 0xff61 && c <= 0xff9f:
			// Mojibake often looks like a run of half-width katakana.
			score -= 2
		case c < 0x20 && c != '\n' && c != '\r' && c != '\t':
			score -= 10
		}
	}
	return score
}

type replacedCluster struct {
	line  int
	value string
}

// encodeText writes "?" for each grapheme cluster that the encoding cannot express in full, so that no cluster is ever written in part.
func encodeText(text, name string) ([]byte, []replacedCluster) {
	switch name {
	case "utf-8":
		return []byte(text), nil
	case "utf-16le":
		return encodeUTF16(text, binary.LittleEndian), nil
	case "utf-16be":
		return encodeUTF16(text, binary.BigEndian), nil
	}
	encoder := legacyEncodings[name].NewEncoder()
	var encoded []byte
	var replaced []replacedCluster
	line := 1
	for lineText := range strings.Lines(text) {
		if whole, err := encoder.Bytes([]byte(lineText)); err == nil {
			encoded = append(encoded, whole...)
			line++
			continue
		}
		clusters := uniseg.NewGraphemes(lineText)
		for clusters.Next() {
			cluster, err := encoder.Bytes(clusters.Bytes())
			if err != nil {
				cluster = []byte("?")
				replaced = append(replaced, replacedCluster{line, clusters.Str()})
			}
			encoded = append(encoded, cluster...)
		}
		line++
	}
	return encoded, replaced
}

func encodeUTF16(text string, order binary.AppendByteOrder) []byte {
	encoded := order.AppendUint16(nil, 0xfeff)
	for _, unit := range utf16.Encode([]rune(text)) {
		encoded = order.AppendUint16(encoded, unit)
	}
	return encoded
}
