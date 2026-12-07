package cppbuild

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/bishopfox/sliver/protobuf/clientpb"
)

// TestCatalogCoversProbeTargets is the drift guard: every target the capability probe lists must have
// at least one catalog row for this host, and every catalog row for this host must correspond to a
// probed target. Without it the two tables can disagree - the probe says "possible" and resolveTarget
// finds nothing, or a catalog row references a toolchain nobody probes.
func TestCatalogCoversProbeTargets(t *testing.T) {
	probed := map[string]bool{}
	for _, row := range SupportedTargets(ProbeHost()) {
		probed[row.GOOS+"/"+row.GOARCH] = true
	}

	inCatalog := map[string]bool{}
	for _, e := range catalog(Options{}) {
		if e.hostOS == runtime.GOOS {
			inCatalog[e.goos+"/"+e.goarch] = true
		}
	}

	for target := range probed {
		if !inCatalog[target] {
			t.Errorf("probe lists %s but the catalog has no row for it on %s", target, runtime.GOOS)
		}
	}
	for target := range inCatalog {
		if !probed[target] {
			t.Errorf("catalog has a row for %s but the probe does not list that target", target)
		}
	}
}

// TestCatalogToolchainsAreProbed: a row whose toolchain the probe does not know would be permanently
// unusable, and nothing else would say so.
func TestCatalogToolchainsAreProbed(t *testing.T) {
	for _, e := range catalog(Options{}) {
		if e.hostOS != runtime.GOOS {
			continue
		}
		found := false
		for _, name := range toolchainCandidates(runtime.GOOS, e.goos, e.goarch) {
			if name == e.toolchain {
				found = true
			}
		}
		if !found {
			t.Errorf("%s/%s row names toolchain %q which is not a candidate", e.goos, e.goarch, e.toolchain)
		}
		if len(e.args) == 0 {
			t.Errorf("%s/%s row has no cmake arguments", e.goos, e.goarch)
		}
	}
}

// TestResolveTargetNativeWorks: the host's own platform must always be buildable; if this fails the
// machine cannot produce anything at all.
func TestResolveTargetNativeWorks(t *testing.T) {
	tgt, err := resolveTarget(runtime.GOOS, runtime.GOARCH, FormatExe, Options{SourceDir: "."})
	if err != nil {
		t.Fatalf("native target %s/%s did not resolve: %v", runtime.GOOS, runtime.GOARCH, err)
	}
	t.Logf("resolved %s/%s -> toolchain=%q args=%v env=%+v",
		runtime.GOOS, runtime.GOARCH, tgt.toolchain, tgt.configureArgs, EnvironmentFor(tgt.toolchain, generatorOf(tgt.configureArgs)))
	if tgt.toolchain == "" {
		t.Error("resolved target does not record which toolchain it will use")
	}
	if len(tgt.names) == 0 {
		t.Error("resolved target has no artifact name to look for")
	}
}

// TestResolveTargetRefusalNamesCandidates: when nothing is usable the error has to say what was tried,
// otherwise the operator is back to guessing.
func TestResolveTargetRefusalNamesCandidates(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the windows-host -> linux case is what this asserts")
	}
	// zig is not installed in the test environment; if it ever is, this test simply stops applying.
	if toolchainUsable("windows", "linux", "amd64", "zig") {
		t.Skip("zig is installed here, so this refusal cannot be exercised")
	}
	_, err := resolveTarget("linux", "amd64", FormatExe, Options{SourceDir: "."})
	if err == nil {
		t.Fatal("linux/amd64 resolved without zig")
	}
	if !strings.Contains(err.Error(), "zig") {
		t.Errorf("refusal does not name the missing toolchain: %v", err)
	}
	if !strings.Contains(err.Error(), "73-build-env-guidance") {
		t.Errorf("refusal does not point at the guidance doc: %v", err)
	}
}

// TestSharedFormatExtensions: a shared build must not claim a .exe, and vice versa.
func TestSharedFormatExtensions(t *testing.T) {
	cases := []struct{ goos, format, want string }{
		{"windows", ".exe", ".exe"},
		{"windows", ".dll", ".dll"},
		{"linux", ".so", ".so"},
	}
	for _, c := range cases {
		e := targetEntry{goos: c.goos, ext: ".exe"}
		format := FormatExe
		if c.format == ".dll" || c.format == ".so" {
			format = FormatShared
		}
		if got := e.artifactExt(format); got != c.want {
			t.Errorf("%s %s: got %q want %q", c.goos, format, got, c.want)
		}
	}
}

