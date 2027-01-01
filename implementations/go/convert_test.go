package yomi

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

const header = "# format: yomi/0.2\n# columns: reading surface pos priority flags annotation comment ext\n"

func hasWarning(r *Result, part string) bool {
	return slices.ContainsFunc(r.Warnings(), func(w string) bool { return strings.Contains(w, part) })
}

func hasLoss(r *Result, code, field string) bool {
	return slices.ContainsFunc(r.Losses, func(l Loss) bool { return l.Code == code && l.Field == field })
}

func TestExport(t *testing.T) {
	tests := []struct {
		name, rows, to, want string
	}{
		{"suppress wins over suggestion-only", "あ\t亜\tnoun\t0\tsuggestion-only,suppress\n", "mozc", "あ\t亜\t抑制単語\n"},
		{"suppress hides the same word in formats without suppress", "あ\t亜\tnoun\t0\nあ\t亜\tunknown\t0\tsuppress\nい\t胃\tnoun\t0\n", "mozc-system", "い\t0\t0\t9000\t胃\n"},
		{"edited pos replaces the original name", `かく	書く	verb.godan.ka	0				{"x-original-pos":{"format":"mozc","name":"名詞","pos":"noun"}}` + "\n", "mozc", "かく\t書く\t動詞カ行五段\n"},
		{"removing suppress takes effect", `あ	亜	unknown	0				{"x-original-pos":{"format":"mozc","name":"抑制単語","pos":"unknown"}}` + "\n", "mozc", "あ\t亜\tその他\n"},
		{"Mozc names are translated for ATOK", `けんきゅう	研究	noun.suru	0				{"x-original-pos":{"format":"mozc","name":"名詞サ変","pos":"noun.suru"}}` + "\n", "atok", "!ATOK_TANGO_TEXT_HEADER_1\nけんきゅう\t研究\tサ変名詞\n"},
		{"phrase is not an abbreviation", "あ\tありがとう\tphrase\t0\n", "mozc", "あ\tありがとう\t名詞\n"},
		{"phrase with the abbreviation flag is", "あ\tありがとう\tphrase\t0\tabbreviation,standalone-only\n", "mozc", "あ\tありがとう\t短縮よみ\n"},
		{"comment stays hidden", "あ\t亜\tnoun\t0\t\t\t内部メモ\n", "mozc", "あ\t亜\t名詞\n"},
		{"edited priority replaces the original cost", `あ	亜	unknown	100				{"x-mozc":{"cost":9000,"left_id":1,"right_id":2}}` + "\n", "mozc-system", "あ\t1\t2\t8000\t亜\n"},
		{"edited priority replaces the original frequency", `あ	亜	noun	100				{"frequency":99,"x-anthy":{"class":"T35"}}` + "\n", "anthy", "あ #T35*999 亜\n"},
		{"Anthy class cannot inject a line", `あ	亜	noun	0				{"x-anthy":{"class":"T35 亜\nい"}}` + "\n", "anthy", "あ #T35 亜\n"},
		{"Anthy compound cannot inject a token", `あ	亜	noun	0				{"x-anthy":{"class":"T35","compound":"#_1亜 #T35 悪"}}` + "\n", "anthy", "あ #T35 亜\n"},
		{"SKK separators are octal", "あ\ta/b;\"\\\\\tunknown\t0\n", "skk", ";; -*- mode: fundamental; coding: utf-8 -*-\n;; okuri-ari entries.\n;; okuri-nasi entries.\nあ /(concat \"a\\057b\\073\\\"\\\\\")/\n"},
		{"SKK expression cannot inject a line", `あ	亜	unknown	0				{"x-skk":{"expression":"(concat \"亜\n\")"}}` + "\n", "skk", ";; -*- mode: fundamental; coding: utf-8 -*-\n;; okuri-ari entries.\n;; okuri-nasi entries.\nあ /亜/\n"},
		{"SKK expression cannot inject code", `あ	亜	unknown	0				{"x-skk":{"expression":"(shell-command \"id\")"}}` + "\n", "skk", ";; -*- mode: fundamental; coding: utf-8 -*-\n;; okuri-ari entries.\n;; okuri-nasi entries.\nあ /亜/\n"},
		{"SKK candidates may contain spaces", "あ\tA B\tunknown\t0\n", "skk", ";; -*- mode: fundamental; coding: utf-8 -*-\n;; okuri-ari entries.\n;; okuri-nasi entries.\nあ /A B/\n"},
		{"SKK candidates follow priority", "あ\t低\tunknown\t-1\nあ\t高\tunknown\t0\n", "skk", ";; -*- mode: fundamental; coding: utf-8 -*-\n;; okuri-ari entries.\n;; okuri-nasi entries.\nあ /高/低/\n"},
		{"fields with line breaks are skipped", "かんじ\t漢字\\nにせ\\t偽行\tnoun\t0\nよみ\t表記\tnoun\t0\n", "mozc", "よみ\t表記\t名詞\n"},
		{"category cannot inject a column", `た	田	noun	0				{"category":"a\tb"}` + "\n", "meltype-user", "た\t田\t名詞\n"},
		{"readings that look like comments are skipped", "\\#あ\t亜\tnoun\t0\n", "mozc", ""},
		{"suppress applies only where the input languages overlap", "あ\t亜\tnoun\t0\nあ\t亜\tnoun\t0\tsuppress\t\t\t{\"language\":\"en\"}\n", "mozc-system", "あ\t0\t0\t9000\t亜\n"},
		{"a broader language tag covers a regional one", "あ\t亜\tnoun\t0\t\t\t\t{\"language\":\"ja-JP\"}\nあ\t亜\tnoun\t0\tsuppress\n", "mozc-system", ""},
		{"suppress for another language does not leak", "あ\t亜\tnoun\t0\tsuppress\t\t\t{\"language\":\"en\"}\n", "mozc", ""},
		{"Mozc accepts 300 bytes", strings.Repeat("あ", 100) + "\t亜\tnoun\t0\n", "mozc", strings.Repeat("あ", 100) + "\t亜\t名詞\n"},
		{"Mozc refuses more than 300 bytes", strings.Repeat("あ", 100) + "a\t亜\tnoun\t0\nい\t" + strings.Repeat("胃", 101) + "\tnoun\t0\n", "mozc", ""},
		{"a long annotation does not cost the entry", "あ\t亜\tnoun\t0\t\t" + strings.Repeat("注", 101) + "\n", "mozc", "あ\t亜\t名詞\n"},
		{"macOS names", "かく\t書く\tverb.godan.ka\t0\nかいしゃ\t会,社\tproper-noun.organization\t0\n", "macos-additional", "かく,書く,カ行五段,,\nかいしゃ,\"会,社\",組織名,,\n"},
		{"Microsoft IME names are rounded", "かく\t書く\tverb.godan.ka\t0\n", "msime", "かく\t書く\t名詞\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mustConvert(t, header+test.rows, Options{To: test.to}).Text; got != test.want {
				t.Errorf("got\n%q\nwant\n%q", got, test.want)
			}
		})
	}
}

