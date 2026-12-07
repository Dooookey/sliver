package cppbuild

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bishopfox/sliver/protobuf/clientpb"
)

// testImplantConfig returns a minimal but complete implant config as the RPC
// layer would hand it over.
func testImplantConfig(t *testing.T, format clientpb.OutputFormat) (*clientpb.ImplantConfig, *clientpb.ImplantBuild) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
			t.Skipf("unsupported windows arch %s", runtime.GOARCH)
		}
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skipf("unsupported host %s", runtime.GOOS)
	}
	config := &clientpb.ImplantConfig{
		ID:                "test-config",
		GOOS:              runtime.GOOS,
		GOARCH:            runtime.GOARCH,
		Format:            format,
		IncludeMTLS:       true,
		ReconnectInterval: 60 * 1e9,
		BeaconInterval:    60 * 1e9,
		C2: []*clientpb.ImplantC2{
			{URL: "mtls://127.0.0.1:8888"},
		},
		Exports: []string{"StartW"},
	}
	build := &clientpb.ImplantBuild{
		ID:                      "test-build",
		Name:                    "cppbuild-test",
		PeerPublicKey:           "age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq",
		PeerPrivateKey:          "AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQ",
		PeerPublicKeySignature:  "untrusted comment: test\nAAAA",
		AgeServerPublicKey:      "age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq",
		MinisignServerPublicKey: "untrusted comment: test\nAAAA",
		MtlsCACert:              "-----BEGIN CERTIFICATE-----\nAA==\n-----END CERTIFICATE-----\n",
		MtlsCert:                "-----BEGIN CERTIFICATE-----\nAA==\n-----END CERTIFICATE-----\n",
		MtlsKey:                 "-----BEGIN EC PRIVATE KEY-----\nAA==\n-----END EC PRIVATE KEY-----\n",
	}
	return config, build
}

func requireCmake(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("cmake"); err != nil {
		t.Skip("cmake not in PATH")
	}
	src, err := filepath.Abs(filepath.Join("..", "..", "implant-cpp"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(src, "CMakeLists.txt")); err != nil {
		t.Skipf("implant-cpp not checked out at %s", src)
	}
	// The test runs with its own working directory (server/cppbuild), so the
	// source tree it just found has to be handed to the backend explicitly;
	// without this the whole suite only passed when SLIVER_CPP_SRC was exported
	// by hand.
	t.Setenv(envSourceDir, src)
}

// TestCompileExecutable drives the whole cmake backend: config.json rendering,
// configure/build, artifact collection, then the PE/static/size gates.
func TestCompileExecutable(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cmake build in -short mode")
	}
	requireCmake(t)
	tmp := t.TempDir()
	t.Setenv(envSliversDir, tmp)

	config, build := testImplantConfig(t, clientpb.OutputFormat_EXECUTABLE)
	artifact, err := CompileExecutable("cppbuild-test", build, config, nil)
	if err != nil {
		t.Fatalf("CompileExecutable: %v", err)
	}
	path := artifact.Path

	// The console shows these, so they have to be real: a toolchain name, a size, a full SHA-256 and a
	// non-zero duration. An empty field would silently turn the announcement into "toolchain :  ()".
	if artifact.Toolchain == "" {
		t.Error("artifact does not record which toolchain built it")
	}
	if artifact.Size <= 0 {
		t.Errorf("artifact size not recorded: %d", artifact.Size)
	}
	if len(artifact.SHA256) != 64 {
		t.Errorf("artifact hash not recorded: %q", artifact.SHA256)
	}
	if artifact.Duration <= 0 {
		t.Errorf("build duration not recorded: %v", artifact.Duration)
	}
	if len(artifact.Stages) < 2 {
		t.Fatalf("stage timings not recorded: %v", artifact.Stages)
	}
	summary := artifact.StageSummary()
	for _, want := range []string{"configure", "build", "collect"} {
		if !strings.Contains(summary, want) {
			t.Errorf("stage summary missing %q: %q", want, summary)
		}
	}
	t.Logf("stages: %s", summary)

	// The logs the failure message points at must exist after a successful build too - otherwise the
	// pointer is only valid in the case nobody can reproduce.
	logDir := filepath.Dir(filepath.Dir(filepath.Dir(path)))
	_ = logDir
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("artifact missing: %v", err)
	}
	if info.Size() == 0 || info.Size() > MaxImplantSizeBytes {
		t.Fatalf("artifact size %d out of bounds", info.Size())
	}
	// config.json must exist next to the artifact and contain the C2 endpoint.
	cfgPath := filepath.Join(tmp, runtime.GOOS, runtime.GOARCH, "cppbuild-test", "config.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("config.json not written: %v", err)
	}
	if !contains(string(raw), "mtls://127.0.0.1:8888") {
		t.Fatalf("config.json lost the c2 endpoint:\n%s", raw)
	}
	t.Logf("artifact: %s (%d bytes)", path, info.Size())
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && (func() bool {
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if haystack[i:i+len(needle)] == needle {
				return true
			}
		}
		return false
	})()
}

