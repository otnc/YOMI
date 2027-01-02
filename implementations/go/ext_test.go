package yomi

import (
	"encoding/json/jsontext"
	"testing"
)

func TestCanonicalJSONMatchesTheLibrary(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"b":1,"a":{"d":[],"c":{}}}`, `{"a":[null,true,false,"",[1,[2]]]}`,
		`{"a":-0.0,"b":1e0,"c":1.50,"d":1e-7,"e":0.000001,"f":123456789.125,"g":9007199254740991,"h":-9007199254740991}`,
		`{"a":"\u00e9\/\u2028\u0001\b\"\\<>&"}`,
		// U+1F600 sorts before U+FFEE in UTF-16 and after it in UTF-8.
		"{\"\uffee\":1,\"\U0001F600\":2,\"a\":3}",
	} {
		ext, err := new(extParser).parse(raw)
		if err != nil {
			t.Errorf("%s: %v", raw, err)
			continue
		}
		want := jsontext.Value(raw)
		if err := want.Canonicalize(); err != nil {
			t.Fatal(err)
		}
		if got := string(appendCanonicalJSON(nil, ext)); got != string(want) {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestExtParserIsReusableAfterAnError(t *testing.T) {
	var parser extParser
	for _, raw := range []string{`{"a":`, `{"a":1,"a":2}`, `{"a":"\ud800"}`, `{"a":9007199254740992}`, `{} {}`, `[]`, `null`, ` `} {
		if ext, err := parser.parse(raw); err == nil {
			t.Errorf("accepted %s as %v", raw, ext)
		}
		if ext, err := parser.parse(`{"a":1}`); err != nil || ext["a"] != 1.0 {
			t.Errorf("after %s: %v, %v", raw, ext, err)
		}
	}
}
