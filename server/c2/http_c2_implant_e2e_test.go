package c2

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/server/configs"
	"github.com/bishopfox/sliver/server/cppbuild"
	"github.com/bishopfox/sliver/server/db"
	"github.com/bishopfox/sliver/server/db/models"
	"github.com/bishopfox/sliver/server/generate"
)

// TestHTTPC2ImplantConnectsToRealListener is stage B of the plan in docs/refactor/99: the compiled artifact, not a
// hand-written client, against a listener that is actually listening on a socket.
//
// The implant is produced by generate.GenerateCppImplant - the same function the generate-cpp RPC calls - and not by
// cppbuild directly, because the difference matters: the RPC path also writes the ImplantBuild row, and without it
// the server cannot look the peer up by public key digest and every session start is a 404. A test that built the
// artifact any other way would prove nothing about the operator's path.
//
// Gated behind SLIVER_CPP_HTTP_E2E=1: it compiles a real implant (tens of seconds) and needs a toolchain, so it does
// not belong in the unit test sweep. `go test -tags "go_sqlite,server" ./server/c2 -run HTTPC2Implant` with the
// variable set is how CI runs it.
func TestHTTPC2ImplantConnectsToRealListener(t *testing.T) {
	if os.Getenv("SLIVER_CPP_HTTP_E2E") == "" {
		t.Skip("set SLIVER_CPP_HTTP_E2E=1 to run the C implant end-to-end test (it compiles an implant)")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skipf("unsupported host %s", runtime.GOOS)
	}

	// --- a real port, known before the build because the implant bakes it in ----------------------
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	c2URL := fmt.Sprintf("http://127.0.0.1:%d", port)

	// --- configuration the operator would have: an HTTP C2 profile and an implant config ----------
	profileName := fmt.Sprintf("e2e-implant-%d", port)
	httpC2Config := configs.GenerateDefaultHTTPC2Config()
	httpC2Config.Name = profileName
	if err := db.SaveHTTPC2Config(httpC2Config); err != nil {
		t.Fatalf("save http c2 config: %v", err)
	}
	t.Cleanup(func() { db.Session().Where("name = ?", profileName).Delete(&models.HttpC2Config{}) })

	implantConfig := &clientpb.ImplantConfig{
		ID:               fmt.Sprintf("e2e-implant-%d", port),
		GOOS:             runtime.GOOS,
		GOARCH:           runtime.GOARCH,
		C2:               []*clientpb.ImplantC2{{URL: c2URL}},
		IncludeHTTP:      true,
		HTTPC2ConfigName: profileName,
		Format:           clientpb.OutputFormat_EXECUTABLE,
	}
	t.Cleanup(func() { db.Session().Delete(&models.ImplantConfig{}) })

	// --- build and register through the RPC's own code path --------------------------------------
	artifact, err := generate.GenerateCppImplant(fmt.Sprintf("e2e-implant-%d", port), implantConfig, cppbuild.Options{})
	if err != nil {
		t.Fatalf("generate implant: %v", err)
	}
	t.Logf("artifact: %s (%d bytes, %s)", artifact.Artifact.Path, artifact.Artifact.Size, artifact.Artifact.Toolchain)
	t.Cleanup(func() {
		// The artifact lives outside the test temp dir (it is what the operator would receive).
		if artifact.Artifact.Path != "" {
			_ = os.Remove(artifact.Artifact.Path)
		}
	})
	if _, err := os.Stat(artifact.Artifact.Path); err != nil {
		t.Fatalf("artifact missing: %v", err)
	}

	// --- listener in front of the real handlers ---------------------------------------------------
	server, err := StartHTTPListener(&clientpb.HTTPListenerReq{
		Host: "127.0.0.1",
		Port: uint32(port),
	})
	if err != nil {
		t.Fatalf("start http listener: %v", err)
	}
	t.Cleanup(func() {
		if server.Cleanup != nil {
			server.Cleanup()
		}
	})
	go func() { _ = server.HTTPServer.Serve(listener) }()

	// --- run the implant and wait for it to register a session -----------------------------------
	cmd := exec.Command(artifact.Artifact.Path)
	cmd.Dir = filepath.Dir(artifact.Artifact.Path)
	var output []byte
	outputCh := make(chan []byte, 1)
	go func() {
		out, _ := cmd.CombinedOutput()
		outputCh <- out
	}()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	deadline := time.Now().Add(60 * time.Second)
	for {
		server.HTTPSessions.mutex.RLock()
		count := len(server.HTTPSessions.active)
		server.HTTPSessions.mutex.RUnlock()
		if count > 0 {
			t.Logf("implant registered %d http session(s) against %s", count, c2URL)
			return
		}
		select {
		case out := <-outputCh:
			output = out
			t.Fatalf("implant exited before establishing a session; output:\n%s", string(output))
		case <-time.After(500 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			select {
			case out := <-outputCh:
				output = out
			default:
			}
			t.Fatalf("no session after 60s against %s; implant output so far:\n%s", c2URL, string(output))
		}
	}
}

// silence the unused-import checker when the test body is skipped by build order
var _ = sync.RWMutex{}
