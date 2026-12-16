// Package cppbuild: host capability probing.
//
// generate-cpp has to answer "can this machine build that target, and with what" *before* it touches
// the disk. Until now the answer was discovered by starting a build and reading the wreckage: a
// missing zig showed up as "cmake -S: exit status 1" several minutes later.
//
// The model mirrors the reference matrix's doctor: every component is PASS, WARN or FAIL with a fix
// command. A target is buildable when its first toolchain in the chain is PASS.
package cppbuild

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// CheckStatus is the verdict for one component.
type CheckStatus string

const (
	StatusPass CheckStatus = "PASS"
	StatusWarn CheckStatus = "WARN"
	StatusFail CheckStatus = "FAIL"
)

// Check is one line of the environment report.
type Check struct {
	Name   string      `json:"name"`
	Status CheckStatus `json:"status"`
	Detail string      `json:"detail"` // version or path, or what is missing
	Fix    string      `json:"fix"`    // copy-pasteable remedy, empty when status is PASS
}

// HostReport is the full capability picture for this machine.
type HostReport struct {
	HostOS   string  `json:"host_os"`
	HostArch string  `json:"host_arch"`
	Checks   []Check `json:"checks"`
}

// toolchainProbe describes one way to reach a target.
type toolchainProbe struct {
	Name string // human name, also what the operator can force
	Tool string // the binary or directory the probe looks for
	Fix  string // what to do when it is missing
	// check reports the version/path detail and whether the tool is usable.
	check func() (bool, string)
}

// hostRejectReason explains why a discovered binary cannot run on this host, or "" when it can.
//
// The case that produced this: a server running inside WSL picked up ninja.exe from a Windows Visual Studio
// directory that had been added to SLIVER_TOOL_PATHS. CMake accepted it as CMAKE_MAKE_PROGRAM and then failed
// with "ninja: fatal: CreateProcess: The system cannot find the path specified" - a message that says nothing
// about the actual mistake. A Windows executable (or script) is never the right answer on a non-Windows host.
func hostRejectReason(path string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".bat", ".cmd", ".ps1", ".com", ".msi", ".dll":
		return "Windows binary (this host is " + runtime.GOOS + ")"
	}
	// An extensionless Windows binary is still a Windows binary; two bytes settle it.
	if f, err := os.Open(path); err == nil {
		var head [2]byte
		if n, _ := f.Read(head[:]); n == 2 && head[0] == 'M' && head[1] == 'Z' {
			f.Close()
			return "Windows binary (this host is " + runtime.GOOS + ")"
		}
		f.Close()
	}
	return ""
}

var (
	rejectedMu    sync.Mutex
	rejectedTools []string
)

// noteRejected records a discovered tool that was skipped, so the operator can be told what was found and why it
// was not used. Silence here looks like "the tool is not installed", which is a different problem with a
// different fix.
func noteRejected(path, reason string) {
	rejectedMu.Lock()
	defer rejectedMu.Unlock()
	for _, entry := range rejectedTools {
		if strings.HasPrefix(entry, path+" ") {
			return
		}
	}
	rejectedTools = append(rejectedTools, path+" - "+reason)
}

// HostRejections lists tools discovered but not usable on this host (most recent run wins).
func HostRejections() []string {
	rejectedMu.Lock()
	defer rejectedMu.Unlock()
	out := make([]string, len(rejectedTools))
	copy(out, rejectedTools)
	return out
}

// ResetRejections clears the record before a new discovery pass.
func ResetRejections() {
	rejectedMu.Lock()
	defer rejectedMu.Unlock()
	rejectedTools = nil
}

func lookTool(names ...string) (string, bool) {
	for _, n := range names {
		p, err := exec.LookPath(n)
		if err != nil {
			continue
		}
		if reason := hostRejectReason(p); reason != "" {
			noteRejected(p, reason)
			continue
		}
		return p, true
	}
	return "", false
}

