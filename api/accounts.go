package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// People log in, edit their profile and make friends at the account service
// (accounts.nelsul.com, github.com/nelsul/accounts), shared by every nelsul.com app. The
// browser talks to it directly for that; this server only asks it, on the internal Docker
// network, whose session a cookie is and who is friends with whom.
//
// Cotinha keeps a local users row per account (users.account_id) for its own tables
// (cotinhas, payments, notifications) and the Pix key, which stays here. The row is linked
// by email the first time someone shows up and keeps a copy of their name, @ and photo,
// refreshed whenever the account changes.

// sessionCookie is the account service's cookie, set on the parent domain.
const sessionCookie = "nelsul_session"

// Account is a person as the account service describes them.
type Account struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Handle    string    `json:"handle"`
	AvatarURL string    `json:"avatar_url"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Accounts is what Cotinha asks the account service. Tests use a fake.
type Accounts interface {
	// Session returns the account behind a session token, or nil when there is none.
	Session(ctx context.Context, token string) (*Account, error)
	// Forget drops what is cached for a session, after the person changed their profile.
	Forget(token string)
	Account(ctx context.Context, id string) (*Account, error)
	Friends(ctx context.Context, accountID string) ([]Account, error)
	AreFriends(ctx context.Context, a, b string) (bool, error)
}

// accountsClient calls the internal API of the account service.
type accountsClient struct {
	base, token string
	http        *http.Client

	mu       sync.Mutex
	sessions map[string]cachedSession
}

type cachedSession struct {
	account *Account
	until   time.Time
}

// sessionCacheTTL is how long a session is trusted without asking again. A logout takes
// at most this long to reach Games Night.
const sessionCacheTTL = time.Minute

func newAccountsClient(base, token string) *accountsClient {
	return &accountsClient{base: strings.TrimRight(base, "/"), token: token, http: &http.Client{Timeout: 5 * time.Second}, sessions: map[string]cachedSession{}}
}

func (c *accountsClient) get(ctx context.Context, path string, header http.Header, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return 0, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("accounts %s: %w", path, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	return res.StatusCode, json.NewDecoder(res.Body).Decode(out)
}

func (c *accountsClient) Session(ctx context.Context, token string) (*Account, error) {
	if token == "" {
		return nil, nil
	}
	key := hashToken(token)
	c.mu.Lock()
	cached, ok := c.sessions[key]
	c.mu.Unlock()
	if ok && time.Now().Before(cached.until) {
		return cached.account, nil
	}
	var acc Account
	status, err := c.get(ctx, "/internal/session", http.Header{"X-Session-Token": {token}}, &acc)
	if err != nil {
		return nil, err
	}
	var out *Account
	switch status {
	case http.StatusOK:
		out = &acc
	case http.StatusUnauthorized:
	default:
		return nil, fmt.Errorf("accounts session: status %d", status)
	}
	c.mu.Lock()
	if len(c.sessions) > 10000 {
		c.sessions = map[string]cachedSession{}
	}
	c.sessions[key] = cachedSession{account: out, until: time.Now().Add(sessionCacheTTL)}
	c.mu.Unlock()
	return out, nil
}

func (c *accountsClient) Forget(token string) {
	c.mu.Lock()
	delete(c.sessions, hashToken(token))
	c.mu.Unlock()
}

func (c *accountsClient) Account(ctx context.Context, id string) (*Account, error) {
	var acc Account
	status, err := c.get(ctx, "/internal/accounts/"+url.PathEscape(id), nil, &acc)
	if err != nil {
		return nil, err
	}
	switch status {
	case http.StatusOK:
		return &acc, nil
	case http.StatusNotFound:
		return nil, nil
	}
	return nil, fmt.Errorf("accounts account: status %d", status)
}

func (c *accountsClient) Friends(ctx context.Context, accountID string) ([]Account, error) {
	var out []Account
	status, err := c.get(ctx, "/internal/accounts/"+url.PathEscape(accountID)+"/friends", nil, &out)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("accounts friends: status %d", status)
	}
	return out, err
}

func (c *accountsClient) AreFriends(ctx context.Context, a, b string) (bool, error) {
	var out struct {
		Friends bool `json:"friends"`
	}
	status, err := c.get(ctx, "/internal/friends?"+url.Values{"a": {a}, "b": {b}}.Encode(), nil, &out)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("accounts are-friends: status %d", status)
	}
	return out.Friends, err
}

// linked remembers which account version each local row already copies, so most requests
// don't write anything.
type linked struct {
	mu   sync.Mutex
	seen map[string]time.Time // account id → updated_at copied
}

// linkUser returns the local user of an account, creating or updating the row when needed.
func (a *App) linkUser(ctx context.Context, acc Account) (string, error) {
	if acc.ID == "" || acc.Email == "" {
		return "", fmt.Errorf("account %q without an email: can't link it", acc.ID)
	}
	a.links.mu.Lock()
	seen, ok := a.links.seen[acc.ID]
	a.links.mu.Unlock()
	var id string
	if ok && seen.Equal(acc.UpdatedAt) {
		if err := a.db.QueryRow(ctx, `SELECT id FROM users WHERE account_id = $1`, acc.ID).Scan(&id); err == nil {
			return id, nil
		} else if !isNoRows(err) {
			return "", err
		}
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var name, handle, avatar string
	err = tx.QueryRow(ctx, `SELECT id, name, coalesce(handle::text, ''), avatar_url FROM users WHERE account_id = $1 FOR UPDATE`, acc.ID).Scan(&id, &name, &handle, &avatar)
	if isNoRows(err) {
		// People who were here before the account service: same email.
		err = tx.QueryRow(ctx, `UPDATE users SET account_id = $1 WHERE email = $2 AND account_id IS NULL
			RETURNING id, name, coalesce(handle::text, ''), avatar_url`, acc.ID, acc.Email).Scan(&id, &name, &handle, &avatar)
	}
	if isNoRows(err) {
		err = tx.QueryRow(ctx, `INSERT INTO users (email, account_id) VALUES ($1, $2) RETURNING id, name, coalesce(handle::text, ''), avatar_url`,
			acc.Email, acc.ID).Scan(&id, &name, &handle, &avatar)
	}
	if err != nil {
		return "", err
	}
	// A brand-new account has no name or @ until the person picks them: keep what Cotinha
	// already had rather than blanking it.
	if acc.Name == "" {
		acc.Name = name
	}
	if acc.Handle == "" {
		acc.Handle = handle
	}
	changed := name != acc.Name || handle != acc.Handle || avatar != acc.AvatarURL
	if changed {
		// A @ is unique here too. Someone who gave it up at the account service may still
		// hold it locally until they come back, so it moves now.
		if acc.Handle != "" {
			if _, err := tx.Exec(ctx, `UPDATE users SET handle = NULL WHERE handle = $1 AND id <> $2`, acc.Handle, id); err != nil {
				return "", err
			}
		}
		var h *string
		if acc.Handle != "" {
			h = &acc.Handle
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET name = $1, handle = $2, avatar_url = $3, email = $4 WHERE id = $5`,
			acc.Name, h, acc.AvatarURL, acc.Email, id); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	a.links.mu.Lock()
	if a.links.seen == nil || len(a.links.seen) > 10000 {
		a.links.seen = map[string]time.Time{}
	}
	a.links.seen[acc.ID] = acc.UpdatedAt
	a.links.mu.Unlock()
	return id, nil
}

