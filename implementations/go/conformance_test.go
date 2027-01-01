package yomi

import (
	"encoding/json/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

type conformanceVector struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Format      string `json:"format"`
	Input       string `json:"input"`
	InputBase64 []byte `json:"input_base64"`
	Expected    any    `json:"expected"`
}

func TestConformance(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []conformanceVector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) == 0 {
		t.Fatal("no conformance vectors")
	}
	for _, vector := range vectors {
		t.Run(vector.Name, func(t *testing.T) {
			input := vector.InputBase64
			if input == nil {
				input = []byte(vector.Input)
			}
			switch vector.Kind {
			case "canonical":
				got := mustConvert(t, string(input), Options{From: "yomi", Sort: true})
				if got.Text != vector.Expected {
					t.Errorf("got\n%q\nwant\n%q", got.Text, vector.Expected)
				}
				if again := mustConvert(t, got.Text, Options{Sort: true}); again.Text != got.Text {
					t.Errorf("not idempotent: %q", again.Text)
				}
			case "reject":
				if result, err := Convert(input, Options{From: "yomi"}); err == nil {
					t.Errorf("accepted: %q", result.Text)
				}
			case "rows":
				got := rowsOf(mustConvert(t, string(input), Options{From: vector.Format}).Text)
				want := make([]string, 0)
				for _, row := range vector.Expected.([]any) {
					want = append(want, row.(string))
				}
				if !slices.Equal(got, want) {
					t.Errorf("got\n%q\nwant\n%q", got, want)
				}
			default:
				t.Fatalf("unknown kind %q", vector.Kind)
			}
		})
	}
}

func mustConvert(t *testing.T, input string, options Options) *Result {
	t.Helper()
	result, err := Convert([]byte(input), options)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func rowsOf(text string) []string {
	return slices.DeleteFunc(strings.Split(strings.TrimSuffix(text, "\n"), "\n"), func(line string) bool {
		return strings.HasPrefix(line, "#")
	})
}
