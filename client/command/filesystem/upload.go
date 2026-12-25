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
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/bishopfox/sliver/client/console"
	"github.com/bishopfox/sliver/implant/sliver/handlers/matcher"
	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/protobuf/sliverpb"
	"github.com/bishopfox/sliver/util/encoders"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"
)

func determineDirPathFilter(targetPath string) (string, string) {
	// The filter
	filter := ""

	// The path the filter applies to
	path := ""

	/*
		Check to see if the remote path is a filter or contains a filter.
		If the path passes the test to be a filter, then it is a filter
		because paths are not valid filters.
	*/
	if targetPath != "." {

		// Check if the path contains a filter
		// Test on a standardized version of the path (change any \ to /)
		testPath := strings.Replace(targetPath, "\\", "/", -1)
		/*
			Cannot use the path or filepath libraries because the OS
			of the client does not necessarily match the OS of the
			implant
		*/
		lastSeparatorOccurrence := strings.LastIndex(testPath, "/")

		if lastSeparatorOccurrence == -1 {
			// Then this is only a filter
			filter = targetPath
			path = "."
		} else {
			// Then we need to test for a filter on the end of the string

			// The indices should be the same because we did not change the length of the string
			path = targetPath[:lastSeparatorOccurrence+1]
			filter = targetPath[lastSeparatorOccurrence+1:]
		}
	} else {
		path = targetPath
		// filter remains blank
	}

	return path, filter
}

func standarizeArchiveFileName(path string, uploadPathSpecified string) string {
	// Change all backslashes to forward slashes
	var standardFilePath string = strings.ReplaceAll(path, "\\", "/")
	var standardUploadPath string = strings.ReplaceAll(uploadPathSpecified, "\\", "/")

	/*
		Remove the volume / root from the directory
		path. This makes it so that files on the
		system where the archive is extracted to
		will not be clobbered.

		Tried with filepath.VolumeName, but that function
		does not work reliably with Windows paths
	*/
	if strings.HasPrefix(standardFilePath, "//") {
		// If this a UNC path, filepath.Rel is not going to work
		return standardFilePath[2:]
	} else {
		beginningOfUploadPath, _, _ := strings.Cut(standardUploadPath, "/")
		if index := strings.Index(standardFilePath, beginningOfUploadPath); index != -1 {
			// Add a / in front to make the specified upload path the root
			standardFilePath = "/" + standardFilePath[index:]
		}
		// Calculate a path relative to the root
		pathParts := strings.SplitN(standardFilePath, "/", 2)
		if len(pathParts) < 2 {
			// Then something is wrong with this path
			return standardFilePath
		}

		basePath := pathParts[0]
		fileRelPath := pathParts[1]

		if basePath == "" {
			// If base path is blank, that means it started with / and / is the root
			return fileRelPath
		} else {
			/*
				Then this is almost certainly Windows, and we will set the archive up
				so that it preserves the path but without the colon.
				Something like:
				c/windows/system32/file.whatever
				Colons are not legal in Windows filenames, so let's get rid of them.
			*/
			basePath = strings.ReplaceAll(basePath, ":", "")
			basePath = strings.ToLower(basePath)
			return basePath + "/" + fileRelPath
		}
	}
}