func TestLossesAreReported(t *testing.T) {
	rows := "あ\t亜\tproper-noun.work\t5\trare\tA\tC\t{\"x-foo\":1}\tE\n"
	input := "# format: yomi/0.2\n# license: MIT\n# attribution: X\n# x-key: v\n" +
		"# columns: reading surface pos priority flags annotation comment ext extra\n" + rows
	r := mustConvert(t, input, Options{To: "meltype-user"})
	for _, want := range [][2]string{
		{"metadata", "license"}, {"metadata", "attribution"}, {"metadata", "x-key"},
		{"priority", "priority"}, {"annotation", "annotation"}, {"comment", "comment"},
		{"pos-rounded", "pos"}, {"flag", "flags"}, {"ext", "ext.x-foo"}, {"column", "extra"},
	} {
		if !hasLoss(r, want[0], want[1]) {
			t.Errorf("missing loss %v in %+v", want, r.Losses)
		}
	}
	index := slices.IndexFunc(r.Losses, func(l Loss) bool { return l.Code == "comment" })
	if loss := r.Losses[index]; loss.Line != 6 || loss.Reading != "あ" || loss.Surface != "亜" || loss.Value != "C" {
		t.Errorf("loss does not identify the entry: %+v", loss)
	}
}

func TestSkippedEntriesAreReported(t *testing.T) {
	for code, row := range map[string]string{
		"suppress":            "あ\t亜\tnoun\t0\tsuppress\n",
		"suggestion-only":     "あ\t亜\tnoun\t0\tsuggestion-only\n",
		"unsafe-text":         "あ\t亜\\n\tnoun\t0\n",
		"forbidden-character": "あ\t亜\u202e\tnoun\t0\n",
		"empty-field":         "あ\t\tnoun\t0\n",
		"unwritable-entry":    "あ い\t亜\tnoun\t0\n",
	} {
		r := mustConvert(t, header+row, Options{To: "skk"})
		if !hasLoss(r, code, "") || strings.Contains(r.Text, "亜") {
			t.Errorf("%s: losses %+v, text %q", code, r.Losses, r.Text)
		}
	}
}

