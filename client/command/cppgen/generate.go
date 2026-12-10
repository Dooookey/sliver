package cppgen

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bishopfox/sliver/client/command/generate"
	"github.com/bishopfox/sliver/client/console"
	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/spf13/cobra"
)

// GenerateCppCmd builds an ImplantConfig from the same flags the official
// `generate` command exposes (subset that the C/C++ runtime supports), then
// hands it to the GenerateCpp RPC. All target/limits/transport semantics match
// upstream because the C2 URI parsing and the units are shared with it.
func GenerateCppCmd(cmd *cobra.Command, con *console.SliverClient, args []string, isBeacon bool) {
	// Host reports run before anything is parsed into a build: --doctor has to work even when the
	// operator has given no target flags, and a report must never compile or save an artifact.
	if handleHostReport(cmd, con) {
		return
	}

	name, config, ok := parseCppFlags(cmd, con, isBeacon)
	if !ok {
		return
	}

	save, _ := cmd.Flags().GetString("save")
	if save == "" {
		save, _ = os.Getwd()
	}

	if config.IsBeacon {
		con.PrintInfof("Generating new %s/%s C/C++ beacon implant (%v interval)\n",
			config.GOOS, config.GOARCH, time.Duration(config.BeaconInterval))
	} else {
		con.PrintInfof("Generating new %s/%s C/C++ implant (%s)\n",
			config.GOOS, config.GOARCH, config.Format)
	}

	// HTTP(S) used to be warned about here as unimplemented: the C runtime had no encoder or session cipher, so a
	// real listener answered 404. That is no longer true - the session layer exists and is verified end to end
	// against a real listener over both plaintext and TLS (server/c2e2e, SLIVER_CPP_HTTP_E2E=1) - so the warning
	// is gone. What remains worth saying is the mistake that actually reached operators twice: the URL scheme has
	// to match the listener's type.
	if config.IncludeHTTP && len(config.C2) > 0 {
		for _, c2 := range config.C2 {
			if c2 == nil {
				continue
			}
			if strings.HasPrefix(c2.URL, "https://") {
				con.PrintInfof("  note      : https:// needs an https listener (one started with a certificate); " +
					"a plain `http` listener will refuse the TLS handshake\n")
				break
			}
		}
	}

	// Say which configuration is being built and what --debug actually did. Until now --debug looked like
	// "build me a debug build" while it only turned on the runtime log, and the artifact stayed Release.
	buildType, _ := cmd.Flags().GetString("build-type")
	if buildType == "" {
		buildType = "release"
	}
	// Where the implant-cpp tree lives. Empty means "let the server search", which is the common case; the flag
	// exists because the searched locations cannot cover every layout and restarting the server to export an
	// environment variable is a poor answer in the middle of a session.
	cppSource, _ := cmd.Flags().GetString("cpp-src")
	// The server enables the runtime log for a Debug build as well, so the line has to say the same thing the
	// artifact will actually do - reporting OFF while the binary logs would be worse than no line at all.
	logState := "runtime log OFF"
	if config.Debug || strings.EqualFold(buildType, "debug") {
		logState = "runtime log ON"
	}
	con.PrintInfof("  build     : %s (%s)\n", strings.Title(buildType), logState)
	if config.Debug && !strings.EqualFold(buildType, "debug") {
		con.PrintInfof("  note      : --debug enables log output only; add --build-type=debug for a Debug build\n")
	}

	start := time.Now()
	ctrl := make(chan bool)
	con.SpinUntil("Compiling with cmake, please wait ...", ctrl)

	toolchain, _ := cmd.Flags().GetString("toolchain")
	buildType, _ = cmd.Flags().GetString("build-type")
	generated, err := con.Rpc.GenerateCpp(context.Background(), &clientpb.GenerateReq{
		Name:      name,
		Config:    config,
		Toolchain: toolchain,
		BuildType: buildType,
		CppSource: cppSource,
	})
	ctrl <- true
	<-ctrl
	if err != nil {
		con.PrintErrorf("%s\n", err)
		return
	}
	if generated.GetFile() == nil || len(generated.GetFile().GetData()) == 0 {
		con.PrintErrorf("Build failed, no file data\n")
		return
	}

	data := generated.GetFile().GetData()
	saveTo, err := resolveSavePath(save, generated.GetFile().GetName())
	if err != nil {
		con.PrintErrorf("%s\n", err)
		return
	}
	if err := os.WriteFile(saveTo, data, 0o700); err != nil {
		con.PrintErrorf("Failed to write to %s: %s\n", saveTo, err)
		return
	}

	// Say which toolchain produced this and what it is. The question "did it use zig, and did I ask for it"
	// used to be answerable only from the server log.
	// "default (env)" and "I asked for it" are different answers: the operator needs to know whether
	// SLIVER_CPP_DEFAULT_TOOLCHAIN decided or their own flag did.
	selected := "automatic"
	switch generated.GetBuildToolchainSelection() {
	case "flag":
		selected = "forced by --toolchain"
	case "env":
		selected = "default from SLIVER_CPP_DEFAULT_TOOLCHAIN"
	}
	con.PrintInfof("  toolchain : %s (%s) - %s\n",
		generated.GetBuildToolchain(), generated.GetBuildToolchainPath(), selected)
	// Where the sources came from, and which revision. An operator reported the same compile error twice because
	// SLIVER_CPP_SRC pointed at an independent clone that pulling the sliver repository never updates.
	if src := generated.GetSourceDir(); src != "" {
		revision := generated.GetSourceCommit()
		if revision == "" {
			revision = "not a git checkout"
		}
		con.PrintInfof("  source    : %s @ %s\n", src, revision)
	}
	if generated.GetBuildSizeBytes() > 0 {
		hash := generated.GetBuildSHA256()
		if len(hash) > 16 {
			hash = hash[:16]
		}
		con.PrintInfof("  artifact  : %s, sha256 %s.., %dms\n",
			formatBytes(generated.GetBuildSizeBytes()), hash, generated.GetBuildDurationMs())
	}
	if stages := generated.GetBuildStages(); stages != "" {
		con.PrintInfof("  stages    : %s\n", stages)
	}

	con.PrintInfof("Build completed in %s\n", time.Since(start).Round(time.Second))
	con.PrintInfof("Implant saved to %s (%d bytes)\n", saveTo, len(data))
	if !config.Debug {
		con.PrintInfof("Artifact is expected to be statically linked; the server rejects >5 MiB builds\n")
	}
}

