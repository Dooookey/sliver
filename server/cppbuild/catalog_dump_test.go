package cppbuild

import (
	"encoding/json"
	"os"
	"testing"
)

// TestDumpCatalog exports the channel catalog as JSON when SLIVER_CATALOG_JSON is set.
//
// The documentation describes the same channels this table defines, and the two have drifted twice already (an
// artifact size that was no longer produced, and an "impossible" combination that MinGW supports). A test is
// the export mechanism rather than a separate command because it runs with the same build tags, needs no extra
// binary in the tree, and `go build ./...` stays unchanged.
func TestDumpCatalog(t *testing.T) {
	out := os.Getenv("SLIVER_CATALOG_JSON")
	if out == "" {
		t.Skip("SLIVER_CATALOG_JSON not set")
	}

	type row struct {
		Host      string `json:"host"`
		Target    string `json:"target"`
		Toolchain string `json:"toolchain"`
		Note      string `json:"note"`
		Extension string `json:"extension"`
	}
	payload := struct {
		Version string `json:"version"`
		Rows    []row  `json:"rows"`
	}{Version: "1"}

	for _, e := range catalog(Options{}) {
		payload.Rows = append(payload.Rows, row{
			Host:      e.hostOS,
			Target:    e.goos + "/" + e.goarch,
			Toolchain: e.toolchain,
			Note:      e.note,
			Extension: e.ext,
		})
	}

	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatalf("marshal catalog: %v", err)
	}
	if err := os.WriteFile(out, append(raw, '\n'), 0o600); err != nil {
		t.Fatalf("write %s: %v", out, err)
	}
	t.Logf("catalog written: %s (%d rows)", out, len(payload.Rows))
}
