package yomi

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"unicode/utf8"
)

// Reader reads a YOMI file one entry at a time, so that a dictionary of any size fits in memory. It does not need the whole file because the metadata and the columns come before the entries.
//
// Metadata holds the header from the start. Entries stays empty; use [Reader.All]. Losses and Warnings cover the lines read so far. Like [Convert], it skips and reports the entries that YOMI forbids.
type Reader struct {
	*Dictionary
	parser  *yomiParser
	scanner *bufio.Scanner
	line    int
	// pending is the first row, which ends the header.
	pending    string
	hasPending bool
}

// NewReader reads the header. It fails when the format line is unreadable or names an unsupported major version, and on invalid UTF-8.
//
//	reader, err := yomi.NewReader(file)
//	if err != nil {
//		return err
//	}
//	for entry, err := range reader.All() {
//		if err != nil {
//			return err
//		}
//		fmt.Println(entry.Reading, entry.Surface)
//	}
func NewReader(r io.Reader) (*Reader, error) {
	dict := newDictionary()
	reader := &Reader{Dictionary: dict, parser: newYomiParser(dict), scanner: newLineScanner(r)}
	row, found, err := reader.nextRow()
	if err != nil {
		return nil, err
	}
	reader.pending, reader.hasPending = row, found
	if err := dict.checkFormat(); err != nil {
		return nil, err
	}
	dict.rejectForbiddenMetadata()
	dict.warnInvalidLanguage()
	return reader, nil
}

func (r *Reader) nextRow() (row string, found bool, err error) {
	for r.scanner.Scan() {
		line := r.scanner.Bytes()
		r.line++
		if r.line == 1 {
			line = bytes.TrimPrefix(line, []byte("\ufeff"))
		}
		if !utf8.Valid(line) {
			return "", false, fmt.Errorf("line %d: yomi files must be UTF-8, but the line has invalid bytes", r.line)
		}
		if text := string(line); r.parser.isRow(text, r.line) {
			return text, true, nil
		}
	}
	return "", false, r.scanner.Err()
}

// All returns the remaining entries in file order. It stops after the first error. Entries stay valid after the loop moves on.
func (r *Reader) All() iter.Seq2[*Entry, error] {
	return func(yield func(*Entry, error) bool) {
		for {
			row, found := r.pending, r.hasPending
			r.pending, r.hasPending = "", false
			if !found {
				var err error
				if row, found, err = r.nextRow(); err != nil {
					yield(nil, err)
					return
				}
			}
			if !found {
				return
			}
			e := new(Entry)
			r.parser.parseRow(e, row, r.line)
			if r.rejectUnwritable(e) {
				continue
			}
			r.warnInvalidLanguageOf(e)
			r.warnVerbReading(e)
			if !yield(e, nil) {
				return
			}
		}
	}
}

// Writer writes a YOMI file one entry at a time, in the order of the calls. The output is in canonical form when the entries arrive in canonical order.
type Writer struct {
	output  *bufio.Writer
	columns []string
	row     []byte
}

// NewWriter writes the metadata and the columns of header. It ignores the entries of header. Call [Writer.Flush] after the last entry.
//
//	writer, err := yomi.NewWriter(output, reader.Dictionary)
//	for entry, err := range reader.All() {
//		if err != nil {
//			return err
//		}
//		if err := writer.Write(entry); err != nil {
//			return err
//		}
//	}
//	return writer.Flush()
func NewWriter(w io.Writer, header *Dictionary) (*Writer, error) {
	writer := &Writer{output: bufio.NewWriter(w), columns: slices.Concat(Columns, header.ExtraColumns)}
	_, err := writer.output.WriteString(yomiHeader(header))
	return writer, err
}

// Write fails when the entry has a value in a column that the header did not declare, because the header is already written. This happens with rows that have more fields than their file declares.
func (w *Writer) Write(e *Entry) error {
	for column, value := range e.Extra {
		if value != "" && !slices.Contains(w.columns[len(Columns):], column) {
			return fmt.Errorf("line %d: column %q is not in the header that was already written", e.Line, column)
		}
	}
	w.row = append(appendEntry(w.row[:0], e, w.columns), '\n')
	_, err := w.output.Write(w.row)
	return err
}

// Flush writes buffered rows to the underlying writer.
func (w *Writer) Flush() error { return w.output.Flush() }

// Canonical describes a file that [CheckCanonical] accepted.
type Canonical struct {
	Entries  int
	Warnings []string
}

// CheckCanonical reports whether data is a YOMI file in canonical form, which is when [Convert] with Sort would return the same bytes. It keeps only two entries in memory and stops at the first difference, so it is faster than comparing the output of Convert. To find out why a file is not canonical, convert it.
//
//	if _, ok := yomi.CheckCanonical(data); !ok {
//		return errors.New("run yomi-convert --fmt")
//	}
func CheckCanonical(data []byte) (*Canonical, bool) {
	reader, err := NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	expected := &prefixMatcher{rest: data}
	writer, err := NewWriter(expected, reader.Dictionary)
	if err != nil {
		return nil, false
	}
	columns := writer.columns
	var previous *Entry
	count := 0
	for e, err := range reader.All() {
		if err != nil || (previous != nil && compareCanonically(previous, e, columns) > 0) || writer.Write(e) != nil {
			return nil, false
		}
		previous = e
		count++
	}
	hasNewColumns := len(columns) != len(Columns)+len(reader.ExtraColumns)
	if writer.Flush() != nil || len(expected.rest) > 0 || hasNewColumns || len(reader.Losses) > 0 {
		return nil, false
	}
	return &Canonical{Entries: count, Warnings: reader.Warnings()}, true
}

var errMismatch = errors.New("output differs")

// prefixMatcher accepts only writes that repeat the bytes in rest.
type prefixMatcher struct{ rest []byte }

func (m *prefixMatcher) Write(p []byte) (int, error) {
	rest, ok := bytes.CutPrefix(m.rest, p)
	if !ok {
		return 0, errMismatch
	}
	m.rest = rest
	return len(p), nil
}
