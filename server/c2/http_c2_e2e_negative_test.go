package c2

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/bishopfox/sliver/protobuf/clientpb"
	serverCrypto "github.com/bishopfox/sliver/server/cryptography"
)

// TestHTTPC2SessionStartRejectsUnknownKey is the negative control for the end-to-end test: a client whose public
// key digest is not registered must not get a session.
//
// Without this, a bug that made the server accept anything - a skipped database lookup, a digest comparison that
// always matched - would leave the positive test green and the transport "working" for every attacker too.
func TestHTTPC2SessionStartRejectsUnknownKey(t *testing.T) {
	server := &SliverHTTPC2{
		ServerConf: &clientpb.HTTPListenerReq{Host: "127.0.0.1", Port: 65535},
		HTTPSessions: &HTTPSessions{
			active: map[string]*HTTPSession{},
			mutex:  &sync.RWMutex{},
		},
	}
	handler := server.router()

	// A well-formed request whose digest belongs to nobody: same shape as the positive test, different key.
	unknownDigest := sha256.Sum256([]byte("no such implant"))
	sessionKey := make([]byte, 32)
	if _, err := rand.Read(sessionKey); err != nil {
		t.Fatalf("session key: %v", err)
	}
	ciphertext, err := serverCrypto.AgeEncrypt(serverCrypto.AgeServerKeyPair().Public, sessionKey)
	if err != nil {
		t.Fatalf("age encrypt: %v", err)
	}
	body := append(append([]byte{}, unknownDigest[:]...), ciphertext...)

	req := httptest.NewRequest(http.MethodPost, "/session?a=0", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code == http.StatusOK {
		t.Fatalf("server accepted a session for an unregistered public key (body %q)", rec.Body.String())
	}
	server.HTTPSessions.mutex.RLock()
	defer server.HTTPSessions.mutex.RUnlock()
	if len(server.HTTPSessions.active) != 0 {
		t.Fatalf("an unregistered key produced %d session(s)", len(server.HTTPSessions.active))
	}
}
