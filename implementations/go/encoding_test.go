package yomi

import (
	"slices"
	"strings"
	"testing"
)

func encode(t *testing.T, text, encoding string) []byte {
	t.Helper()
	encoded, replaced := encodeText(text, encoding)
	if len(replaced) > 0 {
		t.Fatalf("cannot encode %v", replaced)
	}
	return encoded
}

func TestDecodeDetectsEncoding(t *testing.T) {
	const text = "かんじ\t漢字\t名詞\nたなか\t田中\t人名\n"
	for _, encoding := range []string{"utf-8", "utf-16le", "utf-16be", "euc-jp", "shift_jis"} {
		decoded, err := Decode(encode(t, text, encoding), "")
		if err != nil || decoded.Text != text || decoded.Encoding != encoding || decoded.Lossy {
			t.Errorf("%s: %+v, %v", encoding, decoded, err)
		}
	}
	for _, encoding := range []string{"utf-16le", "utf-16be"} {
		withoutBOM := encode(t, text, encoding)[2:]
		if decoded, _ := Decode(withoutBOM, ""); decoded.Text != text || decoded.Encoding != encoding {
			t.Errorf("%s without BOM: %+v", encoding, decoded)
		}
	}
	if decoded, _ := Decode(append([]byte("\xef\xbb\xbf"), text...), ""); decoded.Text != text {
		t.Errorf("UTF-8 with BOM: %q", decoded.Text)
	}
}

func TestDamagedUTF8IsNotReadAsAnotherEncoding(t *testing.T) {
	const good = "かんじ\t漢字\t名詞\nたなか\t田中\t人名\n"
	for _, prefix := range []string{"", "\xef\xbb\xbf"} {
		decoded, err := Decode([]byte(prefix+good+"あ\t\xff亜\t名詞\n"), "")
		if err != nil || decoded.Encoding != "utf-8" || !decoded.Lossy || decoded.Text != good+"あ\t\uFFFD亜\t名詞\n" {
			t.Errorf("BOM %q: %+v, %v", prefix, decoded, err)
		}
		if !slices.ContainsFunc(decoded.Warnings, func(w string) bool { return strings.Contains(w, "1 replacement") }) {
			t.Errorf("BOM %q: no replacement warning in %q", prefix, decoded.Warnings)
		}
	}
}

func TestYomiInputMustBeUTF8(t *testing.T) {
	text := header + "かんじ\t漢字\tnoun\t0\n"
	for _, encoding := range []string{"euc-jp", "shift_jis", "utf-16le"} {
		if _, err := Convert(encode(t, text, encoding), Options{}); err == nil {
			t.Errorf("accepted %s", encoding)
		}
	}
	if _, err := Convert([]byte(text+"あ\t\xff\n"), Options{Encoding: "utf-8"}); err == nil {
		t.Error("accepted invalid bytes with an explicit encoding")
	}
}

func TestLegacyOutput(t *testing.T) {
	r := mustConvert(t, header+"かぞく\t👨‍👩‍👧‍👦\tunknown\t0\nかんじ\t漢字\tunknown\t0\n", Options{To: "skk", OutputEncoding: "euc-jp"})
	if !strings.Contains(r.Text, "coding: euc-jp") {
		t.Error("the coding cookie does not match the encoding")
	}
	decoded, _ := Decode(r.Bytes, "euc-jp")
	if !strings.Contains(decoded.Text, "かぞく /?/\nかんじ /漢字/") {
		t.Errorf("got %q", decoded.Text)
	}
	if !hasLoss(r, "unencodable-character", "output line 4") {
		t.Errorf("losses %+v", r.Losses)
	}
}

func TestDefaultOutputEncoding(t *testing.T) {
	for _, format := range []string{"msime", "atok"} {
		r := mustConvert(t, header+"かんじ\t漢字\tnoun\t0\n", Options{To: format})
		if !slices.Equal(r.Bytes[:2], []byte{0xff, 0xfe}) {
			t.Errorf("%s does not start with a UTF-16LE BOM", format)
		}
	}
}

func TestUnsupportedOptions(t *testing.T) {
	for _, options := range []Options{
		{Encoding: "bogus"}, {OutputEncoding: "bogus"}, {OutputEncoding: "euc-jp"}, {From: "bogus"}, {To: "bogus"},
	} {
		if _, err := Convert([]byte("あ\t亜\t名詞\n"), options); err == nil {
			t.Errorf("accepted %+v", options)
		}
	}
}

func TestDetectsEncodingOfLargeInput(t *testing.T) {
	japanese := strings.Repeat("かんじ\t漢字\t名詞\n", 2*encodingSampleSize/10)
	ascii := strings.Repeat("abc\tABC\tnoun\n", 2*encodingSampleSize/10)
	for _, encoding := range []string{"euc-jp", "shift_jis"} {
		for name, text := range map[string]string{"Japanese": japanese, "ASCII before Japanese": ascii + japanese} {
			decoded, err := Decode(encode(t, text, encoding), "")
			if err != nil || decoded.Encoding != encoding || decoded.Text != text || len(decoded.Warnings) > 0 {
				t.Errorf("%s in %s: detected %s, warnings %q, %v", name, encoding, decoded.Encoding, decoded.Warnings, err)
			}
		}
		damaged := append(encode(t, japanese, encoding), "あ\t\xff\n"...)
		decoded, err := Decode(damaged, "")
		if err != nil || decoded.Encoding != encoding || !decoded.Lossy || len(decoded.Warnings) == 0 {
			t.Errorf("damage after the sample in %s: detected %s, lossy %v, warnings %q, %v", encoding, decoded.Encoding, decoded.Lossy, decoded.Warnings, err)
		}
	}
	damagedUTF8, err := Decode([]byte(japanese+"あ\t\xff\n"), "")
	if err != nil || damagedUTF8.Encoding != "utf-8" || !damagedUTF8.Lossy {
		t.Errorf("damaged UTF-8: detected %s, lossy %v, %v", damagedUTF8.Encoding, damagedUTF8.Lossy, err)
	}
}