func TestReaderLossesAreReported(t *testing.T) {
	for _, test := range []struct{ from, input, code string }{
		{"skk", ";; License: GPL\nあ /亜/\n", "comment-line"},
		{"skk", "あ /(skk-current-date)/\n", "dynamic-candidate"},
		{"skk", "あ /(concat \"\\343\\201\\202\")/\n", "dynamic-candidate"},
		{"skk", "broken\n", "invalid-line"},
		{"mozc", "broken\n", "invalid-line"},
		{"mozc", "# note\nあ\t亜\t名詞\n", "comment-line"},
		{"mozc-system", "あ\tx\t1\t1\t亜\n", "invalid-line"},
		{"anthy", "あ 亜\n", "invalid-line"},
		{"macos-plist", "<plist><dict><key>phrase</key><string>亜</string></dict></plist>", "empty-field"},
		{"yomi", "# format: yomi/0.2\n# free comment\nあ\t亜\n", "comment-line"},
		{"yomi", "# format: yomi/0.2\nあ\t亜\n# license: MIT\n", "comment-line"},
		{"yomi", "# format: yomi/0.2\nあ\t亜\tnoun\t1e9\n", "invalid-priority"},
	} {
		r := mustConvert(t, test.input, Options{From: test.from})
		if !slices.ContainsFunc(r.Losses, func(l Loss) bool { return l.Code == test.code }) {
			t.Errorf("%s %q: losses %+v", test.from, test.input, r.Losses)
		}
	}
}

func TestYomiWarnings(t *testing.T) {
	for part, input := range map[string]string{
		"format declaration is missing": "あ\t亜\n",
		"is newer than":                 "# format: yomi/0.9\nあ\t亜\n",
		"duplicate columns":             "# format: yomi/0.2\n# columns: reading surface reading\nあ\t亜\tい\n",
		"missing required column":       "# format: yomi/0.2\n# columns: reading\nあ\n",
		"unknown flag":                  header + "あ\t亜\tnoun\t0\tnope\n",
		"unknown part of speech":        header + "あ\t亜\tnope\t0\n",
		"unknown escape":                header + "あ\t亜\\q\tnoun\t0\n",
		"reading is not NFC":            header + "か\u3099\t蛾\tnoun\t0\n",
		"x-extra-1":                     "# format: yomi/0.2\n# columns: reading surface\nあ\t亜\t余分\n",
	} {
		if r := mustConvert(t, input, Options{From: "yomi"}); !hasWarning(r, part) {
			t.Errorf("no warning %q: %q", part, r.Warnings())
		}
	}
}

func TestDictionaryPriorityIsApplied(t *testing.T) {
	input := strings.Replace(header, "# columns", "# priority: 500\n# columns", 1) + "あ\t亜\tunknown\t0\n"
	if got := mustConvert(t, input, Options{To: "mozc-system"}).Text; got != "あ\t0\t0\t4000\t亜\n" {
		t.Errorf("got %q", got)
	}
}

