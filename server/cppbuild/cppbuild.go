package cppbuild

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

// Package cppbuild is the CMake build backend for C/C++ implants.
//
// It is deliberately a drop-in replacement for the generate.Sliver* family: the
// same inputs (*clientpb.ImplantConfig / *clientpb.ImplantBuild /
// *clientpb.HTTPC2ImplantConfig) and the same output (path to the artifact
// inside the slivers directory), so the official Go generation path stays
// untouched and server/rpc/rpc-generate-cpp.go can mirror rpc-generate.go
// one-to-one.
//
// The package intentionally does not import server/generate or server/assets:
// it only needs the slivers directory layout, which is reproduced here, so the
// backend can be unit tested without the embedded assets being generated.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/server/log"
)

var (
	cppLog = log.NamedLogger("cppbuild", "generate")
)

const (
	// MaxImplantSizeBytes is a hard failure threshold. Anything above this means
	// a build configuration mistake (debug build, dynamic runtime, LTO off).
	MaxImplantSizeBytes = 5 << 20
	// TargetImplantSizeBytes is the "KB 绾? goal: builds above it are logged as
	// warnings so size regressions are visible in the server console and in CI.
	TargetImplantSizeBytes = 512 << 10

	envSourceDir  = "SLIVER_CPP_SRC"
	envCMake      = "SLIVER_CMAKE"
	envSliversDir = "SLIVER_SLIVERS_DIR"
)

// Format is the artifact flavour requested by the operator.
type Format string

const (
	// FormatExe is a standalone executable.
	FormatExe Format = "exe"
	// FormatShared is a DLL / .so.
	FormatShared Format = "shared"
)

// Options overrides build environment discovery (used by tests and by the
// server config file in later phases).
type Options struct {
	SourceDir string // implant-cpp source tree
	CMake     string // cmake binary
	BuildType string // Release (default) or Debug
	Jobs      int    // parallel build jobs, 0 = cmake default
	// Toolchain, when set, forces one toolchain by name instead of picking the best available.
	Toolchain string
}

