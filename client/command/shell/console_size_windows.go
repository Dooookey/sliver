//go:build windows

package shell

import (
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/term"
)

// The console's own size, independent of whether stdout/stdin were redirected. term.GetSize() on
// Windows asks GetConsoleScreenBufferInfo about the passed handle, which fails whenever that handle is
// a pipe - the reason PTY shells always came up 80x24. Opening CONOUT$ gives the real console even
// then, so the caller gets the operator's window instead of a default.
var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

type consoleCoord struct {
	X int16
	Y int16
}

type consoleSmallRect struct {
	Left   int16
	Top    int16
	Right  int16
	Bottom int16
}

type consoleScreenBufferInfo struct {
	Size              consoleCoord
	CursorPosition    consoleCoord
	Attributes        uint16
	Window            consoleSmallRect
	MaximumWindowSize consoleCoord
}

func consoleSize() (int, int, bool) {
	f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()

	var info consoleScreenBufferInfo
	handle := f.Fd()
	ok, _, _ := procGetConsoleScreenBufferInfo.Call(handle, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return 0, 0, false
	}
	cols := int(info.Window.Right-info.Window.Left) + 1
	rows := int(info.Window.Bottom-info.Window.Top) + 1
	if cols <= 0 || rows <= 0 {
		return 0, 0, false
	}
	return cols, rows, true
}

// terminalSize returns the console size, falling back to the usual terminal queries.
func terminalSize() (int, int, bool) {
	if cols, rows, ok := consoleSize(); ok {
		return cols, rows, true
	}
	if cols, rows, err := term.GetSize(int(os.Stdout.Fd())); err == nil && cols > 0 && rows > 0 {
		return cols, rows, true
	}
	if cols, rows, err := term.GetSize(int(os.Stdin.Fd())); err == nil && cols > 0 && rows > 0 {
		return cols, rows, true
	}
	return 0, 0, false
}