// toolSearchDirs returns the extra directories to look in besides PATH.
//
// The server runs with whatever environment it was started from, which is rarely the shell the operator
// used to verify the tools by hand: zig installed under D:\dev\CMake\zig is "configured" from the
// operator's point of view and invisible to the server. SLIVER_TOOL_PATHS (semicolon separated) is the
// supported way to bridge that gap; the conventional install locations below cover the common cases so
// a fresh install usually works without any configuration.
func toolSearchDirs() []string {
	var dirs []string
	for _, entry := range strings.Split(os.Getenv("SLIVER_TOOL_PATHS"), string(os.PathListSeparator)) {
		if e := strings.TrimSpace(entry); e != "" {
			dirs = append(dirs, e)
		}
	}
	dirs = append(dirs, toolPathsFromFiles()...)
	// Per-tool hints already exist; honour them here so one mechanism covers every tool.
	for _, env := range []string{"SLIVER_ZIG_BIN", "SLIVER_LLVM_BIN", "SLIVER_CLANG_CL_BIN", "SLIVER_MINGW_BIN"} {
		if v := strings.TrimSpace(os.Getenv(env)); v != "" {
			dirs = append(dirs, v)
		}
	}
	// Conventional locations. These are guesses, so they are only ever additive: a hit here still has to
	// pass the tool's own --version check.
	if runtime.GOOS == "windows" {
		for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), `C:\`} {
			if root == "" {
				continue
			}
			dirs = append(dirs,
				filepath.Join(root, "zig"),
				filepath.Join(root, "LLVM", "bin"),
				filepath.Join(root, "msys64", "ucrt64", "bin"),
				filepath.Join(root, "msys64", "mingw64", "bin"),
			)
		}
	} else {
		dirs = append(dirs, "/usr/local/bin", "/usr/bin", "/opt/zig", "/opt/llvm/bin")
	}
	return dirs
}

// toolPathFiles lists where a directory list may be kept. Environment variables are the first choice, but
// a server started from an IDE does not get the environment the operator used: the run configuration has
// its own, and asking someone to edit it for every tool is how "I installed zig" and "the server cannot
// see zig" coexist. A file travels with the machine instead.
func toolPathFiles() []string {
	var files []string
	if exe, err := os.Executable(); err == nil {
		files = append(files, filepath.Join(filepath.Dir(exe), "sliver-cpp-tools.txt"))
	}
	if cwd, err := os.Getwd(); err == nil {
		files = append(files, filepath.Join(cwd, "sliver-cpp-tools.txt"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		files = append(files, filepath.Join(home, ".sliver", "cpp-tool-paths.txt"))
	}
	return files
}

// toolPathsFromFiles reads every existing path file. Format: one directory per line, '#' comments and
// blank lines ignored. Unreadable files are skipped silently - a missing file is the normal case.
func toolPathsFromFiles() []string {
	var dirs []string
	seen := map[string]bool{}
	for _, file := range toolPathFiles() {
		raw, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			entry := strings.TrimSpace(line)
			if entry == "" || strings.HasPrefix(entry, "#") {
				continue
			}
			if seen[entry] {
				continue
			}
			seen[entry] = true
			dirs = append(dirs, entry)
		}
	}
	return dirs
}

// findInTree looks for a tool inside a configured root, including its subdirectories.
//
// "Set the build directory once, then find the tools inside it" is how an operator thinks about it: they
// have D:\dev\CMake with zig, llvm, mingw and ninja side by side, and naming every leaf directory in a
// config file is busywork. The walk is bounded: depth 3 and a skip list, so pointing at C:\ cannot turn a
// doctor call into a filesystem scan.
func findInTree(root string, names ...string) (string, bool) {
	const maxDepth = 3
	skip := map[string]bool{
		".git": true, "node_modules": true, ".cache": true, "cache": true,
		"Windows": true, "System32": true, "$Recycle.Bin": true, "AppData": true,
		"ProgramData": true, "packages": true, "tmp": true, "Temp": true,
	}
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", false
	}

	type entry struct {
		dir   string
		depth int
	}
	queue := []entry{{root, 0}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		if p, ok := findIn([]string{cur.dir}, names...); ok {
			return p, true
		}
		if cur.depth >= maxDepth {
			continue
		}
		children, err := os.ReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, child := range children {
			if !child.IsDir() || skip[child.Name()] {
				continue
			}
			queue = append(queue, entry{filepath.Join(cur.dir, child.Name()), cur.depth + 1})
		}
	}
	return "", false
}

// findTool looks on PATH first, then directly in each configured root, then inside those roots.
// The three steps are reported separately so the doctor output can say which one hit.
func findTool(names ...string) (path string, ok bool, where string) {
	if p, found := lookTool(names...); found {
		return p, true, "PATH"
	}
	roots := toolSearchDirs()
	if p, found := findIn(roots, names...); found {
		return p, true, "configured root"
	}
	for _, root := range roots {
		if p, found := findInTree(root, names...); found {
			return p, true, "under " + root
		}
	}
	return "", false, ""
}

// findIn checks a list of directories for one of the given names. Tools like cl.exe are installed but
// not on PATH (vcvars adds them per-shell), so a PATH-only probe reports a capable machine as unable
// to build anything - which is exactly what the first version did.
func findIn(dirs []string, names ...string) (string, bool) {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, n := range names {
			candidate := filepath.Join(dir, n)
			if info, err := os.Stat(candidate); err != nil || info.IsDir() {
				continue
			}
			if reason := hostRejectReason(candidate); reason != "" {
				noteRejected(candidate, reason)
				continue
			}
			return candidate, true
		}
	}
	return "", false
}

// vswherePath is the documented way to locate a Visual Studio installation without guessing paths.
func vswherePath() string {
	pf := os.Getenv("ProgramFiles(x86)")
	if pf == "" {
		pf = `C:\Program Files (x86)`
	}
	return filepath.Join(pf, "Microsoft Visual Studio", "Installer", "vswhere.exe")
}

// findMSVC locates cl.exe the way the build does: through vswhere, not through PATH.
func findMSVC() (string, bool) {
	vs := vswherePath()
	if _, err := os.Stat(vs); err == nil {
		out, err := exec.Command(vs, "-latest", "-products", "*",
			"-requires", "Microsoft.VisualStudio.Component.VC.Tools.x86.x64",
			"-property", "installationPath").Output()
		if err == nil {
			root := strings.TrimSpace(string(out))
			if root != "" {
				tools := filepath.Join(root, "VC", "Tools", "MSVC")
				entries, _ := os.ReadDir(tools)
				// Newest toolset first: the directory names sort by version.
				for i := len(entries) - 1; i >= 0; i-- {
					if !entries[i].IsDir() {
						continue
					}
					bin := filepath.Join(tools, entries[i].Name(), "bin", "Hostx64", "x64")
					if p, ok := findIn([]string{bin}, "cl.exe"); ok {
						return p, true
					}
				}
			}
		}
	}
	// A developer shell (vcvars already run) is the other legitimate case.
	return lookTool("cl.exe")
}

// clangCLDirs covers PATH, the LLVM installer default, the copy Visual Studio ships, and an explicit
// override for portable layouts.
func clangCLDirs() []string {
	dirs := []string{os.Getenv("SLIVER_CLANG_CL_BIN")}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		dirs = append(dirs, filepath.Join(pf, "LLVM", "bin"))
	}
	if pf := os.Getenv("ProgramFiles(x86)"); pf != "" {
		dirs = append(dirs, filepath.Join(pf, "Microsoft Visual Studio", "2022",
			"BuildTools", "VC", "Tools", "Llvm", "x64", "bin"))
		dirs = append(dirs, filepath.Join(pf, "Microsoft Visual Studio", "2022",
			"Community", "VC", "Tools", "Llvm", "x64", "bin"))
	}
	return dirs
}

// msvcToolsetDir returns the newest MSVC toolset root (.../VC/Tools/MSVC/<ver>), or "".
func msvcToolsetDir() string {
	vs := vswherePath()
	if _, err := os.Stat(vs); err != nil {
		return ""
	}
	out, err := exec.Command(vs, "-latest", "-products", "*",
		"-requires", "Microsoft.VisualStudio.Component.VC.Tools.x86.x64",
		"-property", "installationPath").Output()
	if err != nil {
		return ""
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return ""
	}
	tools := filepath.Join(root, "VC", "Tools", "MSVC")
	entries, _ := os.ReadDir(tools)
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].IsDir() {
			return filepath.Join(tools, entries[i].Name())
		}
	}
	return ""
}

// hasMSVCArch reports whether the installed toolset carries libraries for the given target arch.
// cl.exe itself is the same binary for every target; the ARM64 component is what may be missing, and
// reporting arm64 as buildable without it produces a link failure much later.
func hasMSVCArch(arch string) (bool, string) {
	toolset := msvcToolsetDir()
	if toolset == "" {
		return false, "MSVC toolset not found"
	}
	lib := filepath.Join(toolset, "lib", arch)
	if info, err := os.Stat(lib); err != nil || !info.IsDir() {
		return false, "no " + arch + " libraries in " + toolset + " (install the " + arch + " build tools component)"
	}
	return true, lib
}

func findClangCL() (string, bool) {
	if p, ok := lookTool("clang-cl", "clang-cl.exe"); ok {
		return p, true
	}
	if p, ok := findIn(clangCLDirs(), "clang-cl.exe", "clang-cl"); ok {
		return p, true
	}
	p, ok, _ := findTool("clang-cl", "clang-cl.exe")
	return p, ok
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

// semverAtLeast pulls the first x.y(.z) out of a version string and compares it.
func semverAtLeast(out string, major, minor int) bool {
	re := regexp.MustCompile(`(\d+)\.(\d+)`)
	m := re.FindStringSubmatch(out)
	if m == nil {
		return false
	}
	var ma, mi int
	fmt.Sscanf(m[1], "%d", &ma)
	fmt.Sscanf(m[2], "%d", &mi)
	if ma != major {
		return ma > major
	}
	return mi >= minor
}

// probeCMake is a hard requirement for every target: without it nothing builds.
func probeCMake() (bool, string) {
	p, ok := lookTool("cmake")
	if !ok {
		return false, "not found"
	}
	out, err := exec.Command(p, "--version").CombinedOutput()
	if err != nil {
		return false, "cannot run: " + err.Error()
	}
	if !semverAtLeast(string(out), 3, 25) {
		return false, firstLine(string(out)) + " (need >= 3.25)"
	}
	return true, firstLine(string(out)) + " (" + p + ")"
}

func probeNinja() (bool, string) {
	p, ok := lookTool("ninja")
	if !ok {
		return false, "not found"
	}
	out, err := exec.Command(p, "--version").CombinedOutput()
	if err != nil {
		return false, "cannot run: " + err.Error()
	}
	return true, firstLine(string(out)) + " (" + p + ")"
}

func probeSimple(tool string, args ...string) func() (bool, string) {
	return func() (bool, string) {
		p, ok, where := findTool(tool, tool+".exe")
		if !ok {
			return false, "not found (PATH, then roots: " + strings.Join(toolSearchDirs(), ", ") + ")"
		}
		_ = where
		if len(args) == 0 {
			return true, p
		}
		out, err := exec.Command(p, args...).CombinedOutput()
		if err != nil {
			return true, p // present, version unknown
		}
		return true, firstLine(string(out)) + " (" + p + ")"
	}
}

// probeZig needs a version check: 0.11 and older lack complete glibc support and fail with
// "unable to find libc" deep into a build.
func probeZig() (bool, string) {
	p := ""
	if dir := os.Getenv("SLIVER_ZIG_BIN"); dir != "" {
		candidate := filepath.Join(dir, "zig")
		if runtime.GOOS == "windows" {
			candidate += ".exe"
		}
		if _, err := os.Stat(candidate); err == nil {
			p = candidate
		}
	}
	if p == "" {
		found, ok, where := findTool("zig", "zig.exe")
		if !ok {
			return false, "not found (PATH, then roots: " + strings.Join(toolSearchDirs(), ", ") + ")"
		}
		p = found
		_ = where
	}
	out, err := exec.Command(p, "version").CombinedOutput()
	if err != nil {
		return false, "cannot run: " + err.Error()
	}
	if !semverAtLeast(string(out), 0, 13) {
		return false, firstLine(string(out)) + " (need >= 0.13)"
	}
	return true, firstLine(string(out)) + " (" + p + ")"
}

// probeXwin looks for the SDK layout, not just an executable: xwin ships data, and a half-splatted
// directory fails much later with a confusing missing-header error.
func probeXwin() (bool, string) {
	root := os.Getenv("XWIN_ROOT")
	if root == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, "xwin")
	}
	crt := filepath.Join(root, "crt", "include")
	sdk := filepath.Join(root, "sdk", "include", "ucrt", "stdio.h")
	if _, err := os.Stat(crt); err != nil {
		return false, "no xwin data at " + root
	}
	if _, err := os.Stat(sdk); err != nil {
		return false, "xwin data incomplete at " + root + " (missing sdk/include/ucrt/stdio.h)"
	}
	return true, root
}

// toolchainsFor returns the probe chain for a target on this host, most preferred first.
func toolchainsFor(hostOS, goos, goarch string) []toolchainProbe {
	switch {
	case hostOS == "windows" && goos == "windows":
		if goarch == "arm64" {
			// The x64 cl.exe is always present; the arm64 libs are a separate component, so the
			// probe has to look at the libraries rather than at the compiler.
			return []toolchainProbe{
				{Name: "msvc-arm64", Tool: "cl.exe",
					Fix:   "install the ARM64 build tools component (MSVC v143 ARM64)",
					check: func() (bool, string) { return hasMSVCArch("arm64") }},
			}
		}
		if goarch == "386" {
			return []toolchainProbe{
				{Name: "msvc-x86", Tool: "cl.exe",
					Fix:   "install the x86 build tools component (MSVC v143 x86/x64)",
					check: func() (bool, string) { return hasMSVCArch("x86") }},
			}
		}
		return []toolchainProbe{
			{Name: "msvc", Tool: "cl.exe",
				Fix: "install the VC.Tools.x86.x64 component (vs_BuildTools.exe --add ...)",
				check: func() (bool, string) {
					if p, ok := findMSVC(); ok {
						return true, p
					}
					return false, "cl.exe not found (looked via vswhere and PATH)"
				}},
			{Name: "clang-cl", Tool: "clang-cl",
				Fix: "install LLVM (winget install LLVM.LLVM); VS also ships one under VC/Tools/Llvm",
				check: func() (bool, string) {
					if p, ok := findClangCL(); ok {
						return true, p
					}
					return false, "clang-cl not found (PATH, LLVM install dir, VS Llvm dir)"
				}},
			{Name: "mingw", Tool: "x86_64-w64-mingw32-gcc.exe",
				Fix:   "install MinGW-w64 (x86_64); set SLIVER_MINGW_BIN or SLIVER_TOOL_PATHS to its bin dir",
				check: probeSimple("x86_64-w64-mingw32-gcc.exe")},
		}
	case hostOS == "windows" && goos == "linux":
		return []toolchainProbe{
			{Name: "zig", Tool: "zig",
				Fix:   "install zig >= 0.13, or set SLIVER_ZIG_BIN / SLIVER_TOOL_PATHS to its directory",
				check: probeZig},
		}
	case hostOS == "linux" && goos == "windows":
		// One probe per architecture: the i686 and aarch64 cross compilers are separate packages, and a host
		// with only x86_64 support must say so for the other two rather than reporting "mingw PASS".
		prefix := mingwPrefix(goarch)
		return []toolchainProbe{
			{Name: "mingw", Tool: prefix + "-gcc",
				Fix:   "sudo apt install mingw-w64 (x86_64/i686); the aarch64 target needs aarch64-w64-mingw32-gcc",
				check: probeSimple(prefix + "-gcc")},
			{Name: "clang-cl-xwin", Tool: "clang-cl", Fix: "sudo apt install clang lld llvm && xwin splat --output ~/xwin",
				check: func() (bool, string) {
					ok, detail := probeSimple("clang-cl")()
					if !ok {
						return false, detail
					}
					xok, xdetail := probeXwin()
					if !xok {
						return false, detail + "; " + xdetail
					}
					return true, detail + " + xwin " + xdetail
				}},
		}
	case hostOS == "linux" && goos == "linux":
		if goarch == "arm64" {
			return []toolchainProbe{
				{Name: "aarch64-gcc", Tool: "aarch64-linux-gnu-gcc", Fix: "sudo apt install gcc-aarch64-linux-gnu",
					check: probeSimple("aarch64-linux-gnu-gcc")},
				{Name: "zig", Tool: "zig", Fix: "install zig >= 0.13", check: probeZig},
			}
		}
		return []toolchainProbe{
			{Name: "gcc", Tool: "gcc", Fix: "sudo apt install build-essential", check: probeSimple("gcc")},
			{Name: "clang", Tool: "clang", Fix: "sudo apt install clang", check: probeSimple("clang")},
			// musl is listed last on purpose: it produces the smallest and most portable artifact, but it is a
			// deliberate choice (different libc), not the thing to fall back to silently.
			{Name: "musl-gcc", Tool: "musl-gcc", Fix: "sudo apt install musl-tools", check: probeSimple("musl-gcc")},
		}
	}
	return nil
}

// ProbeHost builds the capability report. It never fails: a missing tool is a WARN, and the caller
// decides whether the requested target is reachable.
func ProbeHost() HostReport {
	rep := HostReport{HostOS: runtime.GOOS, HostArch: runtime.GOARCH}

	add := func(name string, hard bool, probe func() (bool, string), fix string) {
		ok, detail := probe()
		status := StatusPass
		if !ok {
			if hard {
				status = StatusFail
			} else {
				status = StatusWarn
			}
		}
		c := Check{Name: name, Status: status, Detail: detail}
		if !ok {
			c.Fix = fix
		}
		rep.Checks = append(rep.Checks, c)
	}

	add("cmake", true, probeCMake, "apt install cmake / winget install Kitware.CMake (>= 3.25)")
	add("ninja", false, probeNinja, "apt install ninja-build / winget install Ninja-build.Ninja")
	add("msvc (cl.exe)", false, func() (bool, string) {
		if p, ok := findMSVC(); ok {
			return true, p
		}
		return false, "not found via vswhere or PATH"
	}, "Windows: install the VC.Tools.x86.x64 component (vs_BuildTools.exe --add ...)")
	add("clang-cl", false, func() (bool, string) {
		if p, ok := findClangCL(); ok {
			return true, p
		}
		return false, "not found in PATH, LLVM install dir or VS Llvm dir"
	}, "Windows: winget install LLVM.LLVM   Linux: apt install clang")
	add("zig", false, probeZig,
		"winget install zig.zig (>= 0.13), or point SLIVER_ZIG_BIN / SLIVER_TOOL_PATHS at the directory that holds zig.exe")
	add("mingw-w64 (x86_64)", false, probeSimple("x86_64-w64-mingw32-gcc"), "apt install mingw-w64")
	add("mingw-w64 (i686)", false, probeSimple("i686-w64-mingw32-gcc"), "apt install mingw-w64")
	add("mingw-w64 (arm64)", false, probeSimple("aarch64-w64-mingw32-gcc"),
		"install the aarch64-w64-mingw32 cross compiler (mingw-w64 arm64); MSVC ABI arm64 cross is not possible")
	add("aarch64 cross", false, probeSimple("aarch64-linux-gnu-gcc"), "apt install gcc-aarch64-linux-gnu")
	add("musl-gcc", false, probeSimple("musl-gcc"), "apt install musl-tools")
	add("xwin", false, probeXwin, "cargo install xwin && xwin --accept-license splat --output ~/xwin")
	add("wine", false, probeSimple("wine"), "apt install wine (only needed to run cross-built tests)")

	return rep
}

// TargetSupport is one row of the "what can this machine build" table.
type TargetSupport struct {
	GOOS      string `json:"goos"`
	GOARCH    string `json:"goarch"`
	Available bool   `json:"available"`
	Toolchain string `json:"toolchain"`
	Detail    string `json:"detail"`
}

// SupportedTargets evaluates every target of interest against the host report.
func SupportedTargets(rep HostReport) []TargetSupport {
	type want struct{ goos, goarch string }
	wants := []want{
		{"windows", "amd64"}, {"windows", "386"}, {"windows", "arm64"},
		{"linux", "amd64"}, {"linux", "arm64"},
	}
	out := make([]TargetSupport, 0, len(wants))
	for _, w := range wants {
		row := TargetSupport{GOOS: w.goos, GOARCH: w.goarch}
		chain := toolchainsFor(rep.HostOS, w.goos, w.goarch)
		for _, tc := range chain {
			if ok, detail := tc.check(); ok {
				row.Available = true
				row.Toolchain = tc.Name
				row.Detail = detail
				break
			} else if row.Detail == "" {
				row.Detail = tc.Name + ": " + detail
			}
		}
		if !row.Available && len(chain) == 0 {
			row.Detail = "no toolchain path from " + rep.HostOS + " to " + w.goos + "/" + w.goarch
		}
		out = append(out, row)
	}
	return out
}

// RequireTarget is the gate the build runs first. It returns a fully formed refusal when the target
// cannot be built here, naming what is missing and how to get it - the caller adds it to the error.
func RequireTarget(goos, goarch string) error {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		return fmt.Errorf("cppbuild: this host (%s) has no supported toolchain path", runtime.GOOS)
	}
	for _, row := range SupportedTargets(ProbeHost()) {
		if row.GOOS != goos || row.GOARCH != goarch {
			continue
		}
		if row.Available {
			return nil
		}
		return fmt.Errorf("cppbuild: cannot build %s/%s on this %s host.\n  %s\n\n%s",
			goos, goarch, runtime.GOOS, row.Detail, RemediationText())
	}
	return fmt.Errorf("cppbuild: %s/%s is not a supported target", goos, goarch)
}

// FormatReport renders the environment report as the operator-facing table.
func FormatReport(rep HostReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "host: %s/%s\n", rep.HostOS, rep.HostArch)
	fmt.Fprintf(&b, "%-22s %-5s %s\n", "component", "state", "detail")
	for _, c := range rep.Checks {
		fmt.Fprintf(&b, "%-22s %-5s %s\n", c.Name, c.Status, c.Detail)
		if c.Fix != "" {
			fmt.Fprintf(&b, "%-22s %-5s %s\n", "", "", "fix: "+c.Fix)
		}
	}
	fmt.Fprintf(&b, "\n%-18s %-9s %-12s %s\n", "target", "buildable", "toolchain", "detail")
	for _, t := range SupportedTargets(rep) {
		avail := "no"
		if t.Available {
			avail = "yes"
		}
		fmt.Fprintf(&b, "%-18s %-9s %-12s %s\n", t.GOOS+"/"+t.GOARCH, avail, t.Toolchain, t.Detail)
	}
	return b.String()
}

// AddToolPath persists a directory to the operator's tool path file and reports which file was written.
//
// This exists because the natural first-run experience is "generate-cpp says a tool is missing, here is
// the directory it lives in" - and the answer has to survive a restart and work regardless of how the
// server was launched. Environment variables do not (an IDE run configuration has its own), so the
// setting is written to ~/.sliver/cpp-tool-paths.txt.
func AddToolPath(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", fmt.Errorf("cppbuild: empty tool path")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("cppbuild: invalid tool path %q: %w", dir, err)
	}
	info, statErr := os.Stat(abs)
	if statErr != nil || !info.IsDir() {
		return "", fmt.Errorf("cppbuild: %s is not a directory", abs)
	}

	// Home first (survives wherever the server is launched from), then next to the executable, then the
	// working directory. A host that denies writes under the user profile - which this product has run
	// into repeatedly - would otherwise make the setting impossible to persist at all.
	var tried []string
	for _, file := range toolPathFiles() {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			tried = append(tried, file+": "+err.Error())
			continue
		}
		existing, _ := os.ReadFile(file)
		lines := []string{}
		found := false
		for _, line := range strings.Split(string(existing), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.EqualFold(trimmed, abs) {
				found = true
			}
			lines = append(lines, trimmed)
		}
		if found {
			return file, nil // already configured here
		}
		lines = append(lines, abs)
		body := "# directories searched for build tools (zig, clang-cl, mingw, ...)\n" +
			"# one per line; subdirectories are searched too\n" + strings.Join(lines, "\n") + "\n"
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			tried = append(tried, file+": "+err.Error())
			continue
		}
		return file, nil
	}
	return "", fmt.Errorf("cppbuild: cannot persist the tool path (tried %s); set SLIVER_TOOL_PATHS instead",
		strings.Join(tried, "; "))
}

// ToolPathRoots returns the roots currently configured, for the report.
func ToolPathRoots() []string {
	return toolSearchDirs()
}

// DiscoveredTool returns the path of the binary a toolchain name resolves to, and its directory.
//
// The probe and the build have to share one source of truth. They did not: the doctor reported
// "zig PASS 0.13.0 (D:\\dev\\CMake\\zig\\zig.exe)" while the toolchain file refused to configure with
// "zig not found", because the toolchain only looks at PATH and -DSLIVER_ZIG_BIN and nothing passed the
// discovered directory on. Same for ninja: `-G Ninja` needs ninja on PATH, which a server started from an
// IDE does not have.
func DiscoveredTool(toolchain string) (path string, dir string, ok bool) {
	// MSVC and clang-cl are not found by name on PATH: one needs vswhere, the other lives in an install
	// directory. Without these two branches the most common Windows channel reports an empty path, and the
	// console announcement reads "toolchain : msvc ()" - which is how this was noticed.
	switch toolchain {
	case "msvc", "msvc-x86", "msvc-arm64":
		if p, found := findMSVC(); found {
			return p, filepath.Dir(p), true
		}
		return "", "", false
	case "clang-cl", "clang-cl-xwin":
		if p, found := findClangCL(); found {
			return p, filepath.Dir(p), true
		}
		return "", "", false
	}

	names := map[string][]string{
		"zig":         {"zig.exe", "zig"},
		"mingw":       {"x86_64-w64-mingw32-gcc.exe", "x86_64-w64-mingw32-gcc"},
		"aarch64-gcc": {"aarch64-linux-gnu-gcc"},
		"musl-gcc":    {"musl-gcc"},
		"gcc":         {"gcc"},
		"clang":       {"clang"},
		"ninja":       {"ninja.exe", "ninja"},
		"cmake":       {"cmake.exe", "cmake"},
	}[toolchain]
	if len(names) == 0 {
		return "", "", false
	}
	p, found, _ := findTool(names...)
	if !found {
		return "", "", false
	}
	return p, filepath.Dir(p), true
}

// BuildEnvironment is everything the build needs to know about where the tools are.
type BuildEnvironment struct {
	// ToolchainPath is the binary the chosen toolchain resolves to (for diagnostics).
	ToolchainPath string
	// ToolchainDir is the directory to hand to the toolchain file.
	ToolchainDir string
	// ExtraArgs are cmake -D arguments the toolchain file needs to find its compiler.
	ExtraArgs []string
	// PathDirs are directories to prepend to the child's PATH so cmake can find generators and helpers.
	PathDirs []string
}

// EnvironmentFor builds the environment for one target: where its compiler is, where ninja is, and which
// directories the child process needs on PATH.
//
// generator matters for CMAKE_MAKE_PROGRAM: handing ninja's path to the Visual Studio generator makes
// CMake build its own compiler-check project *with ninja* ("Run Build Command(s): ninja ... .vcxproj") and
// the check fails with "cl.exe is not able to compile a simple test program". Only single-config
// generators take a make program.
func EnvironmentFor(toolchain, generator string) BuildEnvironment {
	env := BuildEnvironment{}

	if p, dir, ok := DiscoveredTool(toolchain); ok {
		env.ToolchainPath = p
		env.ToolchainDir = dir
		env.PathDirs = append(env.PathDirs, dir)
		switch toolchain {
		case "zig":
			// windows-zig-linux.cmake takes the directory, not the binary.
			env.ExtraArgs = append(env.ExtraArgs, "-DSLIVER_ZIG_BIN="+dir)
		}
	}

	// Ninja: the generator needs it on PATH unless the cache is told where it is. Passing the path is
	// sturdier than relying on PATH, and it also covers a ninja that lives somewhere unusual - but only for
	// generators that use a make program at all.
	if singleConfig(generator) {
		if ninjaPath, _, ok := DiscoveredTool("ninja"); ok {
			env.PathDirs = append(env.PathDirs, filepath.Dir(ninjaPath))
			env.ExtraArgs = append(env.ExtraArgs, "-DCMAKE_MAKE_PROGRAM="+ninjaPath)
		}
	}

	return env
}

// singleConfig reports whether a generator uses one build type per build tree. Visual Studio and Xcode do
// not, and both reject a make program.
func singleConfig(generator string) bool {
	switch {
	case generator == "":
		return true
	case strings.Contains(generator, "Visual Studio"), strings.Contains(generator, "Xcode"):
		return false
	}
	return true
}

// RemediationText answers "the environment is incomplete - now what?" in the operator's own terms.
//
// The refusal already names what is missing, but a list of missing tools is not guidance: every entry needs
// the install command for *this* host, the place to put a directory that is already installed, and the one
// command that proves the fix worked. Grouped by host because the commands are not interchangeable, and a
// Linux one printed on Windows is noise.
func RemediationText() string {
	rep := ProbeHost()
	var missing []Check
	for _, c := range rep.Checks {
		if c.Status != StatusPass && c.Fix != "" {
			missing = append(missing, c)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "environment: %s/%s\n", rep.HostOS, rep.HostArch)
	if len(missing) == 0 {
		b.WriteString("  every probed component is available\n")
		return b.String()
	}

	fmt.Fprintf(&b, "  %d component(s) unavailable; each line is copy-pasteable\n\n", len(missing))
	var applicable, notApplicable []Check
	for _, c := range missing {
		if componentHost(c.Name) == "any" || componentHost(c.Name) == rep.HostOS {
			applicable = append(applicable, c)
		} else {
			notApplicable = append(notApplicable, c)
		}
	}
	if len(applicable) > 0 {
		if rep.HostOS == "windows" {
			b.WriteString("[Windows]\n")
		} else {
			b.WriteString("[Linux]\n")
		}
		for _, c := range applicable {
			fmt.Fprintf(&b, "  %-20s %s\n", c.Name, c.Fix)
		}
	} else {
		fmt.Fprintf(&b, "  nothing to install for this %s host\n", rep.HostOS)
	}
	if len(notApplicable) > 0 {
		// Listing "apt install gcc-aarch64-linux-gnu" on Windows is not guidance, it is noise: the command
		// cannot run here and the component has no role on this host. They are named once, without a fix,
		// so the report stays complete without pretending they are actionable.
		b.WriteString("\n  not used on this host (no action needed):\n")
		for _, c := range notApplicable {
			fmt.Fprintf(&b, "  %-20s %s component\n", c.Name, componentHost(c.Name))
		}
	}
	b.WriteString("\n")
	b.WriteString("already installed somewhere else? point the server at the directory that contains it:\n")
	b.WriteString("  generate-cpp --tool-path <directory>      (persists; subdirectories are searched)\n")
	b.WriteString("verify with:\n")
	b.WriteString("  generate-cpp --doctor\n")
	return b.String()
}

// componentHost says which build host a component belongs to, so the guidance never prints a command the
// operator's machine cannot run.
func componentHost(name string) string {
	switch {
	case strings.HasPrefix(name, "aarch64"), name == "musl-gcc", name == "wine", name == "xwin",
		name == "mingw-w64 (x86_64)":
		return "linux"
	case strings.HasPrefix(name, "msvc"):
		return "windows"
	}
	return "any"
}

// mingwPrefix maps a Go architecture onto the mingw-w64 cross prefix.
func mingwPrefix(goarch string) string {
	switch goarch {
	case "386":
		return "i686-w64-mingw32"
	case "arm64":
		return "aarch64-w64-mingw32"
	}
	return "x86_64-w64-mingw32"
}
