package console

import (
	"context"
	"sync"
	"time"
)

// TransferInfo is one background download/upload tracked for the `transfers` command.
type TransferInfo struct {
	ID     int
	Kind   string // download / upload
	Target string
	Remote string
	Local  string
	Total  int64
	Done   int64
	State  string // running / completed / failed / cancelled
	Err    string
	Start  time.Time
	End    time.Time
	// Speed is the transfer rate in bytes/second: a rolling-window rate while running (a
	// beacon reports one slice per check-in, seconds apart, so the total-elapsed average
	// reads 0.0 MiB/s) and the overall average once the transfer has finished.
	Speed float64
}

type transferSample struct {
	at   time.Time
	done int64
}

// Transfer is the live handle a background goroutine updates; fields are guarded by transferMu.
type Transfer struct {
	Info TransferInfo

	samples []transferSample
	cancel  context.CancelFunc
}

var (
	transferMu sync.Mutex
	transferID int
	transfers  = map[int]*Transfer{}
)

// NewTransfer registers a running background transfer and returns its handle.
func NewTransfer(kind, target, remote, local string, total int64) *Transfer {
	transferMu.Lock()
	defer transferMu.Unlock()
	transferID++
	t := &Transfer{Info: TransferInfo{
		ID: transferID, Kind: kind, Target: target, Remote: remote, Local: local,
		Total: total, State: "running", Start: time.Now(),
	}}
	transfers[transferID] = t
	return t
}

// SetCancel records the cancel function used by `transfers --cancel`.
func (t *Transfer) SetCancel(cancel context.CancelFunc) {
	if t == nil {
		return
	}
	transferMu.Lock()
	t.cancel = cancel
	transferMu.Unlock()
}

// SetTotal records the total size once it is known.
func (t *Transfer) SetTotal(total int64) {
	if t == nil {
		return
	}
	transferMu.Lock()
	t.Info.Total = total
	transferMu.Unlock()
}

// Progress updates the completed byte count and the rolling-window speed. A beacon
// reports progress once per slice (several seconds apart), so the average since Start can
// look like 0.0 MiB/s; the rate over the last ~30 s shows the current pace instead.
func (t *Transfer) Progress(done int64) {
	if t == nil {
		return
	}
	now := time.Now()
	transferMu.Lock()
	t.Info.Done = done
	t.samples = append(t.samples, transferSample{at: now, done: done})
	const window = 30 * time.Second
	cut := 0
	for cut+1 < len(t.samples) && now.Sub(t.samples[cut].at) > window {
		cut++
	}
	if cut > 0 {
		t.samples = append(t.samples[:0], t.samples[cut:]...)
	}
	if len(t.samples) >= 2 {
		first := t.samples[0]
		last := t.samples[len(t.samples)-1]
		if dt := last.at.Sub(first.at).Seconds(); dt > 0 {
			t.Info.Speed = float64(last.done-first.done) / dt
		}
	}
	transferMu.Unlock()
}

// Finish marks the transfer completed (err == nil) or failed. A finished transfer is not overwritten.
func (t *Transfer) Finish(err error) {
	if t == nil {
		return
	}
	transferMu.Lock()
	defer transferMu.Unlock()
	if t.Info.State != "running" {
		return
	}
	t.Info.End = time.Now()
	if err != nil {
		t.Info.State = "failed"
		t.Info.Err = err.Error()
	} else {
		t.Info.State = "completed"
	}
	if d := t.Info.End.Sub(t.Info.Start).Seconds(); d > 0 {
		t.Info.Speed = float64(t.Info.Done) / d
	}
}

// ListTransfers returns a snapshot of all tracked transfers, oldest first.
func ListTransfers() []TransferInfo {
	transferMu.Lock()
	defer transferMu.Unlock()
	out := make([]TransferInfo, 0, len(transfers))
	for id := 1; id <= transferID; id++ {
		if t, ok := transfers[id]; ok {
			out = append(out, t.Info)
		}
	}
	return out
}

// GetTransfer returns one transfer's snapshot.
func GetTransfer(id int) (TransferInfo, bool) {
	transferMu.Lock()
	defer transferMu.Unlock()
	t, ok := transfers[id]
	if !ok {
		return TransferInfo{}, false
	}
	return t.Info, true
}

// CancelTransfer cancels a running transfer; it reports whether the id existed.
func CancelTransfer(id int) bool {
	transferMu.Lock()
	t, ok := transfers[id]
	if !ok {
		transferMu.Unlock()
		return false
	}
	var cancel context.CancelFunc
	if t.Info.State == "running" {
		cancel = t.cancel
		t.Info.State = "cancelled"
		t.Info.End = time.Now()
	}
	transferMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return true
}

// HasRunningTransfer reports whether the same target/remote pair already has a running transfer.
func HasRunningTransfer(kind, target, remote string) bool {
	transferMu.Lock()
	defer transferMu.Unlock()
	for _, t := range transfers {
		if t.Info.State == "running" && t.Info.Kind == kind && t.Info.Target == target && t.Info.Remote == remote {
			return true
		}
	}
	return false
}

// ClearTransfers drops finished records and returns how many were removed.
func ClearTransfers() int {
	transferMu.Lock()
	defer transferMu.Unlock()
	n := 0
	for id, t := range transfers {
		if t.Info.State != "running" {
			delete(transfers, id)
			n++
		}
	}
	return n
}