// cppMinBeaconInterval mirrors generate.minBeaconInterval.
const cppMinBeaconInterval = 5 * time.Second

// parseCppBeaconFlags reproduces generate.parseBeaconFlags: the interval is
// days+hours+minutes+seconds, and the 60s default only applies when no other
// unit was given. Returns (interval, jitter) in nanoseconds, or ok=false after
// printing an error.
func parseCppBeaconFlags(cmd *cobra.Command, con *console.SliverClient, isBeacon bool) (int64, int64, bool) {
	if !isBeacon {
		return 0, 0, true
	}
	flags := cmd.Flags()
	days, _ := flags.GetInt64("days")
	hours, _ := flags.GetInt64("hours")
	minutes, _ := flags.GetInt64("minutes")
	seconds, _ := flags.GetInt64("seconds")

	interval := time.Duration(days)*24*time.Hour +
		time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute
	// Same rule as upstream: only add the seconds component when it was set
	// explicitly, or when no other unit produced a non-zero interval.
	if flags.Changed("seconds") || interval == 0 {
		interval += time.Duration(seconds) * time.Second
	}
	if interval < cppMinBeaconInterval {
		con.PrintErrorf("beacon interval must be %v or greater\n", cppMinBeaconInterval)
		return 0, 0, false
	}
	jitter, _ := flags.GetInt64("jitter")
	return int64(interval), int64(time.Duration(jitter) * time.Second), true
}

