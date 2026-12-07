package cppbuild

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bishopfox/sliver/protobuf/clientpb"
)

// TestDebugLinuxArtifactRuns is the diagnostic for the field report: a Debug linux/amd64 artifact crashed
// with SIGILL. It builds through the same path the server uses (config injected), then leaves the artifact
// where a human can run it; it deliberately does not execute it, because the test host may have no WSL.
func TestDebugLinuxArtifactRuns(t *testing.T) {
	if os.Getenv("SLIVER_CPP_DEBUG_LINUX_DIAG") != "1" {
		t.Skip("set SLIVER_CPP_DEBUG_LINUX_DIAG=1 to build the diagnostic artifact")
	}
	requireCmake(t)
	if _, _, ok := DiscoveredTool("zig"); !ok {
		t.Skip("zig not available")
	}

	dir := repoScratchDir(t, "debug-linux")
	t.Setenv(envSliversDir, dir)

	config, build := testImplantConfig(t, clientpb.OutputFormat_EXECUTABLE)
	config.GOOS = "linux"
	config.GOARCH = "amd64"
	config.Extension = ""
	// Deliberately NOT setting config.Debug: this exercises the rule that a Debug build type enables the runtime log by itself.
	config.Debug = false
	// Match the field report as closely as possible: an mTLS peer address that nothing is listening on. The
	// crash happened after configuration validation, on the way to the first connection, so a config that
	// fails validation early (the helper's default leaves max_connection_errors at zero) would never reach it.
	config.C2 = []*clientpb.ImplantC2{{URL: "mtls://172.30.224.1:8888"}}
	config.MaxConnectionErrors = 1000

	artifact, err := CompileExecutableWithOptions(Options{BuildType: "Debug"}, "diag-debug-linux", build, config, nil)
	if err != nil {
		t.Fatalf("debug build failed: %v", err)
	}
	t.Logf("artifact: %s (%d bytes, sha %s)", artifact.Path, artifact.Size, artifact.SHA256[:16])
	t.Logf("stages: %s", artifact.StageSummary())
	t.Logf("run it with: wsl -- %s", artifact.Path)

	// Keep the tree so the artifact survives the test run (t.Cleanup would remove the scratch dir).
	keep := filepath.Join(os.TempDir(), "sliver-debug-linux-diag")
	_ = os.MkdirAll(keep, 0o700)
	dst := filepath.Join(keep, "implant-debug")
	raw, err := os.ReadFile(artifact.Path)
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	if err := os.WriteFile(dst, raw, 0o700); err != nil {
		t.Fatalf("copy artifact: %v", err)
	}
	t.Logf("copied to: %s", dst)
}
