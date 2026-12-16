package cppbuild

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/bishopfox/sliver/protobuf/clientpb"
)

// target describes how to configure CMake for one (goos, goarch, format) tuple.
type target struct {
	// configureArgs are extra cmake -D / -G / -A arguments.
	configureArgs []string
	// artifact names to look for, in order of preference.
	names []string
	// ext is the extension appended to the collected artifact name.
	ext string
	// toolchain is the name the capability probe uses for the chosen path; it is reported back so the
	// operator can see which of several possible toolchains actually built the artifact.
	toolchain string
	// toolchainPath is the binary the probe resolved for that toolchain. The build passes its directory to
	// the toolchain file and to the child's PATH, so "the doctor found it" and "the build can use it" cannot
	// disagree again.
	toolchainPath string
}

func (t target) extension(config *clientpb.ImplantConfig) string {
	if config.Extension != "" {
		return config.Extension
	}
	return t.ext
}

// targetEntry is one row of the catalog: "on <host>, goos/goarch is built with <toolchain> using
// <these cmake arguments>".
//
// This replaces a nested switch on (goos, host, goarch). The switch made adding a channel a matter of
// editing control flow in three places, and the set of reachable combinations was impossible to list
// without reading it. As a table it can be printed, tested, and kept in step with host.go's probe.
type targetEntry struct {
	goos      string
	goarch    string
	hostOS    string
	toolchain string   // matches the Name in toolchainProbe
	args      []string // cmake arguments, toolchain file included
	ext       string   // artifact extension for this target (exe/shared both covered by format)
	note      string   // why this channel exists, shown in --list-targets style output
}

// artifactExt returns the extension for the requested format on this target.
func (e targetEntry) artifactExt(format Format) string {
	if format == FormatShared {
		switch e.goos {
		case "windows":
			return ".dll"
		case "linux":
			return ".so"
		}
	}
	return e.ext
}

func toolchainFile(opts Options, name string) string {
	return "-DCMAKE_TOOLCHAIN_FILE=" + filepath.Join(opts.SourceDir, "cmake", "toolchains", name)
}

// catalog lists every reachable channel. Adding a toolchain means adding rows here, not editing a
// control-flow tree; host.go's toolchainsFor() decides which row is actually usable on this machine.
func catalog(opts Options) []targetEntry {
	return []targetEntry{
		// --- Windows host -------------------------------------------------
		{goos: "windows", goarch: "amd64", hostOS: "windows", toolchain: "msvc",
			args: []string{"-G", "Visual Studio 17 2022", "-A", "x64"}, ext: ".exe",
			note: "native MSVC, multi-config generator"},
		{goos: "windows", goarch: "386", hostOS: "windows", toolchain: "msvc-x86",
			args: []string{"-G", "Visual Studio 17 2022", "-A", "Win32"}, ext: ".exe",
			note: "native MSVC, 32-bit toolset required"},
		{goos: "windows", goarch: "arm64", hostOS: "windows", toolchain: "msvc-arm64",
			args: []string{"-G", "Visual Studio 17 2022", "-A", "ARM64"}, ext: ".exe",
			note: "native MSVC, ARM64 component required"},
		{goos: "windows", goarch: "amd64", hostOS: "windows", toolchain: "clang-cl",
			args: []string{"-G", "Ninja", toolchainFile(opts, "windows-clang-cl.cmake")}, ext: ".exe",
			note: "MSVC ABI with the clang front end; needs LLVM and the MSVC headers"},
		{goos: "windows", goarch: "amd64", hostOS: "windows", toolchain: "mingw",
			args: []string{"-G", "Ninja", toolchainFile(opts, "windows-mingw-native.cmake")}, ext: ".exe",
			note: "MinGW-w64 on a Windows host: no CFG-instrumented MSVC static CRT (Donut/migrate safe)"},
		{goos: "linux", goarch: "amd64", hostOS: "windows", toolchain: "zig",
			args: []string{"-G", "Ninja", toolchainFile(opts, "windows-zig-linux.cmake"),
				"-DSLIVER_TARGET_ARCH=amd64"}, ext: "",
			note: "zig cc; the only Windows-host path to an ELF"},
		{goos: "linux", goarch: "arm64", hostOS: "windows", toolchain: "zig",
			args: []string{"-G", "Ninja", toolchainFile(opts, "windows-zig-linux.cmake"),
				"-DSLIVER_TARGET_ARCH=arm64"}, ext: "",
			note: "zig cc; aarch64 ELF from a Windows host"},

		// --- Linux host ---------------------------------------------------
		{goos: "windows", goarch: "amd64", hostOS: "linux", toolchain: "mingw",
			args: []string{"-G", "Ninja", toolchainFile(opts, "linux-mingw-w64.cmake"),
				"-DSLIVER_TARGET_ARCH=amd64"}, ext: ".exe",
			note: "minimal dependency (apt install mingw-w64), MinGW ABI"},
		{goos: "windows", goarch: "386", hostOS: "linux", toolchain: "mingw",
			args: []string{"-G", "Ninja", toolchainFile(opts, "linux-mingw-w64.cmake"),
				"-DSLIVER_TARGET_ARCH=x86"}, ext: ".exe",
			note: "32-bit PE from a Linux host; needs i686-w64-mingw32-gcc"},
		{goos: "windows", goarch: "arm64", hostOS: "linux", toolchain: "mingw",
			args: []string{"-G", "Ninja", toolchainFile(opts, "linux-mingw-w64.cmake"),
				"-DSLIVER_TARGET_ARCH=arm64"}, ext: ".exe",
			note: "arm64 PE via MinGW (MSVC ABI arm64 cross does not exist); needs aarch64-w64-mingw32-gcc"},
		{goos: "windows", goarch: "amd64", hostOS: "linux", toolchain: "clang-cl-xwin",
			args: []string{"-G", "Ninja", toolchainFile(opts, "linux-clang-cl-xwin.cmake"),
				"-DSLIVER_TARGET_ARCH=amd64"}, ext: ".exe",
			note: "MSVC ABI without wine or a Windows machine; needs xwin"},
		{goos: "linux", goarch: "amd64", hostOS: "linux", toolchain: "gcc",
			args: []string{"-G", "Ninja"}, ext: "",
			note: "native build"},
		{goos: "linux", goarch: "amd64", hostOS: "linux", toolchain: "clang",
			args: []string{"-G", "Ninja", "-DCMAKE_C_COMPILER=clang", "-DCMAKE_CXX_COMPILER=clang++"}, ext: "",
			note: "native build with clang"},
		{goos: "linux", goarch: "amd64", hostOS: "linux", toolchain: "musl-gcc",
			args: []string{"-G", "Ninja", "-DCMAKE_C_COMPILER=musl-gcc", "-DSLIVER_TGT_LIBC=musl"}, ext: "",
			note: "musl static build: smallest artifact, no glibc dependency"},
		{goos: "linux", goarch: "arm64", hostOS: "linux", toolchain: "aarch64-gcc",
			args: []string{"-G", "Ninja", toolchainFile(opts, "linux-aarch64-cross.cmake")}, ext: "",
			note: "aarch64 cross; run tests under qemu if installed"},
	}
}

