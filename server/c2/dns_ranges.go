package c2

// dns_ranges.go - which byte ranges of an upstream DNS envelope have actually arrived.
//
// The DNS transport splits an envelope into chunks that travel fire-and-forget, so a chunk
// can be lost in transit without anyone noticing: the server only acknowledged the last
// chunk, and that acknowledgement carried nothing but a checksum (docs/refactor/46).
//
// Everything here works on [start, start+len) ranges, not on a byte *counter*: the old
// completeness test summed chunk lengths, so a duplicated chunk (same Start overwrites, the
// sum still grows) could make an envelope look complete while it still had a hole.

import "sort"

// dnsRange is a half-open byte range [Start, Stop).
type dnsRange struct {
	Start uint32
	Stop  uint32
}

// mergedRanges returns the chunks' ranges merged, sorted and clamped to size. Empty chunks
// and chunks that start past the end are ignored; a chunk that runs past the end is cut at
// size (a peer cannot claim more than it declared).
func mergedRanges(messages map[uint32][]byte, size uint32) []dnsRange {
	if size == 0 || len(messages) == 0 {
		return nil
	}
	raw := make([]dnsRange, 0, len(messages))
	for start, data := range messages {
		if len(data) == 0 || start >= size {
			continue
		}
		stop := uint64(start) + uint64(len(data))
		if stop > uint64(size) {
			stop = uint64(size)
		}
		raw = append(raw, dnsRange{Start: start, Stop: uint32(stop)})
	}
	if len(raw) == 0 {
		return nil
	}
	sort.Slice(raw, func(i, j int) bool { return raw[i].Start < raw[j].Start })
	merged := []dnsRange{raw[0]}
	for _, r := range raw[1:] {
		last := &merged[len(merged)-1]
		if r.Start <= last.Stop { // overlapping or adjacent: extend
			if r.Stop > last.Stop {
				last.Stop = r.Stop
			}
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

// dnsCoverage returns how many bytes of [0, size) the chunks actually cover, and whether
// that is all of them. Duplicates and overlaps are counted once.
func dnsCoverage(messages map[uint32][]byte, size uint32) (uint32, bool) {
	merged := mergedRanges(messages, size)
	var covered uint64
	for _, r := range merged {
		covered += uint64(r.Stop - r.Start)
	}
	if covered > uint64(size) {
		covered = uint64(size)
	}
	return uint32(covered), covered == uint64(size)
}

// dnsMissingRanges returns the gaps in [0, size), at most max entries. More gaps than that
// are reported as a single [0, size) entry, which the implant treats as "resend the whole
// envelope" - the same fallback that already exists, so no extra field is needed.
func dnsMissingRanges(messages map[uint32][]byte, size uint32, max int) []dnsRange {
	if size == 0 {
		return nil
	}
	if max <= 0 {
		max = 1
	}
	merged := mergedRanges(messages, size)
	var gaps []dnsRange
	cursor := uint32(0)
	for _, r := range merged {
		if r.Start > cursor {
			gaps = append(gaps, dnsRange{Start: cursor, Stop: r.Start})
			if len(gaps) > max {
				return []dnsRange{{Start: 0, Stop: size}}
			}
		}
		if r.Stop > cursor {
			cursor = r.Stop
		}
	}
	if cursor < size {
		gaps = append(gaps, dnsRange{Start: cursor, Stop: size})
	}
	if len(gaps) > max {
		return []dnsRange{{Start: 0, Stop: size}}
	}
	return gaps
}
// maxMissingRangesInAnswer caps how many ranges fit in one TXT answer (~180 usable bytes,
// 2 varints per range). Beyond that the answer collapses to [0, Size), which the implant
// already understands as "resend the whole envelope".
const maxMissingRangesInAnswer = 4

// MissingRanges reports the gaps of the pending envelope, at most max entries.
func (p *PendingEnvelope) MissingRanges(max int) []dnsRange {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.complete {
		return nil
	}
	return dnsMissingRanges(p.messages, p.Size, max)
}