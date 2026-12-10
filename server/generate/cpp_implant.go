package generate

import (
	"fmt"
	"time"

	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/server/cppbuild"
	"github.com/bishopfox/sliver/server/db"
)

// CppBuildResult is what a C/C++ implant build produces: the artifact on disk, plus the build and config records
// that were written to the database for it.
type CppBuildResult struct {
	Artifact cppbuild.Artifact
	Build    *clientpb.ImplantBuild
	Config   *clientpb.ImplantConfig
}

// GenerateCppImplant builds a C/C++ implant and registers it, which is everything the generate-cpp RPC does below
// request handling.
//
// It exists as a function because the registration is not optional: the server only recognises an implant that has
// a matching ImplantBuild row - HTTP and DNS sessions look the peer up by public key digest - so any path that
// builds a C implant and skips ImplantBuildSave produces an artifact that can never connect. A test that wants to
// verify the whole chain therefore has to call the same code the RPC calls, not a near copy of it.
func GenerateCppImplant(name string, config *clientpb.ImplantConfig, buildOpts cppbuild.Options) (CppBuildResult, error) {
	result := CppBuildResult{Config: config}

	// The implant validates its own configuration at startup and rejects a zero reconnect interval, a zero
	// max-connection-error count or an empty export list with exit code 2 and, on a GUI-subsystem build, no
	// message at all. Those values are not the caller's business, so they are filled here rather than left for
	// every caller - including tests - to remember. The numbers match the generate-cpp CLI defaults.
	if config.ReconnectInterval <= 0 {
		config.ReconnectInterval = 60 * int64(time.Second)
	}
	if config.PollTimeout <= 0 {
		config.PollTimeout = 360 * int64(time.Second)
	}
	if config.MaxConnectionErrors <= 0 {
		config.MaxConnectionErrors = 1000
	}
	if len(config.Exports) == 0 {
		config.Exports = []string{"StartW"}
	}

	build, err := GenerateConfig(name, config)
	if err != nil {
		return result, fmt.Errorf("generate config: %w", err)
	}
	result.Build = build

	// The HTTP C2 profile is needed for the encoder and cookie names even when the implant uses another
	// transport; a missing profile is a configuration error worth reporting here rather than at connect time.
	httpC2Config, err := db.LoadHTTPC2ConfigByName(config.HTTPC2ConfigName)
	if err != nil {
		return result, fmt.Errorf("load http c2 config %q: %w", config.HTTPC2ConfigName, err)
	}

	switch config.Format {
	case clientpb.OutputFormat_SERVICE, clientpb.OutputFormat_EXECUTABLE:
		result.Artifact, err = cppbuild.CompileExecutableWithOptions(buildOpts, name, build, config,
			httpC2Config.ImplantConfig)
	case clientpb.OutputFormat_SHARED_LIB:
		result.Artifact, err = cppbuild.CompileSharedLibraryWithOptions(buildOpts, name, build, config,
			httpC2Config.ImplantConfig)
	case clientpb.OutputFormat_SHELLCODE:
		return result, fmt.Errorf("shellcode format is not wired for C implants; use exe or shared")
	case clientpb.OutputFormat_GO_ARCHIVE:
		return result, fmt.Errorf("C/C++ implants have no c-archive format; use SHARED_LIB")
	default:
		return result, fmt.Errorf("invalid output format: %s", config.Format)
	}
	if err != nil {
		return result, err
	}

	// Before returning: an implant the server cannot look up is an implant that cannot connect.
	if err := ImplantBuildSave(build, config, result.Artifact.Path); err != nil {
		return result, fmt.Errorf("save implant build: %w", err)
	}
	return result, nil
}
