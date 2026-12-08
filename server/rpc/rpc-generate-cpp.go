package rpc

/*
	Sliver Implant Framework
	Copyright (C) 2019  Bishop Fox

	This program is free software: you can redistribute it and/or modify
	it under the terms of the GNU General Public License as published by
	the Free Software Foundation, either version 3 of the License, or
	(at your option) any later version.

	This program is distributed in the hope that it will be useful,
	but WITHOUT ANY WARRANTY; without even the implied warranty of
	MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
	GNU General Public License for more details.

	You should have received a copy of the GNU General Public License
	along with this program.  If not, see <https://www.gnu.org/licenses/>.
*/

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	consts "github.com/bishopfox/sliver/client/constants"
	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/protobuf/commonpb"
	"github.com/bishopfox/sliver/server/codenames"
	"github.com/bishopfox/sliver/server/core"
	"github.com/bishopfox/sliver/server/cppbuild"
	"github.com/bishopfox/sliver/server/db"
	"github.com/bishopfox/sliver/server/db/models"
	"github.com/bishopfox/sliver/server/generate"
	"github.com/bishopfox/sliver/util"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// GenerateCpp - Generate a C/C++ implant.
//
// This mirrors Generate() (rpc-generate.go) statement by statement: same name
// handling, same config/C2 channel resolution, the same generate.GenerateConfig
// call (so keys, certificates, WG peers and the DB record are produced by the
// official code), the same HTTP C2 profile lookup and the same
// generate.ImplantBuildSave + event publication. The only difference is the
// compilation backend: cmake/cppbuild instead of `go build`.
//
// Keeping the official path untouched means a bug in the C/C++ backend can
// never regress the Go implant generation.
func (rpc *Server) GenerateCpp(ctx context.Context, req *clientpb.GenerateReq) (*clientpb.Generate, error) {
	// --doctor / --list-targets answer questions about the build host; they must not compile anything or
	// touch the DB, so they return before any of the normal generate plumbing runs.
	if req.SetToolPath != "" {
		return setToolPathReport(req.SetToolPath)
	}
	if req.Doctor || req.ListTargets {
		return buildHostReport(req)
	}
	if req.DryRun {
		return dryRunReport(req)
	}

	var (
		err    error
		config *clientpb.ImplantConfig
		name   string
	)

	if req.Name == "" {
		name, err = codenames.GetCodename()
		if err != nil {
			return nil, rpcError(err)
		}
	} else if err := util.AllowedName(req.Name); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	} else {
		name = req.Name
	}

	if req.Config.ID != "" {
		// if this is a profile reuse existing configuration
		config, err = db.ImplantConfigByID(req.Config.ID)
		if err != nil {
			return nil, rpcError(err)
		}
	} else {
		// configure c2 channels to enable
		config = req.Config
		config.IncludeMTLS = config.IncludeMTLS || models.IsC2Enabled([]string{"mtls"}, config.C2)
		config.IncludeWG = config.IncludeWG || models.IsC2Enabled([]string{"wg"}, config.C2)
		config.IncludeHTTP = config.IncludeHTTP || models.IsC2Enabled([]string{"http", "https"}, config.C2)
		config.IncludeDNS = config.IncludeDNS || models.IsC2Enabled([]string{"dns"}, config.C2)
		config.IncludeNamePipe = config.IncludeNamePipe || models.IsC2Enabled([]string{"namedpipe"}, config.C2)
		config.IncludeTCP = config.IncludeTCP || models.IsC2Enabled([]string{"tcppivot"}, config.C2)
	}

	if len(config.Exports) == 0 {
		config.Exports = []string{"StartW"}
	}

	// Official key/cert/WG material + DB record; unchanged.
	build, err := generate.GenerateConfig(name, config)
	if err != nil {
		return nil, rpcError(err)
	}

	// retrieve http c2 implant config
	httpC2Config, err := db.LoadHTTPC2ConfigByName(req.Config.HTTPC2ConfigName)
	if err != nil {
		return nil, rpcError(err)
	}

	var (
		fPath    string
		artifact cppbuild.Artifact
	)
	// BuildType selects the CMake configuration. An unknown value is not silently corrected: the operator
	// asked for something specific and should hear that it is not a thing.
	buildOpts := cppbuild.Options{}
	// Per-request source override, so an operator whose tree lives outside the searched locations does not have
	// to restart the server with SLIVER_CPP_SRC set.
	buildOpts.SourceDir = strings.TrimSpace(req.GetCppSource())
	switch strings.ToLower(req.BuildType) {
	case "", "release":
	case "debug":
		buildOpts.BuildType = "Debug"
	default:
		return nil, status.Errorf(codes.InvalidArgument, "unknown build type %q (release | debug)", req.BuildType)
	}

	switch req.Config.Format {
	case clientpb.OutputFormat_SERVICE, clientpb.OutputFormat_EXECUTABLE:
		artifact, err = cppbuild.CompileExecutableWithOptions(buildOpts, name, build, config, httpC2Config.ImplantConfig)
	case clientpb.OutputFormat_SHARED_LIB:
		artifact, err = cppbuild.CompileSharedLibraryWithOptions(buildOpts, name, build, config, httpC2Config.ImplantConfig)
	case clientpb.OutputFormat_SHELLCODE:
		artifact, err = cppbuild.CompileShellcode(name, build, config, httpC2Config.ImplantConfig)
	case clientpb.OutputFormat_GO_ARCHIVE:
		err = status.Error(codes.Unimplemented, "C/C++ implants have no c-archive format; use SHARED_LIB")
	default:
		err = status.Error(codes.InvalidArgument, fmt.Sprintf("invalid output format: %s", req.Config.Format))
	}
	fPath = artifact.Path
	if err != nil {
		return nil, rpcError(err)
	}

	fileName := filepath.Base(fPath)
	fileData, err := os.ReadFile(fPath)
	if err != nil {
		return nil, rpcError(err)
	}

	// Must happen before returning: the server only recognises an implant that
	// has a matching ImplantBuild row (peer key digest lookup).
	err = generate.ImplantBuildSave(build, config, fPath)
	if err != nil {
		rpcLog.Errorf("Failed to save C++ implant build: %s", err)
		return nil, rpcError(err)
	}

	core.EventBroker.Publish(core.Event{
		EventType: consts.BuildCompletedEvent,
		Data:      []byte(fileName),
	})

	return &clientpb.Generate{
		File: &commonpb.File{
			Name: fileName,
			Data: fileData,
		},
		ImplantName:    build.Name,
		ImplantBuildID: build.ID,
		// The console reports these: which toolchain built the artifact, whether the operator chose it, and
		// what the artifact is. Leaving them empty would push the operator to the server log to answer a
		// question the build already knows.
		BuildToolchain:          artifact.Toolchain,
		BuildToolchainPath:      artifact.ToolchainPath,
		BuildToolchainForced:    artifact.Forced,
		BuildSizeBytes:          artifact.Size,
		BuildSHA256:             artifact.SHA256,
		BuildDurationMs:         artifact.Duration.Milliseconds(),
		BuildStages:             artifact.StageSummary(),
		BuildToolchainSelection: artifact.Selection,
		SourceDir:               artifact.SourceDir,
		SourceCommit:            artifact.SourceCommit,
	}, nil
}

