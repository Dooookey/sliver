package rpc

import (
	"strings"
	"testing"

	"github.com/bishopfox/sliver/protobuf/clientpb"
)

// TestBuildHostReportDoctor: --doctor must answer with the environment report and never touch a build.
func TestBuildHostReportDoctor(t *testing.T) {
	resp, err := buildHostReport(&clientpb.GenerateReq{Doctor: true})
	if err != nil {
		t.Fatalf("buildHostReport: %v", err)
	}
	if resp.GetFile() == nil {
		t.Fatal("no file in the response")
	}
	if resp.GetFile().GetName() != "doctor.txt" {
		t.Errorf("unexpected name %q", resp.GetFile().GetName())
	}
	text := string(resp.GetFile().GetData())
	for _, want := range []string{"host:", "component", "cmake"} {
		if !strings.Contains(text, want) {
			t.Errorf("doctor report missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Generate") {
		t.Error("doctor report looks like a build artefact rather than a report")
	}
}

// TestBuildHostReportTargets: --list-targets answers with the target table only.
func TestBuildHostReportTargets(t *testing.T) {
	resp, err := buildHostReport(&clientpb.GenerateReq{ListTargets: true})
	if err != nil {
		t.Fatalf("buildHostReport: %v", err)
	}
	if got := resp.GetFile().GetName(); got != "targets.txt" {
		t.Fatalf("unexpected name %q", got)
	}
	text := string(resp.GetFile().GetData())
	if !strings.Contains(text, "buildable") {
		t.Errorf("target table has no buildable column:\n%s", text)
	}
	if !strings.Contains(text, "windows/amd64") || !strings.Contains(text, "linux/amd64") {
		t.Errorf("target table does not list the expected targets:\n%s", text)
	}
	// Keep the rendered table in the test output: it is the operator-facing artifact, and a diff in
	// wording is easier to judge from the log than from the assertions above.
	t.Logf("target table:\n%s", text)
}

// TestBuildHostReportPrefersTargets: both flags set means the narrower question wins, deterministically.
func TestBuildHostReportPrefersTargets(t *testing.T) {
	resp, err := buildHostReport(&clientpb.GenerateReq{Doctor: true, ListTargets: true})
	if err != nil {
		t.Fatalf("buildHostReport: %v", err)
	}
	if got := resp.GetFile().GetName(); got != "targets.txt" {
		t.Fatalf("both flags should answer --list-targets, got %q", got)
	}
}