// TestExtensionOverrideWins: operator-specified extensions must still override the catalog's default.
func TestExtensionOverrideWins(t *testing.T) {
	tgt := target{ext: ".exe"}
	cfg := &clientpb.ImplantConfig{Extension: ".bin"}
	if got := tgt.extension(cfg); got != ".bin" {
		t.Fatalf("extension override ignored: got %q", got)
	}
	if got := tgt.extension(&clientpb.ImplantConfig{}); got != ".exe" {
		t.Fatalf("default extension lost: got %q", got)
	}
}

// TestPlanMatchesResolution is the trust anchor for --dry-run: the plan must name the same toolchain and the
// same generator the real build would use, and it must not touch the disk. A dry run that describes a
// different build is worse than no dry run at all.
func TestPlanMatchesResolution(t *testing.T) {
	opts := Options{SourceDir: "."}
	tgt, err := resolveTarget(runtime.GOOS, runtime.GOARCH, FormatExe, opts)
	if err != nil {
		t.Fatalf("resolveTarget: %v", err)
	}

	before := countDirs(t, "build")
	text, err := Plan(runtime.GOOS, runtime.GOARCH, "exe", opts)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	after := countDirs(t, "build")

	if !strings.Contains(text, tgt.toolchain) {
		t.Errorf("plan does not name the resolved toolchain %q:\n%s", tgt.toolchain, text)
	}
	// The path must be real: an empty one prints as "msvc ()" and tells the operator nothing.
	if p, _, ok := DiscoveredTool(tgt.toolchain); ok && p != "" {
		if !strings.Contains(text, p) {
			t.Errorf("plan does not show where %s lives (%q):\n%s", tgt.toolchain, p, text)
		}
	}
	gen := generatorOf(tgt.configureArgs)
	if gen != "" && !strings.Contains(text, gen) {
		t.Errorf("plan does not name the generator %q:\n%s", gen, text)
	}
	if after != before {
		t.Errorf("dry run created %d entries under build/ (before %d)", after, before)
	}
	t.Logf("plan:\n%s", text)
}

func countDirs(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	return len(entries)
}

// TestRemediationTextTellsTheOperatorWhatToDoNext: guidance is only guidance if it ends with a command that
// proves the fix worked.
func TestRemediationTextTellsTheOperatorWhatToDoNext(t *testing.T) {
	text := RemediationText()
	for _, want := range []string{"environment:", "generate-cpp --doctor", "verify with"} {
		if !strings.Contains(text, want) {
			t.Errorf("remediation text missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "unavailable") && !strings.Contains(text, "--tool-path") {
		t.Errorf("text lists gaps but never mentions --tool-path:\n%s", text)
	}
	t.Logf("remediation:\n%s", text)
}

// TestDefaultToolchainFromEnv: SLIVER_CPP_DEFAULT_TOOLCHAIN is the "remember my choice" path, and the report
// has to say the choice came from the environment rather than from a flag.
func TestDefaultToolchainFromEnv(t *testing.T) {
	opts := Options{SourceDir: "."}
	candidates := toolchainCandidates(runtime.GOOS, runtime.GOOS, runtime.GOARCH)
	if len(candidates) == 0 {
		t.Skip("no candidate toolchain on this host")
	}
	want := candidates[0]
	t.Setenv("SLIVER_CPP_DEFAULT_TOOLCHAIN", want)

	resolved := opts.withDefaults()
	if resolved.Toolchain != want {
		t.Fatalf("env default not applied: got %q want %q", resolved.Toolchain, want)
	}
	if got := selectionOf(resolved); got != "env" {
		t.Fatalf("selection source %q, want \"env\"", got)
	}

	// A toolchain named by the caller must beat the environment.
	forced := Options{SourceDir: ".", Toolchain: want}
	if got := selectionOf(forced.withDefaults()); got != "flag" {
		t.Fatalf("explicit toolchain reported as %q", got)
	}
}

// TestDoctorJSONIsParseable: the JSON mode is for scripts, so it has to parse and carry the documented keys.
func TestDoctorJSONIsParseable(t *testing.T) {
	raw, err := DoctorJSON()
	if err != nil {
		t.Fatalf("DoctorJSON: %v", err)
	}
	var doc map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("DoctorJSON produced invalid JSON: %v\n%s", err, raw)
	}
	for _, key := range []string{"version", "host", "arch", "checks", "targets"} {
		if _, ok := doc[key]; !ok {
			t.Errorf("JSON missing key %q", key)
		}
	}
	rawTargets := TargetsJSON()
	if err := json.Unmarshal([]byte(rawTargets), &doc); err != nil {
		t.Fatalf("TargetsJSON produced invalid JSON: %v", err)
	}
	t.Logf("doctor json keys: %d", len(doc))
}