// toolchainCandidates reports the toolchain names the catalog offers for a target on a host, in
// preference order. host.go probes the same names, so "reachable" and "buildable" cannot drift apart.
func toolchainCandidates(hostOS, goos, goarch string) []string {
	var names []string
	for _, e := range catalog(Options{}) {
		if e.hostOS == hostOS && e.goos == goos && e.goarch == goarch {
			names = append(names, e.toolchain)
		}
	}
	return names
}

// resolveTarget maps the Go-side GOOS/GOARCH/Format onto a CMake invocation.
//
// It walks the catalog in order and returns the first row whose toolchain this host can actually use.
// RequireTarget() has already refused the call when nothing is usable, so reaching the fall-through
// here means the catalog and the probe disagree - which is worth an explicit error rather than a
// silently wrong build.
func resolveTarget(goos, goarch string, format Format, opts Options) (target, error) {
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	switch goos {
	case "windows", "linux":
	case "darwin":
		return target{}, fmt.Errorf("cppbuild: darwin targets are not supported yet")
	default:
		return target{}, fmt.Errorf("cppbuild: unsupported GOOS %q", goos)
	}

	artifact := artifactName(format)
	// An explicit toolchain is a hard requirement: silently falling back would report success while the
	// operator believes a different toolchain built the artifact.
	forced := strings.TrimSpace(opts.Toolchain)
	var forcedNames []string
	if forced != "" {
		for _, e := range catalog(opts) {
			if e.hostOS == runtime.GOOS && e.goos == goos && e.goarch == goarch {
				forcedNames = append(forcedNames, e.toolchain)
			}
		}
		found := false
		for _, name := range forcedNames {
			if name == forced {
				found = true
			}
		}
		if !found {
			return target{}, fmt.Errorf("cppbuild: toolchain %q is not a path to %s/%s on %s; available: %v",
				forced, goos, goarch, runtime.GOOS, forcedNames)
		}
	}

	var tried []string
	for _, e := range catalog(opts) {
		if e.hostOS != runtime.GOOS || e.goos != goos || e.goarch != goarch {
			continue
		}
		if forced != "" && e.toolchain != forced {
			continue
		}
		if !toolchainUsable(runtime.GOOS, goos, goarch, e.toolchain) {
			tried = append(tried, e.toolchain)
			continue
		}
		ext := e.artifactExt(format)
		toolPath, _, _ := DiscoveredTool(e.toolchain)
		return target{
			configureArgs: e.args,
			names:         []string{artifact + ext},
			ext:           ext,
			toolchain:     e.toolchain,
			toolchainPath: toolPath,
		}, nil
	}

	if forced != "" {
		return target{}, fmt.Errorf("cppbuild: requested toolchain %q cannot be used for %s/%s here (not installed?); "+
			"see docs/refactor/73-build-env-guidance.md", forced, goos, goarch)
	}
	if len(tried) == 0 {
		return target{}, fmt.Errorf("cppbuild: no toolchain path from %s to %s/%s (see docs/refactor/71-plan-build-pipeline.md)",
			runtime.GOOS, goos, goarch)
	}
	return target{}, fmt.Errorf("cppbuild: %s/%s not buildable here; none of %v is installed (see docs/refactor/73-build-env-guidance.md)",
		goos, goarch, tried)
}

