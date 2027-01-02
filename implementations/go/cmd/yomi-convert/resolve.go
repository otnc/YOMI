package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	yomi "github.com/otnc/YOMI/implementations/go"
)

// runResolve merges files that git left in conflict. Git keeps the versions of both sides and their common ancestor in its index, so this needs no merge driver and no other setup before the merge.
func runResolve(paths []string, stderr io.Writer) error {
	if len(paths) == 0 {
		var err error
		if paths, err = conflictedDictionaries(); err != nil {
			return err
		}
	}
	conflicts := 0
	for _, path := range paths {
		count, err := resolveFile(path, stderr)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		conflicts += count
	}
	if conflicts > 0 {
		return fmt.Errorf("%d words were changed differently on both sides; edit the marked lines, then run git add", conflicts)
	}
	return nil
}

func conflictedDictionaries() ([]string, error) {
	root, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	directory := strings.TrimRight(string(root), "\r\n")
	names, err := git(directory, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	var paths []string
	for name := range strings.SplitSeq(string(names), "\x00") {
		if strings.HasSuffix(name, ".yomi.tsv") {
			paths = append(paths, filepath.Join(directory, filepath.FromSlash(name)))
		}
	}
	if len(paths) == 0 {
		return nil, errors.New("git reports no conflict in *.yomi.tsv files; name the file if it ends differently")
	}
	return paths, nil
}

// resolveFile stages the file when nothing is left to decide, as git mergetool does.
func resolveFile(path string, stderr io.Writer) (conflicts int, err error) {
	directory, name := filepath.Split(path)
	directory = filepath.Clean(directory)
	current, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	versions, err := conflictVersions(directory, name)
	if err != nil {
		return 0, err
	}
	// The index still holds the conflict after someone fixed the file by hand, and that work must not be overwritten.
	if !bytes.HasPrefix(current, []byte("<<<<<<< ")) && !bytes.Contains(current, []byte("\n<<<<<<< ")) {
		return 0, errors.New("the file has no conflict markers, so it seems to be fixed already; run git add if it is")
	}
	result, err := yomi.Merge(versions[0], versions[1], versions[2])
	if err != nil {
		return 0, err
	}
	printWarnings(stderr, result.Warnings)
	if err := os.WriteFile(path, []byte(result.Text), 0o644); err != nil {
		return 0, err
	}
	if result.Conflicts > 0 {
		fmt.Fprintf(stderr, "%s: %d conflicts left\n", path, result.Conflicts)
		return result.Conflicts, nil
	}
	if _, err := git(directory, "--literal-pathspecs", "add", "--", name); err != nil {
		return 0, err
	}
	fmt.Fprintf(stderr, "%s: resolved and staged\n", path)
	return 0, nil
}

// conflictVersions returns the base, ours and theirs versions. The base is empty when both sides added the file.
func conflictVersions(directory, name string) (versions [3][]byte, err error) {
	listing, err := git(directory, "--literal-pathspecs", "ls-files", "--unmerged", "-z", "--", name)
	if err != nil {
		return versions, err
	}
	if len(listing) == 0 {
		return versions, errors.New("git reports no conflict in this file")
	}
	for record := range strings.SplitSeq(strings.TrimSuffix(string(listing), "\x00"), "\x00") {
		// Each record is "<mode> <object> <stage>\t<path>", with the stages 1 to 3 in the order of versions.
		info, _, _ := strings.Cut(record, "\t")
		fields := strings.Fields(info)
		if len(fields) != 3 || len(fields[2]) != 1 || fields[2] < "1" || fields[2] > "3" {
			return versions, fmt.Errorf("cannot read the output of git ls-files: %q", record)
		}
		content, err := git(directory, "cat-file", "blob", fields[1])
		if err != nil {
			return versions, err
		}
		versions[fields[2][0]-'1'] = content
	}
	if versions[1] == nil || versions[2] == nil {
		return versions, errors.New("one side deleted the file; keep it with git add or delete it with git rm")
	}
	return versions, nil
}

// git returns a non-nil slice on success, even when the output is empty.
func git(directory string, args ...string) ([]byte, error) {
	command := exec.Command("git", args...)
	command.Dir = directory
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), errors.Join(err, errors.New(strings.TrimSpace(stderr.String()))))
	}
	return append([]byte{}, stdout.Bytes()...), nil
}
