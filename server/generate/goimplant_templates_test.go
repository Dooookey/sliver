//go:build sliver_generate

package generate

import "testing"

// TestGoImplantTemplatesRender builds exactly one Go implant (mTLS, windows/amd64, session
// mode). TestSliverExecutableWindows covers dozens of combinations and takes hours; this test
// exists to answer one question cheaply: do the implant templates - including the wasm
// extension support in implant/sliver/extension - render and compile at all?
//
// Together with wasmabi (wazero runs the fixture) and implant-cpp's ext_runner (wasm3 runs the
// same fixture), this closes the template-rendering gap that the C++ work cannot reach.
func TestGoImplantTemplatesRender(t *testing.T) {
	mtlsExe(t, "windows", "amd64", false, false)
}
