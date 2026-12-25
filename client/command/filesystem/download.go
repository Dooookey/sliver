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
	"context"
	"errors"
	"fmt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/bishopfox/sliver/client/command/loot"
	"github.com/bishopfox/sliver/client/console"
	"github.com/bishopfox/sliver/client/forms"
	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/protobuf/sliverpb"
	"github.com/bishopfox/sliver/util/encoders"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"
)

func DownloadCmd(cmd *cobra.Command, con *console.SliverClient, args []string) {
	session, beacon := con.ActiveTarget.GetInteractive()
	if session == nil && beacon == nil {
		return
	}

	remotePath := args[0]
	recurse, _ := cmd.Flags().GetBool("recurse")
	chunkSize, _ := cmd.Flags().GetInt64("chunk-size")
	resume, _ := cmd.Flags().GetBool("resume")
	if dry, _ := cmd.Flags().GetBool("dry-run"); dry {
		dryRunDownload(con, cmd, remotePath, args)
		return
	}

	// Large files: loop the RPC in chunks instead of asking for one gigantic response. A single
	// response cannot exceed the implant's per-response limit, and the console has no Start/Stop
	// flag of its own, so this loop is what makes >192 MiB files (and resuming them) possible.
	if !recurse && chunkSize > 0 {
		dst := filepath.Base(remotePath)
		if len(args) > 1 {
			dst = args[1]
		}
		background, _ := cmd.Flags().GetBool("background")
		if background {
			target := ""
			if session, beacon := con.ActiveTarget.GetInteractive(); session != nil {
				target = session.Name
			} else if beacon != nil {
				target = beacon.Name
			}
			if console.HasRunningTransfer("download", target, remotePath) {
				con.PrintErrorf("Background download already running for %s on %s; use 'transfers' to follow it\n",
					remotePath, target)
				return
			}
			tr := console.NewTransfer("download", target, remotePath, dst, 0)
			con.PrintInfof("Background download #%d started (use 'transfers' to follow)\n", tr.Info.ID)
			go DownloadInChunks(con, cmd, remotePath, dst, chunkSize, resume, tr)
			return
		}
		DownloadInChunks(con, cmd, remotePath, dst, chunkSize, resume, nil)
		return
	}

	ctrl := make(chan bool)
	con.SpinUntil(fmt.Sprintf("Downloading %s ...", remotePath), ctrl)
	download, err := con.Rpc.Download(context.Background(), &sliverpb.DownloadReq{
		Request:          con.ActiveTarget.Request(cmd),
		Path:             remotePath,
		Recurse:          recurse,
		RestrictedToFile: false,
	})
	ctrl <- true
	<-ctrl
	if err != nil {
		con.PrintErrorf("%s\n", err)
		return
	}
	if download.Response != nil && download.Response.Async {
		con.AddBeaconCallback(download.Response.TaskID, func(task *clientpb.BeaconTask) {
			err = proto.Unmarshal(task.Response, download)
			if err != nil {
				con.PrintErrorf("Failed to decode response %s\n", err)
				return
			}
			HandleDownloadResponse(download, cmd, args, con)
		})
		con.PrintAsyncResponse(download.Response)
	} else {
		HandleDownloadResponse(download, cmd, args, con)
	}
}