// CompileExecutable mirrors generate.SliverExecutable.
func CompileExecutable(name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (string, error) {
	return compile(FormatExe, Options{}, name, build, config, httpC2)
}

// CompileSharedLibrary mirrors generate.SliverSharedLibrary.
func CompileSharedLibrary(name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (string, error) {
	return compile(FormatShared, Options{}, name, build, config, httpC2)
}

// CompileShellcode mirrors generate.SliverShellcode. The C toolchain produces a
// PE/ELF first; the conversion step (donut/malasada equivalent) is wired in a
// later milestone, so this returns an explicit error instead of a fake artifact.
func CompileShellcode(name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (string, error) {
	return "", fmt.Errorf("cppbuild: shellcode format is not wired yet (exe/shared only)")
}

func compile(format Format, opts Options, name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (string, error) {
	if config == nil || build == nil {
		return "", errors.New("cppbuild: nil implant config or build")
	}
	opts = opts.withDefaults()
	if err := opts.validate(); err != nil {
		return "", err
	}

	// Environment check runs first, before anything is written to disk. A missing toolchain used to
	// surface as "cmake -S: exit status 1" minutes later, after a build tree had been created; now the
	// answer is immediate and says what to install.
	if err := RequireTarget(config.GOOS, config.GOARCH); err != nil {
		return "", err
	}

	tgt, err := resolveTarget(config.GOOS, config.GOARCH, format, opts)
	if err != nil {
		return "", err
	}

	// Feed the probe's findings into the build: the toolchain directory and ninja's location. Without
	// this the doctor can report a tool as PASS while the toolchain file refuses to configure with
	// "zig not found" - which is exactly what happened in the field.
	toolEnv := EnvironmentFor(tgt.toolchain, generatorOf(tgt.configureArgs))
	cppLog.Debugf("toolchain %s resolved to %q (dirs %v, args %v)",
		tgt.toolchain, toolEnv.ToolchainPath, toolEnv.PathDirs, toolEnv.ExtraArgs)

	// artifactDir is where the operator looks for the implant; the build itself happens under the
	// program's own directory (see buildroot.go for why it is not next to the sources and why the
	// location has to be probed rather than assumed).
	artifactDir := filepath.Join(sliversDir(), config.GOOS, config.GOARCH, name)
	binDir := filepath.Join(artifactDir, "bin")
	if err := os.MkdirAll(binDir, 0700); err != nil {
		return "", fmt.Errorf("cppbuild: create bin dir: %w", err)
	}

	buildRoot, err := SelectBuildRoot(opts.SourceDir)
	if err != nil {
		return "", err
	}
	if err := CheckDisk(buildRoot); err != nil {
		return "", err
	}
	work, err := prepareWork(buildRoot, config.GOOS, config.GOARCH, tgt.toolchain, name)
	if err != nil {
		return "", err
	}
	cmakeDir := work.cmake
	defer releaseLock(work.lock)

	// Cleanup runs on the way out and needs to know whether the artifact was actually collected: a
	// return in the middle of the build must keep the tree, a finished build must not.
	buildSucceeded := false
	defer func() { cleanupWork(work, buildSucceeded) }()

	cfgJSON := filepath.Join(artifactDir, "config.json")
	if err := WriteConfigJSON(cfgJSON, name, build, config, httpC2); err != nil {
		return "", fmt.Errorf("cppbuild: write config: %w", err)
	}
	cppLog.Infof("C++ implant config: %s", cfgJSON)

	configureArgs := []string{
		// --fresh: a failed build keeps its tree (deliberate), but reusing its cache made a later run ignore
		// changed toolchain defaults - observed when the zig channel moved from a gnu to a musl target and the
		// artifact stayed dynamically linked because CMakeCache still held the old triple. Builds here are
		// one-shot, so wiping the cache costs nothing and removes a class of stale state.
		"--fresh",
		"-S", opts.SourceDir,
		"-B", cmakeDir,
		"-DCMAKE_BUILD_TYPE=" + opts.BuildType,
		"-DSLIVER_CONFIG_JSON=" + cfgJSON,
		"-DIMPLANT_FORMAT=" + string(format),
		"-DIMPLANT_DEBUG_LOG=" + boolFlag(config.Debug),
		"-DIMPLANT_GUI=" + boolFlag(isGUI(config)),
		"-DBUILD_TESTING=OFF",
	}
	configureArgs = append(configureArgs, tgt.configureArgs...)

	configureArgs = append(configureArgs, toolEnv.ExtraArgs...)
	if err := runCMake(opts.CMake, cmakeDir, opts.SourceDir, work.tmp, toolEnv.PathDirs, configureArgs); err != nil {
		// Say where the wreckage is. The cmake tail alone tells the operator what failed but not where to
		// look next, and the tree is kept on failure precisely so it can be read.
		return "", fmt.Errorf("%w\nbuild tree kept for inspection: %s", err, work.root)
	}
	buildArgs := []string{"--build", cmakeDir, "--config", opts.BuildType}
	if opts.Jobs > 0 {
		buildArgs = append(buildArgs, "--parallel", fmt.Sprintf("%d", opts.Jobs))
	}
	if err := runCMake(opts.CMake, cmakeDir, opts.SourceDir, work.tmp, toolEnv.PathDirs, buildArgs); err != nil {
		return "", err
	}

	src, err := locateArtifact(cmakeDir, tgt)
	if err != nil {
		return "", err
	}
	finalName := name + tgt.extension(config)
	fPath := filepath.Join(binDir, finalName)
	if err := copyFile(src, fPath); err != nil {
		return "", fmt.Errorf("cppbuild: collect artifact: %w", err)
	}
	if err := ValidateArtifact(fPath, format); err != nil {
		return "", err
	}
	// The client reads bin/<name>.bin before sending some Windows RPCs (getsystem
	// looks for the implant's getsystem asset). The C implant answers those RPCs
	// itself, so a placeholder keeps the client path working without shipping a
	// shellcode blob.
	placeholder := filepath.Join(binDir, name+".bin")
	if err := os.WriteFile(placeholder, []byte{}, 0600); err != nil {
		return "", fmt.Errorf("cppbuild: write placeholder bin: %w", err)
	}
	cppLog.Infof("C++ implant placeholder asset: %s", placeholder)
	buildSucceeded = true
	return fPath, nil
}

func (o Options) withDefaults() Options {
	if o.SourceDir == "" {
		o.SourceDir = os.Getenv(envSourceDir)
	}
	if o.SourceDir == "" {
		o.SourceDir = defaultSourceDir()
	}
	if o.CMake == "" {
		o.CMake = os.Getenv(envCMake)
	}
	if o.CMake == "" {
		o.CMake = "cmake"
	}
	if o.BuildType == "" {
		o.BuildType = "Release"
	}
	return o
}

func (o Options) validate() error {
	info, err := os.Stat(o.SourceDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("cppbuild: implant-cpp source dir not found: %s (set %s)", o.SourceDir, envSourceDir)
	}
	if _, err := os.Stat(filepath.Join(o.SourceDir, "CMakeLists.txt")); err != nil {
		return fmt.Errorf("cppbuild: %s is not a CMake project", o.SourceDir)
	}
	if _, err := exec.LookPath(o.CMake); err != nil {
		return fmt.Errorf("cppbuild: cmake not found in PATH: %w", err)
	}
	return nil
}

// sliversDir reproduces generate.GetSliversDir() without importing the assets
// package (which requires the generated embedded FS).
func sliversDir() string {
	if dir := os.Getenv(envSliversDir); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.TempDir()
	}
	return filepath.Join(home, ".sliver", "slivers")
}

// defaultSourceDir looks for implant-cpp next to the working directory (server
// runs from the repo root in dev) and next to the executable (installed server).
func defaultSourceDir() string {
	candidates := []string{}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(cwd, "implant-cpp"),
			filepath.Join(cwd, "..", "implant-cpp"))
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "implant-cpp"),
			filepath.Join(dir, "..", "implant-cpp"))
	}
	for _, c := range candidates {
		if info, err := os.Stat(filepath.Join(c, "CMakeLists.txt")); err == nil && !info.IsDir() {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	return "implant-cpp"
}

func boolFlag(v bool) string {
	if v {
		return "ON"
	}
	return "OFF"
}

// isGUI maps the Go side "hide console window" behaviour (-H=windowsgui) onto
// the CMake option.
func isGUI(config *clientpb.ImplantConfig) bool {
	return config.GOOS == "windows" && !config.Debug
}

// cmakeTempDir picks a temp directory the build's child processes can actually write to.
//
// MSBuild writes a temporary batch file for every PostBuildEvent under %TEMP%\MSBuildTemp. On a host
// where the user profile denies writes to child processes, configure dies with "Failed to run MSBuild
// command" and the operator only sees "cmake -S: exit status 1". Measured on such a host: the source
// drive works, %USERPROFILE% does not. So the first candidate is next to the sources - which is where
// cmake already writes when the tree is built by hand - then the artifact directory, then the system
// temp as a last resort.
func cmakeTempDir(sourceDir, buildDir string) string {
	candidates := make([]string, 0, 3)
	if sourceDir != "" {
		candidates = append(candidates, filepath.Join(sourceDir, "build", "cppbuild-tmp"))
	}
	candidates = append(candidates, filepath.Join(buildDir, "tmp"))
	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0700); err != nil {
			continue
		}
		probe := filepath.Join(dir, "probe.tmp")
		if err := os.WriteFile(probe, []byte("x"), 0600); err != nil {
			continue
		}
		_ = os.Remove(probe)
		return dir
	}
	return os.TempDir()
}