// toolchainUsable asks the capability probe about one specific toolchain.
func toolchainUsable(hostOS, goos, goarch, want string) bool {
	for _, tc := range toolchainsFor(hostOS, goos, goarch) {
		if tc.Name != want {
			continue
		}
		ok, _ := tc.check()
		return ok
	}
	return false
}

func artifactName(format Format) string {
	// CMake target name is "implant" for both formats.
	return "implant"
}

// locateArtifact finds the freshly built binary inside the CMake build tree.
func locateArtifact(cmakeDir string, tgt target) (string, error) {
	searchDirs := []string{
		filepath.Join(cmakeDir, "bin"),
		filepath.Join(cmakeDir, "bin", "Release"),
		filepath.Join(cmakeDir, "bin", "Debug"),
		cmakeDir,
		filepath.Join(cmakeDir, "Release"),
	}
	for _, dir := range searchDirs {
		for _, name := range tgt.names {
			candidate := filepath.Join(dir, name)
			if info, err := statFile(candidate); err == nil && info > 0 {
				return candidate, nil
			}
		}
	}
	// Fall back to a glob so renamed outputs still resolve.
	for _, dir := range searchDirs {
		matches, _ := filepath.Glob(filepath.Join(dir, "implant*"))
		for _, m := range matches {
			if info, err := statFile(m); err == nil && info > 0 {
				return m, nil
			}
		}
	}
	return "", fmt.Errorf("cppbuild: artifact not found under %s", cmakeDir)
}

// TargetsText renders the target table for the client (--list-targets).
func TargetsText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "host: %s/%s\n\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "%-18s %-9s %-14s %s\n", "target", "buildable", "toolchain", "detail")
	for _, t := range SupportedTargets(ProbeHost()) {
		avail := "no"
		if t.Available {
			avail = "yes"
		}
		fmt.Fprintf(&b, "%-18s %-9s %-14s %s\n", t.GOOS+"/"+t.GOARCH, avail, t.Toolchain, t.Detail)
	}
	b.WriteString("\nforce one with --toolchain=<name>; guidance: docs/refactor/73-build-env-guidance.md\n")
	return b.String()
}

// DoctorText renders the full environment report for the client (--doctor).
func DoctorText() string {
	return FormatReport(ProbeHost())
}

// generatorOf extracts the -G value from a row's cmake arguments.
func generatorOf(args []string) string {
	for i, arg := range args {
		if arg == "-G" && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(arg, "-G") && len(arg) > 2 {
			return strings.TrimPrefix(arg, "-G")
		}
	}
	return ""
}

// TargetsJSON is the target table as JSON: same facts as TargetsText, for scripts.
func TargetsJSON() string {
	rep := ProbeHost()
	type row struct {
		Target    string `json:"target"`
		Buildable bool   `json:"buildable"`
		Toolchain string `json:"toolchain,omitempty"`
		Detail    string `json:"detail,omitempty"`
	}
	out := struct {
		Version string `json:"version"`
		Host    string `json:"host"`
		Arch    string `json:"arch"`
		Targets []row  `json:"targets"`
	}{Version: "1", Host: rep.HostOS, Arch: rep.HostArch}
	for _, t := range SupportedTargets(rep) {
		out.Targets = append(out.Targets, row{Target: t.GOOS + "/" + t.GOARCH, Buildable: t.Available,
			Toolchain: t.Toolchain, Detail: t.Detail})
	}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return "{\"error\":\"" + err.Error() + "\"}"
	}
	return string(raw) + "\n"
}
