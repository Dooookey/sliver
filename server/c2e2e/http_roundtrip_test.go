// Package c2e2e holds end-to-end tests that need both the C2 listener and the full RPC surface.
//
// It is a separate package because of an import cycle: server/transport builds the in-process gRPC server through
// server/rpc, and server/rpc imports server/c2 - so a test inside package c2 cannot import transport. Everything
// these tests touch is exported, so the cycle only exists for the test's convenience, not for the product.
package c2e2e

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/protobuf/commonpb"
	"github.com/bishopfox/sliver/protobuf/rpcpb"
	"github.com/bishopfox/sliver/protobuf/sliverpb"
	"github.com/bishopfox/sliver/server/assets"
	"github.com/bishopfox/sliver/server/c2"
	"github.com/bishopfox/sliver/server/certs"
	"github.com/bishopfox/sliver/server/configs"
	"github.com/bishopfox/sliver/server/core"
	"github.com/bishopfox/sliver/server/cppbuild"
	"github.com/bishopfox/sliver/server/db"
	"github.com/bishopfox/sliver/server/db/models"
	"github.com/bishopfox/sliver/server/generate"
	"github.com/bishopfox/sliver/server/transport"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1024 * 1024

// rig is a real listener with a real, compiled implant running against it.
type rig struct {
	cmd    *exec.Cmd
	c2URL  string
	exitCh chan error
}

// newRig reserves a port, generates an implant through the RPC's own code path, serves the real handler chain on
// that port and starts the artifact.
func newRig(t *testing.T, useTLS bool) *rig {
	t.Helper()
	if os.Getenv("SLIVER_CPP_HTTP_E2E") == "" {
		t.Skip("set SLIVER_CPP_HTTP_E2E=1 to run the C implant end-to-end test (it compiles an implant)")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skipf("unsupported host %s", runtime.GOOS)
	}
	certs.SetupCAs()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port

	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	c2URL := fmt.Sprintf("%s://127.0.0.1:%d", scheme, port)

	// ImplantBuildSave refuses an artifact outside the app root, so the directory has to live inside it.
	t.Setenv("SLIVER_SLIVERS_DIR", filepath.Join(assets.GetRootAppDir(), "slivers"))

	profileName := fmt.Sprintf("e2e-http-%d", port)
	httpC2Config := configs.GenerateDefaultHTTPC2Config()
	httpC2Config.Name = profileName
	if err := db.SaveHTTPC2Config(httpC2Config); err != nil {
		t.Fatalf("save http c2 config: %v", err)
	}
	t.Cleanup(func() { db.Session().Where("name = ?", profileName).Delete(&models.HttpC2Config{}) })

	implantConfig := &clientpb.ImplantConfig{
		GOOS:             runtime.GOOS,
		GOARCH:           runtime.GOARCH,
		C2:               []*clientpb.ImplantC2{{URL: c2URL}},
		IncludeHTTP:      true,
		HTTPC2ConfigName: profileName,
		Format:           clientpb.OutputFormat_EXECUTABLE,
		// A console binary with logging on: a GUI-subsystem implant hides exactly the output a failing run needs.
		Debug: true,
	}
	t.Cleanup(func() { db.Session().Delete(&models.ImplantConfig{}) })

	artifact, err := generate.GenerateCppImplant(profileName, implantConfig, cppbuild.Options{})
	if err != nil {
		t.Fatalf("generate implant: %v", err)
	}
	t.Logf("artifact: %s (%d bytes, %s)", artifact.Artifact.Path, artifact.Artifact.Size, artifact.Artifact.Toolchain)
	t.Cleanup(func() { _ = os.Remove(artifact.Artifact.Path) })

	server, err := c2.StartHTTPListener(&clientpb.HTTPListenerReq{Host: "127.0.0.1", Port: uint32(port)})
	if err != nil {
		t.Fatalf("start http listener: %v", err)
	}
	t.Cleanup(func() {
		if server.Cleanup != nil {
			server.Cleanup()
		}
	})
	if useTLS {
		if server.HTTPServer.TLSConfig == nil {
			t.Fatal("listener has no TLS config")
		}
		listener = tls.NewListener(listener, server.HTTPServer.TLSConfig)
	}
	go func() { _ = server.HTTPServer.Serve(listener) }()

	cmd := exec.Command(artifact.Artifact.Path)
	cmd.Dir = filepath.Dir(artifact.Artifact.Path)
	r := &rig{cmd: cmd, c2URL: c2URL, exitCh: make(chan error, 1)}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start implant: %v", err)
	}
	go func() { r.exitCh <- cmd.Wait() }()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		for _, session := range core.Sessions.All() {
			core.Sessions.Remove(session.ID)
		}
	})
	return r
}

// waitForSession waits until the implant's registration envelope has been processed. That, not the transport-level
// session, is what makes the implant addressable by RPC.
func (r *rig) waitForSession(t *testing.T, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		sessions := core.Sessions.All()
		if len(sessions) > 0 {
			return sessions[0].ID
		}
		select {
		case err := <-r.exitCh:
			t.Fatalf("implant exited before registering a session (%v) against %s", err, r.c2URL)
		case <-time.After(250 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("no session registered after %s against %s", timeout, r.c2URL)
		}
	}
}

func TestHTTPC2PingRoundTripPlaintext(t *testing.T) {
	r := newRig(t, false)
	sessionID := r.waitForSession(t, 90*time.Second)
	pingOverSession(t, sessionID, 0x1313)
}

func TestHTTPC2PingRoundTripTLS(t *testing.T) {
	r := newRig(t, true)
	sessionID := r.waitForSession(t, 90*time.Second)
	pingOverSession(t, sessionID, 0x1414)
}

// pingOverSession drives one real RPC: the request leaves on the implant's HTTP poll, the implant answers, and the
// answer arrives on a POST. This is what separates "the socket opened" from "the transport carries commands".
func pingOverSession(t *testing.T, sessionID string, nonce int32) {
	t.Helper()

	grpcServer, grpcListener, err := transport.LocalListener()
	if err != nil {
		t.Fatalf("start local grpc listener: %v", err)
	}
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = grpcListener.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	rpcConn, err := dialBufConn(ctx, grpcListener)
	if err != nil {
		t.Fatalf("dial grpc/bufconn: %v", err)
	}
	t.Cleanup(func() { _ = rpcConn.Close() })
	client := rpcpb.NewSliverRPCClient(rpcConn)

	pingResp, err := client.Ping(ctx, &sliverpb.Ping{
		Nonce: nonce,
		Request: &commonpb.Request{
			SessionID: sessionID,
			Timeout:   int64(30 * time.Second),
		},
	})
	if err != nil {
		t.Fatalf("rpc ping over the http session: %v", err)
	}
	if pingResp.Nonce != nonce {
		t.Fatalf("ping nonce mismatch: got %d want %d", pingResp.Nonce, nonce)
	}
	t.Logf("ping round trip ok over session %s", sessionID)
}

func dialBufConn(ctx context.Context, ln *bufconn.Listener) (*grpc.ClientConn, error) {
	dialer := func(context.Context, string) (net.Conn, error) { return ln.Dial() }
	return grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(dialer),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
}
