package main

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// seen is one request a fake push service got.
type seen struct {
	path   string
	header http.Header
	body   []byte
}

// recorder is a fake push service that records requests and answers with reply.
type recorder struct {
	mu    sync.Mutex
	got   []seen
	reply func(r *http.Request) (int, string)
}

func (rc *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	rc.mu.Lock()
	rc.got = append(rc.got, seen{r.URL.Path, r.Header.Clone(), body})
	reply := rc.reply
	rc.mu.Unlock()
	status, out := 200, ""
	if reply != nil {
		status, out = reply(r)
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, out)
}

func (rc *recorder) last() seen {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return rc.got[len(rc.got)-1]
}

// jwtParts splits a JWT and decodes its header and claims (nil when it isn't one).
func jwtParts(jwt string) (head, claims map[string]any, signing string, sig []byte) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return nil, nil, "", nil
	}
	enc := base64.RawURLEncoding
	h, _ := enc.DecodeString(parts[0])
	c, _ := enc.DecodeString(parts[1])
	sig, _ = enc.DecodeString(parts[2])
	if json.Unmarshal(h, &head) != nil || json.Unmarshal(c, &claims) != nil {
		return nil, nil, "", nil
	}
	return head, claims, parts[0] + "." + parts[1], sig
}

func asJSON(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	return v
}

