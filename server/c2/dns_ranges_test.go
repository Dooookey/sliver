package c2

// dns_ranges_test.go - the range arithmetic behind the upstream missing-block report.
//
// These are the cases that matter for the field: a lost middle chunk, duplicated chunks,
// overlapping chunks, a chunk claiming more than the envelope, and the "too many gaps"
// fallback that tells the implant to resend everything.

import (
	"reflect"
	"sync"
	"testing"

	"github.com/bishopfox/sliver/protobuf/dnspb"
)

func chunk(start int, n int) (uint32, []byte) {
	return uint32(start), make([]byte, n)
}

func build(chunks ...[2]int) map[uint32][]byte {
	m := make(map[uint32][]byte, len(chunks))
	for _, c := range chunks {
		start, data := chunk(c[0], c[1])
		m[start] = data
	}
	return m
}

func TestDNSCoverageComplete(t *testing.T) {
	m := build([2]int{0, 100}, [2]int{100, 100})
	covered, complete := dnsCoverage(m, 200)
	if covered != 200 || !complete {
		t.Fatalf("contiguous chunks: covered=%d complete=%v, want 200/true", covered, complete)
	}
	if gaps := dnsMissingRanges(m, 200, 4); len(gaps) != 0 {
		t.Fatalf("contiguous chunks should have no gaps, got %v", gaps)
	}
}

func TestDNSMissingMiddleChunk(t *testing.T) {
	// [0,100) and [200,300): the middle 100 bytes are missing.
	m := build([2]int{0, 100}, [2]int{200, 100})
	covered, complete := dnsCoverage(m, 300)
	if covered != 200 || complete {
		t.Fatalf("covered=%d complete=%v, want 200/false", covered, complete)
	}
	gaps := dnsMissingRanges(m, 300, 4)
	want := []dnsRange{{Start: 100, Stop: 200}}
	if !reflect.DeepEqual(gaps, want) {
		t.Fatalf("gaps=%v, want %v", gaps, want)
	}
}

func TestDNSDuplicateChunkDoesNotFakeCompleteness(t *testing.T) {
	// The old check summed chunk lengths, so this map looked complete (100+100 >= 150)
	// while [100,150) was never received. Coverage must stay honest.
	m := build([2]int{0, 100}, [2]int{0, 100})
	covered, complete := dnsCoverage(m, 150)
	if covered != 100 || complete {
		t.Fatalf("duplicate chunk: covered=%d complete=%v, want 100/false", covered, complete)
	}
	gaps := dnsMissingRanges(m, 150, 4)
	want := []dnsRange{{Start: 100, Stop: 150}}
	if !reflect.DeepEqual(gaps, want) {
		t.Fatalf("gaps=%v, want %v", gaps, want)
	}
}

func TestDNSOverlappingChunks(t *testing.T) {
	// [0,100) and [50,150) overlap: coverage is 150, not 200.
	m := build([2]int{0, 100}, [2]int{50, 100})
	covered, complete := dnsCoverage(m, 150)
	if covered != 150 || !complete {
		t.Fatalf("overlap: covered=%d complete=%v, want 150/true", covered, complete)
	}
}

func TestDNSChunkPastEndIsClamped(t *testing.T) {
	// A peer claiming more than the declared size must not inflate coverage.
	m := build([2]int{0, 200})
	covered, complete := dnsCoverage(m, 100)
	if covered != 100 || !complete {
		t.Fatalf("clamped: covered=%d complete=%v, want 100/true", covered, complete)
	}
}

