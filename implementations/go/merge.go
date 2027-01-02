package yomi

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// MergeResult is the outcome of [Merge]. Text is in canonical form, except that each conflict is a block between <<<<<<< and >>>>>>> lines.
type MergeResult struct {
	Text      string
	Conflicts int
	Warnings  []string
}

// Merge combines two edited copies of a YOMI file with the version they both started from, as SPEC.md section 13.2 defines. Rows are matched by entry identity, so edits to different words never conflict, wherever they are in the file. An empty base means that the copies have no common version.
//
// It fails when an input holds something that a merge would drop, such as a free comment line.
//
//	result, err := yomi.Merge(base, ours, theirs)
//	if err == nil && result.Conflicts == 0 {
//		os.WriteFile("dictionary.yomi.tsv", []byte(result.Text), 0o644)
//	}
func Merge(base, ours, theirs []byte) (*MergeResult, error) {
	var sides [3]*Dictionary
	var report Report
	for i, input := range []struct {
		name string
		data []byte
	}{{"base", base}, {"ours", ours}, {"theirs", theirs}} {
		dict, err := readForMerge(input.data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", input.name, err)
		}
		for _, warning := range dict.Warnings() {
			report.warnf("%s: %s", input.name, warning)
		}
		sides[i] = dict
	}

	columns := slices.Clone(Columns)
	for _, dict := range sides {
		for _, column := range dict.ExtraColumns {
			if !slices.Contains(columns, column) {
				columns = append(columns, column)
			}
		}
	}
	result := &MergeResult{Warnings: report.Warnings()}
	header := result.mergeMetadata(sides)
	rows := result.mergeEntries(sides, columns)
	result.Text = header + columnsLine(columns) + rows
	return result, nil
}

func readForMerge(data []byte) (*Dictionary, error) {
	if len(data) == 0 {
		return newDictionary(), nil
	}
	dict, _, err := read(data, Options{From: "yomi"})
	if err != nil {
		return nil, err
	}
	dict.rejectUnwritableEntries()
	dict.rejectForbiddenMetadata()
	if len(dict.Losses) > 0 {
		return nil, errors.New(strings.Join(dict.Warnings(), "; ") + "; fix the file before merging, because the merge would drop this")
	}
	dict.Metadata = withDefaultMetadata(dict.Metadata)
	return dict, nil
}

// choose returns the merged value, or false when both sides changed it differently.
func choose(base, ours, theirs string) (string, bool) {
	switch {
	case ours == theirs, theirs == base:
		return ours, true
	case ours == base:
		return theirs, true
	}
	return "", false
}

func (r *MergeResult) conflict(ours, theirs string) string {
	r.Conflicts++
	return "<<<<<<< ours\n" + ours + "=======\n" + theirs + ">>>>>>> theirs\n"
}

func (r *MergeResult) mergeMetadata(sides [3]*Dictionary) string {
	all := map[string]string{}
	for _, dict := range sides {
		maps.Copy(all, dict.Metadata)
	}
	var header strings.Builder
	for _, key := range metadataKeys(all) {
		var lines [3]string
		for i, dict := range sides {
			lines[i] = metadataLine(key, dict.Metadata[key])
		}
		merged, ok := choose(lines[0], lines[1], lines[2])
		if !ok {
			merged = r.conflict(lines[1], lines[2])
		}
		header.WriteString(merged)
	}
	return header.String()
}

type mergedRow struct {
	// entry decides where the text goes. For a conflict it is one of the entries in the block.
	entry *Entry
	text  string
}

func (r *MergeResult) mergeEntries(sides [3]*Dictionary, columns []string) string {
	var groups [3]map[identity][]mergedRow
	keys := map[identity]bool{}
	for i, dict := range sides {
		groups[i] = map[identity][]mergedRow{}
		for _, e := range dict.Entries {
			key := dict.identityOf(e)
			groups[i][key] = append(groups[i][key], mergedRow{e, string(append(appendEntry(nil, e, columns), '\n'))})
			keys[key] = true
		}
	}
	var rows []mergedRow
	for key := range keys {
		var texts [3]string
		for i := range groups {
			slices.SortFunc(groups[i][key], compareRows)
			texts[i] = joinRows(groups[i][key])
		}
		ours, theirs := groups[1][key], groups[2][key]
		switch merged, ok := choose(texts[0], texts[1], texts[2]); {
		case !ok:
			rows = append(rows, mergedRow{slices.Concat(ours, theirs)[0].entry, r.conflict(texts[1], texts[2])})
		case merged == texts[1]:
			rows = append(rows, ours...)
		default:
			rows = append(rows, theirs...)
		}
	}
	slices.SortFunc(rows, compareRows)
	return joinRows(rows)
}

func compareRows(a, b mergedRow) int {
	return cmp.Or(compareEntries(a.entry, b.entry), cmp.Compare(a.text, b.text))
}

func joinRows(rows []mergedRow) string {
	var b strings.Builder
	for _, row := range rows {
		b.WriteString(row.text)
	}
	return b.String()
}