// remoteFileSize asks the target for the size of remotePath with one Ls of its parent directory.
// Best effort: a miss returns 0 and the caller falls back to "no progress bar".
func remoteFileSize(con *console.SliverClient, cmd *cobra.Command, remotePath string) int64 {
	sep := strings.LastIndexAny(remotePath, "/\\")
	var dir, base string
	switch {
	case sep > 0:
		dir, base = remotePath[:sep], remotePath[sep+1:]
	case len(remotePath) > 1 && remotePath[1] == ':':
		// Windows drive-relative path (C:file): the directory is the drive root.
		dir, base = remotePath[:2]+"\\", remotePath[2:]
	default:
		// Bare file name: it lives in the target's working directory.
		dir, base = ".", remotePath
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ls, err := con.Rpc.Ls(ctx, &sliverpb.LsReq{
		Request: con.ActiveTarget.Request(cmd),
		Path:    dir,
	})
	if err != nil || ls == nil {
		return 0
	}
	for _, fi := range ls.Files {
		if strings.EqualFold(filepath.Base(fi.Name), base) {
			if fi.Size > 0 {
				return fi.Size
			}
			return 0
		}
	}
	return 0
}

// transportOf reports the active target's transport name (session or beacon).
func transportOf(con *console.SliverClient) string {
	session, beacon := con.ActiveTarget.GetInteractive()
	switch {
	case session != nil:
		return strings.ToLower(session.GetTransport())
	case beacon != nil:
		return strings.ToLower(beacon.GetTransport())
	}
	return ""
}

// defaultChunkForTransport is what a transfer uses when the operator passed no -c. http(s) defaults to
// 8 MiB because the poll response is ~1.33x the slice and a beacon pays one check-in per slice.
func defaultChunkForTransport(con *console.SliverClient, chunk int64) int64 {
	switch transport := transportOf(con); {
	case strings.Contains(transport, "dns"):
		return 32 * 1024
	case strings.Contains(transport, "http"):
		// 8 MiB slices time out on this host (S-HTTP-1 regressed); 1 MiB is the measured-good value.
		return 1024 * 1024
	}
	return chunk
}

// maxChunkForTransport is the ceiling an explicit -c may not exceed: the http channel stops reading a
// response at 64 MiB, and base64 inflates a slice by ~4/3.
func maxChunkForTransport(con *console.SliverClient, chunk int64) int64 {
	switch transport := transportOf(con); {
	case strings.Contains(transport, "dns"):
		if chunk > 32*1024 {
			return 32 * 1024
		}
	case strings.Contains(transport, "http"):
		/* Beacon result delivery is serial: a result the check-in cannot carry wedges the whole beacon
		 * (a 4 MiB slice leaves its Download task 'sent' forever and the Ls behind it never runs). Until
		 * the implant dispatches tasks off the beacon loop, keep beacon+http at the size that works. */
		if _, beacon := con.ActiveTarget.GetInteractive(); beacon != nil {
			if chunk > 1024*1024 {
				return 1024 * 1024
			}
			break
		}
		if chunk > 16*1024*1024 {
			return 16 * 1024 * 1024
		}
	}
	return chunk
}

// waitBeaconTask blocks until the task completes (or the timeout passes) and returns the task row.
// Beacon transfers get one task per slice, so the caller must wait before it can read the payload.
func waitBeaconTask(ctx context.Context, con *console.SliverClient, taskID string, timeout time.Duration) (*clientpb.BeaconTask, bool) {
	done := make(chan *clientpb.BeaconTask, 1)
	con.AddBeaconCallback(taskID, func(task *clientpb.BeaconTask) {
		select {
		case done <- task:
		default:
		}
	})
	select {
	case task := <-done:
		return task, true
	case <-ctx.Done():
		return nil, false
	case <-time.After(timeout):
		return nil, false
	}
}

// resolveAsync fills in the synchronous payload of a beacon response by waiting for its task.
// errBeaconSliceTimeout marks a slice whose task never completed, so the caller can shrink and retry.
var errBeaconSliceTimeout = fmt.Errorf("beacon slice timed out")

// sliceTooLarge reports whether an implant-side error means "this slice did not fit the transport".
func sliceTooLarge(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "too large") || strings.Contains(lower, "byte limit") ||
		strings.Contains(lower, "exceeds")
}

func resolveAsyncDownload(ctx context.Context, con *console.SliverClient, download *sliverpb.Download) error {
	if download == nil || download.Response == nil || !download.Response.Async {
		return nil
	}
	// Say what we are waiting for: silence here looked like a frozen console.
	con.PrintInfof("Waiting for beacon task %s (next check-in)\n", download.Response.TaskID)
	task, ok := waitBeaconTask(ctx, con, download.Response.TaskID, 10*time.Minute)
	if !ok {
		return fmt.Errorf("%w: task %s", errBeaconSliceTimeout, download.Response.TaskID)
	}
	if !strings.EqualFold(task.State, "completed") {
		return fmt.Errorf("task %s ended in state %s", download.Response.TaskID, task.State)
	}
	return proto.Unmarshal(task.Response, download)
}

