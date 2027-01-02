package yomi

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

const benchmarkReadings = 20_000

// benchmarkWords generates the same words on every run, because real dictionaries cannot be stored in the repository for license reasons. The proportions roughly follow SKK-JISYO.L.
type benchmarkWords struct{ *rand.Rand }

func newBenchmarkWords() benchmarkWords { return benchmarkWords{rand.New(rand.NewPCG(1, 2))} }

func (w benchmarkWords) hiragana(length int) string {
	runes := make([]rune, length)
	for i := range runes {
		runes[i] = 'あ' + rune(w.IntN('ん'-'あ'))
	}
	return string(runes)
}

func (w benchmarkWords) kanji(length int) string {
	// Every code point in this list exists in both EUC-JP and Shift_JIS.
	common := []rune("亜哀愛悪握圧扱安暗案以位依偉囲委威尉意慰易為異移維緯胃衣違遺医井域育一壱逸稲芋印員因姻引飲院陰隠韻右宇羽雨渦浦運雲営影映栄永泳英衛詠鋭液疫益駅悦謁越閲円園宴延援沿演炎煙猿縁遠鉛塩汚凹央奥往応")
	runes := make([]rune, length)
	for i := range runes {
		runes[i] = common[w.IntN(len(common))]
	}
	return string(runes)
}

func benchmarkSkk() string {
	words := newBenchmarkWords()
	var ari, nasi strings.Builder
	for i := range benchmarkReadings {
		b, reading := &nasi, words.hiragana(2+words.IntN(5))
		if i%8 == 0 {
			b, reading = &ari, reading+string("kgstnbmr"[words.IntN(8)])
		}
		b.WriteString(reading + " /")
		for range 1 + words.IntN(3) {
			b.WriteString(words.kanji(1 + words.IntN(4)))
			if words.IntN(10) == 0 {
				b.WriteString(";" + words.hiragana(6))
			}
			b.WriteByte('/')
		}
		b.WriteByte('\n')
	}
	return ";; okuri-ari entries.\n" + ari.String() + ";; okuri-nasi entries.\n" + nasi.String()
}

func benchmarkMozcSystem() string {
	words := newBenchmarkWords()
	var b strings.Builder
	for range benchmarkReadings {
		fmt.Fprintf(&b, "%s\t%d\t%d\t%d\t%s\n", words.hiragana(2+words.IntN(5)),
			words.IntN(2600), words.IntN(2600), words.IntN(12000), words.kanji(1+words.IntN(4)))
	}
	return b.String()
}

// shuffleRows moves the rows of a YOMI file out of canonical order and keeps its header.
func shuffleRows(text string) string {
	lines := slices.Collect(strings.Lines(text))
	rows := lines[slices.IndexFunc(lines, func(line string) bool { return !strings.HasPrefix(line, "#") }):]
	newBenchmarkWords().Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
	return strings.Join(lines, "")
}

func mustConvertForBenchmark(b *testing.B, input []byte, options Options) *Result {
	b.Helper()
	result, err := Convert(input, options)
	if err != nil {
		b.Fatal(err)
	}
	return result
}

func BenchmarkConvert(b *testing.B) {
	skk, mozc := []byte(benchmarkSkk()), []byte(benchmarkMozcSystem())
	skkEUC, _ := encodeText(string(skk), "euc-jp")
	yomiFromSkk := mustConvertForBenchmark(b, skk, Options{From: "skk", Sort: true}).Bytes
	yomiFromMozc := mustConvertForBenchmark(b, mozc, Options{From: "mozc-system", Sort: true}).Bytes
	for _, benchmark := range []struct {
		name    string
		input   []byte
		options Options
	}{
		{"SKKToYOMI", skk, Options{}},
		{"SKKInEUCJPToYOMI", skkEUC, Options{}},
		{"YOMIToSKK", yomiFromSkk, Options{To: "skk"}},
		{"MozcSystemToYOMI", mozc, Options{}},
		{"Format", []byte(shuffleRows(string(yomiFromMozc))), Options{Sort: true}},
	} {
		b.Run(benchmark.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(benchmark.input)))
			for b.Loop() {
				mustConvertForBenchmark(b, benchmark.input, benchmark.options)
			}
		})
	}
}

func BenchmarkCheck(b *testing.B) {
	canonical := mustConvertForBenchmark(b, []byte(benchmarkMozcSystem()), Options{From: "mozc-system", Sort: true}).Bytes
	b.ReportAllocs()
	b.SetBytes(int64(len(canonical)))
	for b.Loop() {
		if _, ok := CheckCanonical(canonical); !ok {
			b.Fatal("the input is not canonical")
		}
	}
}
