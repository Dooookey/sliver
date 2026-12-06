package cppbuild

import (
	"runtime"
	"strings"
	"testing"
)

// TestProbeHostReportsCMake: cmake is the one component every target needs, so a report without it
// passing means the probe itself is broken.
func TestProbeHostReportsCMake(t *testing.T) {
	rep := ProbeHost()
	if len(rep.Checks) == 0 {
		t.Fatal("no checks reported")
	}
	var cmake *Check
	for i := range rep.Checks {
		if rep.Checks[i].Name == "cmake" {
			cmake = &rep.Checks[i]
		}
	}
	if cmake == nil {
		t.Fatal("cmake missing from the report")
	}
	if cmake.Status != StatusPass {
		t.Fatalf("cmake status %q on this machine (detail %q); the build host must have cmake",
			cmake.Status, cmake.Detail)
	}
	if cmake.Detail == "" {
		t.Error("cmake passed but reported no version/path")
	}
}

// TestSupportedTargetsShape: the table the operator sees has to cover every target of interest, and
// each row must explain itself when unavailable.
func TestSupportedTargetsShape(t *testing.T) {
	rep := ProbeHost()
	rows := SupportedTargets(rep)
	if len(rows) != 5 {
		t.Fatalf("expected 5 targets, got %d", len(rows))
	}
	buildable := 0
	for _, r := range rows {
		if r.Available {
			buildable++
			if r.Toolchain == "" {
				t.Errorf("%s/%s available but no toolchain named", r.GOOS, r.GOARCH)
			}
		} else if r.Detail == "" {
			t.Errorf("%s/%s unavailable but no reason given", r.GOOS, r.GOARCH)
		}
	}
	if buildable == 0 {
		t.Fatalf("no target buildable on %s/%s - the probe or the host is broken", runtime.GOOS, runtime.GOARCH)
	}
}

// TestRequireTargetRejectsUnknown: an unsupported target must be refused by name, not by starting a
// build that then fails.
func TestRequireTargetRejectsUnknown(t *testing.T) {
	err := RequireTarget("plan9", "amd64")
	if err == nil {
		t.Fatal("plan9/amd64 was accepted")
	}
	if !strings.Contains(err.Error(), "not a supported target") {
		t.Fatalf("unhelpful error: %v", err)
	}
}

// TestRequireTargetRefusalNamesTheFix: when a combination is impossible (arm64 Windows cross, or a
// missing toolchain), the message must name what is wrong and point at the guidance document.
func TestRequireTargetRefusalNamesTheFix(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the arm64-windows refusal is a linux-host case")
	}
	err := RequireTarget("windows", "arm64")
	if err == nil {
		t.Skip("this linux host has an arm64 mingw cross toolchain; nothing to assert")
	}
	if !strings.Contains(err.Error(), "73-build-env-guidance") {
		t.Fatalf("refusal does not point at the guidance doc: %v", err)
	}
}

// TestFormatReportIsReadable guards the operator-facing rendering: one header row plus one row per
// target, and every non-PASS check carries a fix.
func TestFormatReportIsReadable(t *testing.T) {
	rep := ProbeHost()
	out := FormatReport(rep)
	for _, want := range []string{"host:", "component", "target", "buildable"} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
	for _, c := range rep.Checks {
		if c.Status != StatusPass && c.Fix == "" {
			t.Errorf("%s is %s but suggests no fix", c.Name, c.Status)
		}
	}
	t.Logf("environment report:\n%s", out)
}

// TestDiscoveredToolMatchesProbe: the two answers must agree. A doctor line saying "zig PASS" while the
// build path cannot resolve the same tool is precisely the field failure this guards against.
func TestDiscoveredToolMatchesProbe(t *testing.T) {
	t.Logf("roots: %v", toolSearchDirs())
	for _, tc := range []struct{ name, probeName string }{
		{"zig", "zig"},
		{"ninja", "ninja"},
	} {
		path, dir, ok := DiscoveredTool(tc.name)
		t.Logf("%s: path=%q dir=%q ok=%v", tc.name, path, dir, ok)

		rep := ProbeHost()
		var state CheckStatus
		for _, c := range rep.Checks {
			if c.Name == tc.probeName {
				state = c.Status
			}
		}
		if ok && state != StatusPass {
			t.Errorf("%s resolved through DiscoveredTool but the report says %s", tc.name, state)
		}
		if !ok && state == StatusPass {
			t.Errorf("%s is PASS in the report but DiscoveredTool cannot resolve it", tc.name)
		}
	}
}
