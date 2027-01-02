package yomi

import (
	"runtime"
	"slices"
	"strings"
	"sync"
)

// minChunkSize keeps small dictionaries, which most user dictionaries are, on one goroutine. Only tests change it.
var minChunkSize = 256 << 10

// chunk is a run of whole lines.
type chunk struct {
	text string
	// firstLine is the number of the first line.
	firstLine int
}

// splitChunks divides text at line breaks into at most GOMAXPROCS chunks. It looks only for LF, so a file that uses CR alone stays in one chunk.
func splitChunks(text string, firstLine, minSize int) []chunk {
	count := min(runtime.GOMAXPROCS(0), len(text)/minSize)
	var chunks []chunk
	for remaining := count; remaining > 1; remaining-- {
		target := len(text) / remaining
		end := strings.IndexByte(text[target:], '\n')
		if end < 0 {
			break
		}
		end += target + 1
		chunks = append(chunks, chunk{text[:end], firstLine})
		firstLine += countLineBreaks(text[:end])
		text = text[end:]
	}
	return append(chunks, chunk{text, firstLine})
}

func countLineBreaks(text string) int {
	return strings.Count(text, "\n") + strings.Count(text, "\r") - strings.Count(text, "\r\n")
}

// parseChunks appends to d what parse finds in each chunk, in file order. The result is the same as that of one call for the whole text, as long as parse does not depend on earlier chunks.
func (d *Dictionary) parseChunks(chunks []chunk, parse func(part *Dictionary, index int, c chunk)) {
	if len(chunks) == 1 {
		parse(d, 0, chunks[0])
		return
	}
	parts := make([]*Dictionary, len(chunks))
	var group sync.WaitGroup
	for i, c := range chunks {
		parts[i] = newDictionary()
		group.Go(func() { parse(parts[i], i, c) })
	}
	group.Wait()
	for _, part := range parts {
		d.Entries = append(d.Entries, part.Entries...)
		for _, column := range part.ExtraColumns {
			if !slices.Contains(d.ExtraColumns, column) {
				d.ExtraColumns = append(d.ExtraColumns, column)
			}
		}
		d.Report.absorb(&part.Report)
	}
}
