package cppbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestSourceCommitReadsAGitCheckout covers the field question "which copy of implant-cpp did that build use?".
// The answer has to survive both layouts: a git clone (report the commit) and an unpacked release tarball (say so
// rather than failing).
func TestSourceCommitReadsAGitCheckout(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	if err := os.WriteFile(filepath.Join(dir, "CMakeLists.txt"), []byte("project(x)\n"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	run("add", ".")
	run("commit", "-m", "initial")

	got := sourceCommit(dir)
	if got == "" {
		t.Fatal("no commit reported for a git checkout")
	}
	if len(got) != 8 || strings.ContainsAny(got, " \n") {
		t.Fatalf("expected an 8-character short hash, got %q", got)
	}
}

// TestSourceCommitIsQuietOutsideGit: a release tarball is a legitimate way to obtain the tree, and the build must
// not fail or complain because of it.
func TestSourceCommitIsQuietOutsideGit(t *testing.T) {
	if got := sourceCommit(t.TempDir()); got != "" {
		t.Fatalf("expected no commit for a plain directory, got %q", got)
	}
	if got := sourceCommit(""); got != "" {
		t.Fatalf("expected no commit for an empty path, got %q", got)
	}
}
