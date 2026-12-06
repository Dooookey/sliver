package cppbuild

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Where builds live, and why it is not simply next to the sources.
//
// The operator asked for the build tree to sit under the program's own directory, cleaned up after a
// successful build. Two constraints from earlier debugging shape the implementation:
//
//   - the directory has to be writable by *child processes*, not just by the server. On one host the
//     user profile accepted writes from the server and denied them to MSBuild, which surfaced as
//     MSB6003/MSB3191 deep inside configure. The only reliable test is to create a file and see.
//   - a failed build must keep its tree. The failure that cost three rounds of debugging left nothing
//     behind but "cmake -S: exit status 1".

const (
	envBuildRoot = "SLIVER_CPP_BUILD_ROOT"
	envKeepBuild = "SLIVER_CPP_KEEP_BUILD"
)

// minFreeBytes is the space a single implant build needs. Measured on a full mbedTLS build: ~1.2 GB
// across objects, PDB and the link step.
const minFreeBytes int64 = 2 << 30 // 2 GiB

// buildRootCandidates returns the ordered locations to try, most preferred first.
//
// sourceDir is included because an IDE-run server has its executable and its working directory both
// inside the user profile (JetBrains keeps them under AppData\Local), and the profile is exactly where
// grandchildren are denied. The source tree sits on a real drive in every working setup, so it is the
// dependable last resort - it is also where builds lived before this feature existed.
func buildRootCandidates(sourceDir string) []string {
	var out []string
	if v := os.Getenv(envBuildRoot); v != "" {
		out = append(out, v)
	}
	if exe, err := os.Executable(); err == nil {
		out = append(out, filepath.Join(filepath.Dir(exe), "builds"))
	}
	if cwd, err := os.Getwd(); err == nil {
		out = append(out, filepath.Join(cwd, "builds"))
	}
	out = append(out, filepath.Join(os.TempDir(), "sliver-builds"))
	if sourceDir != "" {
		out = append(out, filepath.Join(sourceDir, "build", "cppbuild"))
	}
	return out
}

// dirWritable proves writability the only way that counts: create a file and remove it again.
func dirWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false
	}
	probe := filepath.Join(dir, ".write-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return false
	}
	_, werr := f.Write([]byte("x"))
	cerr := f.Close()
	_ = os.Remove(probe)
	return werr == nil && cerr == nil
}

// dirWritableForChildren is the probe that actually matters.
//
// The failing component is never the server: it is MSBuild, cl.exe or the linker, running two process
// levels down. On this class of host the server writes its own profile directory without complaint while
// its grandchildren are denied, which is how a build root under AppData\Local turned into an unhandled
// MSBuild exception (exit code -532462766, stack ending in FileUtilities.ClearCacheDirectory).
//
// The child used here is cmake itself: it is required anyway, it is the process that will create the
// build tree, and `cmake -E touch <abs path>` needs no shell, so quoting and redirection cannot turn a
// real failure into a false negative (which is what a "cmd /c echo x> path" probe did).
func dirWritableForChildren(dir string) bool {
	if !dirWritable(dir) {
		return false
	}
	probe := filepath.Join(dir, ".child-write-probe")
	_ = os.Remove(probe)

	cmakeBin := "cmake"
	if v := os.Getenv("SLIVER_CMAKE"); v != "" {
		cmakeBin = v
	}
	if _, err := exec.LookPath(cmakeBin); err == nil {
		if err := exec.Command(cmakeBin, "-E", "touch", probe).Run(); err == nil {
			if info, statErr := os.Stat(probe); statErr == nil && info.Size() >= 0 {
				_ = os.Remove(probe)
				return true
			}
		}
		_ = os.Remove(probe)
		return false
	}

	// No cmake (a check run before anything is installed): fall back to a shell write.
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "type", "nul", ">", probe)
	} else {
		cmd = exec.Command("sh", "-c", "printf x > "+shQuote(probe))
	}
	if err := cmd.Run(); err != nil {
		return false
	}
	info, err := os.Stat(probe)
	ok := err == nil && info.Size() > 0
	_ = os.Remove(probe)
	return ok
}