func TestAPNsRequests(t *testing.T) {
	if p, err := newAPNs("", "KEY", "TEAM"); p != nil || err != nil {
		t.Fatal("no key: APNs is off, without an error")
	}
	if _, err := newAPNs("not a key", "KEY", "TEAM"); err == nil {
		t.Fatal("a broken key should say so")
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pemText := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	// As the .env file has it: one line, its breaks written as \n.
	p, err := newAPNs(strings.ReplaceAll(pemText, "\n", `\n`), "KEY1234567", "TEAM123456")
	if err != nil || p == nil {
		t.Fatal(err)
	}
	if p.host != "https://api.push.apple.com" || p.sandbox != "https://api.sandbox.push.apple.com" {
		t.Fatalf("hosts %s %s", p.host, p.sandbox)
	}
	rc := &recorder{}
	srv := httptest.NewServer(rc)
	defer srv.Close()
	p.host, p.sandbox = srv.URL+"/production", srv.URL+"/development"
	ctx := context.Background()
	token := strings.Repeat("0f", 32)

	// An alert, to a phone on the production host.
	m := PushMessage{Title: "Pagamento para conferir", Body: "Davi diz que te pagou R$ 30,00. Toque para conferir.", Path: "/pagamento/p1",
		Thread: "pagamentos", Collapse: "payment-p1", Channel: "pagamentos", Badge: 2, Expires: time.Unix(1797048000, 0)}
	if err := p.Push(ctx, Device{Token: token, Platform: "ios", App: appID}, m); err != nil {
		t.Fatal(err)
	}
	got := rc.last()
	if got.path != "/production/3/device/"+token {
		t.Fatalf("path %s", got.path)
	}
	for k, v := range map[string]string{"apns-topic": appID, "apns-push-type": "alert", "apns-priority": "10",
		"apns-collapse-id": "payment-p1", "apns-expiration": "1797048000", "content-type": "application/json"} {
		if got.header.Get(k) != v {
			t.Errorf("%s: %q, want %q", k, got.header.Get(k), v)
		}
	}
	want := asJSON(t, []byte(`{"aps":{"alert":{"title":"Pagamento para conferir","body":"Davi diz que te pagou R$ 30,00. Toque para conferir."},"sound":"default","thread-id":"pagamentos","badge":2},"path":"/pagamento/p1"}`))
	if g := asJSON(t, got.body); !reflect.DeepEqual(g, want) {
		t.Fatalf("payload %s", got.body)
	}
	// The provider token: ES256, signed with the team's key.
	auth := got.header.Get("authorization")
	if !strings.HasPrefix(auth, "bearer ") {
		t.Fatalf("authorization %q", auth)
	}
	head, claims, signing, sig := jwtParts(strings.TrimPrefix(auth, "bearer "))
	if head["alg"] != "ES256" || head["kid"] != "KEY1234567" || claims["iss"] != "TEAM123456" || len(sig) != 64 {
		t.Fatalf("jwt %v %v", head, claims)
	}
	if iat, _ := claims["iat"].(float64); time.Since(time.Unix(int64(iat), 0)) > time.Minute {
		t.Fatalf("iat %v", claims["iat"])
	}
	sum := sha256.Sum256([]byte(signing))
	if !ecdsa.Verify(&key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("bad JWT signature")
	}

	// A development build goes to the sandbox host, with the same (cached) token; no collapse
	// or expiry unless asked, and a badge of -1 leaves the icon's number as it is.
	if err := p.Push(ctx, Device{Token: token, Platform: "ios", App: appID, Sandbox: true}, PushMessage{Title: "a", Body: "b", Path: "/", Badge: -1}); err != nil {
		t.Fatal(err)
	}
	got = rc.last()
	if got.path != "/development/3/device/"+token || got.header.Get("authorization") != auth ||
		got.header.Get("apns-collapse-id") != "" || got.header.Get("apns-expiration") != "" || strings.Contains(string(got.body), "badge") {
		t.Fatalf("sandbox push %s %v %s", got.path, got.header, got.body)
	}

	// Phones that are gone, and other failures.
	for _, c := range []struct {
		status int
		body   string
		gone   bool
	}{
		{410, `{"reason":"Unregistered"}`, true},
		{400, `{"reason":"BadDeviceToken"}`, true},
		{500, `{"reason":"InternalServerError"}`, false},
		{403, `{"reason":"ExpiredProviderToken"}`, false},
	} {
		rc.mu.Lock()
		rc.reply = func(*http.Request) (int, string) { return c.status, c.body }
		rc.mu.Unlock()
		err := p.Push(ctx, Device{Token: token, Platform: "ios", App: appID}, m)
		if err == nil || errors.Is(err, errGoneDevice) != c.gone {
			t.Errorf("%d %s: %v", c.status, c.body, err)
		}
	}
	// Apple refused the provider token: the next push signs a new one.
	p.mu.Lock()
	fresh := p.jwt == ""
	p.mu.Unlock()
	if !fresh {
		t.Fatal("an expired provider token should be dropped")
	}
}

func TestFCMRequests(t *testing.T) {
	if p, err := newFCM("  "); p != nil || err != nil {
		t.Fatal("no service account: FCM is off, without an error")
	}
	if _, err := newFCM("{not json"); err == nil {
		t.Fatal("a broken service account should say so")
	}
	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(rk)
	var tokenCalls int
	var mu sync.Mutex
	calls := func() int {
		mu.Lock()
		defer mu.Unlock()
		return tokenCalls
	}
	access := "ya29.test-access-1"
	send := &recorder{}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	tokenURI := srv.URL + "/token"
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tokenCalls++
		mu.Unlock()
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			http.Error(w, "grant", 400)
			return
		}
		head, claims, signing, sig := jwtParts(r.Form.Get("assertion"))
		sum := sha256.Sum256([]byte(signing))
		iat, _ := claims["iat"].(float64)
		exp, _ := claims["exp"].(float64)
		if rsa.VerifyPKCS1v15(&rk.PublicKey, crypto.SHA256, sum[:], sig) != nil || head["alg"] != "RS256" || head["kid"] != "key-id-1" ||
			claims["iss"] != "pusher@demo-project.example.test" || claims["scope"] != "https://www.googleapis.com/auth/firebase.messaging" ||
			claims["aud"] != tokenURI || exp-iat != 3600 {
			http.Error(w, "assertion", 401)
			return
		}
		mu.Lock()
		tok := access
		mu.Unlock()
		_, _ = io.WriteString(w, `{"access_token":"`+tok+`","expires_in":3599,"token_type":"Bearer"}`)
	})
	mux.Handle("/v1/projects/demo-project/messages:send", send)

	sa, _ := json.MarshalIndent(map[string]string{
		"type": "service_account", "project_id": "demo-project", "private_key_id": "key-id-1",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "pusher@demo-project.example.test", "token_uri": tokenURI,
	}, "", "  ")
	// As the .env file has it: base64 on one line. Plain JSON works too.
	if p, err := newFCM(string(sa)); err != nil || p == nil {
		t.Fatalf("plain JSON: %v", err)
	}
	p, err := newFCM(base64.StdEncoding.EncodeToString(sa))
	if err != nil || p == nil {
		t.Fatal(err)
	}
	if p.sendURL != "https://fcm.googleapis.com/v1/projects/demo-project/messages:send" {
		t.Fatalf("send url %s", p.sendURL)
	}
	p.sendURL = srv.URL + "/v1/projects/demo-project/messages:send"
	ctx := context.Background()
	d := Device{Token: "fcm-token:APA91b-test", Platform: "android", App: appID}
	m := PushMessage{Title: "Pagamento para conferir", Body: "Davi diz que te pagou R$ 30,00.", Path: "/pagamento/p1", Thread: "pagamentos",
		Collapse: "payment-p1", Channel: "pagamentos", Expires: time.Now().Add(10 * time.Minute)}

	if err := p.Push(ctx, d, m); err != nil {
		t.Fatal(err)
	}
	got := send.last()
	if got.header.Get("Authorization") != "Bearer ya29.test-access-1" || got.header.Get("Content-Type") != "application/json" {
		t.Fatalf("headers %v", got.header)
	}
	var body struct {
		Message struct {
			Token        string            `json:"token"`
			Notification map[string]string `json:"notification"`
			Data         map[string]string `json:"data"`
			Android      struct {
				Priority     string            `json:"priority"`
				TTL          string            `json:"ttl"`
				Notification map[string]string `json:"notification"`
			} `json:"android"`
		} `json:"message"`
	}
	if err := json.Unmarshal(got.body, &body); err != nil {
		t.Fatal(err)
	}
	msg := body.Message
	ttl, _ := strconv.Atoi(strings.TrimSuffix(msg.Android.TTL, "s"))
	if msg.Token != d.Token || !reflect.DeepEqual(msg.Notification, map[string]string{"title": m.Title, "body": m.Body}) ||
		!reflect.DeepEqual(msg.Data, map[string]string{"path": "/pagamento/p1", "thread": "pagamentos"}) || msg.Android.Priority != "HIGH" ||
		!reflect.DeepEqual(msg.Android.Notification, map[string]string{"channel_id": "pagamentos", "tag": "payment-p1"}) ||
		!strings.HasSuffix(msg.Android.TTL, "s") || ttl < 590 || ttl > 600 {
		t.Fatalf("message %s", got.body)
	}

	// The access token is kept: a second push doesn't ask Google again.
	if err := p.Push(ctx, d, PushMessage{Title: "Pedido de amizade", Body: "x", Path: "/amigos", Channel: "amigos"}); err != nil {
		t.Fatal(err)
	}
	if n := calls(); n != 1 {
		t.Fatalf("%d token calls, want 1", n)
	}
	var plain map[string]any
	_ = json.Unmarshal(send.last().body, &plain)
	if a := plain["message"].(map[string]any)["android"].(map[string]any); a["ttl"] != nil || a["notification"].(map[string]any)["tag"] != nil {
		t.Fatalf("no expiry or collapse unless asked: %v", a)
	}

	// Google turned the access token down: a new one, and the push goes through.
	mu.Lock()
	access = "ya29.test-access-2"
	mu.Unlock()
	send.mu.Lock()
	send.reply = func(r *http.Request) (int, string) {
		if r.Header.Get("Authorization") != "Bearer ya29.test-access-2" {
			return 401, `{"error":{"code":401,"status":"UNAUTHENTICATED"}}`
		}
		return 200, `{"name":"projects/demo-project/messages/1"}`
	}
	send.mu.Unlock()
	if err := p.Push(ctx, d, m); err != nil {
		t.Fatalf("after a refused token: %v", err)
	}
	if n := calls(); n != 2 {
		t.Fatalf("%d token calls, want 2", n)
	}

	// The app was removed from the phone.
	send.mu.Lock()
	send.reply = func(*http.Request) (int, string) {
		return 404, `{"error":{"code":404,"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`
	}
	send.mu.Unlock()
	if err := p.Push(ctx, d, m); !errors.Is(err, errGoneDevice) {
		t.Fatalf("unregistered: %v", err)
	}
	// Tokens FCM will never take are gone too (made up, or another Firebase project's); an
	// invalid argument elsewhere in the message is our fault, not the token's.
	for _, c := range []struct {
		status int
		body   string
		gone   bool
	}{
		{400, `{"error":{"code":400,"message":"The registration token is not a valid FCM registration token","status":"INVALID_ARGUMENT","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"INVALID_ARGUMENT"}]}}`, true},
		{400, `{"error":{"code":400,"message":"Request contains an invalid argument.","status":"INVALID_ARGUMENT","details":[{"@type":"type.googleapis.com/google.rpc.BadRequest","fieldViolations":[{"field":"message.token","description":"Invalid registration token"}]}]}}`, true},
		{403, `{"error":{"code":403,"message":"SenderId mismatch","status":"PERMISSION_DENIED","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"SENDER_ID_MISMATCH"}]}}`, true},
		{400, `{"error":{"code":400,"message":"Request contains an invalid argument.","status":"INVALID_ARGUMENT","details":[{"@type":"type.googleapis.com/google.rpc.BadRequest","fieldViolations":[{"field":"message.android.ttl","description":"Invalid duration"}]}]}}`, false},
		{400, `registration token, but not JSON`, false},
		{403, `{"error":{"code":403,"message":"Permission denied.","status":"PERMISSION_DENIED"}}`, false},
	} {
		send.mu.Lock()
		send.reply = func(*http.Request) (int, string) { return c.status, c.body }
		send.mu.Unlock()
		if err := p.Push(ctx, d, m); err == nil || errors.Is(err, errGoneDevice) != c.gone {
			t.Errorf("%d %s: %v", c.status, c.body, err)
		}
	}
	send.mu.Lock()
	send.reply = func(*http.Request) (int, string) { return 500, `{"error":{"code":500}}` }
	send.mu.Unlock()
	if err := p.Push(ctx, d, m); err == nil || errors.Is(err, errGoneDevice) {
		t.Fatalf("server error: %v", err)
	}
}

func TestPushRouter(t *testing.T) {
	// Each platform goes through its own service; a service that is off drops its pushes quietly.
	r := pushRouter{}
	ctx := context.Background()
	if err := r.Push(ctx, Device{Token: "x", Platform: "ios"}, PushMessage{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Push(ctx, Device{Token: "x", Platform: "android"}, PushMessage{}); err != nil {
		t.Fatal(err)
	}
}