// runCMake executes cmake and streams combined output to the server log.
// runCMake runs cmake with TEMP/TMP pointed at the build tree's own tmp/.
//
// The preferred order matters: the build tree lives somewhere the caller proved writable (buildroot.go),
// so it is the first choice. cmakeTempDir falls back to the source tree and then the system temp for
// the case where dir is not one of our work trees.
func runCMake(cmakeBin, dir, sourceDir, workTmp string, extraPath []string, args []string) error {
	cmd := exec.Command(cmakeBin, args...)
	cmd.Dir = dir
	tmp := workTmp
	if tmp == "" {
		tmp = cmakeTempDir(sourceDir, filepath.Dir(dir))
	}
	// MSBuild reuses worker nodes between invocations, and a reused node keeps the
	// environment of whoever started it - including TEMP. On a host where the user profile denies writes
	// to child processes, a node started earlier then fails with "Failed to run MSBuild command to get
	// the value of VCTargetsPath", which says nothing about the real cause.
	// English messages from cmake/MSBuild/compilers. Their output is returned to the client as text, and
	// a Chinese-locale toolchain writes GBK into that stream, which arrives as mojibake ("闁倻鏁ゆ禍?.NET
	// Framework MSBuild"). Forcing the locale keeps the diagnostics readable and ASCII-searchable; it
	// changes no build behaviour.
	extraEnv := []string{
		"MSBUILDDISABLENODEREUSE=1",
		"VSLANG=1033",
		"DOTNET_CLI_UI_LANGUAGE=en",
		"LANG=C",
		"LC_ALL=C",
	}
	if tmp != "" {
		if err := os.MkdirAll(tmp, 0o700); err == nil {
			extraEnv = append(extraEnv, "TEMP="+tmp, "TMP="+tmp)
		}
	}
	if len(extraPath) > 0 {
		// Prepend, do not replace: the compiler driver and cmake itself may still need the inherited PATH.
		extraEnv = append(extraEnv, "PATH="+strings.Join(append(extraPath, os.Getenv("PATH")), string(os.PathListSeparator)))
	}
	cmd.Env = append(os.Environ(), extraEnv...)
	return runCMakeCmd(cmakeBin, dir, args, cmd)
}

func runCMakeCmd(cmakeBin, dir string, args []string, cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	if os.Getenv("SLIVER_CPP_VERBOSE") == "1" {
		// Debug aid: mirror cmake output to stderr (tests, CI, local debugging).
		_, _ = os.Stderr.Write(out)
	}
	if err != nil {
		tail := string(out)
		if len(tail) > 4096 {
			tail = tail[len(tail)-4096:]
		}
		cppLog.Errorf("cmake %s failed: %s\n%s", strings.Join(args, " "), err, tail)
		// The operator only ever saw "cmake -S: exit status 1" while the reason sat in the server log.
		// Carry a readable slice of it back to the client.
		short := tail
		if len(short) > 1200 {
			short = short[len(short)-1200:]
		}
		return fmt.Errorf("cppbuild: cmake %s: %w\n%s", args[0], err, strings.TrimSpace(short))
	}
	cppLog.Debugf("cmake %s ok", strings.Join(args, " "))
	return nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0700)
}

func init() {
	// Surface obviously wrong host/target combinations early instead of letting
	// cmake fail with a cryptic toolchain error.
	if runtime.GOOS == "darwin" {
		cppLog.Warnf("C++ implant builds on darwin hosts are not supported yet")
	}
}
