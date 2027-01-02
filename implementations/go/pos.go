package yomi

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Registries and mappings to the names used by existing IMEs. See docs/pos.md.

var posRegistry = []string{
	"unknown",
	"none",
	"noun",
	"noun.suru",
	"noun.zuru",
	"noun.adjectival",
	"noun.suru-adjectival",
	"noun.adverbial",
	"noun.single-kanji",
	"proper-noun",
	"proper-noun.person",
	"proper-noun.person.family",
	"proper-noun.person.given",
	"proper-noun.person.other",
	"proper-noun.place",
	"proper-noun.place.suffixed",
	"proper-noun.organization",
	"proper-noun.product",
	"proper-noun.work",
	"verb",
	"verb.godan",
	"verb.ichidan",
	"verb.suru",
	"verb.zuru",
	"verb.kuru",
	"verb.rahen",
	"verb.nahen",
	"adjective.i",
	"adjective.na",
	"adjective.tari",
	"adverb",
	"rentaishi",
	"conjunction",
	"interjection",
	"independent",
	"particle",
	"particle.final",
	"auxiliary",
	"prefix",
	"prefix.person",
	"prefix.place",
	"prefix.number",
	"suffix",
	"suffix.person",
	"suffix.place",
	"suffix.organization",
	"suffix.counter",
	"suffix.number",
	"ordinal",
	"number",
	"symbol",
	"symbol.alphabet",
	"symbol.emoticon",
	"symbol.punctuation",
	"phrase",
	"phrase.idiom",
}

var flagRegistry = []string{
	"abbreviation",
	"standalone-only",
	"suggestion-only",
	"suggestion-also",
	"candidate-only",
	"suppress",
	"misspelled",
	"rare",
	"shortened",
	"case-sensitive",
	"isolated",
	"okurigana-stem",
	"inflected",
	"no-learning",
	"template",
	"connect-suru",
	"connect-na",
	"connect-sa",
}

var godanRowKana = map[string]string{
	"a":  "ア",
	"ka": "カ",
	"ga": "ガ",
	"sa": "サ",
	"za": "ザ",
	"ta": "タ",
	"da": "ダ",
	"na": "ナ",
	"ba": "バ",
	"pa": "パ",
	"ma": "マ",
	"ya": "ヤ",
	"ra": "ラ",
	"wa": "ワ",
	"ha": "ハ",
}

