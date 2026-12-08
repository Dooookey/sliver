package cppbuild

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestBuildFailureNamesSkippedTools is about what the operator reads. When a tool was found but could not run on
// this host, the failure must say so: "install ninja" and "the ninja you have is a Windows binary" are different
// problems with different fixes, and only one of them is solved by installing packages.
func TestBuildFailureNamesSkippedTools(t *testing.T) {
	ResetRejections()
	noteRejected("/mnt/d/Visual Studio/Ninja/ninja.exe", "Windows binary (this host is linux)")

	work := workPaths{root: "/tmp/build-tree"}
	err := buildFailure("configure", 1500*time.Millisecond, work, "/tmp/build-tree/logs/configure.log", "",
		errors.New("cmake --fresh: exit status 1"))
	if err == nil {
		t.Fatal("buildFailure returned nil")
	}
	msg := err.Error()

	for _, want := range []string{
		"configure stage failed",
		"found but not usable on this host",
		"ninja.exe",
		"Windows binary",
		"apt install ninja-build",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("message does not mention %q:\n%s", want, msg)
		}
	}
	ResetRejections()
}

// TestBuildFailureWithoutRejectionsStaysQuiet is the other half: do not print an empty "found but not usable"
// section, which would train people to skip that part of the message.
func TestBuildFailureWithoutRejectionsStaysQuiet(t *testing.T) {
	ResetRejections()
	work := workPaths{root: "/tmp/build-tree"}
	err := buildFailure("build", time.Second, work, "/tmp/log", "", errors.New("boom"))
	if strings.Contains(err.Error(), "found but not usable") {
		t.Fatalf("empty rejection section printed:\n%s", err.Error())
	}
}
