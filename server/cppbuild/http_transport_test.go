package cppbuild

import (
	"runtime"
	"testing"

	"github.com/bishopfox/sliver/protobuf/clientpb"
)

// TestHTTPTransportCompiles exists because two rounds of "implicit declaration" errors arrived from the field in
// files this environment never compiled: channel_http.c and http_session.c are only part of the build when the
// config's features.http is true, and every build here defaulted to mtls. A compiler cannot report a defect in a
// translation unit it was never given.
//
// The test says nothing about HTTP being usable at runtime - it is not (the C runtime has no encoder or session
// cipher). It asserts that the transport sources still compile, which is the part that regressed twice.
func TestHTTPTransportCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cmake build in -short mode")
	}
	requireCmake(t)
	t.Setenv(envSliversDir, t.TempDir())

	config, build := testImplantConfig(t, clientpb.OutputFormat_EXECUTABLE)
	config.C2 = []*clientpb.ImplantC2{{URL: "http://127.0.0.1:8888"}}
	config.IncludeMTLS = false
	config.IncludeHTTP = true
	config.GOOS = runtime.GOOS
	config.GOARCH = runtime.GOARCH

	artifact, err := CompileExecutable("http-compile", build, config, nil)
	if err != nil {
		t.Fatalf("the HTTP transport sources do not compile:\n%v", err)
	}
	t.Logf("http transport artifact: %d bytes, stages %s", artifact.Size, artifact.StageSummary())
	if artifact.Size <= 0 {
		t.Fatal("artifact has no size")
	}
}
