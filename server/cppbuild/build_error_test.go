package cppbuild

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestFirstErrorExcerptFindsTheRealError covers the case that produced this: a mingw build failed at step ~168,
// but the tail of the ninja log showed only successful compilations, so the operator had no visible error at all.
func TestFirstErrorExcerptFindsTheRealError(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "build.log")
	content := strings.Join([]string{
		"[165/190] Building C object CMakeFiles/sliver_core.dir/src/platform/win32/screenshot.c.obj",
		"[166/190] Building C object CMakeFiles/sliver_core.dir/src/platform/win32/tempfile.c.obj",
		"/src/platform/win32/dllload.c:40:34: warning: cast between incompatible function types",
		"[167/190] Building C object CMakeFiles/sliver_core.dir/src/platform/win32/dllload.c.obj",
		"/src/transport/http.c:212:9: error: 'ssize_t' undeclared (first use in this function)",
		"  212 |   ssize_t n = read(fd, buf, len);",
		"      |   ^~~~~~~",
		"[168/190] Building C object CMakeFiles/sliver_crypto.dir/third_party/monocypher/monocypher.c.obj",
		"ninja: build stopped: subcommand failed.",
	}, "\n")
	if err := os.WriteFile(logPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}

	excerpt := firstErrorExcerpt(logPath)
	if excerpt == "" {
		t.Fatal("no excerpt produced")
	}
	if !strings.Contains(excerpt, "error: 'ssize_t' undeclared") {
		t.Fatalf("excerpt does not contain the error:\n%s", excerpt)
	}
	// Six lines of context are intentional (parallel ninja jobs interleave), but the excerpt has to stay short
	// enough to read: dumping the whole log is the behaviour this replaces.
	if lines := strings.Count(strings.TrimRight(excerpt, "\n"), "\n") + 1; lines > 9 {
		t.Fatalf("excerpt is %d lines, too long to read:\n%s", lines, excerpt)
	}
}

// TestBuildFailureDoesNotLeakFormatVerbs is the regression for a bug that reached an operator: buildFailure used
// %w inside fmt.Sprintf, so the message read "%!w(*fmt.wrapError=&{...})" instead of the error text.
func TestBuildFailureDoesNotLeakFormatVerbs(t *testing.T) {
	ResetRejections()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "configure.log")
	if err := os.WriteFile(logPath, []byte("CMake Error at CMakeLists.txt:3\n"), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}

	err := buildFailure("build", time.Second, workPaths{root: dir}, logPath, "",
		errors.New("cppbuild: cmake --build: exit status 1"))
	msg := err.Error()

	if strings.Contains(msg, "%!") {
		t.Fatalf("message contains an unformatted verb:\n%s", msg)
	}
	if !strings.Contains(msg, "cmake --build: exit status 1") {
		t.Fatalf("message lost the wrapped error:\n%s", msg)
	}
	if !strings.Contains(msg, "CMake Error") {
		t.Fatalf("message omits the log excerpt:\n%s", msg)
	}
}