func TestDedupe(t *testing.T) {
	t.Run("different flags stay separate", func(t *testing.T) {
		rows := "あ\t亜\tnoun\t0\nあ\t亜\tnoun\t0\tsuppress\n"
		if got := rowsOf(mustConvert(t, header+rows, Options{Dedupe: true}).Text); len(got) != 2 {
			t.Errorf("got %q", got)
		}
	})
	t.Run("conflicts are reported and ext is merged", func(t *testing.T) {
		rows := "あ\t亜\tnoun\t1\t\tA\t\t{\"o\":{\"a\":1,\"b\":1}}\nあ\t亜\tnoun\t3\t\tB\tC\t{\"o\":{\"b\":2,\"c\":3}}\n"
		r := mustConvert(t, header+rows, Options{Dedupe: true})
		want := []string{"あ\t亜\tnoun\t3\t\tA\tC\t{\"o\":{\"a\":1,\"b\":1,\"c\":3}}"}
		if got := rowsOf(r.Text); !slices.Equal(got, want) {
			t.Errorf("got %q", got)
		}
		for _, field := range []string{"priority", "annotation", "ext.o.b"} {
			if !hasLoss(r, "merge-conflict", field) {
				t.Errorf("missing conflict on %s", field)
			}
		}
	})
}

func TestMozcIDDef(t *testing.T) {
	r := mustConvert(t, "あ\t1\t2\t3000\t亜\n", Options{MozcIDDef: "sha256:a"})
	if !strings.Contains(r.Text, "# mozc-id-def: sha256:a\n") {
		t.Errorf("id.def is not recorded: %q", r.Text)
	}
	if _, err := Convert(r.Bytes, Options{To: "mozc-system", MozcIDDef: "sha256:b"}); err == nil {
		t.Error("accepted another id.def")
	}
}

func TestExamplesRoundTrip(t *testing.T) {
	for file, format := range map[string]string{
		"mozc-user.txt": "mozc", "meltype-user.txt": "meltype-user", "mozc-system.txt": "mozc-system",
		"atok.txt": "atok", "skk-jisyo.txt": "skk", "anthy.t": "anthy",
		"macos-user.plist": "macos-plist", "macos-additional.csv": "macos-additional",
	} {
		t.Run(file, func(t *testing.T) {
			original, err := os.ReadFile(filepath.Join("../../examples", file))
			if err != nil {
				t.Fatal(err)
			}
			viaYomi := mustConvert(t, string(original), Options{From: format, Sort: false})
			if got := mustConvert(t, viaYomi.Text, Options{To: format}).Text; got != string(original) {
				t.Errorf("got\n%s\nwant\n%s", got, original)
			}
		})
	}
}