var posOfName = map[string]string{
	"名詞":       "noun",
	"一般名詞":     "noun",
	"普通名詞":     "noun",
	"固有名詞":     "proper-noun",
	"固有一般":     "proper-noun",
	"その他の固有名詞": "proper-noun",
	"人名":       "proper-noun.person",
	"固有人名":     "proper-noun.person",
	"その他の人名":   "proper-noun.person.other",
	"固有人他":     "proper-noun.person.other",
	"姓":        "proper-noun.person.family",
	"固有人姓":     "proper-noun.person.family",
	"名":        "proper-noun.person.given",
	"地名":       "proper-noun.place",
	"地名その他":    "proper-noun.place",
	"固有地名":     "proper-noun.place",
	"単純地名":     "proper-noun.place",
	"接尾語付き地名":  "proper-noun.place.suffixed",
	"組織":       "proper-noun.organization",
	"組織名":      "proper-noun.organization",
	"固有組織":     "proper-noun.organization",
	"固有商品":     "proper-noun.product",
	"名詞サ変":     "noun.suru",
	"サ変名詞":     "noun.suru",
	"さ変名詞":     "noun.suru",
	"名詞ザ変":     "noun.zuru",
	"ざ変名詞":     "noun.zuru",
	"名詞形動":     "noun.adjectival",
	"形動名詞":     "noun.adjectival",
	"形容動詞":     "adjective.na",
	"名サ形動":     "noun.suru-adjectival",
	"さ変形動名詞":   "noun.suru-adjectival",
	"副詞的名詞":    "noun.adverbial",
	"単漢字":      "noun.single-kanji",
	"副詞":       "adverb",
	"連体詞":      "rentaishi",
	"接続詞":      "conjunction",
	"感動詞":      "interjection",
	"独立語":      "independent",
	"その他自立語":   "independent",
	"助詞":       "particle",
	"終助詞":      "particle.final",
	"助動詞":      "auxiliary",
	"接頭語":      "prefix",
	"接頭辞":      "prefix",
	"姓名接頭語":    "prefix.person",
	"地名接頭語":    "prefix.place",
	"数字列接頭語":   "prefix.number",
	"冠数詞":      "prefix.number",
	"接尾語":      "suffix",
	"接尾辞":      "suffix",
	"接尾一般":     "suffix",
	"接尾人名":     "suffix.person",
	"人名接尾語":    "suffix.person",
	"接尾地名":     "suffix.place",
	"地名接尾語":    "suffix.place",
	"組織名接尾語":   "suffix.organization",
	"数字列接尾語":   "suffix.number",
	"助数詞":      "suffix.counter",
	"数":        "number",
	"数詞":       "number",
	"序数詞":      "ordinal",
	"記号":       "symbol",
	"顔文字":      "symbol.emoticon",
	"アルファベット":  "symbol.alphabet",
	"句読点":      "symbol.punctuation",
	"短縮よみ":     "unknown",
	"短縮読み":     "unknown",
	"成句":       "phrase.idiom",
	"慣用句":      "phrase.idiom",
	"動詞":       "verb",
	"五段動詞":     "verb.godan",
	"一段動詞":     "verb.ichidan",
	"動詞一段":     "verb.ichidan",
	"カ変動詞":     "verb.kuru",
	"動詞カ変":     "verb.kuru",
	"サ変動詞":     "verb.suru",
	"動詞サ変":     "verb.suru",
	"ザ変動詞":     "verb.zuru",
	"動詞ザ変":     "verb.zuru",
	"ラ変動詞":     "verb.rahen",
	"動詞ラ変":     "verb.rahen",
	"ナ変動詞":     "verb.nahen",
	"形容詞":      "adjective.i",
	"形動タリ":     "adjective.tari",
	"その他":      "unknown",
	"無品詞":      "none",
	"品詞なし":     "none",
	"サジェストのみ":  "unknown",
	"抑制単語":     "unknown",
}

var tsvNames = map[string]string{
	"noun":                       "名詞",
	"noun.suru":                  "名詞サ変",
	"noun.zuru":                  "名詞ザ変",
	"noun.adjectival":            "名詞形動",
	"noun.suru-adjectival":       "名サ形動",
	"noun.adverbial":             "副詞的名詞",
	"noun.single-kanji":          "単漢字",
	"proper-noun":                "固有名詞",
	"proper-noun.person":         "人名",
	"proper-noun.person.family":  "姓",
	"proper-noun.person.given":   "名",
	"proper-noun.person.other":   "固有人他",
	"proper-noun.place":          "地名",
	"proper-noun.place.suffixed": "接尾語付き地名",
	"proper-noun.organization":   "組織",
	"proper-noun.product":        "固有商品",
	"verb":                       "動詞",
	"verb.godan":                 "五段動詞",
	"verb.ichidan":               "動詞一段",
	"verb.suru":                  "動詞サ変",
	"verb.zuru":                  "動詞ザ変",
	"verb.kuru":                  "動詞カ変",
	"verb.rahen":                 "動詞ラ変",
	"verb.nahen":                 "ナ変動詞",
	"adjective.i":                "形容詞",
	"adjective.na":               "形容動詞",
	"adjective.tari":             "形動タリ",
	"adverb":                     "副詞",
	"rentaishi":                  "連体詞",
	"conjunction":                "接続詞",
	"interjection":               "感動詞",
	"independent":                "独立語",
	"particle":                   "助詞",
	"particle.final":             "終助詞",
	"auxiliary":                  "助動詞",
	"prefix":                     "接頭語",
	"prefix.person":              "姓名接頭語",
	"prefix.place":               "地名接頭語",
	"prefix.number":              "冠数詞",
	"suffix":                     "接尾一般",
	"suffix.person":              "接尾人名",
	"suffix.place":               "接尾地名",
	"suffix.organization":        "組織名接尾語",
	"suffix.counter":             "助数詞",
	"suffix.number":              "数字列接尾語",
	"ordinal":                    "序数詞",
	"number":                     "数",
	"symbol":                     "記号",
	"symbol.alphabet":            "アルファベット",
	"symbol.emoticon":            "顔文字",
	"symbol.punctuation":         "句読点",
	"phrase.idiom":               "慣用句",
	"none":                       "品詞なし",
	"unknown":                    "その他",
}