func TestDNSMissingRangesFallbackWhenTooMany(t *testing.T) {
	// Chunks every 20 bytes leave five separate gaps; with max=4 that must collapse into
	// "resend everything" (which the implant already knows how to do).
	m := build([2]int{0, 10}, [2]int{20, 10}, [2]int{40, 10}, [2]int{60, 10}, [2]int{80, 10})
	if gaps := dnsMissingRanges(m, 100, 4); !reflect.DeepEqual(gaps, []dnsRange{{Start: 0, Stop: 100}}) {
		t.Fatalf("gaps=%v, want the whole envelope [{0 100}]", gaps)
	}
	// With a larger budget the same input reports the real gaps.
	gaps := dnsMissingRanges(m, 100, 8)
	if len(gaps) != 5 {
		t.Fatalf("max=8 should report 5 gaps, got %d (%v)", len(gaps), gaps)
	}
}

func TestDNSMissingRangesUnsorted(t *testing.T) {
	// Insertion order must not matter.
	m := make(map[uint32][]byte)
	m[200] = make([]byte, 100)
	m[0] = make([]byte, 100)
	gaps := dnsMissingRanges(m, 300, 4)
	want := []dnsRange{{Start: 100, Stop: 200}}
	if !reflect.DeepEqual(gaps, want) {
		t.Fatalf("gaps=%v, want %v", gaps, want)
	}
}

func TestDNSRangesEmptyChunkIgnored(t *testing.T) {
	m := map[uint32][]byte{0: {}, 10: make([]byte, 10)}
	gaps := dnsMissingRanges(m, 20, 4)
	want := []dnsRange{{Start: 0, Stop: 10}, {Start: 20, Stop: 20}}
	// The second entry is degenerate (start == stop at the very end): only the real gap counts.
	if len(gaps) != 1 || !reflect.DeepEqual(gaps[0], dnsRange{Start: 0, Stop: 10}) {
		t.Fatalf("gaps=%v (want a single [0,10); empty chunks are ignored), len=%d want %v",
			gaps, len(gaps), want)
	}
}

// --- PendingEnvelope behaviour (v0.21 A2) ---------------------------------

func newPending(size uint32) *PendingEnvelope {
	return &PendingEnvelope{Size: size, messages: map[uint32][]byte{}, mutex: &sync.Mutex{}}
}

func TestPendingInsertOverrunIsRefused(t *testing.T) {
	p := newPending(8)
	complete, invalid := p.Insert(&dnspb.DNSMessage{Start: 5, Stop: 10, Size: 8, Data: []byte("67890")})
	if !invalid || complete {
		t.Fatalf("chunk past the declared size: complete=%v invalid=%v, want false/true", complete, invalid)
	}
	if len(p.messages) != 0 {
		t.Fatalf("a refused chunk must not be stored, got %d entries", len(p.messages))
	}
}

func TestPendingDuplicateDoesNotComplete(t *testing.T) {
	p := newPending(150)
	if c, i := p.Insert(&dnspb.DNSMessage{Start: 0, Size: 150, Data: make([]byte, 100)}); c || i {
		t.Fatalf("first chunk: complete=%v invalid=%v", c, i)
	}
	// Same Start again: the map overwrites, coverage stays 100 < 150.
	if c, i := p.Insert(&dnspb.DNSMessage{Start: 0, Size: 150, Data: make([]byte, 100)}); c || i {
		t.Fatalf("duplicate chunk must not complete the envelope (complete=%v invalid=%v)", c, i)
	}
	if p.received != 100 {
		t.Fatalf("received=%d, want 100 (lengths must not be summed)", p.received)
	}
	if gaps := p.MissingRanges(4); len(gaps) != 1 || gaps[0] != (dnsRange{Start: 100, Stop: 150}) {
		t.Fatalf("gaps=%v, want [{100 150}]", gaps)
	}
}

func TestPendingMissingRangesEmptyWhenComplete(t *testing.T) {
	p := newPending(100)
	if c, _ := p.Insert(&dnspb.DNSMessage{Start: 0, Size: 100, Data: make([]byte, 100)}); !c {
		t.Fatal("a full single chunk must complete the envelope")
	}
	if gaps := p.MissingRanges(4); len(gaps) != 0 {
		t.Fatalf("a complete envelope has no gaps, got %v", gaps)
	}
}
