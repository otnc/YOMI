package main

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"testing"
)

const unsorted = "# format: yomi/0.2\nい\t胃\nあ\t亜\n"

func writeInput(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.tsv")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFormatInPlaceThenCheck(t *testing.T) {
	path := writeInput(t, unsorted)
	if err := run([]string{"--check", path}, io.Discard, io.Discard); err == nil {
		t.Error("--check accepted an unsorted file")
	}
	if err := run([]string{"--fmt", path, path}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"--check", path}, io.Discard, io.Discard); err != nil {
		t.Errorf("--check rejected the output of --fmt: %v", err)
	}
}

func TestConvertRefusesToOverwriteInput(t *testing.T) {
	path := writeInput(t, unsorted)
	if err := run([]string{"--to", "mozc", path, path}, io.Discard, io.Discard); err == nil {
		t.Error("overwrote the input")
	}
	if got, _ := os.ReadFile(path); string(got) != unsorted {
		t.Errorf("input changed: %q", got)
	}
}

func TestReport(t *testing.T) {
	path := writeInput(t, "# format: yomi/0.2\n# license: MIT\nあ\t亜\n")
	reportPath := filepath.Join(t.TempDir(), "report.json")
	var stdout bytes.Buffer
	if err := run([]string{"--to", "mozc", "--report", reportPath, path}, &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "あ\t亜\tその他\n" {
		t.Errorf("stdout %q", got)
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Entries int `json:"entries"`
		Losses  []struct {
			Code  string `json:"code"`
			Field string `json:"field"`
		} `json:"losses"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Entries != 1 || len(report.Losses) != 1 || report.Losses[0].Field != "license" {
		t.Errorf("report %+v", report)
	}
}

func TestMergeExitCodes(t *testing.T) {
	base := writeInput(t, "# format: yomi/0.2\nあ\t亜\n")
	edited := writeInput(t, "# format: yomi/0.2\n# columns: reading surface priority\nあ\t亜\t5\n")
	other := writeInput(t, "# format: yomi/0.2\n# columns: reading surface priority\nあ\t亜\t9\n")
	commented := writeInput(t, "# format: yomi/0.2\n# メモ\nあ\t亜\n")
	tests := []struct {
		name   string
		theirs string
		want   int
	}{{"clean", base, 0}, {"conflict", other, 1}, {"refused", commented, 129}}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output.tsv")
			err := run([]string{"--merge", base, edited, test.theirs, output}, io.Discard, io.Discard)
			got := 0
			if err != nil {
				got = exitCode(err)
			}
			if got != test.want {
				t.Errorf("exit code %d, want %d (%v)", got, test.want, err)
			}
			if _, statErr := os.Stat(output); (statErr == nil) != (test.want != 129) {
				t.Errorf("output written: %v", statErr == nil)
			}
		})
	}
}
