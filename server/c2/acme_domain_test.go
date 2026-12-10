package c2

import (
	"strings"
	"testing"
)

// TestValidateACMEDomain covers the configuration that produced a permanently broken listener in the field:
//
//	https --lhost 172.30.231.143 --lport 8443 --lets-encrypt     (no --domain at all)
//
// The listener started, every implant handshake was answered with a fatal alert, and the only thing the operator
// could see was "the peer sent a fatal alert". ACME cannot do better: it issues certificates for public DNS names.
func TestValidateACMEDomain(t *testing.T) {
	rejected := map[string]string{
		"":               "no domain",
		"172.30.231.143": "private IP",
		"127.0.0.1":      "loopback",
		"localhost":      "localhost",
		"host.local":     "mDNS name",
		"implant":        "not fully qualified",
	}
	for domain, why := range rejected {
		if err := validateACMEDomain(domain); err == nil {
			t.Errorf("%q (%s) was accepted; ACME cannot issue for it", domain, why)
		}
	}

	accepted := []string{"c2.example.com", "a.b.example.org"}
	for _, domain := range accepted {
		if err := validateACMEDomain(domain); err != nil {
			t.Errorf("%q was rejected: %v", domain, err)
		}
	}
}

// TestValidateACMEDomainMessageIsActionable: the message has to name the three ways forward, because "invalid
// domain" leaves an operator with no move.
func TestValidateACMEDomainMessageIsActionable(t *testing.T) {
	err := validateACMEDomain("172.30.231.143")
	if err == nil {
		t.Fatal("private IP accepted")
	}
	msg := err.Error()
	for _, want := range []string{"--domain", "--cert", "--lets-encrypt"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message does not mention %q: %s", want, msg)
		}
	}
}
