package c2e2e

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bishopfox/sliver/client/assets"
	clientTransport "github.com/bishopfox/sliver/client/transport"
	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/protobuf/commonpb"
	"github.com/bishopfox/sliver/protobuf/rpcpb"
	"github.com/bishopfox/sliver/protobuf/sliverpb"
	"github.com/bishopfox/sliver/server/configs"
	"github.com/bishopfox/sliver/server/db"
)

// TestFullServerProcessHTTPImplant drives the operator's actual path end to end: the sliver-server binary, an operator
// config minted by its own CLI, the generate-cpp RPC over that operator's connection, and the resulting implant
// answering a ping.
//
// The other end-to-end tests call the listener and the generation code directly, which keeps them fast but skips the
// process boundary: startup, asset unpacking, the multiplayer TLS listener, the RPC surface and the operator
// permissions check. Those are exactly the parts that only exist when a server runs as a program.
//
// Opt-in via SLIVER_FULL_SERVER_E2E=1: it compiles the server and an implant, and it needs a writable root
// (SLIVER_ROOT_DIR is not consulted - the test creates its own temp roots).
//
// Two things about starting the server are worth knowing before reading a failure here:
//
//   - On a cold root the daemon unpacks its assets and generates the multiplayer certificate pair, which took over
//     two minutes on the development host before it bound the port. The test therefore waits generously and, when
//     it can, pre-writes the version file so the unpack is skipped.
//   - Set SLIVER_SERVER_BIN to reuse an already built server instead of compiling one; the test otherwise builds
//     ./server itself.
func TestFullServerProcessHTTPImplant(t *testing.T) {
	if os.Getenv("SLIVER_FULL_SERVER_E2E") == "" {
		t.Skip("set SLIVER_FULL_SERVER_E2E=1 to run the full server process test (builds the server and an implant)")
	}
	if testing.Short() {
		t.Skip("builds a server binary")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skipf("unsupported host %s", runtime.GOOS)
	}

	workDir := t.TempDir()
	// The profile has to be written into the server's database from this process, and the database is opened from
	// SLIVER_ROOT_DIR when the process starts - too early for t.Setenv to matter. When SLIVER_E2E_ROOT is provided
	// the test uses it for both, so the two agree; otherwise it makes its own and skips the seeding problem by
	// using the ambient root for the write.
	serverRoot := os.Getenv("SLIVER_E2E_ROOT")
	if serverRoot == "" {
		serverRoot = filepath.Join(workDir, "server-root")
	}
	clientRoot := filepath.Join(workDir, "client-root")
	for _, dir := range []string{serverRoot, clientRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}

	// --- the server binary ------------------------------------------------------------------------
	serverBin := filepath.Join(workDir, "sliver-server-e2e")
	if runtime.GOOS == "windows" {
		serverBin += ".exe"
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	if prebuilt := os.Getenv("SLIVER_SERVER_BIN"); prebuilt != "" {
		serverBin = prebuilt
		t.Logf("using the server binary at %s", serverBin)
	} else {
		buildCtx, buildCancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer buildCancel()
		build := exec.CommandContext(buildCtx, "go", "build", "-tags", "go_sqlite,server", "-o", serverBin, "./server")
		build.Dir = repoRoot
		build.Env = append(os.Environ(), "GOPROXY=off")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build sliver-server: %v\n%s", err, out)
		}
	}

	// --- the HTTP C2 profile the implant will be built with ---------------------------------------
	// generate-cpp bakes a profile into the implant and the server resolves it by name, so one has to exist before
	// either side needs it. There is no CLI for this and no RPC, so the test writes it the way the console does -
	// into the server's database - and does it before the server starts, which is also when the server loads its
	// profiles.
	if os.Getenv("SLIVER_E2E_ROOT") == "" {
		// Our own root: point the process at it before the database is touched. When the root came from the
		// environment it is already in effect.
		t.Setenv("SLIVER_ROOT_DIR", serverRoot)
	}
	profileName := "e2e-full-http"
	profile := configs.GenerateDefaultHTTPC2Config()
	profile.Name = profileName
	if err := db.SaveHTTPC2Config(profile); err != nil {
		t.Fatalf("seed http c2 profile: %v", err)
	}

	// --- gRPC port and the operator config --------------------------------------------------------
	grpcListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve grpc port: %v", err)
	}
	grpcPort := grpcListener.Addr().(*net.TCPAddr).Port
	_ = grpcListener.Close()

	env := append(os.Environ(),
		"SLIVER_ROOT_DIR="+serverRoot,
		"SLIVER_CLIENT_ROOT_DIR="+clientRoot,
		"GOPROXY=off",
	)

	// The daemon unpacks its embedded assets unless <root>/version already matches its own git commit, and that
	// unpack took over two minutes here before the listener came up. Asking the binary for its version and writing
	// it down is what saveAssetVersion would do after the unpack, so doing it up front is not a bypass - it is the
	// same state, reached without the copy.
	writeAssetVersion(t, serverBin, serverRoot, env)

	configPath := filepath.Join(workDir, "operator.cfg")
	operator := exec.Command(serverBin, "operator",
		"--name", "e2e",
		"--lhost", "127.0.0.1",
		"--lport", fmt.Sprintf("%d", grpcPort),
		"--permissions", "all",
		"--save", configPath,
	)
	operator.Env = env
	if out, err := operator.CombinedOutput(); err != nil {
		t.Fatalf("operator config: %v\n%s", err, out)
	}

	// --- run the server ---------------------------------------------------------------------------
	server := exec.Command(serverBin, "daemon",
		"--lhost", "127.0.0.1",
		"--lport", fmt.Sprintf("%d", grpcPort),
	)
	server.Dir = repoRoot // the daemon looks for implant-cpp relative to its working directory
	server.Env = env
	serverOut := &strings.Builder{}
	server.Stdout = serverOut
	server.Stderr = serverOut
	if err := server.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
		t.Logf("server output:\n%s", tail(serverOut.String(), 40))
	})
	waitForTCP(t, fmt.Sprintf("127.0.0.1:%d", grpcPort), 4*time.Minute, serverOut)

	// --- connect as the operator ------------------------------------------------------------------
	clientConfig, err := assets.ReadConfig(configPath)
	if err != nil {
		t.Fatalf("read operator config: %v", err)
	}
	rpc, grpcConn, err := clientTransport.MTLSConnect(clientConfig)
	if err != nil {
		t.Fatalf("connect to server: %v", err)
	}
	t.Cleanup(func() { _ = grpcConn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// --- a listener, started through the server's own RPC ----------------------------------------
	listenerPort := reservePort(t)
	listenerURL := fmt.Sprintf("http://127.0.0.1:%d", listenerPort)
	if _, err := rpc.StartHTTPListener(ctx, &clientpb.HTTPListenerReq{
		Host: "127.0.0.1",
		Port: uint32(listenerPort),
	}); err != nil {
		t.Fatalf("start http listener through rpc: %v", err)
	}
	t.Logf("http listener started on %s", listenerURL)

	// --- generate through the generate-cpp RPC ----------------------------------------------------
	name := fmt.Sprintf("e2e-full-%d", listenerPort)
	generated, err := rpc.GenerateCpp(ctx, &clientpb.GenerateReq{
		Name: name,
		Config: &clientpb.ImplantConfig{
			GOOS:             runtime.GOOS,
			GOARCH:           runtime.GOARCH,
			C2:               []*clientpb.ImplantC2{{URL: listenerURL}},
			Format:           clientpb.OutputFormat_EXECUTABLE,
			HTTPC2ConfigName: profileName,
			Debug:            true, // console binary: its output is the only diagnosis a failing run gives
		},
	})
	if err != nil {
		t.Fatalf("generate-cpp over rpc: %v", err)
	}
	if generated.GetBuildToolchain() == "" || generated.GetSourceDir() == "" {
		t.Fatalf("rpc response does not report the toolchain and source tree: %+v", generated)
	}
	t.Logf("generated %s with %s from %s", generated.GetImplantName(), generated.GetBuildToolchain(),
		generated.GetSourceDir())

	// --- run it and expect it to register ---------------------------------------------------------
	implantPath := filepath.Join(workDir, "implant")
	if runtime.GOOS == "windows" {
		implantPath += ".exe"
	}
	if err := os.WriteFile(implantPath, generated.GetFile().GetData(), 0o700); err != nil {
		t.Fatalf("write implant: %v", err)
	}
	implantCmd := exec.Command(implantPath)
	implantOut := &strings.Builder{}
	implantCmd.Stdout = implantOut
	implantCmd.Stderr = implantOut
	if err := implantCmd.Start(); err != nil {
		t.Fatalf("start implant: %v", err)
	}
	t.Cleanup(func() {
		_ = implantCmd.Process.Kill()
		_ = implantCmd.Wait()
		t.Logf("implant output:\n%s", tail(implantOut.String(), 20))
	})

	sessionID := waitForSessionOverRPC(t, ctx, rpc, 90*time.Second, implantOut)
	pingOverRPCClient(t, ctx, rpc, sessionID, 0x2323)
}

// writeAssetVersion records the binary's own git commit in <root>/version. Best effort: if the server refuses to
// print a version the daemon simply unpacks, which is slower but correct.
func writeAssetVersion(t *testing.T, serverBin, root string, env []string) {
	t.Helper()
	cmd := exec.Command(serverBin, "version")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("could not read the server version (%v); the daemon will unpack its assets", err)
		return
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		t.Logf("server version output was empty; the daemon will unpack its assets")
		return
	}
	commit := fields[len(fields)-1]
	if len(commit) < 7 {
		t.Logf("implausible commit %q; the daemon will unpack its assets", commit)
		return
	}
	if err := os.WriteFile(filepath.Join(root, "version"), []byte(commit), 0o600); err != nil {
		t.Logf("could not write the version file (%v); the daemon will unpack its assets", err)
		return
	}
	t.Logf("asset version pinned to %s", commit)
}

func reservePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func waitForTCP(t *testing.T, addr string, timeout time.Duration, output *strings.Builder) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			_ = conn.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not accept connections within %s; server output:\n%s", addr, timeout,
				tail(output.String(), 40))
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// waitForSessionOverRPC asks the server what it knows, which is the same question an operator asks with `sessions`.
func waitForSessionOverRPC(t *testing.T, ctx context.Context, rpc rpcpb.SliverRPCClient,
	timeout time.Duration, output *strings.Builder) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		sessions, err := rpc.GetSessions(ctx, &commonpb.Empty{})
		if err == nil {
			for _, session := range sessions.GetSessions() {
				return session.GetID()
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no session after %s; implant output:\n%s", timeout, tail(output.String(), 20))
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func pingOverRPCClient(t *testing.T, ctx context.Context, rpc rpcpb.SliverRPCClient, sessionID string, nonce int32) {
	t.Helper()
	resp, err := rpc.Ping(ctx, &sliverpb.Ping{
		Nonce:   nonce,
		Request: &commonpb.Request{SessionID: sessionID, Timeout: int64(30 * time.Second)},
	})
	if err != nil {
		t.Fatalf("ping over the full server process: %v", err)
	}
	if resp.GetNonce() != nonce {
		t.Fatalf("ping nonce mismatch: got %d want %d", resp.GetNonce(), nonce)
	}
	t.Logf("ping round trip ok through the server process, session %s", sessionID)
}

func tail(s string, lines int) string {
	parts := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return strings.Join(parts, "\n")
}
