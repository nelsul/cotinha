package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests need a Postgres they may create databases in (TEST_DATABASE_URL); without
// it they are skipped. Locally: TEST_DATABASE_URL=postgres://cotinha:cotinha@127.0.0.1:5434/cotinha
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("cotinha_test_%d", rand.Uint32())
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		_, _ = admin.Exec(context.Background(), `DROP DATABASE `+name+` WITH (FORCE)`)
		admin.Close()
	})
	if err := migrate(ctx, db, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	return db
}

// fakeAccounts stands in for the account service: tokens are "tok-<handle>".
type fakeAccounts struct {
	people  map[string]*Account // by handle
	friends map[[2]string]bool
	down    bool
}

func newFakeAccounts(handles ...string) *fakeAccounts {
	f := &fakeAccounts{people: map[string]*Account{}, friends: map[[2]string]bool{}}
	for i, h := range handles {
		f.people[h] = &Account{ID: fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1), Email: h + "@example.test", Name: h, Handle: h, UpdatedAt: time.Unix(1, 0)}
	}
	return f
}

func (f *fakeAccounts) befriend(x, y string) {
	a, b := f.people[x].ID, f.people[y].ID
	f.friends[[2]string{a, b}], f.friends[[2]string{b, a}] = true, true
}

func (f *fakeAccounts) Session(_ context.Context, token string) (*Account, error) {
	if f.down {
		return nil, errors.New("account service down")
	}
	if p, ok := f.people[strings.TrimPrefix(token, "tok-")]; ok && strings.HasPrefix(token, "tok-") {
		c := *p
		return &c, nil
	}
	return nil, nil
}

func (f *fakeAccounts) Forget(string) {}

func (f *fakeAccounts) Account(_ context.Context, id string) (*Account, error) {
	for _, p := range f.people {
		if p.ID == id {
			c := *p
			return &c, nil
		}
	}
	return nil, nil
}