var atokNames = withOverrides(tsvNames, map[string]string{
	"noun":                      "一般名詞",
	"noun.suru":                 "サ変名詞",
	"noun.adjectival":           "形容動詞",
	"proper-noun":               "固有一般",
	"proper-noun.person":        "固有人名",
	"proper-noun.person.family": "固有人姓",
	"proper-noun.place":         "固有地名",
	"proper-noun.organization":  "固有組織",
	"verb.ichidan":              "一段動詞",
	"verb.suru":                 "サ変動詞",
	"verb.zuru":                 "ザ変動詞",
	"verb.kuru":                 "カ変動詞",
	"number":                    "数詞",
	"unknown":                   "一般名詞",
	"none":                      "一般名詞",
})

var macosNames = withOverrides(tsvNames, map[string]string{
	"noun.suru":                "サ変名詞",
	"proper-noun.organization": "組織名",
	"verb.ichidan":             "一段動詞",
	"verb.suru":                "サ変動詞",
	"unknown":                  "その他",
	"none":                     "その他",
})

func withOverrides(base, overrides map[string]string) map[string]string {
	merged := maps.Clone(base)
	maps.Copy(merged, overrides)
	return merged
}

var flagsOfName = map[string][]string{
	"短縮よみ": {"abbreviation", "standalone-only"}, "短縮読み": {"abbreviation", "standalone-only"},
	"サジェストのみ": {"suggestion-only"}, "抑制単語": {"suppress"},
	"独立語": {"isolated"}, "その他自立語": {"isolated"},
}

var (
	godanNameRe     = regexp.MustCompile(`^(?:動詞)?([アカガサザタダナハバパマヤラワ])行五段(?:活用|音便|特殊)?$`)
	hiraganaGodanRe = regexp.MustCompile(`^([あかがさざただなはばぱまやらわ])行五段$`)
	classicalRe     = regexp.MustCompile(`^(上二段|下二段|ハ行四段|形容詞[ウイエ])`)
	unsafePosNameRe = regexp.MustCompile(`[\x00-\x1f\x7f,、;/]`)
)

const hiraganaToKatakana = 'ア' - 'あ'

type mappedPos struct {
	pos   string
	flags []string
	known bool
}

// mapPos maps a part-of-speech name of an existing IME to the common ID and the flags that the name implies.
func mapPos(name string) mappedPos {
	name = strings.TrimSpace(name)
	if pos, ok := posOfName[name]; ok {
		return mappedPos{pos: pos, flags: flagsOfName[name], known: true}
	}
	row := ""
	if match := godanNameRe.FindStringSubmatch(name); match != nil {
		row = match[1]
	} else if match := hiraganaGodanRe.FindStringSubmatch(name); match != nil {
		row = string([]rune(match[1])[0] + hiraganaToKatakana)
	}
	for id, kana := range godanRowKana {
		if kana == row {
			return mappedPos{pos: "verb.godan." + id, known: true}
		}
	}
	// The registry leaves out classical conjugation in v0.2, so only the coarse category is mapped and the name itself stays in ext.
	if classicalRe.MatchString(name) {
		if strings.HasPrefix(name, "形容詞") {
			return mappedPos{pos: "adjective.i"}
		}
		return mappedPos{pos: "verb"}
	}
	return mappedPos{pos: "unknown"}
}

