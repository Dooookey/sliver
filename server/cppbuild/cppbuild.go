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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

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
	// MaxDebugImplantSizeBytes is the ceiling for a build that keeps symbols; the release ceiling would
	// reject the artifact the operator explicitly asked for.
	MaxDebugImplantSizeBytes = 32 << 20
	// TargetImplantSizeBytes is the "keep it small" goal: builds above it are logged as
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
	// ToolchainSource records where Toolchain came from: "flag", "env" or "" (automatic). It exists so the
	// console can say *why* a toolchain was used, not just which one - "default" and "I asked for this" are
	// different answers to the same question.
	ToolchainSource string
}

// Artifact is what a successful build produces, described in the terms an operator cares about.
//
// It used to be just a path. The console then had nothing to say beyond "done", which left "which toolchain
// built this, and is it what I asked for" to the server log - the one question the build should answer.
type Artifact struct {
	Path          string
	Toolchain     string
	ToolchainPath string
	Forced        bool // true when the toolchain was named rather than picked automatically
	// Selection is "flag", "env" or "auto" - the console prints it verbatim.
	Selection string
	// SourceDir/SourceCommit name the tree the build read. Operators point SLIVER_CPP_SRC at an independent
	// clone, so 'which copy did this use?' is a real question with a one-line answer.
	SourceDir    string
	SourceCommit string
	Size         int64
	SHA256       string
	Duration     time.Duration
	Stages       []Stage
}

// Stage is one phase of a build with how long it took.
//
// The console used to show a spinner and then either "done" or an error. With stages, a slow build says
// where the time went and a failed build says which phase broke - which is the difference between "it does
// not work" and "configure failed in 3s, the compiler is fine".
type Stage struct {
	Name     string
	Duration time.Duration
}

// StageSummary renders the stages for a console line.
func (a Artifact) StageSummary() string {
	parts := make([]string, 0, len(a.Stages))
	for _, st := range a.Stages {
		parts = append(parts, fmt.Sprintf("%s %s", st.Name, st.Duration.Round(time.Millisecond)))
	}
	return strings.Join(parts, " | ")
}

// stageClock records the phases of one build.
type stageClock struct {
	stages []Stage
	start  time.Time
}

func newStageClock() *stageClock { return &stageClock{start: time.Now()} }

// mark closes the current stage and starts the next one.
func (c *stageClock) mark(name string) {
	now := time.Now()
	c.stages = append(c.stages, Stage{Name: name, Duration: now.Sub(c.start)})
	c.start = now
}

// current returns how long the open stage has been running, for error messages.
func (c *stageClock) current() time.Duration { return time.Since(c.start) }