// requireUser finds the person behind the account cookie and their local user.
func (a *App) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil || c.Value == "" {
			writeError(w, 401, "Entre para continuar.")
			return
		}
		acc, err := a.accounts.Session(r.Context(), c.Value)
		if err != nil {
			a.log.Error("accounts session", "err", err)
			writeError(w, 503, "Não deu para conferir o seu login agora. Tente de novo.")
			return
		} else if acc == nil {
			writeError(w, 401, "Entre para continuar.")
			return
		}
		userID, err := a.linkUser(r.Context(), *acc)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), userKey, userID)
		ctx = context.WithValue(ctx, accountKey, acc.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// handleSyncMe copies the account again right away. The login and profile screens call it
// after changing something at the account service, so Cotinha shows it at once.
func (a *App) handleSyncMe(w http.ResponseWriter, r *http.Request) {
	c, _ := r.Cookie(sessionCookie)
	a.accounts.Forget(c.Value)
	acc, err := a.accounts.Session(r.Context(), c.Value)
	if err != nil {
		a.serverError(w, r, err)
		return
	} else if acc == nil {
		writeError(w, 401, "Entre para continuar.")
		return
	}
	id, err := a.linkUser(r.Context(), *acc)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	me, err := a.loadMe(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, me)
}

// handleForgetSession drops the cached session before the site logs out at the account
// service, so Cotinha doesn't keep the person logged in for the cache's minute.
func (a *App) handleForgetSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		a.accounts.Forget(c.Value)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func currentAccount(ctx context.Context) string {
	id, _ := ctx.Value(accountKey).(string)
	return id
}

// accountOf is the account behind a local user, "" when there is none yet.
func (a *App) accountOf(ctx context.Context, userID string) (string, error) {
	var acc *string
	err := a.db.QueryRow(ctx, `SELECT account_id::text FROM users WHERE id = $1`, userID).Scan(&acc)
	if isNoRows(err) {
		return "", nil
	}
	return deref(acc), err
}

// areFriends says whether two local users are friends at the account service.
func (a *App) areFriends(ctx context.Context, x, y string) (bool, error) {
	ax, err := a.accountOf(ctx, x)
	if err != nil || ax == "" {
		return false, err
	}
	ay, err := a.accountOf(ctx, y)
	if err != nil || ay == "" {
		return false, err
	}
	return a.accounts.AreFriends(ctx, ax, ay)
}

// friendUsers lists the local users of someone's friends, creating rows for friends who
// never opened Cotinha (so they can be in a cotinha).
func (a *App) friendUsers(ctx context.Context) ([]string, error) {
	friends, err := a.accounts.Friends(ctx, currentAccount(ctx))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(friends))
	for _, f := range friends {
		id, err := a.linkUser(ctx, f)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// internalRoutes answer the account service on the internal Docker network (INTERNAL_ADDR):
// friend requests and acceptances become Cotinha notifications, and two people with an open
// debt stay friends until they settle it.
func (a *App) internalRoutes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, a.requireAccountsToken)
	r.Post("/internal/accounts/events", a.handleAccountEvent)
	r.Get("/internal/accounts/can-unfriend", a.handleCanUnfriend)
	return r
}

