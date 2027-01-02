package yomi

import (
	"fmt"
	"strconv"
	"strings"
)

// Loss records one value that the output does not contain. Line is the input line, or 0 when the value has no single source line.
type Loss struct {
	Code    string `json:"code"`
	Line    int    `json:"line,omitzero"`
	Reading string `json:"reading,omitempty"`
	Surface string `json:"surface,omitempty"`
	Pos     string `json:"pos,omitempty"`
	Field   string `json:"field,omitempty"`
	Value   any    `json:"value,omitempty"`
}

// Report collects warnings for people and losses for programs. The zero value is ready to use.
type Report struct {
	Losses   []Loss
	messages []string
	counts   map[string]int
}

// warn merges identical messages and replaces {n} by how often one was added.
func (r *Report) warn(message string) {
	if r.counts == nil {
		r.counts = map[string]int{}
	}
	if r.counts[message] == 0 {
		r.messages = append(r.messages, message)
	}
	r.counts[message]++
}

func (r *Report) warnf(format string, args ...any) { r.warn(fmt.Sprintf(format, args...)) }

func (r *Report) lose(loss Loss, message string) {
	r.Losses = append(r.Losses, loss)
	r.warn(message)
}

func (r *Report) loseFrom(e *Entry, code, field string, value any, message string) {
	r.lose(Loss{Code: code, Line: e.Line, Reading: e.Reading, Surface: e.Surface,
		Pos: e.Pos, Field: field, Value: value}, message)
}

// absorb adds the contents of other as if they had been reported here. Unlike merge, it keeps counting {n} across both reports.
func (r *Report) absorb(other *Report) {
	r.Losses = append(r.Losses, other.Losses...)
	for _, message := range other.messages {
		r.warn(message)
		r.counts[message] += other.counts[message] - 1
	}
}

func (r *Report) merge(other *Report) {
	r.Losses = append(r.Losses, other.Losses...)
	for _, message := range other.Warnings() {
		r.warn(message)
	}
}

// Warnings returns one message per kind of problem, in the order the problems were found. Control characters from the input are made visible.
func (r *Report) Warnings() []string {
	warnings := make([]string, len(r.messages))
	for i, message := range r.messages {
		text := strings.ReplaceAll(message, "{n}", strconv.Itoa(r.counts[message]))
		warnings[i] = makePrintable(text)
	}
	return warnings
}

func makePrintable(text string) string {
	var b strings.Builder
	for _, c := range text {
		if c < 0x20 || (c >= 0x7f && c <= 0x9f) || c == 0x2028 || c == 0x2029 || isBidiControl(c) {
			fmt.Fprintf(&b, `\u{%x}`, c)
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}