// DownloadInChunks pulls remotePath in chunkSize slices, appending to dst. Each slice is one
// DownloadReq{Start,Stop} - the implant already honours those fields, so no server or implant change
// is involved. Resume starts at the size of the local file; EOF is detected when a slice comes back
// shorter than requested. A slice that hits the gRPC deadline halves the chunk and retries: what a
// host can read and compress inside the budget depends on the host (190 MiB is fine on Kali and too
// slow inside a VM whose security products inspect every read), and Ctrl+C stops the loop cleanly so
// --resume can pick it up.
func DownloadInChunks(con *console.SliverClient, cmd *cobra.Command, remotePath string,
	dst string, chunkSize int64, resume bool, bg *console.Transfer) {

	const minChunk = 8 * 1024 * 1024
	// In the background the per-slice lines are replaced by the registry; only the final one-line
	// completion/failure notice is printed (see transfers).
	infof := func(format string, a ...interface{}) {
		if bg == nil {
			con.PrintInfof(format, a...)
		}
	}
	warnf := func(format string, a ...interface{}) {
		if bg == nil {
			con.PrintWarnf(format, a...)
		}
	}
	successf := func(format string, a ...interface{}) {
		if bg == nil {
			con.PrintSuccessf(format, a...)
		}
	}
	failf := func(format string, a ...interface{}) {
		if bg != nil {
			bg.Finish(fmt.Errorf(format, a...))
			return
		}
		con.PrintErrorf(format, a...)
	}
	var ctx context.Context
	var stop context.CancelFunc
	if bg != nil {
		ctx, stop = context.WithCancel(context.Background())
		bg.SetCancel(stop)
	} else {
		ctx, stop = signal.NotifyContext(context.Background(), os.Interrupt)
	}
	defer stop()

	var offset int64
	if resume {
		if info, err := os.Stat(dst); err == nil {
			offset = info.Size()
			if offset > 0 {
				infof("Resuming %s at %d bytes\n", dst, offset)
			}
		}
	}
	openFlags := os.O_CREATE | os.O_WRONLY
	if offset > 0 {
		openFlags |= os.O_APPEND
	} else {
		openFlags |= os.O_TRUNC
	}
	out, err := os.OpenFile(dst, openFlags, 0o644)
	if err != nil {
		failf("Failed to open local file %s: %s\n", dst, err)
		return
	}
	defer out.Close()

	chunk := chunkSize
	if !cmd.Flags().Changed("chunk-size") {
		chunk = defaultChunkForTransport(con, chunkSize)
	}
	if capped := maxChunkForTransport(con, chunk); capped != chunk {
		infof("chunk capped at %d bytes for this transport\n", capped)
		chunk = capped
	}
	total := remoteFileSize(con, cmd, remotePath)
	if bg != nil {
		bg.SetTotal(total)
	}
	if total > 0 {
		infof("%s: %d bytes to transfer\n", filepath.Base(remotePath), total)
	}
	started := time.Now()
	for {
		if ctx.Err() != nil {
			warnf("Interrupted; re-run with --resume to continue from %d bytes\n", offset)
			return
		}
		var ctrl chan bool
		if bg == nil {
			ctrl = make(chan bool)
			con.SpinUntil(fmt.Sprintf("Downloading %s @ %d", filepath.Base(remotePath), offset), ctrl)
		}
		download, err := con.Rpc.Download(ctx, &sliverpb.DownloadReq{
			Request:          con.ActiveTarget.Request(cmd),
			Path:             remotePath,
			Start:            offset,
			Stop:             offset + chunk,
			RestrictedToFile: true,
		})
		if ctrl != nil {
			ctrl <- true
			<-ctrl
		}
		if err != nil {
			if ctx.Err() != nil {
				warnf("Interrupted; re-run with --resume to continue from %d bytes\n", offset)
				return
			}
			if status.Code(err) == codes.DeadlineExceeded && chunk > minChunk {
				chunk /= 2
				warnf("%d MiB slice exceeded the timeout, retrying at %d MiB\n",
					(chunk*2)/(1024*1024), chunk/(1024*1024))
				continue
			}
			failf("%s\n", err)
			infof("Stopped at %d bytes; re-run with --resume to continue\n", offset)
			return
		}
		if download.Response != nil && download.Response.Err != "" {
			failf("%s\n", download.Response.Err)
			return
		}
		if err := resolveAsyncDownload(ctx, con, download); err != nil {
			if errors.Is(err, errBeaconSliceTimeout) && chunk > 1024*1024 {
				/* A hung task blocks the whole beacon queue, so do not leave it behind: shrink the slice
				 * and ask for the same offset again at a size the transport demonstrably carries. */
				chunk /= 2
				warnf("%s; retrying the same offset with %d MiB slices\n", err, chunk/(1024*1024))
				continue
			}
			failf("%s\n", err)
			infof("Stopped at %d bytes; re-run with --resume to continue\n", offset)
			return
		}
		/* The beacon check above ran before the async reply was resolved, so an error that only arrived
		 * with the task (the implant's "result too large for this transport") must be handled here too.
		 * Halve the slice and ask for the same offset again; show the real text when it cannot shrink. */
		if download.Response != nil && download.Response.Err != "" {
			if sliceTooLarge(download.Response.Err) && chunk > 1024*1024 {
				chunk /= 2
				warnf("%s; retrying the same offset with %d MiB slices\n",
					download.Response.Err, chunk/(1024*1024))
				continue
			}
			failf("%s\n", download.Response.Err)
			return
		}
		if !download.Exists {
			if offset == 0 {
				failf("Remote file %s does not exist\n", remotePath)
				if bg != nil {
					return
				}
			}
			break
		}
		data := download.Data
		if download.Encoder == "gzip" {
			decoded, derr := new(encoders.Gzip).Decode(data)
			if derr != nil {
				failf("Failed to decode chunk: %s\n", derr)
				return
			}
			data = decoded
		}
		if len(data) == 0 {
			break
		}
		if _, werr := out.Write(data); werr != nil {
			failf("Failed to write data %v\n", werr)
			return
		}
		offset += int64(len(data))
		if bg != nil {
			bg.Progress(offset)
		}
		if total > 0 {
			pct := int(offset * 100 / total)
			if pct > 100 {
				pct = 100
			}
			infof("[%3d%%] %d/%d bytes  %.1f MiB/s\n", pct, offset, total,
				float64(offset)/1024/1024/time.Since(started).Seconds())
		}
		if int64(len(data)) < chunk {
			break // last slice
		}
	}
	elapsed := time.Since(started).Seconds()
	if bg != nil {
		bg.Progress(offset)
		bg.Finish(nil)
		if elapsed > 0 {
			con.PrintSuccessf("[+] Background download #%d complete: %s -> %s (%d bytes, %.1f MiB/s)\n",
				bg.Info.ID, remotePath, dst, offset, float64(offset)/1024/1024/elapsed)
		} else {
			con.PrintSuccessf("[+] Background download #%d complete: %s -> %s (%d bytes)\n",
				bg.Info.ID, remotePath, dst, offset)
		}
		return
	}
	if elapsed > 0 {
		successf("Wrote %d bytes (1 file successfully, 0 files unsuccessfully) to %s (%.1f MiB/s)\n",
			offset, dst, float64(offset)/1024/1024/elapsed)
	} else {
		successf("Wrote %d bytes (1 file successfully, 0 files unsuccessfully) to %s\n", offset, dst)
	}
}

