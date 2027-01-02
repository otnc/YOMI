package yomi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	maxExtDepth    = 64
	maxSafeInteger = 1<<53 - 1
)

// extParser reads ext values. It reuses its decoder, because most rows of a large dictionary have a small ext.
type extParser struct {
	source  strings.Reader
	decoder *jsontext.Decoder
}

// parse fails on JSON whose meaning would change when it is decoded. The decoder itself rejects duplicate keys and lone surrogates.
func (p *extParser) parse(raw string) (map[string]any, error) {
	p.source.Reset(raw)
	if p.decoder == nil {
		p.decoder = jsontext.NewDecoder(&p.source)
	} else {
		p.decoder.Reset(&p.source)
	}
	value, err := p.readValue()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	hasOneValue := true
	for {
		if _, err := p.readValue(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		hasOneValue = false
	}
	ext, isObject := value.(map[string]any)
	if !isObject || !hasOneValue {
		return nil, errors.New("ext must be a JSON object")
	}
	return ext, nil
}

// readValue returns io.EOF when no value is left.
func (p *extParser) readValue() (any, error) {
	token, err := p.decoder.ReadToken()
	if errors.Is(err, io.EOF) {
		return nil, io.EOF
	}
	if err != nil {
		return nil, fmt.Errorf("invalid ext JSON: %w", err)
	}
	if p.decoder.StackDepth() > maxExtDepth {
		return nil, fmt.Errorf("ext nesting is deeper than %d", maxExtDepth)
	}
	switch token.Kind() {
	case '{':
		object := map[string]any{}
		for p.decoder.PeekKind() != '}' {
			name, err := p.decoder.ReadToken()
			if err != nil {
				return nil, fmt.Errorf("invalid ext JSON: %w", err)
			}
			// The next read overwrites the token.
			key := name.String()
			if object[key], err = p.readValue(); err != nil {
				return nil, err
			}
		}
		_, err := p.decoder.ReadToken()
		return object, err
	case '[':
		array := []any{}
		for p.decoder.PeekKind() != ']' {
			item, err := p.readValue()
			if err != nil {
				return nil, err
			}
			array = append(array, item)
		}
		_, err := p.decoder.ReadToken()
		return array, err
	case '0':
		literal := token.String()
		number, err := token.Float()
		if err != nil || math.IsInf(number, 0) || (number == math.Trunc(number) && math.Abs(number) > maxSafeInteger) {
			return nil, fmt.Errorf("ext number %s is outside the range that can be kept exactly", literal)
		}
		return number, nil
	case '"':
		return token.String(), nil
	case 't', 'f':
		return token.Bool(), nil
	}
	return nil, nil
}

// appendCanonicalJSON writes RFC 8785. Every value in Ext comes from extParser or from a parser in this package, so encoding cannot fail for those.
func appendCanonicalJSON(encoded []byte, value any) []byte {
	switch value := value.(type) {
	case string:
		return appendJSONString(encoded, value)
	case float64:
		if value == math.Trunc(value) && math.Abs(value) <= maxSafeInteger {
			return strconv.AppendInt(encoded, int64(value), 10)
		}
	case map[string]any:
		encoded = append(encoded, '{')
		keys := slices.AppendSeq(make([]string, 0, 8), maps.Keys(value))
		slices.SortFunc(keys, compareUTF16)
		for i, key := range keys {
			if i > 0 {
				encoded = append(encoded, ',')
			}
			encoded = appendJSONString(encoded, key)
			encoded = append(encoded, ':')
			encoded = appendCanonicalJSON(encoded, value[key])
		}
		return append(encoded, '}')
	case []any:
		encoded = append(encoded, '[')
		for i, item := range value {
			if i > 0 {
				encoded = append(encoded, ',')
			}
			encoded = appendCanonicalJSON(encoded, item)
		}
		return append(encoded, ']')
	}
	other, err := json.Marshal(value)
	if err == nil {
		err = (*jsontext.Value)(&other).Canonicalize()
	}
	if err != nil {
		panicOnExt(err)
	}
	return append(encoded, other...)
}

func appendJSONString(encoded []byte, text string) []byte {
	quoted, err := jsontext.AppendQuote(encoded, text)
	if err != nil {
		panicOnExt(err)
	}
	return quoted
}

func panicOnExt(err error) { panic(fmt.Sprintf("yomi: Ext holds a value that is not JSON: %v", err)) }

// compareUTF16 orders keys as RFC 8785 requires. The order differs from that of UTF-8 only for characters above U+FFFF.
func compareUTF16(a, b string) int {
	isAboveBMP := func(c rune) bool { return c > 0xffff }
	if strings.ContainsFunc(a, isAboveBMP) || strings.ContainsFunc(b, isAboveBMP) {
		return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
	}
	return strings.Compare(a, b)
}

func extObject(ext map[string]any, key string) map[string]any {
	object, _ := ext[key].(map[string]any)
	return object
}

func extString(ext map[string]any, key string) string {
	text, _ := ext[key].(string)
	return text
}

func extInteger(ext map[string]any, key string) (int, bool) {
	number, ok := ext[key].(float64)
	return int(number), ok && number == math.Trunc(number)
}
