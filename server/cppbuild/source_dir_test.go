package cppbuild

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// setHome points the home lookup at a scratch directory for the duration of a test.
//
// os.UserHomeDir reads USERPROFILE on Windows and HOME elsewhere, so both are set: a test that only handles one
// would pass on the author's machine and fail in CI on the other OS.
func setHome(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", dir)
	} else {
		t.Setenv("HOME", dir)
	}
	t.Setenv("HOME", dir)
}

// TestResolveSourceDirFindsSliverImplantsLayout covers the layout reported from the field: the tree unpacked as
// ~/sliver-implants/sliver-implant-cpp while the server ran from an unrelated directory. Before the candidate
// list was widened, this only produced "implant-cpp source dir not found: implant-cpp".
func TestResolveSourceDirFindsSliverImplantsLayout(t *testing.T) {
	// Neutral working directory: the resolver walks up from it, and this repository itself contains implant-cpp,
	// which would win before the home-based candidate these tests are about.
	t.Chdir(t.TempDir())
	home := t.TempDir()
	setHome(t, home)

	tree := filepath.Join(home, "sliver-implants", "sliver-implant-cpp")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatalf("create fake tree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tree, "CMakeLists.txt"), []byte("project(x)\n"), 0o600); err != nil {
		t.Fatalf("write CMakeLists: %v", err)
	}

	found, tried := ResolveSourceDir()
	if found == "" {
		t.Fatalf("tree not found; searched %v", tried)
	}
	if got, want := filepath.Clean(found), filepath.Clean(tree); !strings.EqualFold(got, want) {
		t.Fatalf("resolved %q, want %q", got, want)
	}
}

// TestResolveSourceDirScansUnknownNamesUnderSliverImplants covers a directory name we cannot predict: anything
// under ~/sliver-implants that holds a CMakeLists.txt is the project as far as this code is concerned.
func TestResolveSourceDirScansUnknownNamesUnderSliverImplants(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	setHome(t, home)

	tree := filepath.Join(home, "sliver-implants", "implant-cpp-0.31.0")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatalf("create fake tree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tree, "CMakeLists.txt"), []byte("project(x)\n"), 0o600); err != nil {
		t.Fatalf("write CMakeLists: %v", err)
	}

	found, _ := ResolveSourceDir()
	if got, want := filepath.Clean(found), filepath.Clean(tree); found == "" || !strings.EqualFold(got, want) {
		t.Fatalf("resolved %q, want %q", found, want)
	}
}

// TestValidateReportsEverySearchedPath is about the message, not the failure: a bare "not found: implant-cpp"
// sent one operator looking in the wrong place entirely.
func TestValidateReportsEverySearchedPath(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)

	missing := filepath.Join(home, "definitely-not-here")
	err := Options{SourceDir: missing, CMake: "cmake"}.validate()
	if err == nil {
		t.Fatal("validate accepted a directory that does not exist")
	}
	msg := err.Error()
	for _, want := range []string{"implant-cpp source dir not found", "searched:", envSourceDir, "--cpp-src"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message does not mention %q:\n%s", want, msg)
		}
	}
	// It must name the paths it tried, not just say it failed.
	if !strings.Contains(msg, filepath.Join(home, "sliver-implants", "sliver-implant-cpp")) {
		t.Errorf("message omits the sliver-implants candidate:\n%s", msg)
	}
}