// shQuote keeps a path with spaces usable in the POSIX probe.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// SelectBuildRoot returns the first candidate that accepts a write, and records which one it was so
// the operator can see where their disk is going.
func SelectBuildRoot(sourceDir string) (string, error) {
	var tried []string
	for _, dir := range buildRootCandidates(sourceDir) {
		if dir == "" {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		if dirWritable(abs) && dirWritableForChildren(abs) {
			cppLog.Infof("build root: %s", abs)
			return abs, nil
		}
		tried = append(tried, abs)
		cppLog.Warnf("build root candidate rejected (children cannot write there): %s", abs)
	}
	return "", fmt.Errorf("cppbuild: no build root that child processes can write (tried %s).\n"+
		"  set %s to a directory on a normal drive, e.g. D:\\sliver-builds",
		strings.Join(tried, ", "), envBuildRoot)
}

// workPaths is the layout of one build.
type workPaths struct {
	root    string // <buildRoot>/<goos>-<goarch>-<toolchain>-<name>
	cmake   string // root/build
	tmp     string // root/tmp     (children get TEMP/TMP pointed here)
	logs    string // root/logs
	cfgJSON string // root/config.json (copy; the artifact directory keeps the authoritative one)
	lock    string // root/.lock
}

// prepareWork creates the tree and takes the lock.
func prepareWork(buildRoot, goos, goarch, toolchain, name string) (workPaths, error) {
	w := workPaths{
		root: filepath.Join(buildRoot, fmt.Sprintf("%s-%s-%s-%s", goos, goarch, toolchain, name)),
	}
	w.cmake = filepath.Join(w.root, "build")
	w.tmp = filepath.Join(w.root, "tmp")
	w.logs = filepath.Join(w.root, "logs")
	w.cfgJSON = filepath.Join(w.root, "config.json")
	w.lock = filepath.Join(w.root, ".lock")

	for _, d := range []string{w.cmake, w.tmp, w.logs} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return w, fmt.Errorf("cppbuild: create %s: %w", d, err)
		}
	}

	// A second build of the same target would share cmake's cache and interleave its output. The lock
	// is advisory and stale-tolerant: a crashed build must not block the next one forever.
	if err := takeLock(w.lock); err != nil {
		return w, err
	}
	return w, nil
}

func takeLock(path string) error {
	const staleAfter = 3 * time.Hour
	if info, err := os.Stat(path); err == nil {
		if time.Since(info.ModTime()) < staleAfter {
			return fmt.Errorf("cppbuild: another build is using %s (lock from %s); remove the file if that build is gone",
				filepath.Dir(path), info.ModTime().Format(time.RFC3339))
		}
		_ = os.Remove(path) // stale: a previous run died
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("cppbuild: cannot take the build lock: %w", err)
	}
	fmt.Fprintf(f, "%d %s\n", os.Getpid(), time.Now().Format(time.RFC3339))
	return f.Close()
}

func releaseLock(path string) { _ = os.Remove(path) }

// cleanupWork removes the disposable parts of the tree after a successful build and keeps the rest.
//
// Success: build/ and tmp/ go (they are large and useless once the artifact is collected), logs/ and
// config.json stay so the exact build can be reproduced or explained later.
// Failure: everything stays. The failure is the only evidence of what went wrong, and deleting it was
// how an earlier investigation lost its ground truth.
func cleanupWork(w workPaths, success bool) {
	if os.Getenv(envKeepBuild) == "1" {
		cppLog.Infof("build tree kept (%s=1): %s", envKeepBuild, w.root)
		return
	}
	if !success {
		cppLog.Warnf("build failed; keeping the tree for inspection: %s", w.root)
		return
	}
	var freed int64
	for _, d := range []string{w.cmake, w.tmp} {
		freed += dirSize(d)
		if err := os.RemoveAll(d); err != nil {
			// Not fatal: the artifact is already collected. But do not hide it - a tree that cannot be
			// removed will grow across builds and nobody would notice.
			cppLog.Warnf("could not remove %s: %v", d, err)
		}
	}
	cppLog.Infof("build tree cleaned: %s (%d MiB freed, logs kept)", w.root, freed>>20)
}

// dirSize is a best-effort size for the log line; errors simply count as zero.
func dirSize(dir string) int64 {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// CheckDisk is the pre-flight guard. It returns nil when the check cannot be performed - refusing a
// build because a filesystem refused to report its free space would be worse than trying.
func CheckDisk(dir string) error {
	free, ok := freeBytes(dir)
	if !ok {
		cppLog.Debugf("disk check skipped (free space unknown for %s)", dir)
		return nil
	}
	if free < minFreeBytes {
		return fmt.Errorf("cppbuild: %s has %d MiB free, an implant build needs about %d MiB",
			dir, free>>20, minFreeBytes>>20)
	}
	return nil
}

// treeReport summarises what accumulated under the build root, so a host that keeps failing builds
// does not fill its disk silently.
func treeReport(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	var total int64
	stale := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		size := dirSize(dir)
		total += size
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
			stale++
		}
	}
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("build root %s holds %d MiB in %d trees (%d older than a week); set %s=1 to keep failures, remove old trees to reclaim space",
		root, total>>20, len(entries), stale, envKeepBuild)
}

var _ = runtime.GOOS
