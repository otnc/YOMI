package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const resolveHeader = "# format: yomi/0.2\n# language: ja\n# columns: reading surface pos priority flags annotation comment ext\n"

// startConflict leaves a repository in the middle of a merge that git could not finish, and makes it the working directory. An empty version means that the file does not exist there.
func startConflict(t *testing.T, name, base, ours, theirs string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	runGit := func(args ...string) error {
		return exec.Command("git", append([]string{"-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...).Run()
	}
	mustGit := func(args ...string) {
		t.Helper()
		if err := runGit(args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	commit := func(text string) {
		t.Helper()
		if text == "" {
			os.Remove(name)
		} else if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		} else if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit("add", "-A")
		mustGit("commit", "-q", "--allow-empty", "-m", "version")
	}
	mustGit("init", "-q", "-b", "ours")
	commit(base)
	mustGit("switch", "-q", "-c", "theirs")
	commit(theirs)
	mustGit("switch", "-q", "ours")
	commit(ours)
	if runGit("merge", "theirs") == nil {
		t.Fatal("git merged the versions without a conflict")
	}
}

func isUnmerged(t *testing.T) bool {
	t.Helper()
	output, err := exec.Command("git", "ls-files", "--unmerged").Output()
	if err != nil {
		t.Fatal(err)
	}
	return len(output) > 0
}

func TestResolve(t *testing.T) {
	const name = "辞書/[a] b.yomi.tsv"
	row := func(text string) string { return text + "\tnoun\t0\n" }
	a, i, u := row("あ\t亜"), row("い\t胃"), row("う\t鵜")
	tests := []struct {
		name, base, ours, theirs string
		args                     []string
		want                     string
	}{
		{"different words on adjacent lines", resolveHeader + a, resolveHeader + a + i, resolveHeader + a + u, nil, resolveHeader + a + i + u},
		{"named file", resolveHeader + a, resolveHeader + a + i, resolveHeader + a + u, []string{name}, resolveHeader + a + i + u},
		{"deletion next to an addition", resolveHeader + a + i, resolveHeader + a, resolveHeader + a + i + u, nil, resolveHeader + a + u},
		{"file added on both sides", "", resolveHeader + a, resolveHeader + i, nil, resolveHeader + a + i},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			startConflict(t, name, test.base, test.ours, test.theirs)
			if err := run(append([]string{"--resolve"}, test.args...), io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(name); string(got) != test.want {
				t.Errorf("got\n%s\nwant\n%s", got, test.want)
			}
			if isUnmerged(t) {
				t.Error("the resolved file is not staged")
			}
		})
	}
}

func TestResolveFromSubdirectory(t *testing.T) {
	startConflict(t, "x.yomi.tsv", resolveHeader, resolveHeader+"あ\t亜\n", resolveHeader+"い\t胃\n")
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir("sub")
	if err := run([]string{"--resolve"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestResolveLeavesRealConflictsToTheUser(t *testing.T) {
	startConflict(t, "x.yomi.tsv", resolveHeader+"あ\t亜\tnoun\t0\n", resolveHeader+"あ\t亜\tnoun\t5\nい\t胃\tnoun\t0\n", resolveHeader+"あ\t亜\tnoun\t9\n")
	err := run([]string{"--resolve"}, io.Discard, io.Discard)
	if err == nil || exitCode(err) != 1 {
		t.Errorf("error %v", err)
	}
	want := resolveHeader + "<<<<<<< ours\nあ\t亜\tnoun\t5\n=======\nあ\t亜\tnoun\t9\n>>>>>>> theirs\nい\t胃\tnoun\t0\n"
	if got, _ := os.ReadFile("x.yomi.tsv"); string(got) != want {
		t.Errorf("got\n%s", got)
	}
	if !isUnmerged(t) {
		t.Error("staged a file that still has a conflict")
	}
}

func TestResolveKeepsTheFileWhenItCannotHelp(t *testing.T) {
	ours, theirs := resolveHeader+"あ\t亜\tnoun\t0\n", resolveHeader+"い\t胃\tnoun\t0\n"
	t.Run("fixed by hand", func(t *testing.T) {
		startConflict(t, "x.yomi.tsv", resolveHeader, ours, theirs)
		if err := os.WriteFile("x.yomi.tsv", []byte(ours), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{"--resolve"}, io.Discard, io.Discard); err == nil {
			t.Error("accepted a file without conflict markers")
		}
		if got, _ := os.ReadFile("x.yomi.tsv"); string(got) != ours {
			t.Errorf("overwrote the fix with\n%s", got)
		}
	})
	t.Run("deleted on one side", func(t *testing.T) {
		startConflict(t, "x.yomi.tsv", ours, "", theirs)
		if err := run([]string{"--resolve"}, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "deleted") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("no conflict", func(t *testing.T) {
		startConflict(t, "x.txt", "a\n", "b\n", "c\n")
		if err := run([]string{"--resolve"}, io.Discard, io.Discard); err == nil {
			t.Error("accepted a repository without a conflicted dictionary")
		}
	})
}
