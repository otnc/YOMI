package yomi

import (
	"bufio"
	"bytes"
	"io"
	"iter"
	"math"
	"strings"
)

// numberedLines splits text at LF, CRLF and CR, and counts lines from 1. Text after the last line break is a line too, even when it is empty.
func numberedLines(text string) iter.Seq2[int, string] { return chunk{text, 1}.lines() }

func (c chunk) lines() iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		text := c.text
		for number := c.firstLine; ; number++ {
			end := strings.IndexAny(text, "\r\n")
			if end < 0 {
				yield(number, text)
				return
			}
			line := text[:end]
			if strings.HasPrefix(text[end:], "\r\n") {
				end++
			}
			if !yield(number, line) {
				return
			}
			text = text[end+1:]
		}
	}
}

// newLineScanner splits a stream at the same line breaks as numberedLines, without a limit on the line length.
func newLineScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, math.MaxInt)
	scanner.Split(func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		end := bytes.IndexAny(data, "\r\n")
		switch {
		case end < 0 && atEOF && len(data) > 0:
			return len(data), data, nil
		case end < 0:
			return 0, nil, nil
		case bytes.HasPrefix(data[end:], []byte("\r\n")):
			return end + 2, data[:end], nil
		case data[end] == '\r' && end+1 == len(data) && !atEOF:
			// The LF of a CRLF pair may be in the next read.
			return 0, nil, nil
		}
		return end + 1, data[:end], nil
	})
	return scanner
}

// isASCIISpace matches the same characters as \s in a regular expression.
func isASCIISpace(c rune) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}
