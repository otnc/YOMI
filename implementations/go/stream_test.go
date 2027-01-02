package yomi

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func readAll(t *testing.T, reader *Reader) []*Entry {
	t.Helper()
	var entries []*Entry
	for e, err := range reader.All() {
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	return entries
}

func copyStream(t *testing.T, input string) string {
	t.Helper()
	reader, err := NewReader(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	writer, err := NewWriter(&output, reader.Dictionary)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range readAll(t, reader) {
		if err := writer.Write(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func TestStreamCopiesWhatConvertWrites(t *testing.T) {
	input := "# format: yomi/0.2\n# x-key: 値\n# columns: reading surface ext x-a\n" +
		"い\t胃\t{\"b\":1,\"a\":[]}\tメモ\nあ\t亜\\n\n\\#\t＃\n"
	if got, want := copyStream(t, input), mustConvert(t, input, Options{}).Text; got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestReaderSplitsLinesAcrossReads(t *testing.T) {
	input := "\ufeff# format: yomi/0.2\r\n\r\nあ\t亜\r\nい\t胃\rう\t鵜\nえ\t絵"
	reader, err := NewReader(iotest.OneByteReader(strings.NewReader(input)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, e := range readAll(t, reader) {
		got[e.Reading+e.Surface] = e.Line
	}
	want := map[string]int{"あ亜": 3, "い胃": 4, "う鵜": 5, "え絵": 6}
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
	for word, line := range want {
		if got[word] != line {
			t.Errorf("%s is on line %d, want %d", word, got[word], line)
		}
	}
	if warnings := reader.Warnings(); len(warnings) > 0 {
		t.Errorf("warnings %q", warnings)
	}
}

func TestReaderReportsWhatItSkips(t *testing.T) {
	reader, err := NewReader(strings.NewReader(header + "あ\t亜\x01\nい\t\nう\t鵜\n# 後\n"))
	if err != nil {
		t.Fatal(err)
	}
	if entries := readAll(t, reader); len(entries) != 1 || entries[0].Surface != "鵜" {
		t.Errorf("entries %+v", entries)
	}
	var codes []string
	for _, loss := range reader.Losses {
		codes = append(codes, loss.Code)
	}
	if want := []string{"forbidden-character", "empty-field", "comment-line"}; !slices.Equal(codes, want) {
		t.Errorf("losses %q, want %q", codes, want)
	}
}

func TestReaderRejects(t *testing.T) {
	for name, input := range map[string]string{
		"another major version": "# format: yomi/1.0\nあ\t亜\n",
		"invalid header bytes":  "# format: yomi/0.2\n# name: \xff\n",
	} {
		if _, err := NewReader(strings.NewReader(input)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	reader, err := NewReader(strings.NewReader(header + "あ\t亜\nい\t\xff\nう\t鵜\n"))
	if err != nil {
		t.Fatal(err)
	}
	var surfaces []string
	var last error
	for e, err := range reader.All() {
		if last = err; err == nil {
			surfaces = append(surfaces, e.Surface)
		}
	}
	if last == nil || !slices.Equal(surfaces, []string{"亜"}) {
		t.Errorf("surfaces %q, error %v", surfaces, last)
	}
}

func TestWriterRefusesUndeclaredColumn(t *testing.T) {
	reader, err := NewReader(strings.NewReader("# format: yomi/0.2\n# columns: reading surface\nあ\t亜\t余り\n"))
	if err != nil {
		t.Fatal(err)
	}
	writer, err := NewWriter(&bytes.Buffer{}, reader.Dictionary)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range readAll(t, reader) {
		if err := writer.Write(e); err == nil {
			t.Error("dropped a value without an error")
		}
	}
}

func TestCheckCanonical(t *testing.T) {
	const columns = "# columns: reading surface pos priority flags annotation comment ext\n"
	const head = "# format: yomi/0.2\n# language: ja\n" + columns
	tests := []struct {
		name, input string
		want        bool
	}{
		{"no entries", head, true},
		{"sorted", head + "あ\t亜\tnoun\t5\nあ\t阿\tnoun\t0\nい\t胃\tnoun\t0\n", true},
		{"all fields", head + "\\#\t\\t\\\\\tnoun\t-1\trare,x-a\t注\tメモ\t{\"a\":1,\"b\":\"é\"}\n", true},
		{"equal rows", head + "あ\t亜\tnoun\t0\nあ\t亜\tnoun\t0\n", true},
		{"warnings only", head + "か\u3099\t蛾\tfoo\t0\n", true},
		{"ties ordered by row", head + "あ\t亜\tnoun\t0\nあ\t亜\tadverb\t0\n", false},
		{"unsorted readings", head + "い\t胃\tnoun\t0\nあ\t亜\tnoun\t0\n", false},
		{"ascending priority", head + "あ\t亜\tnoun\t0\nあ\t阿\tnoun\t5\n", false},
		{"no final line break", head + "あ\t亜\tnoun\t0", false},
		{"blank last line", head + "あ\t亜\tnoun\t0\n\n", false},
		{"CRLF", strings.ReplaceAll(head, "\n", "\r\n"), false},
		{"BOM", "\ufeff" + head, false},
		{"empty", "", false},
		{"no language", "# format: yomi/0.2\n" + columns, false},
		{"unsorted flags", head + "あ\t亜\tnoun\t0\trare,abbreviation\n", false},
		{"unsorted ext", head + "あ\t亜\tnoun\t0\t\t\t\t{\"b\":1,\"a\":1}\n", false},
		{"repeated empty field", head + "あ\t亜\tnoun\t0\t\n", false},
		{"undeclared empty field", head + "あ\t亜\tnoun\t0\t\t\t\t\t\n", false},
		{"forbidden character", head + "あ\t亜\u202e\tnoun\t0\n", false},
		{"comment after entries", head + "あ\t亜\tnoun\t0\n# メモ\n", false},
		{"invalid UTF-8", head + "あ\t\xff\tnoun\t0\n", false},
		{"another major version", strings.Replace(head, "0.2", "1.0", 1), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			canonical, got := CheckCanonical([]byte(test.input))
			if got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
			converted, err := Convert([]byte(test.input), Options{From: "yomi", Sort: true})
			if same := err == nil && string(converted.Bytes) == test.input; same != got {
				t.Fatalf("Convert disagrees: %v", same)
			}
			if got && (canonical.Entries != len(converted.Entries) ||
				!slices.Equal(slices.Sorted(slices.Values(canonical.Warnings)), slices.Sorted(slices.Values(converted.Warnings())))) {
				t.Errorf("got %+v, want %d entries and %q", canonical, len(converted.Entries), converted.Warnings())
			}
		})
	}
}
