// Package wasmabi pins the extension ABI with a cross-runtime check.
//
// Sliver's Go implant runs extensions on wazero (implant/sliver/extension/wasm.go); the C
// implant runs the same modules on wasm3 with the shim in implant-cpp/src/ext/ext_run.c.
// Those two are only compatible if the same module produces the same bytes and the same exit
// code on both. This test is the reference half: it executes the fixture that the C side
// asserts on (implant-cpp/tests/unit/test_ext.c) through wazero, so a mismatch shows up as a
// failing test on one side or the other instead of as "extensions behave oddly in the field".
//
// What it does NOT prove: that the Go implant's template path (implant/sliver/extension) is
// byte-identical - those files are templates and only exist after `generate` renders them.
// wazero is the runtime underneath that path, so this is the closest verifiable reference.
package wasmabi

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

const fixture = "../implant-cpp/tests/fixtures/wasi-hello.wasm"

func TestWasiHelloMatchesTheCShim(t *testing.T) {
	wasmBytes, err := os.ReadFile(filepath.Clean(fixture))
	if err != nil {
		t.Fatalf("read %s: %v", fixture, err)
	}

	ctx := context.Background()
	runtime := wazero.NewRuntime(ctx)
	defer func() { _ = runtime.Close(ctx) }()
	wasi_snapshot_preview1.MustInstantiate(ctx, runtime)

	var stdout bytes.Buffer
	cfg := wazero.NewModuleConfig().
		WithArgs("wasi", "hello"). // the reference prepends "wasi"; see wasm.go:74
		WithStdout(&stdout).
		WithStderr(&stdout)

	_, err = runtime.InstantiateWithConfig(ctx, wasmBytes, cfg)
	exitCode := 0
	if err != nil {
		var exitErr *sys.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("instantiate: %v", err)
		}
		exitCode = int(exitErr.ExitCode())
	}

	// These are the same two assertions the C test makes (test_ext.c): identical bytes and an
	// identical exit code, so a drift in either runtime's shim breaks the build.
	if got, want := stdout.String(), "hello\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want 0", exitCode)
	}
	t.Logf("wazero reference: %q, exit %d (matches implant-cpp/tests/unit/test_ext.c)",
		stdout.String(), exitCode)
}