func (f *fakeAccounts) Friends(_ context.Context, id string) ([]Account, error) {
	var out []Account
	for _, p := range f.people {
		if f.friends[[2]string{id, p.ID}] {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (f *fakeAccounts) AreFriends(_ context.Context, x, y string) (bool, error) {
	return f.friends[[2]string{x, y}], nil
}

func accountsApp(t *testing.T, f *fakeAccounts) (*App, func(method, path, token string) (int, string)) {
	t.Helper()
	a := &App{cfg: Config{AccountsToken: "secret"}, db: testDB(t), accounts: f, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	h, internal := a.routes(), a.internalRoutes()
	return a, func(method, path, token string) (int, string) {
		req := httptest.NewRequest(method, path, nil)
		target := h
		if strings.HasPrefix(path, "/internal/") {
			target = internal
			req.Header.Set("Authorization", "Bearer "+token)
		} else if token != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		}
		rec := httptest.NewRecorder()
		target.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
}

func TestAccountsLinkByEmailKeepsPixAndCopiesProfile(t *testing.T) {
	f := newFakeAccounts("ana")
	a, call := accountsApp(t, f)
	ctx := context.Background()
	var old string
	if err := a.db.QueryRow(ctx, `INSERT INTO users (email, name, handle, pix_key_type, pix_key)
		VALUES ('ana@example.test', 'Ana Antiga', 'ana.antiga', 'email', 'ana@example.test') RETURNING id`).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if code, body := call("GET", "/api/me", "tok-ana"); code != 200 || !strings.Contains(body, `"onboarded":true`) {
		t.Fatalf("me: %d %s", code, body)
	}
	var id, name, handle, pix string
	if err := a.db.QueryRow(ctx, `SELECT id, name, handle, pix_key FROM users WHERE email = 'ana@example.test'`).Scan(&id, &name, &handle, &pix); err != nil {
		t.Fatal(err)
	}
	if id != old || name != "ana" || handle != "ana" || pix != "ana@example.test" {
		t.Fatalf("got %s %q @%s pix %q", id, name, handle, pix)
	}
}

func TestAccountsNewAccountKeepsLocalProfile(t *testing.T) {
	f := newFakeAccounts("ana")
	f.people["ana"].Name, f.people["ana"].Handle = "", ""
	a, call := accountsApp(t, f)
	ctx := context.Background()
	if _, err := a.db.Exec(ctx, `INSERT INTO users (email, name, handle) VALUES ('ana@example.test', 'Ana', 'ana')`); err != nil {
		t.Fatal(err)
	}
	if code, _ := call("GET", "/api/me", "tok-ana"); code != 200 {
		t.Fatal("me")
	}
	var name, handle string
	_ = a.db.QueryRow(ctx, `SELECT name, handle FROM users WHERE email = 'ana@example.test'`).Scan(&name, &handle)
	if name != "Ana" || handle != "ana" {
		t.Fatalf("got %q @%s: an empty account must not blank the local profile", name, handle)
	}
}

func TestAccountsSessionErrors(t *testing.T) {
	f := newFakeAccounts("ana")
	_, call := accountsApp(t, f)
	if code, _ := call("GET", "/api/me", ""); code != 401 {
		t.Errorf("no cookie: %d", code)
	}
	if code, _ := call("GET", "/api/me", "tok-nobody"); code != 401 {
		t.Errorf("unknown session: %d", code)
	}
	f.down = true
	if code, _ := call("GET", "/api/me", "tok-ana"); code != 503 {
		t.Errorf("account service down: %d", code)
	}
}

func TestAccountsFriendsEventsAndUnfriendCheck(t *testing.T) {
	f := newFakeAccounts("ana", "bia")
	f.befriend("ana", "bia")
	a, call := accountsApp(t, f)
	ctx := context.Background()
	if code, _ := call("GET", "/api/me", "tok-ana"); code != 200 {
		t.Fatal("me")
	}
	// Bia never opened Cotinha: she shows up in Ana's friends, with a local row.
	if code, body := call("GET", "/api/friends", "tok-ana"); code != 200 || !strings.Contains(body, `"handle":"bia"`) {
		t.Fatalf("friends: %d %s", code, body)
	}
	ana, bia := f.people["ana"].ID, f.people["bia"].ID

	// Internal calls need the token.
	if code, _ := call("GET", "/internal/accounts/can-unfriend?a="+ana+"&b="+bia, "wrong"); code != 401 {
		t.Fatalf("wrong token: %d", code)
	}
	// An event becomes a notification for the person it is about.
	req := httptest.NewRequest("POST", "/internal/accounts/events", strings.NewReader(`{"type":"friend_accepted","from":"`+bia+`","to":"`+ana+`"}`))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	a.internalRoutes().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("event: %d %s", rec.Code, rec.Body)
	}
	var kind, actor string
	if err := a.db.QueryRow(ctx, `SELECT n.kind, u.handle FROM notifications n JOIN users u ON u.id = n.actor_id
		JOIN users me ON me.id = n.user_id WHERE me.handle = 'ana'`).Scan(&kind, &actor); err != nil {
		t.Fatal(err)
	}
	if kind != "friend_accepted" || actor != "bia" {
		t.Fatalf("notification %s from @%s", kind, actor)
	}

	// No debt: they may unfriend. Bia owes Ana: they may not.
	if code, body := call("GET", "/internal/accounts/can-unfriend?a="+ana+"&b="+bia, "secret"); code != 200 || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("no debt: %d %s", code, body)
	}
	if _, err := a.db.Exec(ctx, `
		WITH c AS (INSERT INTO cotinhas (creditor_id, title, total_cents, split_mode)
			SELECT id, 'Pizza', 2000, 'equal' FROM users WHERE handle = 'ana' RETURNING id, creditor_id)
		INSERT INTO cotinha_shares (cotinha_id, user_id, amount_cents)
		SELECT c.id, c.creditor_id, 1000 FROM c UNION ALL SELECT c.id, (SELECT id FROM users WHERE handle = 'bia'), 1000 FROM c`); err != nil {
		t.Fatal(err)
	}
	if code, body := call("GET", "/internal/accounts/can-unfriend?a="+bia+"&b="+ana, "secret"); code != 200 || !strings.Contains(body, `"ok":false`) {
		t.Fatalf("open debt: %d %s", code, body)
	}
}
