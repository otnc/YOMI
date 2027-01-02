// Command yomi-convert converts between Japanese IME dictionary formats.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	yomi "github.com/otnc/YOMI/implementations/go"
)

const usage = `Usage: yomi-convert [options] INPUT [OUTPUT]
       yomi-convert --resolve [FILE...]
       yomi-convert --merge BASE OURS THEIRS [OUTPUT]

Convert between Japanese IME dictionary formats, through YOMI (draft).
OUTPUT defaults to stdout. Warnings about lossy or unmapped data go to stderr.
Output is UTF-8, except msime and atok, which are UTF-16LE.

Formats:
  yomi                     unified draft format (UTF-8 TSV with metadata header)
  tsv-user / mozc / msime  reading, surface, pos, comment (tab separated)
  meltype-user             Meltype user dictionary (4th column is a category)
  mozc-system              reading, left_id, right_id, cost, surface
  atok                     ATOK word file
  skk                      SKK-JISYO
  anthy                    Anthy / alt-cannadic dictionary source
  macos-plist              macOS user dictionary export (.plist)
  macos-additional         macOS additional dictionary (CSV)

Examples:
  yomi-convert SKK-JISYO.L dictionary.yomi.tsv
  yomi-convert --to skk --output-encoding euc-jp dictionary.yomi.tsv SKK-JISYO
  yomi-convert --fmt dictionary.yomi.tsv dictionary.yomi.tsv

When git reports a conflict in a dictionary, merge it word by word:
  yomi-convert --resolve

Optional merge driver, to do that during every git merge (then set
"*.yomi.tsv merge=yomi" in .gitattributes):
  git config merge.yomi.driver "yomi-convert --merge %O %A %B %A"

Options:
`

func main() {
	err := run(os.Args[1:], os.Stdout, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(exitCode(err))
	}
}

type mergeFailure struct{ error }

// exitCode tells git a conflict, which leaves the output for the user to fix, from a failed merge. Git only stops on codes above 128, and would otherwise present the unmerged file as the result.
func exitCode(err error) int {
	if _, failed := errors.AsType[mergeFailure](err); failed {
		return 129
	}
	return 1
}

func run(args []string, stdout, stderr io.Writer) error {
	var options yomi.Options
	flags := flag.NewFlagSet("yomi-convert", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, usage)
		flags.PrintDefaults()
	}
	flags.StringVar(&options.From, "from", "auto", "input `format`")
	flags.StringVar(&options.To, "to", "yomi", "output `format`")
	flags.StringVar(&options.Name, "name", "", "set the dictionary `name`")
	flags.StringVar(&options.License, "license", "", "set the license (`SPDX` expression)")
	flags.StringVar(&options.Encoding, "encoding", "", "input `encoding`, instead of detecting it")
	flags.StringVar(&options.OutputEncoding, "output-encoding", "", "output `encoding`: utf-8, utf-16le, utf-16be, euc-jp or shift_jis")
	flags.BoolVar(&options.Sort, "sort", false, "write entries in canonical order")
	flags.BoolVar(&options.Dedupe, "dedupe", false, "merge duplicate entries")
	format := flags.Bool("fmt", false, "rewrite a YOMI file in canonical form; OUTPUT may be INPUT")
	check := flags.Bool("check", false, "fail unless INPUT is in canonical form")
	merge := flags.Bool("merge", false, "merge OURS and THEIRS, which both started from BASE; conflicts are marked in OUTPUT and the exit status is 1")
	resolve := flags.Bool("resolve", false, "merge dictionaries that git left in conflict and stage them; without FILE, every conflicted *.yomi.tsv")
	reportPath := flags.String("report", "", "write every lost value to `file` as JSON")
	idDefPath := flags.String("id-def", "", "record the Mozc id.def `file` that left/right IDs refer to, and reject a dictionary made for another one")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *resolve {
		return runResolve(flags.Args(), stderr)
	}
	if *merge {
		return runMerge(flags.Args(), stdout, stderr)
	}
	if flags.NArg() < 1 || flags.NArg() > 2 {
		flags.Usage()
		return errors.New("expected INPUT and an optional OUTPUT")
	}
	if (*format || *check) && options.To != "yomi" {
		return errors.New("--fmt and --check only apply to YOMI output")
	}
	input, output := flags.Arg(0), flags.Arg(1)
	if isSameFile(input, output) && !*format {
		return errors.New("input and output are the same file")
	}
	options.Sort = options.Sort || *format || *check
	if *idDefPath != "" {
		idDef, err := os.ReadFile(*idDefPath)
		if err != nil {
			return err
		}
		options.MozcIDDef = fmt.Sprintf("sha256:%x", sha256.Sum256(idDef))
	}
	data, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	isPlainCheck := *check && *reportPath == "" && (options.From == "auto" || options.From == "yomi") &&
		options == yomi.Options{From: options.From, To: "yomi", Sort: true}
	if isPlainCheck {
		// A file that fails goes through Convert below, which explains the problems.
		if canonical, ok := yomi.CheckCanonical(data); ok {
			printWarnings(stderr, canonical.Warnings)
			fmt.Fprintf(stderr, "converted %d entries from yomi to yomi\n", canonical.Entries)
			fmt.Fprintln(stderr, "canonical form OK")
			return nil
		}
	}
	result, err := yomi.Convert(data, options)
	if err != nil {
		return err
	}
	printWarnings(stderr, result.Warnings())
	fmt.Fprintf(stderr, "converted %d entries from %s to %s\n", len(result.Entries), result.Format, result.Target)
	if *reportPath != "" {
		if err := writeReport(*reportPath, result); err != nil {
			return err
		}
	}
	switch {
	case *check:
		if !bytes.Equal(data, result.Bytes) {
			return errors.New("not in canonical form (run with --fmt to rewrite)")
		}
		fmt.Fprintln(stderr, "canonical form OK")
		return nil
	case output != "":
		return os.WriteFile(output, result.Bytes, 0o644)
	}
	_, err = stdout.Write(result.Bytes)
	return err
}