// buildHostReport answers the two "what can this machine do" questions without building anything.
//
// The report travels in Generate.File: no new response message, and the client already knows how to
// print a file's bytes. Keeping it text also means the server can add rows without a protocol change.
func buildHostReport(req *clientpb.GenerateReq) (*clientpb.Generate, error) {
	var (
		text string
		name string
	)
	switch {
	case req.ListTargets && req.JSON:
		text, name = cppbuild.TargetsJSON(), "targets.json"
	case req.ListTargets:
		text, name = cppbuild.TargetsText(), "targets.txt"
	case req.JSON:
		jsonText, err := cppbuild.DoctorJSON()
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		text, name = jsonText, "doctor.json"
	default:
		text, name = cppbuild.DoctorText(), "doctor.txt"
	}
	rcpGenLog.Infof("%s report requested (%d bytes)", name, len(text))
	return &clientpb.Generate{File: &commonpb.File{Name: name, Data: []byte(text)}}, nil
}

// setToolPathReport stores an operator-supplied tool root and answers with the environment report, so one
// command shows both the effect and the current state: "set this directory" then immediately "here is what
// that found".
func setToolPathReport(dir string) (*clientpb.Generate, error) {
	file, err := cppbuild.AddToolPath(dir)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	rcpGenLog.Infof("tool path added (%s), stored in %s", dir, file)

	text := "tool path added: " + dir + "\nstored in: " + file + "\n\n" + cppbuild.DoctorText()
	return &clientpb.Generate{File: &commonpb.File{Name: "doctor.txt", Data: []byte(text)}}, nil
}

// dryRunReport resolves the target and toolchain and reports what would happen, without creating a build
// tree or running cmake. The answer goes back in Generate.File like the other reports.
func dryRunReport(req *clientpb.GenerateReq) (*clientpb.Generate, error) {
	goos, goarch, format := "", "", "exe"
	if req.Config != nil {
		goos, goarch = req.Config.GOOS, req.Config.GOARCH
		switch req.Config.Format {
		case clientpb.OutputFormat_SHARED_LIB:
			format = "shared"
		}
	}
	text, err := cppbuild.Plan(goos, goarch, format, cppbuild.Options{Toolchain: req.Toolchain})
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	return &clientpb.Generate{File: &commonpb.File{Name: "build-plan.txt", Data: []byte(text)}}, nil
}