func TestYomiExamplesAreCanonical(t *testing.T) {
	files, err := filepath.Glob("../../examples/*.yomi.tsv")
	if err != nil || len(files) == 0 {
		t.Fatal("no examples", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		r := mustConvert(t, string(raw), Options{Sort: true})
		if r.Text != string(raw) || len(r.Warnings()) > 0 {
			t.Errorf("%s: warnings %q, canonical form:\n%s", file, r.Warnings(), r.Text)
		}
	}
}

func TestSegmentLengthsMatchReading(t *testing.T) {
	raw, err := os.ReadFile("../../examples/system-dictionary.yomi.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range mustConvert(t, string(raw), Options{}).Entries {
		segments, ok := e.Ext["segments"].([]any)
		if !ok {
			continue
		}
		total := 0
		for _, segment := range segments {
			length, _ := extInteger(segment.(map[string]any), "reading_length")
			total += length
		}
		if total != utf8.RuneCountInString(e.Reading) {
			t.Errorf("%s: segments cover %d characters", e.Reading, total)
		}
	}
}

func TestDetectFormat(t *testing.T) {
	for want, text := range map[string]string{
		"skk": "かんじ /漢字/\n", "anthy": "かんじ #T35*300 漢字\n", "mozc-system": "あ\t1\t2\t3\t亜\n",
		"atok": "!ATOK_TANGO_TEXT_HEADER_1\n", "macos-additional": "あ,亜,名詞,,\n",
		"tsv-user": "あ\t亜\t名詞\n", "yomi": "# name: x\n# format: yomi/0.2\n",
		"macos-plist": "<plist version=\"1.0\"><key>phrase</key></plist>",
	} {
		if got := DetectFormat(text); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestEmojiSurvivesEveryFormat(t *testing.T) {
	emoji := []string{"👨‍👩‍👧‍👦", "👩‍⚕️", "🇯🇵", "👍🏽", "1️⃣", "🏳️‍🌈"}
	var rows strings.Builder
	for i, surface := range emoji {
		fmt.Fprintf(&rows, "よみ%d\t%s\tsymbol.emoticon\t0\n", i, surface)
	}
	for _, format := range Formats() {
		written := mustConvert(t, header+rows.String(), Options{To: format})
		back, err := Convert(written.Bytes, Options{From: format})
		if err != nil {
			t.Fatal(format, err)
		}
		got := []string{}
		for _, e := range back.Entries {
			got = append(got, e.Surface)
		}
		if !slices.Equal(got, emoji) {
			t.Errorf("%s: got %q", format, got)
		}
	}
}

func TestLargeSkkDictionary(t *testing.T) {
	var input strings.Builder
	for i := range 60000 {
		fmt.Fprintf(&input, "よみ%d /表記%d/\n", i, i)
	}
	if r := mustConvert(t, input.String(), Options{To: "skk"}); !strings.Contains(r.Text, "よみ59999 /表記59999/") {
		t.Error("the last entry is missing")
	}
}

func TestVerbReadingWarnings(t *testing.T) {
	tests := []struct {
		name, row string
		want      bool
	}{
		{"wrong row", "ぐぐ\tググ\tverb.godan.ra\t0", true},
		{"dictionary form", "ぐぐる\tググる\tverb.godan.ra\t0", false},
		{"katakana ending", "サボル\tサボる\tverb.godan.ra\t0", false},
		{"decomposed kana", "およく\u3099\t泳ぐ\tverb.godan.ga\t0", false},
		{"stem flag", "か\t書\tverb.godan.ka\t0\tokurigana-stem", false},
		{"inflected form", "かき\t書き\tverb.godan.ka\t0\tinflected", false},
		{"irregular verb", "あい\t愛\tverb.suru\t0", true},
		{"unspecified conjugation", "かき\t書き\tverb\t0", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := mustConvert(t, header+test.row+"\n", Options{})
			if got := hasWarning(result, "dictionary form"); got != test.want {
				t.Errorf("warned = %v, want %v: %q", got, test.want, result.Warnings())
			}
			if !strings.Contains(result.Text, test.row) {
				t.Errorf("entry was changed: %q", result.Text)
			}
		})
	}
}

func TestLanguageTags(t *testing.T) {
	for tag, valid := range map[string]bool{"ja": true, "zh-Hant-TW": true, "*": true, "123": false, "ja_JP": false, "": false} {
		result := mustConvert(t, header+"あ\t亜\tnoun\t0\t\t\t\t{\"language\":\""+tag+"\"}\n", Options{})
		if got := !hasWarning(result, "BCP 47"); got != valid {
			t.Errorf("%q: valid = %v, want %v", tag, got, valid)
		}
	}
}

func TestDedupeKeepsInputLanguagesApart(t *testing.T) {
	rows := "あ\t亜\tnoun\t0\nあ\t亜\tnoun\t0\t\t\t\t{\"language\":\"JA\"}\nあ\t亜\tnoun\t0\t\t\t\t{\"language\":\"en\"}\n"
	if got := len(mustConvert(t, header+rows, Options{Dedupe: true}).Entries); got != 2 {
		t.Errorf("got %d entries, want the two Japanese ones merged and the English one apart", got)
	}
}

func TestOlderMinorVersionIsReadWithoutWarning(t *testing.T) {
	text := "# format: yomi/0.1\n# columns: reading surface\nあ\t亜\n"
	if warnings := mustConvert(t, text, Options{}).Warnings(); len(warnings) > 0 {
		t.Errorf("unexpected warnings: %q", warnings)
	}
}
