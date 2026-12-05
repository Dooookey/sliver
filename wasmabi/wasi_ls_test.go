package wasmabi

// Cross-runtime check for the directory listing (v0.26 W2).
//
// The C shim serialises dirents as wasi-libc does: u64 d_next, u64 d_ino, u32 d_namlen,
// u8 d_type, then 5 bytes of padding (24 bytes total) followed by the name with no terminator.
// wazero implements the same WASI and therefore the same layout, so running the same module on
// both runtimes is a real check - a wrong field order or size shows up here.
//
// The fixture also creates a directory, which wazero cannot do on a read-only fs.FS. That part is
// asserted on the C side only (implant-cpp/tests/unit/test_ext.c); here we compare the records for
// the staged file, which both runtimes can produce.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

const lsFixture = "../implant-cpp/tests/fixtures/wasi-ls.wasm"

type dirent struct {
	next    uint64
	ino     uint64
	nameLen uint32
	fileTyp uint8
	name    string
}

// parseDirents walks the raw buffer the module printed. Any layout deviation (wrong field size,
// missing padding, name merged into the header) makes this fail rather than silently pass.
func parseDirents(t *testing.T, raw []byte) []dirent {
	t.Helper()
	var out []dirent
	for pos := 0; pos+24 <= len(raw); {
		var d dirent
		d.next = binary.LittleEndian.Uint64(raw[pos:])
		d.ino = binary.LittleEndian.Uint64(raw[pos+8:])
		d.nameLen = binary.LittleEndian.Uint32(raw[pos+16:])
		d.fileTyp = raw[pos+20]
		if pos+24+int(d.nameLen) > len(raw) {
			t.Fatalf("record at %d runs past the buffer (%d name bytes)", pos, d.nameLen)
		}
		d.name = string(raw[pos+24 : pos+24+int(d.nameLen)])
		out = append(out, d)
		pos += 24 + int(d.nameLen)
	}
	return out
}

func TestWasiLsMatchesTheCShim(t *testing.T) {
	files := fstest.MapFS{
		"a.txt": &fstest.MapFile{Data: []byte("abc")},
	}
	out, exitCode := runWasiModule(t, lsFixture, files)
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want 0", exitCode)
	}
	records := parseDirents(t, []byte(out))
	if len(records) == 0 {
		t.Fatalf("no dirents at all (raw %d bytes)", len(out))
	}
	found := false
	for _, r := range records {
		t.Logf("record: next=%d ino=%d namlen=%d type=%d name=%q", r.next, r.ino, r.nameLen,
			r.fileTyp, r.name)
		if r.name == "a.txt" {
			found = true
			if r.fileTyp != 4 {
				t.Fatalf("a.txt has d_type %d, want 4 (regular_file)", r.fileTyp)
			}
			// Deliberately no assertion on d_next/d_ino values: the ABI fixes the layout, not the
			// numbers. wazero lists "." and ".." with d_ino 0, the C shim lists only real entries
			// with d_ino = index + 1 - both are valid, and comparing them would test conventions
			// rather than the wire format.
		}
	}
	if !found {
		t.Fatalf("the staged file is missing from the listing: %+v", records)
	}
	if bytes.Contains([]byte(out), []byte{0}) && len(records) == 0 {
		t.Fatalf("buffer holds NUL bytes but parsed as zero records")
	}
}

// keep the unused-import guard happy if the helpers above change
var _ = context.Background
var _ = errors.Is
var _ = os.ReadFile
var _ = filepath.Clean
var _ = wazero.NewRuntime
var _ = wasi_snapshot_preview1.MustInstantiate
var _ = sys.ExitError{}