func tarDirectory(sourcePath string, pathAsSpecified string, sourceFilter string, recurse bool, preserveDirStructure bool) ([]byte, int, int, error) {
	readFiles := 0
	unreadableFiles := 0
	var matchingFiles []string
	var buffer bytes.Buffer
	tarWriter := tar.NewWriter(&buffer)

	/*
		Build the list of files to include in the archive.

		Walking the directory can take a long time and do a lot of unnecessary work
		if we do not need to recurse through subdirectories.

		If we are not recursing, then read the directory without worrying about
		subdirectories.
	*/
	if !recurse {
		testPath := strings.ReplaceAll(sourcePath, "\\", "/")
		directory, err := os.Open(sourcePath)
		if err != nil {
			return nil, readFiles, unreadableFiles, err
		}
		directoryFiles, err := directory.Readdirnames(0)
		directory.Close()
		if err != nil {
			return nil, readFiles, unreadableFiles, err
		}

		for _, fileName := range directoryFiles {
			standardFileName := strings.ReplaceAll(testPath+fileName, "\\", "/")
			if sourceFilter != "" {
				match, err := matcher.Match(sourcePath+sourceFilter, standardFileName)
				if err == nil && match {
					matchingFiles = append(matchingFiles, standardFileName)
				}
			} else {
				matchingFiles = append(matchingFiles, standardFileName)
			}
		}
	} else {
		filepath.WalkDir(sourcePath, func(file string, d os.DirEntry, err error) error {
			filePath := strings.ReplaceAll(file, "\\", "/")
			if sourceFilter != "" {
				// Normalize paths
				testPath := strings.ReplaceAll(filepath.Dir(file), "\\", "/") + "/"
				match, matchErr := matcher.Match(testPath+sourceFilter, filePath)
				if !match || matchErr != nil {
					// If there is an error, it is because the filter is bad, so it is not a match
					return nil
				}
				matchingFiles = append(matchingFiles, file)
			} else {
				matchingFiles = append(matchingFiles, file)
			}
			return nil
		})
	}

	var fileName string

	for _, file := range matchingFiles {
		fi, err := os.Stat(file)
		if err != nil {
			// Cannot get info on the file, so skip it
			unreadableFiles += 1
			continue
		}

		if preserveDirStructure {
			fileName = standarizeArchiveFileName(file, pathAsSpecified)
		} else {
			fileName = fi.Name()
		}

		// If the file is a SymLink replace fileInfo and path with the symlink destination.
		if fi.Mode()&os.ModeSymlink == os.ModeSymlink {
			file, err = filepath.EvalSymlinks(file)
			if err != nil {
				unreadableFiles += 1
				continue
			}

			fi, err = os.Lstat(file)
			if err != nil {
				unreadableFiles += 1
				continue
			}
		}

		header, err := tar.FileInfoHeader(fi, file)
		if err != nil {
			unreadableFiles += 1
			continue
		}
		// Keep the symlink file path for the header name.
		header.Name = filepath.ToSlash(fileName)
		// Check that we can open the file before we try to write it to the archive
		if !fi.IsDir() {
			data, err := os.Open(file)
			if err != nil {
				// Skip this file and do not write it to the archive.
				unreadableFiles += 1
				continue
			}
			if err := tarWriter.WriteHeader(header); err != nil {
				unreadableFiles += 1
				data.Close()
				continue
			}
			if _, err := io.Copy(tarWriter, data); err != nil {
				unreadableFiles += 1
				data.Close()
				continue
			}
			data.Close()
			readFiles += 1
		} else {
			if err := tarWriter.WriteHeader(header); err != nil {
				unreadableFiles += 1
				continue
			}
		}
	}

	if err := tarWriter.Close(); err != nil {
		return buffer.Bytes(), readFiles, unreadableFiles, err
	}
	return buffer.Bytes(), readFiles, unreadableFiles, nil
}

// UploadCmd - Upload a file to the remote system

