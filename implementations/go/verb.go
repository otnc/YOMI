package yomi

import (
	"slices"
	"strings"
)

var dictionaryFormEndings = map[string][]string{
	"verb.ichidan": {"る"}, "verb.suru": {"する"}, "verb.zuru": {"ずる", "づる"}, "verb.kuru": {"くる"},
	"verb.godan.a": {"う"}, "verb.godan.wa": {"う"}, "verb.godan.ha": {"ふ", "う"},
	"verb.godan.ka": {"く"}, "verb.godan.ga": {"ぐ"}, "verb.godan.sa": {"す"}, "verb.godan.za": {"ず"},
	"verb.godan.ta": {"つ"}, "verb.godan.da": {"づ"}, "verb.godan.na": {"ぬ"},
	"verb.godan.ba": {"ぶ"}, "verb.godan.pa": {"ぷ"}, "verb.godan.ma": {"む"},
	"verb.godan.ya": {"ゆ"}, "verb.godan.ra": {"る"},
}

var hiraganaFolder = strings.NewReplacer(
	"ウ", "う", "ク", "く", "グ", "ぐ", "ス", "す", "ズ", "ず", "ツ", "つ", "ヅ", "づ", "ヌ", "ぬ",
	"フ", "ふ", "ブ", "ぶ", "プ", "ぷ", "ム", "む", "ユ", "ゆ", "ル", "る")

// isDictionaryForm reports whether the reading can be the dictionary form of its part of speech. Entries flagged as stems or inflected forms always pass.
func isDictionaryForm(e *Entry) bool {
	endings, isVerb := dictionaryFormEndings[e.Pos]
	if !isVerb || e.hasFlag("okurigana-stem") || e.hasFlag("inflected") {
		return true
	}
	reading := hiraganaFolder.Replace(wordKeyOf(e).reading)
	return slices.ContainsFunc(endings, func(ending string) bool { return strings.HasSuffix(reading, ending) })
}

func (d *Dictionary) warnVerbReadings() {
	for _, e := range d.Entries {
		if !isDictionaryForm(e) {
			d.warnf("{n} readings do not end like the dictionary form of %s (kept); an IME would conjugate them wrongly", e.Pos)
		}
	}
}