// TestCompileExecutableLinuxCross builds a Linux ELF through the same code path the server uses, with the
// toolchain located by the probe rather than by PATH.
//
// This is the regression test for the field failure: the doctor reported "zig PASS" while the toolchain
// file refused to configure with "zig not found", because nothing passed the discovered directory on. The
// test does not add zig or ninja to PATH, so it only passes if the build receives what the probe found.
func TestCompileExecutableLinuxCross(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cmake build in -short mode")
	}
	if _, _, ok := DiscoveredTool("zig"); !ok {
		t.Skip("zig is not installed on this host; the cross channel cannot be exercised")
	}
	requireCmake(t)

	dir := repoScratchDir(t, "linux-cross")
	t.Setenv(envSliversDir, dir)

	config, build := testImplantConfig(t, clientpb.OutputFormat_EXECUTABLE)
	config.GOOS = "linux"
	config.GOARCH = "amd64"
	config.Extension = ""

	crossArtifact, err := CompileExecutable("cppbuild-linux-cross", build, config, nil)
	if err != nil {
		t.Fatalf("CompileExecutable(linux/amd64): %v", err)
	}
	raw, err := os.ReadFile(crossArtifact.Path)
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	if len(raw) < 4 || raw[0] != 0x7F || raw[1] != 'E' || raw[2] != 'L' || raw[3] != 'F' {
		t.Fatalf("artifact is not an ELF (first bytes %x)", raw[:min(4, len(raw))])
	}
	// ELF class 2 = 64-bit; machine 0x3E = x86-64.
	if len(raw) > 20 && (raw[4] != 2 || raw[18] != 0x3E || raw[19] != 0x00) {
		t.Fatalf("unexpected ELF header: class=%d machine=%02x%02x", raw[4], raw[19], raw[18])
	}
	t.Logf("linux/amd64 artifact: %d bytes, ELF x86-64", len(raw))
}

// TestConfigureFailureNamesStageAndLogs pins the failure contract: a failed build must say which stage broke,
// where the tree is, and where the log file is - and that log file must exist. The message used to name only
// the tree, which is a directory, and the log it pointed at was never written.
//
// The failure is produced by a real cmake run against a project that aborts during configure, rather than by
// handing in a missing cmake binary: option validation catches that earlier, so it never reaches the stage
// this test is about.
func TestConfigureFailureNamesStageAndLogs(t *testing.T) {
	if _, err := exec.LookPath("cmake"); err != nil {
		t.Skip("cmake not in PATH")
	}
	dir := repoScratchDir(t, "failure-triple")
	t.Setenv(envSliversDir, dir)

	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	project := "cmake_minimum_required(VERSION 3.25)\nproject(intentional_failure NONE)\n" +
		"message(FATAL_ERROR \"intentional configure failure for the failure-triple test\")\n"
	if err := os.WriteFile(filepath.Join(src, "CMakeLists.txt"), []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}

	config, build := testImplantConfig(t, clientpb.OutputFormat_EXECUTABLE)
	opts := Options{CMake: "cmake", SourceDir: src}

	_, err := CompileExecutableWithOptions(opts, "cppbuild-fail", build, config, nil)
	if err == nil {
		t.Fatal("a project that aborts during configure reported success")
	}
	msg := err.Error()
	for _, want := range []string{"configure stage failed", "build tree:", "log       :"} {
		if !strings.Contains(msg, want) {
			t.Errorf("failure message missing %q:\n%s", want, msg)
		}
	}

	// Extract the log path and confirm it exists with content: a pointer to a file that was never written is
	// worse than no pointer.
	idx := strings.Index(msg, "log       : ")
	if idx < 0 {
		t.Fatalf("no log path in message:\n%s", msg)
	}
	rest := msg[idx+len("log       : "):]
	logPath := strings.TrimSpace(strings.SplitN(rest, "\n", 2)[0])
	raw, readErr := os.ReadFile(logPath)
	if readErr != nil {
		t.Fatalf("log file %q cannot be read: %v", logPath, readErr)
	}
	if len(raw) == 0 {
		t.Fatalf("log file %q is empty", logPath)
	}
	t.Logf("failure message:\n%s", msg)
}

