package filesystem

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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bishopfox/sliver/client/console"
	"github.com/spf13/cobra"
)

// The --dry-run paths compute and print the slicing plan from local state and the active
// transport only: they never call the RPC, so the chunk math (defaults, per-transport caps,
// slice count) can be checked without sending a single packet to the target.

func humanBytes(n int64) string {
	return fmt.Sprintf("%.1f MiB (%d bytes)", float64(n)/1024/1024, n)
}

func targetKind(con *console.SliverClient) string {
	session, beacon := con.ActiveTarget.GetInteractive()
	if session != nil {
		return "session"
	}
	if beacon != nil {
		return "beacon"
	}
	return "none"
}

// uploadDryRunSlice mirrors the slicing rules of UploadInChunks and UploadCmd: the chunked
// path is chosen on the raw flag (<==0 disables), an unchanged flag falls back to the
// per-transport default, and http is capped at 32 MiB.
func uploadDryRunSlice(con *console.SliverClient, cmd *cobra.Command, raw int64) (int64, string) {
	eff := raw
	note := "explicit -c"
	if !cmd.Flags().Changed("chunk-size") {
		switch t := transportOf(con); {
		case strings.Contains(t, "dns"):
			eff = 32 * 1024
			note = "default for dns"
		case strings.Contains(t, "http"):
			eff = 32 * 1024 * 1024
			note = "default for http"
		default:
			note = "default"
		}
	}
	if t := transportOf(con); strings.Contains(t, "http") && eff > 32*1024*1024 {
		eff = 32 * 1024 * 1024
		note = "capped for http"
	}
	return eff, note
}

func localTreeSize(path string) (int64, int, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, err
	}
	if !info.IsDir() {
		return info.Size(), 1, nil
	}
	var total int64
	files := 0
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if fi, ierr := d.Info(); ierr == nil {
			total += fi.Size()
			files++
		}
		return nil
	})
	return total, files, err
}

func dryRunUpload(con *console.SliverClient, cmd *cobra.Command, localPath, remotePath string) {
	con.PrintInfof("[dry-run] upload: no RPC sent, no bytes transferred\n")
	total, files, err := localTreeSize(localPath)
	if err != nil {
		con.PrintErrorf("[dry-run] local source %s: %s\n", localPath, err)
		return
	}
	if remotePath == "" {
		remotePath = filepath.Base(localPath)
	}
	con.PrintInfof("[dry-run] local: %s (%d file(s), %s)\n", localPath, files, humanBytes(total))
	con.PrintInfof("[dry-run] remote: %s\n", remotePath)
	con.PrintInfof("[dry-run] target: %s, transport: %s\n", targetKind(con), transportOf(con))

	chunkSize, _ := cmd.Flags().GetInt64("chunk-size")
	resume, _ := cmd.Flags().GetBool("resume")
	info, serr := os.Stat(localPath)
	regular := serr == nil && info.Mode().IsRegular()
	if resume && regular {
		con.PrintInfof("[dry-run] resume: start offset = remote size (one Ls at run time; not sent here)\n")
	}
	if chunkSize <= 0 {
		con.PrintInfof("[dry-run] plan: single request (%s, -c 0)\n", humanBytes(total))
		return
	}
	if regular && info.Size() > chunkSize {
		eff, note := uploadDryRunSlice(con, cmd, chunkSize)
		if eff <= 0 {
			eff = chunkSize
		}
		slices := (info.Size() + eff - 1) / eff
		last := info.Size() - (slices-1)*eff
		con.PrintInfof("[dry-run] chunk: %s (%s)\n", humanBytes(eff), note)
		con.PrintInfof("[dry-run] plan: %d slice(s) of up to %d bytes, last slice %s\n", slices, eff, humanBytes(last))
		return
	}
	con.PrintInfof("[dry-run] plan: single request (source is not a regular file larger than the slice)\n")
}

// downloadDryRunSlice mirrors DownloadInChunks: unchanged flag -> per-transport default,
// then the per-transport ceiling; the remote size is NOT fetched here.
func downloadDryRunSlice(con *console.SliverClient, cmd *cobra.Command, raw int64) (int64, string) {
	note := "explicit -c"
	chunk := raw
	if !cmd.Flags().Changed("chunk-size") {
		chunk = defaultChunkForTransport(con, raw)
		note = "default for " + transportOf(con)
	}
	if capped := maxChunkForTransport(con, chunk); capped != chunk {
		chunk = capped
		note = "capped for " + transportOf(con)
	}
	return chunk, note
}

func dryRunDownload(con *console.SliverClient, cmd *cobra.Command, remotePath string, args []string) {
	con.PrintInfof("[dry-run] download: no RPC sent, no bytes transferred\n")
	dst := filepath.Base(remotePath)
	if len(args) > 1 {
		dst = args[1]
	}
	con.PrintInfof("[dry-run] remote: %s -> local: %s\n", remotePath, dst)
	con.PrintInfof("[dry-run] target: %s, transport: %s\n", targetKind(con), transportOf(con))

	recurse, _ := cmd.Flags().GetBool("recurse")
	resume, _ := cmd.Flags().GetBool("resume")
	chunkSize, _ := cmd.Flags().GetInt64("chunk-size")
	if resume {
		ap := ""
		if info, err := os.Stat(dst); err == nil && info.Size() > 0 {
			ap = fmt.Sprintf(" (%s from the local file)", humanBytes(info.Size()))
		}
		con.PrintInfof("[dry-run] resume: start offset = local file size%s\n", ap)
	}
	if recurse {
		con.PrintInfof("[dry-run] plan: single recursive request (--recurse)\n")
		return
	}
	if chunkSize <= 0 {
		con.PrintInfof("[dry-run] plan: single request (-c 0)\n")
		return
	}
	chunk, note := downloadDryRunSlice(con, cmd, chunkSize)
	con.PrintInfof("[dry-run] chunk: %s (%s)\n", humanBytes(chunk), note)
	con.PrintInfof("[dry-run] plan: chunked; slices = ceil(remote size / chunk); remote size is resolved by one Ls at run time (not sent here)\n")
}