// parseCppFlags mirrors the relevant part of generate.parseCompileFlags.
func parseCppFlags(cmd *cobra.Command, con *console.SliverClient, isBeacon bool) (string, *clientpb.ImplantConfig, bool) {
	flags := cmd.Flags()

	name, _ := flags.GetString("name")
	name = strings.ToLower(strings.TrimSpace(name))

	goos, _ := flags.GetString("os")
	goos = strings.ToLower(goos)
	if goos != "windows" && goos != "linux" {
		con.PrintErrorf("C/C++ implants support windows and linux (got %q)\n", goos)
		return "", nil, false
	}

	goarch, _ := flags.GetString("arch")
	formatFlag, _ := flags.GetString("format")
	format := outputFormatFromFlag(formatFlag, con)

	c2s := []*clientpb.ImplantC2{}
	parsers := []struct {
		flag  string
		parse func(string) ([]*clientpb.ImplantC2, error)
	}{
		{"mtls", generate.ParseMTLSc2},
		{"wg", generate.ParseWGc2},
		{"http", generate.ParseHTTPc2},
		{"dns", generate.ParseDNSc2},
		{"named-pipe", generate.ParseNamedPipec2},
		{"tcp-pivot", generate.ParseTCPPivotc2},
	}
	counts := map[string]int{}
	for _, p := range parsers {
		raw, _ := flags.GetString(p.flag)
		parsed, err := p.parse(raw)
		if err != nil {
			con.PrintErrorf("%s\n", err)
			return "", nil, false
		}
		counts[p.flag] = len(parsed)
		c2s = append(c2s, parsed...)
	}
	if len(c2s) == 0 {
		con.PrintErrorf("Must specify at least one of --mtls, --wg, --http, --dns, --named-pipe, or --tcp-pivot\n")
		return "", nil, false
	}

	debug, _ := flags.GetBool("debug")
	debugFile, _ := flags.GetString("debug-file")
	strategy, _ := flags.GetString("strategy")
	reconnect, _ := flags.GetInt64("reconnect")
	pollTimeout, _ := flags.GetInt64("poll-timeout")
	maxErrors, _ := flags.GetUint32("max-errors")
	c2Profile, _ := flags.GetString("c2profile")
	keyExchange, _ := flags.GetUint32("key-exchange")
	tcpComms, _ := flags.GetUint32("tcp-comms")
	allProtocols, _ := flags.GetBool("all-protocols")
	interval, jitter, ok := parseCppBeaconFlags(cmd, con, isBeacon)
	if !ok {
		return "", nil, false
	}
	exportsRaw, _ := flags.GetString("exports")
	runAtLoad, _ := flags.GetBool("run-at-load")
	serviceName, _ := flags.GetString("service-name")

	limitDatetime, _ := flags.GetString("limit-datetime")
	limitDomainJoined, _ := flags.GetBool("limit-domainjoined")
	limitUsername, _ := flags.GetString("limit-username")
	limitHostname, _ := flags.GetString("limit-hostname")
	limitFileExists, _ := flags.GetString("limit-fileexists")
	limitLocale, _ := flags.GetString("limit-locale")

	exports := []string{}
	for _, e := range strings.Split(exportsRaw, ",") {
		if trimmed := strings.TrimSpace(e); trimmed != "" {
			exports = append(exports, trimmed)
		}
	}
	if len(exports) == 0 {
		exports = []string{"StartW"}
	}

	config := &clientpb.ImplantConfig{
		GOOS:                goos,
		GOARCH:              goarch,
		Format:              format,
		IsBeacon:            isBeacon,
		BeaconInterval:      interval,
		BeaconJitter:        jitter,
		ReconnectInterval:   reconnect * int64(time.Second),
		PollTimeout:         pollTimeout * int64(time.Second),
		MaxConnectionErrors: maxErrors,
		Debug:               debug,
		DebugFile:           debugFile,
		ConnectionStrategy:  strategy,
		C2:                  c2s,
		HTTPC2ConfigName:    c2Profile,
		WGKeyExchangePort:   keyExchange,
		WGTcpCommsPort:      tcpComms,
		CanaryDomains:       nil,
		Exports:             exports,
		RunAtLoad:           runAtLoad,
		ServiceName:         serviceName,

		IncludeMTLS:     counts["mtls"] > 0 || allProtocols,
		IncludeWG:       counts["wg"] > 0 || allProtocols,
		IncludeHTTP:     counts["http"] > 0 || allProtocols,
		IncludeDNS:      counts["dns"] > 0 || allProtocols,
		IncludeNamePipe: counts["named-pipe"] > 0 || allProtocols,
		IncludeTCP:      counts["tcp-pivot"] > 0 || allProtocols,

		LimitDatetime:     limitDatetime,
		LimitDomainJoined: limitDomainJoined,
		LimitUsername:     limitUsername,
		LimitHostname:     limitHostname,
		LimitFileExists:   limitFileExists,
		LimitLocale:       limitLocale,
	}

	switch format {
	case clientpb.OutputFormat_SHARED_LIB:
		config.IsSharedLib = true
	case clientpb.OutputFormat_SHELLCODE:
		config.IsShellcode = true
	case clientpb.OutputFormat_SERVICE:
		config.IsService = true
	}
	if goos == "windows" && format != clientpb.OutputFormat_EXECUTABLE {
		con.PrintWarnf("C/C++ implant: Windows shared/service artifacts are experimental in P0\n")
	}

	return name, config, true
}

