package cppbuild

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestSelectBuildRootHonoursOverride: an explicit root wins and must be usable as given.
func TestSelectBuildRootHonoursOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(envBuildRoot, dir)
	got, err := SelectBuildRoot()
	if err != nil {
		t.Fatalf("SelectBuildRoot: %v", err)
	}
	want, _ := filepath.Abs(dir)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// TestSelectBuildRootRejectsUnwritable: the probe has to fail the candidate rather than hand back a
// path that configure will choke on later. On Windows a path under a file (not a directory) cannot be
// created; that is enough to exercise the refusal without needing a read-only volume.
func TestSelectBuildRootRejectsUnwritable(t *testing.T) {
	if runtime.GOOS != "windows" && os.Geteuid() == 0 {
		t.Skip("running as root: permissions are not enforced")
	}
	base := t.TempDir()
	file := filepath.Join(base, "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envBuildRoot, filepath.Join(file, "builds"))
	// Fall back to a temp root so the test does not depend on the rest of the candidate list being
	// unusable; what matters is that the bogus entry is not chosen.
	fallback := filepath.Join(base, "fallback")
	t.Setenv("TMPDIR", fallback)
	if got, err := SelectBuildRoot(); err == nil {
		if got == filepath.Join(file, "builds") {
			t.Fatalf("chose the unwritable candidate %q", got)
		}
	}
}

// TestPrepareWorkLayout: the tree must have build/, tmp/ and logs/ before anything runs, and the lock
// must prevent a second concurrent build of the same target.
func TestPrepareWorkLayout(t *testing.T) {
	root := t.TempDir()
	w, err := prepareWork(root, "windows", "amd64", "msvc", "unit")
	if err != nil {
		t.Fatalf("prepareWork: %v", err)
	}
	defer releaseLock(w.lock)

	for _, d := range []string{w.root, w.cmake, w.tmp, w.logs} {
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			t.Errorf("missing directory %s", d)
		}
	}
	if _, err := os.Stat(w.lock); err != nil {
		t.Errorf("lock not taken: %v", err)
	}

	if _, err := prepareWork(root, "windows", "amd64", "msvc", "unit"); err == nil {
		t.Error("a second build of the same target was allowed while the lock is held")
	}
}

// TestPrepareWorkStaleLock: a crashed build must not block the target forever.
func TestPrepareWorkStaleLock(t *testing.T) {
	root := t.TempDir()
	want := filepath.Join(root, "linux-amd64-gcc-unit", ".lock")
	if err := os.MkdirAll(filepath.Dir(want), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, []byte("12345 dead\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-4 * time.Hour)
	if err := os.Chtimes(want, old, old); err != nil {
		t.Fatal(err)
	}
	w, err := prepareWork(root, "linux", "amd64", "gcc", "unit")
	if err != nil {
		t.Fatalf("stale lock blocked the build: %v", err)
	}
	releaseLock(w.lock)
}

// TestCleanupKeepsLogsOnSuccess: build/ and tmp/ are disposable, logs/ is the record of what ran.
func TestCleanupKeepsLogsOnSuccess(t *testing.T) {
	root := t.TempDir()
	w, err := prepareWork(root, "linux", "amd64", "gcc", "cleanup")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { releaseLock(w.lock) })

	if err := os.WriteFile(filepath.Join(w.cmake, "CMakeCache.txt"), make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.tmp, "junk"), make([]byte, 1024), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.logs, "configure.log"), []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv(envKeepBuild, "")
	cleanupWork(w, true)

	for _, gone := range []string{w.cmake, w.tmp} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s was not removed after a successful build", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(w.logs, "configure.log")); err != nil {
		t.Errorf("logs were removed: %v", err)
	}
}

// TestCleanupKeepsEverythingOnFailure: after a failure the tree is the only evidence.
func TestCleanupKeepsEverythingOnFailure(t *testing.T) {
	root := t.TempDir()
	w, err := prepareWork(root, "linux", "amd64", "gcc", "failed")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { releaseLock(w.lock) })

	if err := os.WriteFile(filepath.Join(w.cmake, "CMakeCache.txt"), []byte("cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envKeepBuild, "")
	cleanupWork(w, false)

	if _, err := os.Stat(w.cmake); err != nil {
		t.Errorf("failed build lost its tree: %v", err)
	}
}

// TestCleanupHonoursKeepEnv: the escape hatch has to work, otherwise debugging a build means racing
// the cleaner.
func TestCleanupHonoursKeepEnv(t *testing.T) {
	root := t.TempDir()
	w, err := prepareWork(root, "linux", "amd64", "gcc", "keep")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { releaseLock(w.lock) })

	t.Setenv(envKeepBuild, "1")
	cleanupWork(w, true)
	if _, err := os.Stat(w.cmake); err != nil {
		t.Errorf("%s=1 did not keep the tree: %v", envKeepBuild, err)
	}
}

// TestCheckDiskRuns: the guard must not block a build on a healthy volume, and must not fail when the
// filesystem declines to report free space.
func TestCheckDiskRuns(t *testing.T) {
	if err := CheckDisk(t.TempDir()); err != nil {
		t.Fatalf("disk guard refused a normal temp dir: %v", err)
	}
	if err := CheckDisk(filepath.Join(t.TempDir(), "does", "not", "exist")); err != nil {
		t.Fatalf("disk guard should be silent when space is unknown: %v", err)
	}
}
