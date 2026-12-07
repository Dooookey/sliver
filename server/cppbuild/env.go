package cppbuild

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Environment is the record of one build, written next to the artifact as environment.json.
//
// Two questions make this worth a file: "what exactly produced this binary" (a release note cannot answer
// it six months later) and "can I get the same bytes again" (which requires knowing the toolchain version,
// the configuration digest and the seed, not just the command line someone typed).
//
// Everything here is computed from things the build already knows. Nothing is inferred from the host after
// the fact: that would describe a different machine than the one that compiled the artifact.
type Environment struct {
	Schema    int    `json:"schema"`
	Implant   string `json:"implant"`
	GOOS      string `json:"goos"`
	GOARCH    string `json:"goarch"`
	Format    string `json:"format"`
	BuildType string `json:"build_type"`
	Beacon    bool   `json:"beacon"`

	Host     string `json:"host"`
	HostArch string `json:"host_arch"`
	BuildID  string `json:"build_id"`
	Seed     string `json:"seed"`
	CMake    string `json:"cmake"`

	Toolchain       string `json:"toolchain"`
	ToolchainPath   string `json:"toolchain_path"`
	ToolchainVer    string `json:"toolchain_version"`
	ToolchainSelect string `json:"toolchain_selection"`

	ConfigSHA256   string `json:"config_sha256"`
	ArtifactName   string `json:"artifact_name"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	ArtifactBytes  int64  `json:"artifact_bytes"`
	DurationMs     int64  `json:"duration_ms"`
	Stages         string `json:"stages"`

	BuiltAt string `json:"built_at"`
}

// toolVersion asks a compiler for its version, in the two spellings that cover our toolchains.
func toolVersion(path string) string {
	if path == "" {
		return ""
	}
	for _, arg := range [][]string{{"--version"}, {"version"}} {
		out, err := exec.Command(path, arg...).CombinedOutput()
		if err == nil && len(out) > 0 {
			return strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
		}
	}
	// cl.exe answers neither: with no arguments it prints its banner and exits non-zero. Look for the line
	// that carries the version rather than trusting the first line or the exit code.
	out, _ := exec.Command(path).CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "Version") {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// cmakeVersion reports the cmake that ran, so a build can be explained on a host where cmake later changed.
func cmakeVersion(bin string) string {
	out, err := exec.Command(bin, "--version").CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
}

// configDigest hashes the injected configuration, which is the input that must match for two builds to be
// comparable. The seed lives inside it, so a different seed shows up as a different digest.
func configDigest(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// versionFromPath recovers a toolchain version from its location when the binary will not tell us.
//
// cl.exe is the case that matters: it answers neither --version nor version, prints nothing usable without
// a developer environment, and yet its version is right there in the path
// (.../VC/Tools/MSVC/14.44.35207/bin/Hostx64/x64/cl.exe). Reading it is exact and costs no process.
func versionFromPath(path string) string {
	markers := []string{"/MSVC/", "\\MSVC\\"}
	for _, marker := range markers {
		if idx := strings.Index(path, marker); idx >= 0 {
			rest := path[idx+len(marker):]
			if end := strings.IndexAny(rest, "\\/"); end > 0 {
				return "MSVC " + rest[:end]
			}
		}
	}
	return ""
}

// seedFromConfig derives the build seed from the configuration digest: 16 hex characters, the length the
// cmake side expects. Identical configurations therefore share a seed even across machines, which is what
// makes two builds comparable instead of merely similar.
func seedFromConfig(path string) string {
	digest := configDigest(path)
	if len(digest) < 16 {
		return ""
	}
	return digest[:16]
}

// WriteEnvironment stores the record beside the artifact. Failure to write is reported but never fails a
// build that already produced a working artifact.
func WriteEnvironment(dir string, env Environment) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "environment.json")
	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// readEnvironment is used by the tests and by tooling that compares two builds.
func readEnvironment(path string) (Environment, error) {
	var env Environment
	raw, err := os.ReadFile(path)
	if err != nil {
		return env, err
	}
	err = json.Unmarshal(raw, &env)
	return env, err
}

// newEnvironment assembles the record. Kept separate from compile() so the fields stay testable without
// running a build.
func newEnvironment(name, goos, goarch, format, buildType string, beacon bool, buildID, seed string,
	cmakeBin, toolchain, toolchainPath, selection, configPath string) Environment {

	rep := ProbeHost()
	return Environment{
		Schema:          1,
		Implant:         name,
		GOOS:            goos,
		GOARCH:          goarch,
		Format:          format,
		BuildType:       buildType,
		Beacon:          beacon,
		Host:            rep.HostOS,
		HostArch:        rep.HostArch,
		BuildID:         buildID,
		Seed:            seed,
		CMake:           cmakeVersion(cmakeBin),
		Toolchain:       toolchain,
		ToolchainPath:   toolchainPath,
		ToolchainVer:    firstNonEmpty(toolVersion(toolchainPath), versionFromPath(toolchainPath)),
		ToolchainSelect: selection,
		ConfigSHA256:    configDigest(configPath),
		BuiltAt:         time.Now().UTC().Format(time.RFC3339),
	}
}

var _ = runtime.GOOS
var _ = fmt.Sprintf