// remoteUploadInfo reports whether remotePath exists on the target and its size. Unlike remoteFileSize it
// distinguishes "missing" from "size 0" and resolves the asynchronous Ls of a beacon.
func remoteUploadInfo(con *console.SliverClient, cmd *cobra.Command, remotePath string) (bool, int64, error) {
	sep := strings.LastIndexAny(remotePath, "/\\")
	var dir, base string
	switch {
	case sep > 0:
		dir, base = remotePath[:sep], remotePath[sep+1:]
	case len(remotePath) > 1 && remotePath[1] == ':':
		dir, base = remotePath[:2]+"\\", remotePath[2:]
	default:
		dir, base = ".", remotePath
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ls, err := con.Rpc.Ls(ctx, &sliverpb.LsReq{Request: con.ActiveTarget.Request(cmd), Path: dir})
	if err != nil {
		return false, 0, err
	}
	if ls == nil {
		return false, 0, fmt.Errorf("ls returned no response")
	}
	if ls.Response != nil && ls.Response.Err != "" {
		return false, 0, fmt.Errorf("%s", ls.Response.Err)
	}
	if ls.Response != nil && ls.Response.Async {
		con.PrintInfof("Waiting for beacon task %s (next check-in)\n", ls.Response.TaskID)
		task, ok := waitBeaconTask(ctx, con, ls.Response.TaskID, 10*time.Minute)
		if !ok {
			return false, 0, fmt.Errorf("beacon task %s did not complete in time", ls.Response.TaskID)
		}
		var done sliverpb.Ls
		if err := proto.Unmarshal(task.Response, &done); err != nil {
			return false, 0, err
		}
		ls = &done
	}
	for _, fi := range ls.Files {
		if strings.EqualFold(filepath.Base(fi.Name), base) {
			return true, fi.Size, nil
		}
	}
	return false, 0, nil
}

// UploadInChunks streams localPath to the target in chunkSize slices. Slice 0 carries Overwrite so
// the file starts empty; every later slice carries Append, which the implant honours by opening the
// destination for append instead of refusing "already exists". That keeps the transfer one RPC per
// slice with no server change.
func UploadInChunks(con *console.SliverClient, cmd *cobra.Command, localPath, remotePath string,
	chunkSize int64, overwrite bool, start int64, bg *console.Transfer) {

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

	in, err := os.Open(localPath)
	if err != nil {
		failf("Failed to open %s: %s\n", localPath, err)
		return
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		failf("Failed to stat %s: %s\n", localPath, err)
		return
	}
	total := info.Size()
	if bg != nil {
		bg.SetTotal(total)
	}
	base := filepath.Base(localPath)
	if remotePath == "" {
		remotePath = base
	}
	infof("%s: %d bytes to upload -> %s\n", base, total, remotePath)

	// Upload has its own http sizes: 32 MiB measured good (73-180 MiB/s), while 1 MiB failed at once with
	// 'cannot decode the gzip payload'. Download keeps 1 MiB (8 MiB times out on the same host).
	if !cmd.Flags().Changed("chunk-size") {
		switch t := transportOf(con); {
		case strings.Contains(t, "dns"):
			chunkSize = 32 * 1024
		case strings.Contains(t, "http"):
			chunkSize = 32 * 1024 * 1024
		}
	}
	if t := transportOf(con); strings.Contains(t, "http") && chunkSize > 32*1024*1024 {
		chunkSize = 32 * 1024 * 1024
	}
	if start < 0 || start >= total {
		failf("Nothing to upload: remote is at %d of %d bytes\n", start, total)
		return
	}
	if start > 0 {
		infof("Resuming %s at %d bytes\n", remotePath, start)
	}
	buf := make([]byte, chunkSize)
	started := time.Now()
	offset := start
	for offset < total {
		if ctx.Err() != nil {
			warnf("Interrupted at %d bytes; re-run with --resume to continue\n", offset)
			return
		}
		n, rerr := in.ReadAt(buf, offset)
		if n == 0 {
			if rerr != nil {
				break
			}
			continue
		}
		encoded, eerr := new(encoders.Gzip).Encode(buf[:n])
		if eerr != nil {
			failf("Failed to encode chunk: %s\n", eerr)
			return
		}
		var ctrl chan bool
		if bg == nil {
			ctrl = make(chan bool)
			con.SpinUntil(fmt.Sprintf("Uploading %s @ %d", base, offset), ctrl)
		}
		req := &sliverpb.UploadReq{
			Request:  con.ActiveTarget.Request(cmd),
			Path:     remotePath,
			Data:     encoded,
			Encoder:  "gzip",
			IsIOC:    false,
			FileName: base,
			// A resumed transfer starts at offset > 0: append, never overwrite (even when -o was given).
			Overwrite: overwrite && offset == 0,
			Append:    offset > 0,
		}
		up, uerr := con.Rpc.Upload(ctx, req)
		if ctrl != nil {
			ctrl <- true
			<-ctrl
		}
		if uerr != nil {
			if ctx.Err() != nil {
				warnf("Interrupted at %d bytes; re-run with --resume to continue\n", offset)
				return
			}
			failf("%s\n", uerr)
			return
		}
		if up.Response != nil && up.Response.Err != "" {
			failf("%s\n", up.Response.Err)
			return
		}
		if up.Response != nil && up.Response.Async {
			// Beacon: the slice was queued, not written. Wait for the task so the progress line means
			// "on the target" rather than "in the queue".
			infof("Waiting for beacon task %s (next check-in)\n", up.Response.TaskID)
			task, ok := waitBeaconTask(ctx, con, up.Response.TaskID, 10*time.Minute)
			if !ok {
				if ctx.Err() != nil {
					warnf("Interrupted at %d bytes; re-run with --resume to continue\n", offset)
					return
				}
				warnf("Task %s did not complete in time; stopping at %d bytes\n",
					up.Response.TaskID, offset)
				return
			}
			if !strings.EqualFold(task.State, "completed") {
				failf("Task %s ended in state %s\n", up.Response.TaskID, task.State)
				return
			}
			var done sliverpb.Upload
			if err := proto.Unmarshal(task.Response, &done); err == nil && done.Response != nil && done.Response.Err != "" {
				failf("%s\n", done.Response.Err)
				return
			}
		}
		offset += int64(n)
		infof("[%3d%%] %d/%d bytes  %.1f MiB/s\n", int(offset*100/total), offset, total,
			float64(offset)/1024/1024/time.Since(started).Seconds())
	}
	elapsed := time.Since(started).Seconds()
	if bg != nil {
		bg.Progress(offset)
		bg.Finish(nil)
		con.PrintSuccessf("[+] Background upload #%d complete: %s -> %s (%d bytes, %.1f MiB/s)\n",
			bg.Info.ID, localPath, remotePath, offset-start, float64(offset-start)/1024/1024/elapsed)
		return
	}
	successf("Uploaded %d bytes to %s (%.1f MiB/s)\n", offset-start, remotePath,
		float64(offset-start)/1024/1024/elapsed)
}

func UploadCmd(cmd *cobra.Command, con *console.SliverClient, args []string) {
	readFiles := 0
	unreadableFiles := 0
	var isDirectory bool
	var fileName string
	var sourceInfomation fs.FileInfo
	var uploadData []byte

	session, beacon := con.ActiveTarget.GetInteractive()
	if session == nil && beacon == nil {
		return
	}

	remotePath := ""

	localPath := args[0]
	if len(args) > 1 {
		remotePath = args[1]
	}
	if dry, _ := cmd.Flags().GetBool("dry-run"); dry {
		dryRunUpload(con, cmd, localPath, remotePath)
		return
	}

	// Chunked path: a big local file does not fit in one UploadReq. The implant appends when the
	// request carries Append, so the console sends MIME-sized slices and keeps only Overwrite on the
	// first one. -c 0 restores the single-shot behaviour.
	resume, _ := cmd.Flags().GetBool("resume")
	background, _ := cmd.Flags().GetBool("background")
	if chunkSize, _ := cmd.Flags().GetInt64("chunk-size"); chunkSize > 0 {
		info, statErr := os.Stat(localPath)
		launch := func(start, chunk int64) {
			overwrite, _ := cmd.Flags().GetBool("overwrite")
			if !background {
				UploadInChunks(con, cmd, localPath, remotePath, chunk, overwrite, start, nil)
				return
			}
			target := ""
			if session, beacon := con.ActiveTarget.GetInteractive(); session != nil {
				target = session.Name
			} else if beacon != nil {
				target = beacon.Name
			}
			if console.HasRunningTransfer("upload", target, remotePath) {
				con.PrintErrorf("Background upload already running for %s on %s; use 'transfers' to follow it\n",
					remotePath, target)
				return
			}
			tr := console.NewTransfer("upload", target, remotePath, localPath, 0)
			con.PrintInfof("Background upload #%d started (use 'transfers' to follow)\n", tr.Info.ID)
			go UploadInChunks(con, cmd, localPath, remotePath, chunk, overwrite, start, tr)
		}
		if resume && statErr == nil && info.Mode().IsRegular() {
			if remotePath == "" {
				remotePath = filepath.Base(localPath)
			}
			exists, rsize, rerr := remoteUploadInfo(con, cmd, remotePath)
			if rerr != nil {
				con.PrintErrorf("Failed to stat remote %s: %s\n", remotePath, rerr)
				return
			}
			if !exists {
				con.PrintErrorf("Remote file %s does not exist; nothing to resume\n", remotePath)
				return
			}
			if rsize >= info.Size() {
				con.PrintInfof("Remote %s already has %d of %d bytes; nothing to upload\n",
					remotePath, rsize, info.Size())
				return
			}
			launch(rsize, chunkSize)
			return
		}
		if statErr == nil && info.Mode().IsRegular() && info.Size() > chunkSize {
			launch(0, chunkSize)
			return
		}
	}

	recurse, _ := cmd.Flags().GetBool("recurse")
	preserve, _ := cmd.Flags().GetBool("preserve")
	isIOC, _ := cmd.Flags().GetBool("ioc")
	overwrite, _ := cmd.Flags().GetBool("overwrite")

	if localPath == "" {
		con.PrintErrorf("Missing parameter, see `help upload`\n")
		return
	}

	src, _ := filepath.Abs(localPath)

	if remotePath == "" {
		remotePath = fileName
	}

	dst := remotePath

	// Get information on the source - is it a directory?
	srcPath, srcFilter := determineDirPathFilter(src)
	sourceInfomation, err := os.Stat(src)

	if err == nil && sourceInfomation.IsDir() {
		if !strings.HasSuffix(src, string(os.PathSeparator)) {
			src += string(os.PathSeparator)
		}
		srcPath = src
		srcFilter = ""
	}

	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// Check to see if src ends with a filter
			sourceInfomation, err = os.Stat(srcPath)
			if errors.Is(err, fs.ErrNotExist) {
				con.PrintErrorf("The source %s does not exist.\n", src)
				return
			} else if errors.Is(err, fs.ErrPermission) {
				con.PrintErrorf("Permissions error when trying to read %s.\n", src)
				return
			}
		}
		if errors.Is(err, fs.ErrPermission) {
			con.PrintErrorf("Permissions error when trying to read %s.\n", src)
			return
		}
	}

	// If we still do not have information about the source at this point, bail.
	if sourceInfomation == nil {
		con.PrintErrorf("Could not get information about the upload source %s\n", src)
		return
	}

	if sourceInfomation.IsDir() {
		// tar the directory and send it over
		uploadData, readFiles, unreadableFiles, err = tarDirectory(srcPath, localPath, srcFilter, recurse, preserve)
		if err != nil {
			con.PrintErrorf("%s\n", err)
			return
		}
		if readFiles == 0 {
			con.PrintErrorf("Could not find any files matching %s\n", src)
			return
		}
		isDirectory = true
		fileName = ""
	} else {
		uploadData, err = os.ReadFile(src)
		if err != nil {
			con.PrintErrorf("%s\n", err)
			return
		}
		readFiles = 1
		unreadableFiles = 0
		isDirectory = false
		fileName = filepath.Base(src)
	}

	uploadGzip, _ := new(encoders.Gzip).Encode(uploadData)

	var readFilesQualifier string
	var unsuccessfulFiles string

	if readFiles == 1 {
		readFilesQualifier = ""
	} else {
		readFilesQualifier = "s"
	}

	if unreadableFiles > 0 {
		if unreadableFiles == 1 {
			unsuccessfulFiles = fmt.Sprintf(" (could not read %d file)", unreadableFiles)
		} else {
			unsuccessfulFiles = fmt.Sprintf(" (could not read %d files)", unreadableFiles)
		}
	} else {
		unsuccessfulFiles = ""
	}

	ctrl := make(chan bool)
	con.SpinUntil(fmt.Sprintf("Uploading %d file%s %sfrom %s to %s", readFiles,
		readFilesQualifier,
		unsuccessfulFiles,
		src,
		dst), ctrl)
	// Single-shot / directory uploads used context.Background(): Ctrl+C could not cancel
	// the in-flight RPC (the chunked path already binds a signal context). Bind one here too
	// so interrupting an upload answers immediately, like download.
	sigCtx, sigStop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer sigStop()
	upload, err := con.Rpc.Upload(sigCtx, &sliverpb.UploadReq{
		Request:     con.ActiveTarget.Request(cmd),
		Path:        dst,
		Data:        uploadGzip,
		Encoder:     "gzip",
		IsIOC:       isIOC,
		FileName:    fileName,
		IsDirectory: isDirectory,
		Overwrite:   overwrite,
	})
	ctrl <- true
	<-ctrl
	if err != nil {
		if sigCtx.Err() != nil {
			con.PrintWarnf("Interrupted\n")
			return
		}
		con.PrintErrorf("%s\n", err)
		return
	}
	if upload.Response != nil && upload.Response.Async {
		con.AddBeaconCallback(upload.Response.TaskID, func(task *clientpb.BeaconTask) {
			err = proto.Unmarshal(task.Response, upload)
			if err != nil {
				con.PrintErrorf("Failed to decode response %s\n", err)
				return
			}
			PrintUpload(upload, con)
		})
		con.PrintAsyncResponse(upload.Response)
	} else {
		PrintUpload(upload, con)
	}
}

// PrintUpload - Print the result of the upload command.
func PrintUpload(upload *sliverpb.Upload, con *console.SliverClient) {
	if upload.Response != nil && upload.Response.Err != "" {
		con.PrintErrorf("%s\n", upload.Response.Err)
		return
	}
	writtenFileQualifier := "s"
	if upload.WrittenFiles == 1 {
		writtenFileQualifier = ""
	}
	unwrittenFileQualifier := "s"
	if upload.UnwriteableFiles == 1 {
		unwrittenFileQualifier = ""
	}
	if upload.WrittenFiles > 0 {
		if upload.UnwriteableFiles > 0 {
			con.PrintInfof("Wrote %d file%s successfully (%d file%s not written) to %s\n", upload.WrittenFiles, writtenFileQualifier, upload.UnwriteableFiles, unwrittenFileQualifier, upload.Path)
		} else {
			con.PrintInfof("Wrote %d file%s successfully to %s\n", upload.WrittenFiles, writtenFileQualifier, upload.Path)
		}
	} else {
		con.PrintInfof("Could not write %d file%s to %s: the files already exist on the target\n", upload.UnwriteableFiles, unwrittenFileQualifier, upload.Path)
	}
}
