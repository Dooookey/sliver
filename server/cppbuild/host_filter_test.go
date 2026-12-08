package cppbuild

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestHostRejectReason covers the failure from the field: a server inside WSL found ninja.exe in a Windows
// Visual Studio directory and handed it to CMake, which failed with
// "ninja: fatal: CreateProcess: The system cannot find the path specified".
func TestHostRejectReason(t *testing.T) {
	dir := t.TempDir()

	exe := filepath.Join(dir, "ninja.exe")
	if err := os.WriteFile(exe, []byte("MZ\x90\x00"), 0o755); err != nil {
		t.Fatalf("write fake exe: %v", err)
	}
	script := filepath.Join(dir, "tool.cmd")
	if err := os.WriteFile(script, []byte("@echo off\n"), 0o755); err != nil {
		t.Fatalf("write fake cmd: %v", err)
	}
	// A Windows executable without an extension is still a Windows executable.
	extensionless := filepath.Join(dir, "ninja")
	if err := os.WriteFile(extensionless, []byte("MZ\x90\x00\x03"), 0o755); err != nil {
		t.Fatalf("write extensionless exe: %v", err)
	}
	elf := filepath.Join(dir, "ninja-elf")
	if err := os.WriteFile(elf, []byte("\x7fELF\x02\x01\x01"), 0o755); err != nil {
		t.Fatalf("write fake elf: %v", err)
	}

	if runtime.GOOS == "windows" {
		// On Windows every one of these is fine to attempt; the platform decides.
		for _, p := range []string{exe, script, extensionless, elf} {
			if reason := hostRejectReason(p); reason != "" {
				t.Errorf("%s rejected on windows: %s", p, reason)
			}
		}
		return
	}

	for _, p := range []string{exe, script} {
		if reason := hostRejectReason(p); reason == "" {
			t.Errorf("%s accepted on %s", p, runtime.GOOS)
		}
	}
	if reason := hostRejectReason(extensionless); reason == "" {
		t.Errorf("extensionless PE accepted on %s", runtime.GOOS)
	}
	if reason := hostRejectReason(elf); reason != "" {
		t.Errorf("ELF rejected on %s: %s", runtime.GOOS, reason)
	}
}

// TestFindInSkipsWindowsTools checks that the filter is wired into discovery, not just defined: a Windows binary
// sitting in a configured root must not be returned, and must be recorded so the failure message can name it.
func TestFindInSkipsWindowsTools(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the rejection only applies to non-Windows hosts")
	}
	root := t.TempDir()
	winPath := filepath.Join(root, "ninja.exe")
	if err := os.WriteFile(winPath, []byte("MZ\x90\x00"), 0o755); err != nil {
		t.Fatalf("write fake exe: %v", err)
	}

	ResetRejections()
	if got, ok := findIn([]string{root}, "ninja", "ninja.exe"); ok {
		t.Fatalf("discovery returned a Windows binary: %s", got)
	}
	skipped := HostRejections()
	if len(skipped) == 0 {
		t.Fatal("the rejected tool was not recorded, so the failure cannot explain itself")
	}
	if !strings.Contains(skipped[0], "Windows binary") {
		t.Fatalf("rejection reason is not actionable: %s", skipped[0])
	}
}