// resolveSavePath mirrors the official output path behaviour: an existing
// directory means "save inside it", anything else is taken as the file name.
func resolveSavePath(save, remoteName string) (string, error) {
	info, err := os.Stat(save)
	if err == nil && info.IsDir() {
		return filepath.Join(save, filepath.Base(remoteName)), nil
	}
	if err == nil && !info.IsDir() {
		return save, nil
	}
	if os.IsNotExist(err) {
		// Treat a path without extension as a directory to create.
		if filepath.Ext(save) == "" {
			if mkErr := os.MkdirAll(save, 0o700); mkErr != nil {
				return "", fmt.Errorf("cannot create %s: %w", save, mkErr)
			}
			return filepath.Join(save, filepath.Base(remoteName)), nil
		}
		return save, nil
	}
	return "", errors.New("invalid save path: " + save)
}

// handleHostReport implements --doctor and --list-targets: ask the server, print the text it returns.
//
// The server owns the toolchains, so the question has to travel there; the answer comes back in
// Generate.File, which is why nothing here saves it to disk.
func handleHostReport(cmd *cobra.Command, con *console.SliverClient) bool {
	wantDoctor, _ := cmd.Flags().GetBool("doctor")
	wantTargets, _ := cmd.Flags().GetBool("list-targets")
	toolPath, _ := cmd.Flags().GetString("tool-path")
	wantDryRun, _ := cmd.Flags().GetBool("dry-run")
	if !wantDoctor && !wantTargets && toolPath == "" && !wantDryRun {
		return false
	}

	ctrl := make(chan bool)
	label := "Asking the server about its build environment ..."
	con.SpinUntil(label, ctrl)
	wantJSON, _ := cmd.Flags().GetBool("json")
	req := &clientpb.GenerateReq{
		Doctor:      wantDoctor,
		ListTargets: wantTargets,
		SetToolPath: toolPath,
		DryRun:      wantDryRun,
		JSON:        wantJSON,
	}
	if wantDryRun {
		// The plan needs the same target the build would use, so the flags have to be parsed even though
		// nothing is compiled.
		_, cfg, ok := parseCppFlags(cmd, con, isBeaconFor(cmd))
		if !ok {
			return true
		}
		req.Config = cfg
		tc, _ := cmd.Flags().GetString("toolchain")
		req.Toolchain = tc
	}

	resp, err := con.Rpc.GenerateCpp(context.Background(), req)
	ctrl <- true
	<-ctrl

	if err != nil {
		con.PrintErrorf("%s\n", err)
		return true
	}
	text := string(resp.GetFile().GetData())
	if text == "" {
		con.PrintErrorf("the server returned an empty report\n")
		return true
	}
	con.PrintInfof("%s\n", text)
	return true
}

// formatBytes renders a size the way a build report wants it: kilobytes below a megabyte.
func formatBytes(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KiB", (n+1023)/1024)
}

// isBeaconFor tells whether the command is the beacon variant, so the dry-run path can parse the same flags
// the build path would.
func isBeaconFor(cmd *cobra.Command) bool {
	return cmd.Name() == "beacon" || strings.Contains(cmd.Use, "beacon")
}