// CompileExecutable mirrors generate.SliverExecutable.
func CompileExecutable(name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (Artifact, error) {
	return compile(FormatExe, Options{}, name, build, config, httpC2)
}

// CompileExecutableWithOptions is CompileExecutable with a caller-supplied configuration (build type).
func CompileExecutableWithOptions(opts Options, name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (Artifact, error) {
	ResetRejections() // one discovery pass per build, so the report describes this build
	return compile(FormatExe, opts, name, build, config, httpC2)
}

// CompileSharedLibraryWithOptions is CompileSharedLibrary with a caller-supplied configuration.
func CompileSharedLibraryWithOptions(opts Options, name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (Artifact, error) {
	return compile(FormatShared, opts, name, build, config, httpC2)
}

// CompileSharedLibrary mirrors generate.SliverSharedLibrary.
func CompileSharedLibrary(name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (Artifact, error) {
	return compile(FormatShared, Options{}, name, build, config, httpC2)
}

// CompileShellcode mirrors generate.SliverShellcode. The C toolchain produces a
// PE/ELF first; the conversion step (donut/malasada equivalent) is wired in a
// later milestone, so this returns an explicit error instead of a fake artifact.
func CompileShellcode(name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (Artifact, error) {
	return Artifact{}, fmt.Errorf("cppbuild: shellcode format is not wired yet (exe/shared only)")
}

func compile(format Format, opts Options, name string, build *clientpb.ImplantBuild, config *clientpb.ImplantConfig, httpC2 *clientpb.HTTPC2ImplantConfig) (Artifact, error) {
	if config == nil || build == nil {
		return Artifact{}, errors.New("cppbuild: nil implant config or build")
	}
	started := time.Now()
	clock := newStageClock()
	opts = opts.withDefaults()
	if err := opts.validate(); err != nil {
		return Artifact{}, err
	}

	// Environment check runs first, before anything is written to disk. A missing toolchain used to
	// surface as "cmake -S: exit status 1" minutes later, after a build tree had been created; now the
	// answer is immediate and says what to install.
	if err := RequireTarget(config.GOOS, config.GOARCH); err != nil {
		return Artifact{}, err
	}

	tgt, err := resolveTarget(config.GOOS, config.GOARCH, format, opts)
	if err != nil {
		return Artifact{}, err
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
		return Artifact{}, fmt.Errorf("cppbuild: create bin dir: %w", err)
	}

	buildRoot, err := SelectBuildRoot(opts.SourceDir)
	if err != nil {
		return Artifact{}, err
	}
	if err := CheckDisk(buildRoot); err != nil {
		return Artifact{}, err
	}
	work, err := prepareWork(buildRoot, config.GOOS, config.GOARCH, tgt.toolchain, name)
	if err != nil {
		return Artifact{}, err
	}
	cmakeDir := work.cmake
	defer releaseLock(work.lock)

	// Cleanup runs on the way out and needs to know whether the artifact was actually collected: a
	// return in the middle of the build must keep the tree, a finished build must not.
	buildSucceeded := false
	defer func() { cleanupWork(work, buildSucceeded) }()

	cfgJSON := filepath.Join(artifactDir, "config.json")
	if err := WriteConfigJSON(cfgJSON, name, build, config, httpC2); err != nil {
		return Artifact{}, fmt.Errorf("cppbuild: write config: %w", err)
	}
	cppLog.Infof("C++ implant config: %s", cfgJSON)

	// Derive the seed from the configuration digest: identical inputs get identical seeds, which is what makes
	// two builds comparable, and the value is recorded instead of vanishing inside a configure run.
	seed := seedFromConfig(cfgJSON)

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
		"-DIMPLANT_DEBUG_LOG=" + boolFlag(config.Debug || opts.BuildType == "Debug"),
		// A Debug configuration that strips its symbols is a contradiction, and it is what the field artifact
		// was: 2.4 MiB, "Debug (runtime log OFF)", yet `file` reported it stripped, so a SIGILL gave a
		// backtrace of addresses and nothing else.
		"-DIMPLANT_STRIP=" + boolFlag(opts.BuildType != "Debug"),
		"-DSLIVER_BUILD_SEED=" + seed,
		"-DIMPLANT_GUI=" + boolFlag(isGUI(config)),
		// Every official Go implant ships the WASI extension runtime; the `extensions` and `wasm`
		// console commands depend on it (MsgCallExtension / MsgExecWasmExtension*). The C build
		// keeps it behind this gate; generate-cpp turns it on.
		"-DSLIVER_ENABLE_WASM_EXT=ON",
		"-DBUILD_TESTING=OFF",
	}
	configureArgs = append(configureArgs, tgt.configureArgs...)

	configureArgs = append(configureArgs, toolEnv.ExtraArgs...)
	configureLog := filepath.Join(work.logs, "configure.log")
	if err := runCMake(opts.CMake, cmakeDir, opts.SourceDir, work.tmp, toolEnv.PathDirs, configureLog, configureArgs); err != nil {
		return Artifact{}, buildFailure("configure", clock.current(), work, configureLog, opts.SourceDir, err)
	}
	clock.mark("configure")
	buildArgs := []string{"--build", cmakeDir, "--config", opts.BuildType}
	if opts.Jobs > 0 {
		buildArgs = append(buildArgs, "--parallel", fmt.Sprintf("%d", opts.Jobs))
	}
	buildLog := filepath.Join(work.logs, "build.log")
	if err := runCMake(opts.CMake, cmakeDir, opts.SourceDir, work.tmp, toolEnv.PathDirs, buildLog, buildArgs); err != nil {
		return Artifact{}, buildFailure("build", clock.current(), work, buildLog, opts.SourceDir, err)
	}
	clock.mark("build")

	src, err := locateArtifact(cmakeDir, tgt)
	if err != nil {
		return Artifact{}, err
	}
	finalName := name + tgt.extension(config)
	fPath := filepath.Join(binDir, finalName)
	if err := copyFile(src, fPath); err != nil {
		return Artifact{}, fmt.Errorf("cppbuild: collect artifact: %w", err)
	}
	if err := ValidateArtifact(fPath, format, opts.BuildType == "Debug"); err != nil {
		return Artifact{}, err
	}
	// The client reads bin/<name>.bin before sending some Windows RPCs (getsystem
	// looks for the implant's getsystem asset). The C implant answers those RPCs
	// itself, so a placeholder keeps the client path working without shipping a
	// shellcode blob.
	placeholder := filepath.Join(binDir, name+".bin")
	if err := os.WriteFile(placeholder, []byte{}, 0600); err != nil {
		return Artifact{}, fmt.Errorf("cppbuild: write placeholder bin: %w", err)
	}
	clock.mark("collect")
	cppLog.Infof("C++ implant placeholder asset: %s", placeholder)

	info := Artifact{
		Path:          fPath,
		Toolchain:     tgt.toolchain,
		ToolchainPath: toolEnv.ToolchainPath,
		Forced:        strings.TrimSpace(opts.Toolchain) != "",
		Selection:     selectionOf(opts),
		Duration:      time.Since(started),
		Stages:        clock.stages,
		SourceDir:     opts.SourceDir,
		SourceCommit:  sourceCommit(opts.SourceDir),
	}
	if st, err := os.Stat(fPath); err == nil {
		info.Size = st.Size()
	}
	if sum, err := fileSHA256(fPath); err == nil {
		info.SHA256 = sum
	}
	// Record what produced this artifact. Written next to config.json so the pair answers "what was built"
	// and "with what"; a failure here is logged and does not fail a build that already succeeded.
	env := newEnvironment(name, config.GOOS, config.GOARCH, string(format), opts.BuildType, config.IsBeacon,
		build.GetID(), seed, opts.CMake, tgt.toolchain, toolEnv.ToolchainPath,
		selectionOf(opts), cfgJSON)
	env.ArtifactName = finalName
	env.ArtifactSHA256 = info.SHA256
	env.ArtifactBytes = info.Size
	env.DurationMs = info.Duration.Milliseconds()
	env.Stages = info.StageSummary()
	if envPath, envErr := WriteEnvironment(artifactDir, env); envErr == nil {
		cppLog.Infof("build environment recorded: %s", envPath)
	} else {
		cppLog.Warnf("could not record the build environment: %v", envErr)
	}

	buildSucceeded = true
	return info, nil
}

func (o Options) withDefaults() Options {
	if o.SourceDir == "" {
		o.SourceDir = os.Getenv(envSourceDir)
	}
	if o.SourceDir == "" {
		// ResolveSourceDir also returns the paths it tried, so a failure can list them.
		if found, _ := ResolveSourceDir(); found != "" {
			o.SourceDir = found
		} else {
			o.SourceDir = "implant-cpp"
		}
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
	if o.Toolchain == "" {
		if env := strings.TrimSpace(os.Getenv("SLIVER_CPP_DEFAULT_TOOLCHAIN")); env != "" {
			o.Toolchain = env
			o.ToolchainSource = "env"
		}
	}
	return o
}

func (o Options) validate() error {
	info, err := os.Stat(o.SourceDir)
	if err != nil || !info.IsDir() {
		// Say what was tried. "not found: implant-cpp" sent one operator looking in the wrong place entirely,
		// because the tree was unpacked under ~/sliver-implants/ and the server ran from somewhere else.
		tried := sourceDirCandidates()
		var b strings.Builder
		fmt.Fprintf(&b, "cppbuild: implant-cpp source dir not found: %s\n", o.SourceDir)
		if o.SourceDir != "" {
			fmt.Fprintf(&b, "  (from %s or --cpp-src)\n", envSourceDir)
		}
		b.WriteString("  searched:\n")
		for _, c := range tried {
			fmt.Fprintf(&b, "    %s\n", c)
		}
		fmt.Fprintf(&b, "  fix: set %s=/path/to/implant-cpp, pass --cpp-src, or place the tree in one of the paths above\n", envSourceDir)
		return errors.New(b.String())
	}
	if _, err := os.Stat(filepath.Join(o.SourceDir, "CMakeLists.txt")); err != nil {
		return fmt.Errorf("cppbuild: %s is not a CMake project (no CMakeLists.txt)", o.SourceDir)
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
	// Honour a relocated root. Without this the artifact was written under ~/.sliver even when SLIVER_ROOT_DIR
	// pointed somewhere else, which then failed the registration that requires the file to live inside the root:
	// "invalid path ... is not a subdirectory of ...". Observed when an end-to-end test ran the server with its own
	// root on a host where the home directory is not writable.
	if root := strings.TrimSpace(os.Getenv("SLIVER_ROOT_DIR")); root != "" {
		return filepath.Join(root, "slivers")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.TempDir()
	}
	return filepath.Join(home, ".sliver", "slivers")
}

// sourceDirCandidates lists every place the implant-cpp tree is looked for, in order. It is a function rather
// than a literal so the failure message can print exactly what was tried - "not found: implant-cpp" tells an
// operator nothing, and a Linux install that unpacked the tree under ~/sliver-implants/ is a normal layout.
func sourceDirCandidates() []string {
	candidates := []string{}
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if !seen[p] {
			seen[p] = true
			candidates = append(candidates, p)
		}
	}

	if cwd, err := os.Getwd(); err == nil {
		add(filepath.Join(cwd, "implant-cpp"))
		// Walk up a few levels. A server started from a subdirectory - and every `go test` run in this repository,
		// which executes with the package as its working directory - is already inside the tree; looking only at
		// the immediate parent reports "not found" while the operator is standing in the repository.
		for depth := 1; depth <= 4; depth++ {
			add(filepath.Join(cwd, strings.Repeat(".."+string(os.PathSeparator), depth), "implant-cpp"))
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		add(filepath.Join(dir, "implant-cpp"))
		add(filepath.Join(dir, "..", "implant-cpp"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		// Observed in the field: the tree unpacked as ~/sliver-implants/sliver-implant-cpp, with the server
		// started from an unrelated directory.
		add(filepath.Join(home, "sliver-implants", "implant-cpp"))
		add(filepath.Join(home, "sliver-implants", "sliver-implant-cpp"))
		add(filepath.Join(home, "sliver-implant-cpp"))
		add(filepath.Join(home, ".sliver", "implant-cpp"))
		// Any other name under ~/sliver-implants that looks like the project.
		if entries, err := os.ReadDir(filepath.Join(home, "sliver-implants")); err == nil {
			for _, entry := range entries {
				if entry.IsDir() {
					add(filepath.Join(home, "sliver-implants", entry.Name()))
				}
			}
		}
	}
	add("/usr/local/share/sliver/implant-cpp")
	add("/opt/sliver/implant-cpp")
	return candidates
}

// ResolveSourceDir returns the first candidate that is a CMake project, plus the list of paths tried.
func ResolveSourceDir() (string, []string) {
	candidates := sourceDirCandidates()
	for _, c := range candidates {
		if info, err := os.Stat(filepath.Join(c, "CMakeLists.txt")); err == nil && !info.IsDir() {
			return c, candidates
		}
	}
	return "", candidates
}

// sourceCommit returns the short commit of the implant-cpp tree, or "" when it is not a git checkout (a release
// tarball is a legitimate way to get the tree) or git is missing. Best effort: the build must not depend on it.
//
// The repository root is checked explicitly. `git -C <dir> rev-parse HEAD` happily walks up and reports an
// enclosing repository: pointed at a directory inside some other checkout it would name that checkout's commit,
// which is worse than saying nothing.
func sourceCommit(dir string) string {
	if dir == "" {
		return ""
	}
	root, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	reported := filepath.Clean(strings.TrimSpace(string(root)))
	wanted := filepath.Clean(dir)
	if abs, err := filepath.Abs(wanted); err == nil {
		wanted = abs
	}
	same := strings.EqualFold(reported, wanted)
	if !same {
		// Symlinked checkouts report the resolved path, so compare the real ones before giving up.
		if a, errA := filepath.EvalSymlinks(reported); errA == nil {
			if b, errB := filepath.EvalSymlinks(wanted); errB == nil {
				same = strings.EqualFold(a, b)
			}
		}
	}
	if !same {
		return ""
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--short=8", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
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
func runCMake(cmakeBin, dir, sourceDir, workTmp string, extraPath []string, logPath string, args []string) error {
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
	// a Chinese-locale toolchain writes GBK into that stream, which arrives as mojibake ("闂侇偄鍊婚弫銈嗙?.NET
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
	return runCMakeCmd(cmakeBin, dir, args, logPath, cmd)
}

func runCMakeCmd(cmakeBin, dir string, args []string, logPath string, cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	// Persist the full output. Until now it only existed in memory and in the server log, so the failure
	// message could say "the tree is kept" without naming anything an operator could actually open.
	if logPath != "" {
		header := fmt.Sprintf("$ %s %s\n# dir: %s\n\n", cmakeBin, strings.Join(args, " "), dir)
		if werr := os.WriteFile(logPath, append([]byte(header), out...), 0o600); werr != nil {
			cppLog.Warnf("could not write %s: %v", logPath, werr)
		}
	}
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

// fileSHA256 hashes an artifact so the console can show what was produced and two builds can be compared
// without a separate tool.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Plan describes what a build would do, without doing it.
//
// The point is to answer "which toolchain, with which arguments, into which directory" *before* a
// directory exists or a compiler runs. It shares resolveTarget and EnvironmentFor with the real build, so
// the plan cannot describe a different build than the one that would run - that equivalence is what makes
// a dry run trustworthy.
func Plan(goos, goarch, format string, opts Options) (string, error) {
	opts = opts.withDefaults()
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	f := FormatExe
	switch format {
	case "shared", "dll", "so", "SHARED":
		f = FormatShared
	}

	if err := RequireTarget(goos, goarch); err != nil {
		return "", err
	}
	tgt, err := resolveTarget(goos, goarch, f, opts)
	if err != nil {
		return "", err
	}
	env := EnvironmentFor(tgt.toolchain, generatorOf(tgt.configureArgs))
	root, rootErr := SelectBuildRoot(opts.SourceDir)

	var b strings.Builder
	fmt.Fprintf(&b, "plan for %s/%s (%s)\n", goos, goarch, f)
	fmt.Fprintf(&b, "  toolchain : %s (%s)\n", tgt.toolchain, env.ToolchainPath)
	if strings.TrimSpace(opts.Toolchain) != "" {
		fmt.Fprintf(&b, "  selected  : forced by --toolchain / SLIVER_TOOLCHAIN\n")
	} else {
		fmt.Fprintf(&b, "  selected  : automatic (first usable in the catalog)\n")
	}
	fmt.Fprintf(&b, "  generator : %s\n", generatorOf(tgt.configureArgs))
	fmt.Fprintf(&b, "  configure : cmake --fresh -S %s -B <root>/%s-%s-%s-<name>/build %s %s\n",
		opts.SourceDir, goos, goarch, tgt.toolchain, strings.Join(tgt.configureArgs, " "), strings.Join(env.ExtraArgs, " "))
	if rootErr != nil {
		fmt.Fprintf(&b, "  build root: (unavailable: %v)\n", rootErr)
	} else {
		fmt.Fprintf(&b, "  build root: %s\n", root)
	}
	fmt.Fprintf(&b, "  artifact  : <name>%s under %s\n", tgt.extension(&clientpb.ImplantConfig{}), sliversDir())
	b.WriteString("  note      : nothing was written; run without --dry-run to build\n")
	return b.String(), nil
}

// buildFailure assembles the three things an operator needs after a failed phase: which phase, where the
// tree is, and which file to open. The old message named only the tree, which is a directory, not an answer.
func buildFailure(stage string, elapsed time.Duration, work workPaths, logPath string, sourceDir string, err error) error {
	// %w belongs to fmt.Errorf, not fmt.Sprintf: using it in a Sprintf printed the verb and the wrapped value
	// literally ("%!w(*fmt.wrapError=&{...})"), which is how this reached an operator before anyone noticed.
	var b strings.Builder
	fmt.Fprintf(&b, "cppbuild: %s stage failed after %s\n%v\n", stage, elapsed.Round(time.Millisecond), err)
	if excerpt := firstErrorExcerpt(logPath); excerpt != "" {
		b.WriteString("\nfirst error in the log:\n")
		b.WriteString(excerpt)
	}
	if sourceDir != "" {
		// Which tree was compiled. A stale independent clone under SLIVER_CPP_SRC produced the same compile error
		// twice; naming the directory and its revision in the failure is what would have ended that in one round.
		revision := sourceCommit(sourceDir)
		if revision == "" {
			revision = "not a git checkout"
		}
		fmt.Fprintf(&b, "\nsource    : %s @ %s\n", sourceDir, revision)
	}
	fmt.Fprintf(&b, "\nwhere to look:\n  build tree: %s\n  log       : %s\n", work.root, logPath)
	b.WriteString("  next      : read the log tail above; the tree is kept for inspection (remove it when done)\n")

	// A tool that was found but skipped explains failures that otherwise read as "the tool is not installed",
	// and the two have different fixes. Observed in the field: CMake picked ninja.exe from a Windows directory
	// on WSL and died with "CreateProcess: The system cannot find the path specified".
	if skipped := HostRejections(); len(skipped) > 0 {
		b.WriteString("\nfound but not usable on this host:")
		for _, entry := range skipped {
			b.WriteString("\n  " + entry)
		}
		b.WriteString("\ninstall the native package for this host (for example: apt install ninja-build cmake)\n")
	}
	return errors.New(b.String())
}

// firstErrorExcerpt returns the first compiler/linker error from a build log, with a few lines of context.
//
// The tail of a ninja log is the wrong place to look: the failure happens earlier and everything after it is
// noise from parallel jobs finishing. An operator reported a build failure whose visible tail contained only
// successful compilations, so the actual error had to be dug out of the file by hand.
func firstErrorExcerpt(logPath string) string {
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(raw), "\n")
	patterns := []string{"error:", "fatal error", "cmake error", "FAILED:", "undefined reference", "No such file or directory"}
	for i, line := range lines {
		lower := strings.ToLower(line)
		hit := false
		for _, p := range patterns {
			if strings.Contains(lower, strings.ToLower(p)) {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		from := i - 2
		if from < 0 {
			from = 0
		}
		to := i + 6
		if to > len(lines) {
			to = len(lines)
		}
		var b strings.Builder
		for _, l := range lines[from:to] {
			b.WriteString("  " + l + "\n")
		}
		return b.String()
	}
	return ""
}

// selectionOf says where the toolchain choice came from, for the console line.
func selectionOf(opts Options) string {
	switch {
	case opts.ToolchainSource == "env":
		return "env"
	case strings.TrimSpace(opts.Toolchain) != "":
		return "flag"
	}
	return "auto"
}

// DoctorJSON renders the environment report as JSON, for CI and for scripts that do not want to parse a
// table. Keys are stable; the shape is documented in 75-build-matrix.md.
func DoctorJSON() (string, error) {
	rep := ProbeHost()
	type checkJSON struct {
		Name   string `json:"name"`
		State  string `json:"state"`
		Detail string `json:"detail"`
		Fix    string `json:"fix,omitempty"`
	}
	type targetJSON struct {
		Target    string `json:"target"`
		Buildable bool   `json:"buildable"`
		Toolchain string `json:"toolchain,omitempty"`
		Detail    string `json:"detail,omitempty"`
	}
	out := struct {
		Version string       `json:"version"`
		Host    string       `json:"host"`
		Arch    string       `json:"arch"`
		Checks  []checkJSON  `json:"checks"`
		Targets []targetJSON `json:"targets"`
	}{Version: "1", Host: rep.HostOS, Arch: rep.HostArch}

	for _, c := range rep.Checks {
		out.Checks = append(out.Checks, checkJSON{Name: c.Name, State: string(c.Status), Detail: c.Detail, Fix: c.Fix})
	}
	for _, t := range SupportedTargets(rep) {
		out.Targets = append(out.Targets, targetJSON{
			Target: t.GOOS + "/" + t.GOARCH, Buildable: t.Available,
			Toolchain: t.Toolchain, Detail: t.Detail,
		})
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw) + "\n", nil
}
