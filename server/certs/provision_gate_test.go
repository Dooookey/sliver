//go:build server && go_sqlite && sliver_generate

package certs

import (
	"os"
	"path/filepath"
	"testing"
)

// TestProvisionGateRoot creates the certificate authorities that the implant-generation tests need.
//
// Why this exists: server/generate signs an implant certificate with the "mtls-implant" CA. On a root dir with
// no CA (any freshly created SLIVER_ROOT_DIR), GetCertificateAuthority fails and certs.go calls Fatalf - a
// process-level exit, so the failure surfaces as "FAIL" with no test name and no message, and the log line
// that explains it is written to sliver.log inside the root.
//
// A real server provisions this on first start (SetupCAs). The gate cannot run a whole server before every
// test, so this test does the provisioning step and nothing else. It is idempotent: SetupCAs only creates what
// is missing.
func TestProvisionGateRoot(t *testing.T) {
	root := os.Getenv("SLIVER_ROOT_DIR")
	if root == "" {
		t.Skip("SLIVER_ROOT_DIR is not set; the default root is provisioned by a real server start")
	}
	if err := os.MkdirAll(filepath.Join(root, "certs"), 0o700); err != nil {
		t.Fatalf("create certs dir under %s: %v", root, err)
	}

	SetupCAs()

	// Prove it worked rather than trusting the call: the next thing that needs a CA is the generate test.
	if _, _, err := GetCertificateAuthorityPEM("mtls-implant"); err != nil {
		t.Fatalf("mtls-implant CA still missing after setup: %v", err)
	}
	t.Logf("certificate authorities provisioned under %s", root)
}
