package yomi

import (
	"strings"
	"testing"
)

const canonicalHeader = "# format: yomi/0.2\n# language: ja\n# columns: reading surface pos priority flags annotation comment ext\n"

func TestMerge(t *testing.T) {
	const a, b, c = "あ\t亜\tnoun\t0\n", "い\t胃\tnoun\t0\n", "う\t鵜\tnoun\t0\n"
	const aRaised, aNoted = "あ\t亜\tnoun\t5\n", "あ\t亜\tnoun\t0\t\t注\n"
	tests := []struct {
		name, base, ours, theirs, want string
		conflicts                      int
	}{
		{"additions at the same place", a, a + b, a + c, a + b + c, 0},
		{"one side edits", a + b, aRaised + b, a + b, aRaised + b, 0},
		{"edit and unrelated removal", a + b, aRaised + b, a, aRaised, 0},
		{"same edit on both sides", a, aRaised, aRaised, aRaised, 0},
		{"different edits", a + b, aRaised + b, aNoted + b, "<<<<<<< ours\n" + aRaised + "=======\n" + aNoted + ">>>>>>> theirs\n" + b, 1},
		{"edit and removal", a + b, b, aRaised + b, "<<<<<<< ours\n=======\n" + aRaised + ">>>>>>> theirs\n" + b, 1},
		{"suppress is another entry", a, aRaised, a + "あ\t亜\tnoun\t0\tsuppress\n", aRaised + "あ\t亜\tnoun\t0\tsuppress\n", 0},
		{"repeated rows are counted", a + a, a + a, a, a, 0},
		{"row order does not matter", a + b, b + a, a + b + c, a + b + c, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Merge([]byte(canonicalHeader+test.base), []byte(canonicalHeader+test.ours), []byte(canonicalHeader+test.theirs))
			if err != nil {
				t.Fatal(err)
			}
			if want := canonicalHeader + test.want; result.Text != want || result.Conflicts != test.conflicts {
				t.Errorf("got %d conflicts and\n%s\nwant %d and\n%s", result.Conflicts, result.Text, test.conflicts, want)
			}
		})
	}
}

func TestMergeWithoutBase(t *testing.T) {
	result, err := Merge(nil, []byte(canonicalHeader+"あ\t亜\tnoun\t0\n"), []byte(canonicalHeader+"い\t胃\tnoun\t0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := canonicalHeader + "あ\t亜\tnoun\t0\nい\t胃\tnoun\t0\n"; result.Text != want || result.Conflicts != 0 {
		t.Errorf("got %d conflicts and %q", result.Conflicts, result.Text)
	}
}

func TestMergeMetadataAndColumns(t *testing.T) {
	file := func(metadata, columns, row string) []byte {
		return []byte("# format: yomi/0.2\n" + metadata + "# columns: reading surface " + columns + "\n" + row)
	}
	result, err := Merge(
		file("# license: MIT\n# version: 1\n", "", "あ\t亜\n"),
		file("# license: CC0-1.0\n# version: 2\n", "x-ours", "あ\t亜\to\n"),
		file("# license: MIT\n# name: n\n# version: 3\n", "x-theirs", "あ\t亜\nい\t胃\tt\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# format: yomi/0.2\n# name: n\n" +
		"<<<<<<< ours\n# version: 2\n=======\n# version: 3\n>>>>>>> theirs\n" +
		"# language: ja\n# license: CC0-1.0\n" +
		"# columns: reading surface pos priority flags annotation comment ext x-ours x-theirs\n" +
		"あ\t亜\tunknown\t0\t\t\t\t\to\nい\t胃\tunknown\t0\t\t\t\t\t\tt\n"
	if result.Text != want || result.Conflicts != 1 {
		t.Errorf("got %d conflicts and\n%s\nwant\n%s", result.Conflicts, result.Text, want)
	}
}

func TestMergeRefusesWhatItWouldDrop(t *testing.T) {
	good := canonicalHeader + "あ\t亜\tnoun\t0\n"
	for name, bad := range map[string]string{
		"comment line":    "# メモ\n" + good,
		"conflict marker": good + "<<<<<<< ours\n",
		"empty surface":   good + "い\n",
		"other format":    "かんじ\t漢字\t名詞\n\xff",
	} {
		if result, err := Merge([]byte(good), []byte(good), []byte(bad)); err == nil {
			t.Errorf("%s: merged into %q", name, result.Text)
		} else if !strings.HasPrefix(err.Error(), "theirs: ") {
			t.Errorf("%s: error does not name the input: %v", name, err)
		}
	}
}
