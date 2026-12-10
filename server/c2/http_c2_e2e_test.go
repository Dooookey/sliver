package c2

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"testing"

	"github.com/bishopfox/sliver/protobuf/clientpb"
	"github.com/bishopfox/sliver/protobuf/sliverpb"
	"github.com/bishopfox/sliver/server/configs"
	serverCrypto "github.com/bishopfox/sliver/server/cryptography"
	"github.com/bishopfox/sliver/server/db"
	"github.com/bishopfox/sliver/server/db/models"
	"google.golang.org/protobuf/proto"
)

// TestHTTPC2SessionEstablishOverRealHandlers is stage A of the end-to-end plan (docs/refactor/99): a client that is
// written against the documented wire format, talking to the *real* handler chain - router, anonymous handler,
// startSessionHandler - with the real database lookups and the real age key exchange.
//
// It exists because the HTTP transport had only ever been tested against a stub we wrote ourselves, so both ends
// could agree on a format that the actual server does not use. Everything here comes from server/c2/http.go and
// server/cryptography: the 32-byte public-key digest prefix, the HMAC over the session init, the age envelope, the
// cookie, and the follow-up poll.
//
// Not covered here, deliberately: TCP/TLS termination and the built implant. Stage B runs the compiled artifact
// against a listener that is actually listening.
func TestHTTPC2SessionEstablishOverRealHandlers(t *testing.T) {
	// --- server side configuration, as the operator's generate + listen would leave it -------------
	httpC2Config := configs.GenerateDefaultHTTPC2Config()
	httpC2Config.Name = "e2e-http"

	if err := db.SaveHTTPC2Config(httpC2Config); err != nil {
		t.Fatalf("save http c2 config: %v", err)
	}
	t.Cleanup(func() { db.Session().Where("name = ?", "e2e-http").Delete(&models.HttpC2Config{}) })

	implantConfig := &models.ImplantConfig{
		GOOS:             runtime.GOOS,
		GOARCH:           runtime.GOARCH,
		IncludeHTTP:      true,
		HttpC2ConfigName: "e2e-http",
		Format:           clientpb.OutputFormat_EXECUTABLE,
	}
	if err := db.Session().Create(implantConfig).Error; err != nil {
		t.Fatalf("create implant config: %v", err)
	}
	t.Cleanup(func() { db.Session().Delete(implantConfig) })

	// The build row is what the server looks up by public key digest. generate.ImplantBuildSave writes exactly
	// this when an implant is generated, which is why the test must create it: a build that is not registered gets
	// a 404 no matter how correct the client is.
	peerKeyPair, err := serverCrypto.RandomAgeKeyPair()
	if err != nil {
		t.Fatalf("peer keypair: %v", err)
	}
	peerDigest := sha256.Sum256([]byte(peerKeyPair.Public))
	implantBuild := &models.ImplantBuild{
		Name:                "e2e-http-build",
		PeerPublicKey:       peerKeyPair.Public,
		PeerPublicKeyDigest: hex.EncodeToString(peerDigest[:]),
		PeerPrivateKey:      peerKeyPair.Private,
		ImplantConfigID:     implantConfig.ID,
		AgeServerPublicKey:  serverCrypto.AgeServerKeyPair().Public,
	}
	if err := db.Session().Create(implantBuild).Error; err != nil {
		t.Fatalf("create implant build: %v", err)
	}
	t.Cleanup(func() { db.Session().Delete(implantBuild) })

	server := &SliverHTTPC2{
		ServerConf: &clientpb.HTTPListenerReq{Host: "127.0.0.1", Port: 65535},
		HTTPSessions: &HTTPSessions{
			active: map[string]*HTTPSession{},
			mutex:  &sync.RWMutex{},
		},
	}
	handler := server.router()

	// --- client side: the wire format from cryptography/implant.go: AgeKeyExToServer ----------------
	sessionKey := make([]byte, 32)
	if _, err := rand.Read(sessionKey); err != nil {
		t.Fatalf("session key: %v", err)
	}
	initPlaintext, err := proto.Marshal(&sliverpb.HTTPSessionInit{Key: sessionKey})
	if err != nil {
		t.Fatalf("marshal session init: %v", err)
	}
	// hmac(sha256(peer private), plaintext) || plaintext, age-encrypted to the server's public key.
	macKey := sha256.Sum256([]byte(peerKeyPair.Private))
	mac := hmac.New(sha256.New, macKey[:])
	mac.Write(initPlaintext)
	payload := append(mac.Sum(nil), initPlaintext...)
	ciphertext, err := serverCrypto.AgeEncrypt(serverCrypto.AgeServerKeyPair().Public, payload)
	if err != nil {
		t.Fatalf("age encrypt session init: %v", err)
	}
	// The server reads the first 32 bytes as the public key digest before decrypting.
	body := append(append([]byte{}, peerDigest[:]...), ciphertext...)

	// ?a=0 - the default HTTP C2 profile uses a one-character nonce query argument, and a nonce of zero selects
	// the no-op encoder, which is what a plain request body needs.
	startURL := "/session?a=0"
	req := httptest.NewRequest(http.MethodPost, startURL, bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("session start: got %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("session start returned no cookie; the server issued no session identifier")
	}

	server.HTTPSessions.mutex.RLock()
	sessionCount := len(server.HTTPSessions.active)
	server.HTTPSessions.mutex.RUnlock()
	if sessionCount != 1 {
		t.Fatalf("expected exactly one registered session, got %d", sessionCount)
	}

	// --- authenticated poll: the same cookie must be accepted and answered with "nothing to send" -----------
	poll := httptest.NewRequest(http.MethodGet, startURL, nil)
	poll.RemoteAddr = "127.0.0.1:12345"
	for _, cookie := range cookies {
		poll.AddCookie(cookie)
	}
	pollRec := httptest.NewRecorder()
	handler.ServeHTTP(pollRec, poll)

	if pollRec.Code != http.StatusOK && pollRec.Code != http.StatusNoContent &&
		pollRec.Code != http.StatusAccepted {
		t.Fatalf("poll: got %d, want 200/202/204 (body %q)", pollRec.Code, pollRec.Body.String())
	}
	if pollRec.Code == http.StatusNoContent && pollRec.Body.Len() != 0 {
		t.Fatalf("204 with a body (%d bytes)", pollRec.Body.Len())
	}
}