func prettifyDownloadName(path string) string {
	nonAlphaNumericRegex, err := regexp.Compile("[^a-zA-Z0-9]+")
	if err != nil {
		// Well, we tried.
		return path
	}

	pathNoSeparators := strings.ReplaceAll(path, "\\", "_")
	pathNoSeparators = strings.ReplaceAll(pathNoSeparators, "/", "_")

	filteredString := nonAlphaNumericRegex.ReplaceAllString(pathNoSeparators, "_")

	// Collapse multiple underscores into one
	multipleUnderscoreRegex, err := regexp.Compile("_{2,}")
	if err != nil {
		return filteredString
	}

	filteredString = multipleUnderscoreRegex.ReplaceAllString(filteredString, "_")

	// If there is an underscore at the front of the filename, strip that off
	filteredString, _ = strings.CutPrefix(filteredString, "_")

	return filteredString
}

func HandleDownloadResponse(download *sliverpb.Download, cmd *cobra.Command, args []string, con *console.SliverClient) {
	var err error
	if download.Response != nil && download.Response.Err != "" {
		con.PrintErrorf("%s\n", download.Response.Err)
		return
	}

	if download.Encoder == "gzip" {
		download.Data, err = new(encoders.Gzip).Decode(download.Data)
		if err != nil {
			con.PrintErrorf("Decoding failed %s", err)
		}
	}

	// Use download.Path because a glob matching a single file on the remote will not have the
	// correct file name - the filename will contain the globs if we use the path from the user
	// On non-Windows systems, filepath.Base will not see backslashes, so we will replace them
	// on systems that do not use backslashes as path separators
	remotePath := download.Path
	if strings.Contains(download.Path, "\\") && string(os.PathSeparator) != "\\" {
		remotePath = strings.ReplaceAll(download.Path, "\\", "/")
	}

	var localPath string
	if len(args) == 1 {
		localPath = "."
	} else {
		localPath = args[1]
	}
	saveLoot, _ := cmd.Flags().GetBool("loot")

	if download.ReadFiles == 0 {
		// No files downloaded successfully.
		con.PrintErrorf("No files downloaded from the implant - check permissions, path, and / or filters.\n")
		return
	}

	if saveLoot {
		lootName, _ := cmd.Flags().GetString("name")
		// Hand off to the loot package to take care of looting
		fType, _ := cmd.Flags().GetString("file-type")
		fileType := loot.ValidateLootFileType(fType, download.Data)
		loot.LootDownload(download, lootName, fileType, cmd, con)
	} else {
		fileName := filepath.Base(remotePath)
		dst, err := filepath.Abs(localPath)
		if err != nil {
			con.PrintErrorf("%s\n", err)
			return
		}

		fi, err := os.Stat(dst)
		if err != nil && !os.IsNotExist(err) {
			con.PrintErrorf("%s\n", err)
			return
		}
		if err == nil && fi.IsDir() {
			if download.IsDir {
				// Come up with a good file name - filters might make the filename ugly
				session, beacon := con.ActiveTarget.Get()
				implantName := ""
				if session != nil {
					implantName = session.Name
				} else if beacon != nil {
					implantName = beacon.Name
				}

				fileName = fmt.Sprintf("%s_download_%s_%d.tar.gz", filepath.Base(implantName), filepath.Base(prettifyDownloadName(remotePath)), time.Now().Unix())
			}
			if runtime.GOOS == "windows" {
				// Windows has a file path length of 260 characters
				// +1 for the path separator before the file name
				if len(dst)+len(fileName)+1 > 260 {
					// Make an effort to shorten the file name. If this does not work, the operator will have to find somewhere else to put the file
					fileName = fmt.Sprintf("down_%d.tar.gz", time.Now().Unix())
				}
			}
			dst = filepath.Join(dst, fileName)
		}

		// Add an extension to a directory download if one is not provided.
		if download.IsDir && (!strings.HasSuffix(dst, ".tgz") && !strings.HasSuffix(dst, ".tar.gz")) {
			dst += ".tar.gz"
		}

		if _, err := os.Stat(dst); err == nil {
			overwrite := false
			_ = forms.Confirm("Overwrite local file?", &overwrite)
			if !overwrite {
				return
			}
		}

		dstFile, err := os.Create(dst)
		if err != nil {
			con.PrintErrorf("Failed to open local file %s: %s\n", dst, err)
			return
		}
		defer dstFile.Close()
		n, err := dstFile.Write(download.Data)
		if err != nil {
			con.PrintErrorf("Failed to write data %v\n", err)
		} else {
			var readFilesText string
			var unreadFilesText string

			if download.ReadFiles == 1 {
				readFilesText = "file"
			} else {
				readFilesText = "files"
			}

			if download.UnreadableFiles == 1 {
				unreadFilesText = "file"
			} else {
				unreadFilesText = "files"
			}

			con.PrintInfof("Wrote %d bytes (%d %s successfully, %d %s unsuccessfully) to %s\n",
				n,
				download.ReadFiles,
				readFilesText,
				download.UnreadableFiles,
				unreadFilesText,
				dstFile.Name())
		}
	}
}
