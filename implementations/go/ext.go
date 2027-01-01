package yomi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

const (
	maxExtDepth    = 64
	maxSafeInteger = 1<<53 - 1
)

// parseExt fails on JSON whose meaning would change when it is decoded. The decoder rejects duplicate keys and lone surrogates. Integers beyond float64 precision need the separate pass over the tokens.
func parseExt(raw string) (map[string]any, error) {
	decoder := jsontext.NewDecoder(strings.NewReader(raw))
	for {
		token, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid ext JSON: %w", err)
		}
		if decoder.StackDepth() > maxExtDepth {
			return nil, fmt.Errorf("ext nesting is deeper than %d", maxExtDepth)
		}
		if token.Kind() != '0' {
			continue
		}
		literal := token.String()
		number, err := token.Float()
		if err != nil || math.IsInf(number, 0) || (number == math.Trunc(number) && math.Abs(number) > maxSafeInteger) {
			return nil, fmt.Errorf("ext number %s is outside the range that can be kept exactly", literal)
		}
	}
	var ext map[string]any
	if err := json.Unmarshal([]byte(raw), &ext); err != nil || ext == nil {
		return nil, errors.New("ext must be a JSON object")
	}
	return ext, nil
}

// canonicalJSON writes RFC 8785. Every value in Ext comes from parseExt or from a parser in this package, so encoding cannot fail for those.
func canonicalJSON(value any) string {
	encoded, err := json.Marshal(value)
	if err == nil {
		err = (*jsontext.Value)(&encoded).Canonicalize()
	}
	if err != nil {
		panic(fmt.Sprintf("yomi: Ext holds a value that is not JSON: %v", err))
	}
	return string(encoded)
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