func runMerge(paths []string, stdout, stderr io.Writer) error {
	if len(paths) < 3 || len(paths) > 4 {
		return mergeFailure{errors.New("--merge expects BASE, OURS, THEIRS and an optional OUTPUT")}
	}
	var inputs [3][]byte
	for i := range inputs {
		data, err := os.ReadFile(paths[i])
		if err != nil {
			return mergeFailure{err}
		}
		inputs[i] = data
	}
	result, err := yomi.Merge(inputs[0], inputs[1], inputs[2])
	if err != nil {
		return mergeFailure{err}
	}
	printWarnings(stderr, result.Warnings)
	if len(paths) == 4 {
		err = os.WriteFile(paths[3], []byte(result.Text), 0o644)
	} else {
		_, err = io.WriteString(stdout, result.Text)
	}
	if err != nil {
		return mergeFailure{err}
	}
	if result.Conflicts > 0 {
		return fmt.Errorf("%d merge conflicts are marked in the output", result.Conflicts)
	}
	return nil
}

func isSameFile(a, b string) bool {
	aInfo, aErr := os.Stat(a)
	bInfo, bErr := os.Stat(b)
	return aErr == nil && bErr == nil && os.SameFile(aInfo, bInfo)
}

func printWarnings(stderr io.Writer, warnings []string) {
	const maxShown = 20
	for _, warning := range warnings[:min(len(warnings), maxShown)] {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	if hidden := len(warnings) - maxShown; hidden > 0 {
		fmt.Fprintf(stderr, "warning: ... and %d more (use --report for the full list)\n", hidden)
	}
}

// writeReport puts one loss on each line, so that a large report stays readable with line based tools.
func writeReport(path string, result *yomi.Result) (err error) {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	writer := bufio.NewWriter(file)
	warnings := result.Warnings()
	if warnings == nil {
		warnings = []string{}
	}
	summary, err := json.Marshal(struct {
		SourceFormat string   `json:"source_format"`
		TargetFormat string   `json:"target_format"`
		Entries      int      `json:"entries"`
		Warnings     []string `json:"warnings"`
	}{result.Format, result.Target, len(result.Entries), warnings})
	if err != nil {
		return err
	}
	fmt.Fprintf(writer, "%s,\"losses\":[", strings.TrimSuffix(string(summary), "}"))
	for i, loss := range result.Losses {
		line, err := json.Marshal(loss)
		if err != nil {
			return err
		}
		if i > 0 {
			writer.WriteByte(',')
		}
		fmt.Fprintf(writer, "\n%s", line)
	}
	fmt.Fprint(writer, "\n]}\n")
	return writer.Flush()
}
