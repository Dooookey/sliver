//go:build !windows

package shell

import (
	"os"

	"golang.org/x/term"
)

// terminalSize asks the attached terminal, then /dev/tty so a redirected stdout still yields the
// operator's window instead of the 80x24 fallback.
func terminalSize() (int, int, bool) {
	if cols, rows, err := term.GetSize(int(os.Stdout.Fd())); err == nil && cols > 0 && rows > 0 {
		return cols, rows, true
	}
	if cols, rows, err := term.GetSize(int(os.Stdin.Fd())); err == nil && cols > 0 && rows > 0 {
		return cols, rows, true
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	if cols, rows, err := term.GetSize(int(f.Fd())); err == nil && cols > 0 && rows > 0 {
		return cols, rows, true
	}
	return 0, 0, false
}