func (a *App) requireAccountsToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if a.cfg.AccountsToken == "" || subtle.ConstantTimeCompare([]byte(got), []byte(a.cfg.AccountsToken)) != 1 {
			writeError(w, 401, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// userOfAccount is the local user of an account id, creating it from the account service
// when the person never opened Cotinha.
func (a *App) userOfAccount(ctx context.Context, id string) (string, error) {
	var local string
	err := a.db.QueryRow(ctx, `SELECT id FROM users WHERE account_id = $1`, id).Scan(&local)
	if err == nil || !isNoRows(err) {
		return local, err
	}
	acc, err := a.accounts.Account(ctx, id)
	if err != nil {
		return "", err
	} else if acc == nil {
		return "", fmt.Errorf("account %s not found", id)
	}
	return a.linkUser(ctx, *acc)
}

// handleAccountEvent turns "from asked to" and "from accepted to's request" into a
// notification for to, as Cotinha did before friends moved to the account service.
func (a *App) handleAccountEvent(w http.ResponseWriter, r *http.Request) {
	var ev struct {
		Type string    `json:"type"`
		From string    `json:"from"`
		To   string    `json:"to"`
		At   time.Time `json:"at"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&ev); err != nil || !uuidRe.MatchString(ev.From) || !uuidRe.MatchString(ev.To) {
		writeError(w, 400, "bad event")
		return
	}
	if ev.Type != "friend_request" && ev.Type != "friend_accepted" {
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	ctx := r.Context()
	from, err := a.userOfAccount(ctx, ev.From)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	to, err := a.userOfAccount(ctx, ev.To)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := notify(ctx, a.db, to, ev.Type, from, "", "", 0); err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleCanUnfriend keeps two people friends while one of them owes the other.
func (a *App) handleCanUnfriend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var nx, ny *string
	if err := a.db.QueryRow(ctx, `SELECT
		(SELECT id::text FROM users WHERE account_id::text = $1),
		(SELECT id::text FROM users WHERE account_id::text = $2)`, r.URL.Query().Get("a"), r.URL.Query().Get("b")).Scan(&nx, &ny); err != nil {
		a.serverError(w, r, err)
		return
	}
	x, y := deref(nx), deref(ny)
	if x == "" || y == "" {
		// One of them never used Cotinha: nothing can be open between them.
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	bal, err := a.pairBalances(ctx, x)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if b, ok := bal[y]; ok && (b.TheyOwe > 0 || b.IOwe > 0) {
		writeJSON(w, 200, map[string]any{"ok": false, "reason": "Acertem as contas no Cotinha antes de desfazer a amizade."})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

var errNoAccounts = errors.New("ACCOUNTS_INTERNAL_URL and ACCOUNTS_TOKEN are required")