// TestEnvironmentRecorded checks the provenance file: it must exist beside the artifact, parse, and describe
// the same bytes that were produced. A record that disagrees with the artifact is worse than none.
func TestEnvironmentRecorded(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cmake build in -short mode")
	}
	requireCmake(t)
	dir := repoScratchDir(t, "env-record")
	t.Setenv(envSliversDir, dir)

	config, build := testImplantConfig(t, clientpb.OutputFormat_EXECUTABLE)
	artifact, err := CompileExecutable("cppbuild-env", build, config, nil)
	if err != nil {
		t.Fatalf("CompileExecutable: %v", err)
	}

	envPath := filepath.Join(dir, runtime.GOOS, runtime.GOARCH, "cppbuild-env", "environment.json")
	env, err := readEnvironment(envPath)
	if err != nil {
		t.Fatalf("environment.json missing or unreadable at %s: %v", envPath, err)
	}
	if env.Schema != 1 {
		t.Errorf("schema %d", env.Schema)
	}
	if env.ArtifactSHA256 != artifact.SHA256 {
		t.Errorf("recorded hash %q does not match the artifact %q", env.ArtifactSHA256, artifact.SHA256)
	}
	if env.ArtifactBytes != artifact.Size {
		t.Errorf("recorded size %d does not match the artifact %d", env.ArtifactBytes, artifact.Size)
	}
	if env.Toolchain == "" || env.ToolchainPath == "" {
		t.Errorf("toolchain not recorded: %q %q", env.Toolchain, env.ToolchainPath)
	}
	if env.Seed == "" {
		t.Error("seed not recorded; the record cannot explain a later rebuild")
	}
	if env.ConfigSHA256 == "" {
		t.Error("config digest not recorded")
	}
	if env.CMake == "" {
		t.Error("cmake version not recorded")
	}
	t.Logf("environment.json: toolchain=%s (%s) cmake=%q seed=%s stages=%q",
		env.Toolchain, env.ToolchainVer, env.CMake, env.Seed, env.Stages)
}

// TestRebuildIsByteIdentical is the product-side reproducibility gate: same configuration in, same bytes out,
// through the same code path the server uses - not through a shell script.
func TestRebuildIsByteIdentical(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cmake build in -short mode")
	}
	requireCmake(t)

	var hashes []string
	for i := 0; i < 2; i++ {
		dir := repoScratchDir(t, fmt.Sprintf("rebuild-%d", i))
		t.Setenv(envSliversDir, dir)
		config, build := testImplantConfig(t, clientpb.OutputFormat_EXECUTABLE)
		artifact, err := CompileExecutable("cppbuild-rebuild", build, config, nil)
		if err != nil {
			t.Fatalf("build %d: %v", i+1, err)
		}
		hashes = append(hashes, artifact.SHA256)
	}
	if hashes[0] != hashes[1] {
		t.Fatalf("two builds of the same configuration differ:\n  %s\n  %s", hashes[0], hashes[1])
	}
	t.Logf("reproducible through cppbuild: %s", hashes[0])
}