func godanKana(pos string) (string, bool) {
	row, ok := strings.CutPrefix(pos, "verb.godan.")
	kana, known := godanRowKana[row]
	return kana, ok && known
}

var registeredPos = func() map[string]bool {
	registered := map[string]bool{}
	for _, pos := range posRegistry {
		registered[pos] = true
	}
	return registered
}()

func isRegisteredPos(pos string) bool {
	_, isGodan := godanKana(pos)
	return isGodan || registeredPos[pos]
}

type posVocabulary struct {
	names                           map[string]string
	abbreviation, noun, godanPrefix string
}

var (
	tsvVocabulary   = &posVocabulary{tsvNames, "短縮よみ", "名詞", "動詞"}
	atokVocabulary  = &posVocabulary{atokNames, "短縮読み", "一般名詞", ""}
	macosVocabulary = &posVocabulary{macosNames, "短縮よみ", "名詞", ""}
)

var vocabularyOfFormat = map[string]*posVocabulary{
	"tsv-user": tsvVocabulary, "mozc": tsvVocabulary, "msime": tsvVocabulary,
	"meltype-user": tsvVocabulary, "atok": atokVocabulary, "macos-additional": macosVocabulary,
}

var msimeNames = []string{"名詞", "人名", "地名", "短縮よみ", "顔文字", "その他"}

// setOriginalPos keeps the source name because several names map to one common ID. The format and ID tell a writer whether the name still describes the entry.
func (d *Dictionary) setOriginalPos(e *Entry, name, format string) {
	if name == "" {
		return
	}
	mapped := mapPos(name)
	e.Pos = mapped.pos
	e.Flags = append(e.Flags, mapped.flags...)
	e.setExt("x-original-pos", map[string]any{"format": format, "name": name, "pos": mapped.pos})
	if !mapped.known {
		d.warnf("line %d: part of speech %q has no common ID yet, kept in ext", e.Line, name)
	}
}

// usableOriginalName returns "" once someone has edited pos or flags, and for formats with another vocabulary.
func usableOriginalName(e *Entry, target string) string {
	original := extObject(e.Ext, "x-original-pos")
	name, format := extString(original, "name"), extString(original, "format")
	switch {
	case name == "" || unsafePosNameRe.MatchString(name):
		return ""
	case vocabularyOfFormat[format] != vocabularyOfFormat[target] || extString(original, "pos") != e.Pos:
		return ""
	case target == "msime" && format != "msime":
		return ""
	}
	for _, flag := range mapPos(name).flags {
		if !e.hasFlag(flag) {
			return ""
		}
	}
	return name
}

func choosePosName(e *Entry, target string) string {
	vocabulary := vocabularyOfFormat[target]
	// suppress must win over every other flag, or the word comes back as a candidate.
	if e.hasFlag("suppress") {
		return "抑制単語"
	}
	if e.hasFlag("suggestion-only") && vocabulary == tsvVocabulary {
		return "サジェストのみ"
	}
	if original := usableOriginalName(e, target); original != "" {
		return original
	}
	name, ok := vocabulary.names[e.Pos]
	if kana, isGodan := godanKana(e.Pos); isGodan {
		name = vocabulary.godanPrefix + kana + "行五段"
	} else if e.hasFlag("abbreviation") && (e.Pos == "unknown" || e.Pos == "phrase") {
		name = vocabulary.abbreviation
	} else if e.Pos == "phrase" {
		name = vocabulary.noun
	} else if !ok {
		name = vocabulary.names["unknown"]
	}
	if target == "msime" && !slices.Contains(msimeNames, name) {
		return vocabulary.noun
	}
	return name
}

type targetPos struct {
	name string
	// impliedFlags are the flags that the name itself expresses.
	impliedFlags []string
	// rounded is true when reading the name back gives another ID.
	rounded bool
}

func resolveTargetPos(e *Entry, target string) targetPos {
	name := choosePosName(e, target)
	mapped := mapPos(name)
	return targetPos{name: name, impliedFlags: mapped.flags, rounded: mapped.pos != e.Pos}
}
