package yomi

import (
	"math/rand/v2"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// convertInChunks converts with up to eight chunks of at least minSize bytes, whatever machine runs the test.
func convertInChunks(t *testing.T, input string, options Options, minSize int) *Result {
	t.Helper()
	defer func(size, procs int) {
		minChunkSize = size
		runtime.GOMAXPROCS(procs)
	}(minChunkSize, runtime.GOMAXPROCS(8))
	minChunkSize = minSize
	return mustConvert(t, input, options)
}

func TestChunksGiveTheSameResultAsOnePass(t *testing.T) {
	// Each list mixes valid lines with lines whose warnings, losses or meaning depend on their position.
	formats := map[string]struct {
		header string
		lines  []string
	}{
		"yomi": {"# format: yomi/0.2\r\n# columns: reading surface pos x-extra-2\n\n# memo\n", []string{
			"あ\t亜\tnoun", "い\t胃\tfoo\tメモ", "う\t鵜\tnoun\t\t余り", "え\t絵\tnoun\t\t1\t2\t3", "お\\q\t尾", "# 後", "", "か\t", "き\t木\x01",
		}},
		"skk": {"", []string{
			";; okuri-ari entries.", ";; okuri-nasi entries.", "; okuri-", ";; メモ", "あk /開/空/", "い /胃;臓器/(concat \"a\\057b\")/(now)/", "okuri-ari /x/", "壊れた行", "",
		}},
		"mozc-system": {"", []string{
			"あ\t1\t2\t3000\t亜", "い\t1\t2\t-5\t胃\t余り", "う\t1\t2\t99999999999999999999\t鵜", "# メモ", "壊れた行", "",
		}},
	}
	random := rand.New(rand.NewPCG(3, 4))
	for format, source := range formats {
		t.Run(format, func(t *testing.T) {
			for range 300 {
				var input strings.Builder
				input.WriteString(source.header)
				for range random.IntN(40) {
					input.WriteString(source.lines[random.IntN(len(source.lines))])
					input.WriteString([]string{"\n", "\n", "\r\n", "\r"}[random.IntN(4)])
				}
				options := Options{From: format}
				want := convertInChunks(t, input.String(), options, 1<<30)
				got := convertInChunks(t, input.String(), options, 1)
				if got.Text != want.Text {
					t.Fatalf("input %q\ngot\n%q\nwant\n%q", input.String(), got.Text, want.Text)
				}
				if !reflect.DeepEqual(got.Warnings(), want.Warnings()) {
					t.Fatalf("input %q\ngot warnings\n%q\nwant\n%q", input.String(), got.Warnings(), want.Warnings())
				}
				if !reflect.DeepEqual(got.Losses, want.Losses) {
					t.Fatalf("input %q\ngot losses\n%+v\nwant\n%+v", input.String(), got.Losses, want.Losses)
				}
				for i, e := range got.Entries {
					if e.Line != want.Entries[i].Line {
						t.Fatalf("input %q\nentry %d is on line %d, want %d", input.String(), i, e.Line, want.Entries[i].Line)
					}
				}
			}
		})
	}
}

func TestSplitChunksKeepsLinesWhole(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(4))
	text := strings.Repeat("あ\t亜\r\n", 10) + strings.Repeat("い\r", 5) + "う\n" + "え"
	chunks := splitChunks(text, 1, 1)
	if len(chunks) < 2 {
		t.Fatalf("got %d chunks", len(chunks))
	}
	joined := ""
	for _, c := range chunks {
		if want := 1 + countLineBreaks(joined); c.firstLine != want {
			t.Errorf("chunk starts at line %d, want %d", c.firstLine, want)
		}
		if joined != "" && !strings.HasSuffix(joined, "\n") {
			t.Errorf("chunk starts inside a line after %q", joined)
		}
		joined += c.text
	}
	if joined != text {
		t.Errorf("got %q", joined)
	}
}
