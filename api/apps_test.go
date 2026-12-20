package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// appCall is one request to the site's routes as the person with token, with a JSON body.
func appCall(a *App, method, path, token, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestDevices(t *testing.T) {
	f := newFakeAccounts("ana", "bia")
	a, _ := accountsApp(t, f)
	ctx := context.Background()
	owner := func(token string) string {
		t.Helper()
		var h string
		if err := a.db.QueryRow(ctx, `SELECT u.handle FROM devices d JOIN users u ON u.id = d.user_id WHERE d.token = $1`, token).Scan(&h); err != nil {
			return ""
		}
		return h
	}
	if code, body := appCall(a, "POST", "/api/me/devices", "tok-ana", `{"token":"fcm:APA91b-x1","platform":"android","app":"com.nelsul.cotinha","sandbox":false}`); code != 200 {
		t.Fatalf("add: %d %s", code, body)
	}
	if owner("fcm:APA91b-x1") != "ana" {
		t.Fatal("the phone should be Ana's")
	}
	// Bia signs in on the same phone: it moves to her.
	if code, _ := appCall(a, "POST", "/api/me/devices", "tok-bia", `{"token":"fcm:APA91b-x1","platform":"android","app":"com.nelsul.cotinha"}`); code != 200 || owner("fcm:APA91b-x1") != "bia" {
		t.Fatalf("move: %d %s", code, owner("fcm:APA91b-x1"))
	}
	for _, bad := range []string{`{"token":"short","platform":"ios"}`, `{"token":"0123456789abcdef","platform":"web"}`, `{"token":"0123456789abcdef","platform":"ios","extra":1}`} {
		if code, _ := appCall(a, "POST", "/api/me/devices", "tok-ana", bad); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	// Ana can't drop Bia's phone; Bia can, percent-encoded.
	appCall(a, "DELETE", "/api/me/devices/fcm%3AAPA91b-x1", "tok-ana", "")
	if owner("fcm:APA91b-x1") != "bia" {
		t.Fatal("someone else's phone stays")
	}
	if code, _ := appCall(a, "DELETE", "/api/me/devices/fcm%3AAPA91b-x1", "tok-bia", ""); code != 200 || owner("fcm:APA91b-x1") != "" {
		t.Fatal("her own phone goes")
	}
	if code, _ := appCall(a, "POST", "/api/me/devices", "", `{"token":"0123456789abcdef","platform":"ios"}`); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}

func TestWidget(t *testing.T) {
	f := newFakeAccounts("ana", "bia", "caio")
	a, _ := accountsApp(t, f)
	ctx := context.Background()
	// Everyone opens Cotinha once.
	for _, h := range []string{"ana", "bia", "caio"} {
		if code, body := appCall(a, "GET", "/api/me", "tok-"+h, ""); code != 200 {
			t.Fatalf("%s: %d %s", h, code, body)
		}
	}
	// Ana paid 60 for the three of them (Bia and Caio owe 20 each); Caio paid 10 for Ana and himself.
	if _, err := a.db.Exec(ctx, `
		WITH u AS (SELECT handle::text AS h, id FROM users),
		pizza AS (INSERT INTO cotinhas (creditor_id, title, total_cents, split_mode)
			SELECT id, 'Pizza', 6000, 'equal' FROM u WHERE h = 'ana' RETURNING id),
		uber AS (INSERT INTO cotinhas (creditor_id, title, total_cents, split_mode)
			SELECT id, 'Uber', 1000, 'equal' FROM u WHERE h = 'caio' RETURNING id)
		INSERT INTO cotinha_shares (cotinha_id, user_id, amount_cents)
		SELECT pizza.id, u.id, 2000 FROM pizza, u
		UNION ALL SELECT uber.id, u.id, 500 FROM uber, u WHERE u.h IN ('ana', 'caio')`); err != nil {
		t.Fatal(err)
	}
	// Bia said she paid 20: waiting for Ana.
	if _, err := a.db.Exec(ctx, `INSERT INTO payments (payer_id, payee_id, amount_cents, method)
		SELECT b.id, a.id, 2000, 'pix_manual' FROM users a, users b WHERE a.handle = 'ana' AND b.handle = 'bia'`); err != nil {
		t.Fatal(err)
	}
	code, body := appCall(a, "GET", "/api/me/widget", "tok-ana", "")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var w WidgetData
	if err := json.Unmarshal([]byte(body), &w); err != nil {
		t.Fatal(err)
	}
	// Bia's pending payment isn't confirmed: she still owes it.
	if w.ToReceive != 4000 || w.ToPay != 500 || w.ToConfirm != 1 || w.UpdatedAt.IsZero() || len(w.People) != 2 ||
		w.People[0].Name != "bia" || w.People[0].Net != 2000 || w.People[1].Name != "caio" || w.People[1].Net != 1500 {
		t.Fatalf("widget %s", body)
	}
	if code, _ := appCall(a, "GET", "/api/me/widget", "", ""); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}

func TestAppLinkFiles(t *testing.T) {
	a := &App{}
	for _, p := range []string{"/.well-known/apple-app-site-association", "/.well-known/assetlinks.json"} {
		if code, _ := appCall(a, "GET", p, "", ""); code != 404 {
			t.Errorf("%s without settings: %d", p, code)
		}
	}
	a.cfg.AppleTeamID = "TEAM123456"
	a.cfg.AndroidCertSHA256 = certList(" aa:bb , cc:dd ")
	code, body := appCall(a, "GET", "/.well-known/apple-app-site-association", "", "")
	if code != 200 || !strings.Contains(body, `"appIDs":["TEAM123456.com.nelsul.cotinha"]`) || !strings.Contains(body, `{"/":"/pagamento/*"}`) {
		t.Fatalf("aasa: %d %s", code, body)
	}
	code, body = appCall(a, "GET", "/.well-known/assetlinks.json", "", "")
	if code != 200 || !strings.Contains(body, `"package_name":"com.nelsul.cotinha"`) || !strings.Contains(body, `["AA:BB","CC:DD"]`) {
		t.Fatalf("assetlinks: %d %s", code, body)
	}
}
