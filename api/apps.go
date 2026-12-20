package main

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// What the phone apps (mobile/) ask for beyond the site's own API: where to push (devices),
// the widgets' snapshot (WidgetData), and the files that let the apps open the site's links.

var (
	// What an APNs token (hex) or an FCM token may look like.
	pushTokenRe = regexp.MustCompile(`^[A-Za-z0-9_.:\-]{8,400}$`)
	bundleIDRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.\-]{2,119}$`)
)

// maxDevices is how many phones one person keeps: the newest win. Old phones that never logged
// out drop off, and made-up tokens can't pile up for the push loop to send to.
const maxDevices = 10

// handleAddDevice is POST /api/me/devices {token, platform, app, sandbox}: this phone gets my
// pushes. A token belongs to one person: signing in as someone else on the phone moves it.
func (a *App) handleAddDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
		App      string `json:"app"`
		Sandbox  bool   `json:"sandbox"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Token = strings.TrimSpace(in.Token)
	if in.App == "" {
		in.App = appID
	}
	if !pushTokenRe.MatchString(in.Token) || (in.Platform != "ios" && in.Platform != "android") || !bundleIDRe.MatchString(in.App) {
		writeError(w, 400, "Aparelho inválido.")
		return
	}
	ctx := r.Context()
	me := currentUser(ctx)
	err := pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO devices (token, user_id, platform, app, sandbox) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (token) DO UPDATE SET user_id = $2, platform = $3, app = $4, sandbox = $5, updated_at = now()`,
			in.Token, me, in.Platform, in.App, in.Sandbox); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			DELETE FROM devices WHERE user_id = $1 AND token NOT IN (
				SELECT token FROM devices WHERE user_id = $1 ORDER BY token = $2 DESC, updated_at DESC, token LIMIT $3)`,
			me, in.Token, maxDevices)
		return err
	})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleRemoveDevice is DELETE /api/me/devices/{token}: on logout, this phone stops getting my
// pushes. Someone else's token stays theirs. Clients may percent-encode the token (FCM's ":").
func (a *App) handleRemoveDevice(w http.ResponseWriter, r *http.Request) {
	token, err := url.PathUnescape(chi.URLParam(r, "token"))
	if err != nil {
		writeError(w, 404, "Não encontrado.")
		return
	}
	if _, err := a.db.Exec(r.Context(), `DELETE FROM devices WHERE token = $1 AND user_id = $2`, token, currentUser(r.Context())); err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// devices is someone's phones, the newest first.
func (a *App) devices(ctx context.Context, userID string) []Device {
	rows, err := a.db.Query(ctx, `SELECT token, platform, app, sandbox FROM devices WHERE user_id = $1 ORDER BY updated_at DESC LIMIT $2`, userID, maxDevices)
	if err != nil {
		a.log.Error("push: devices", "err", err)
		return nil
	}
	devices, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Device, error) {
		var d Device
		return d, row.Scan(&d.Token, &d.Platform, &d.App, &d.Sandbox)
	})
	if err != nil {
		a.log.Error("push: devices", "err", err)
		return nil
	}
	return devices
}

// WidgetData is what the apps' balance widget shows: the overall balance, the payments waiting
// for me to confirm, the people with the biggest balances, and the unread notifications (the
// iPhone icon's badge). The widget is on a home or lock screen others may see: iOS hides the
// amounts and names while the phone is locked.
type WidgetData struct {
	UpdatedAt time.Time      `json:"updated_at"`
	ToReceive int64          `json:"to_receive_cents"`
	ToPay     int64          `json:"to_pay_cents"`
	ToConfirm int            `json:"to_confirm"`
	People    []WidgetPerson `json:"people"`
	Unread    int            `json:"unread"`
}

// WidgetPerson is one balance: positive, they owe me; negative, I owe them.
type WidgetPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"` // the first name
	Net  int64  `json:"net_cents"`
}

// widgetPeople is how many people the widget lists, the biggest balances first.
const widgetPeople = 3

// handleWidget is GET /api/me/widget.
func (a *App) handleWidget(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	me := currentUser(ctx)
	out := WidgetData{UpdatedAt: time.Now().UTC().Truncate(time.Second), People: []WidgetPerson{}}
	bal, err := a.pairBalances(ctx, me)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	type net struct {
		id  string
		net int64
	}
	var nets []net
	for id, b := range bal {
		out.ToReceive += b.TheyOwe
		out.ToPay += b.IOwe
		if n := b.TheyOwe - b.IOwe; n != 0 {
			nets = append(nets, net{id, n})
		}
	}
	sort.Slice(nets, func(i, j int) bool {
		ai, aj := abs(nets[i].net), abs(nets[j].net)
		if ai != aj {
			return ai > aj
		}
		return nets[i].id < nets[j].id
	})
	for _, n := range nets[:min(len(nets), widgetPeople)] {
		u, err := a.userByID(ctx, n.id)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		name := firstName(u.Name)
		if name == "" {
			name = "@" + u.Handle
		}
		out.People = append(out.People, WidgetPerson{ID: n.id, Name: name, Net: n.net})
	}
	if err := a.db.QueryRow(ctx, `SELECT count(*) FROM payments WHERE payee_id = $1 AND status = 'pending'`, me).Scan(&out.ToConfirm); err != nil {
		a.serverError(w, r, err)
		return
	}
	if out.Unread, err = a.unreadCount(ctx, me); err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// The site's links open in the apps (universal links on iOS, app links on Android) only when
// these two files vouch for them. Both are 404 until their settings exist.
var appLinkPaths = []string{"/add/*", "/cotinha/*", "/pagamento/*", "/pagar/*", "/nova", "/notificacoes"}

// handleAppleAppSite is GET /.well-known/apple-app-site-association (APPLE_TEAM_ID).
func (a *App) handleAppleAppSite(w http.ResponseWriter, r *http.Request) {
	if a.cfg.AppleTeamID == "" {
		writeError(w, 404, "Não encontrado.")
		return
	}
	components := make([]map[string]string, 0, len(appLinkPaths))
	for _, p := range appLinkPaths {
		components = append(components, map[string]string{"/": p})
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, 200, map[string]any{"applinks": map[string]any{"details": []any{
		map[string]any{"appIDs": []string{a.cfg.AppleTeamID + "." + appID}, "components": components},
	}}})
}

// handleAssetLinks is GET /.well-known/assetlinks.json (ANDROID_CERT_SHA256: the signing
// certificates' SHA-256 fingerprints).
func (a *App) handleAssetLinks(w http.ResponseWriter, r *http.Request) {
	if len(a.cfg.AndroidCertSHA256) == 0 {
		writeError(w, 404, "Não encontrado.")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, 200, []any{map[string]any{
		"relation": []string{"delegate_permission/common.handle_all_urls"},
		"target": map[string]any{
			"namespace":                "android_app",
			"package_name":             appID,
			"sha256_cert_fingerprints": a.cfg.AndroidCertSHA256,
		},
	}})
}

// certList reads a comma list of fingerprints, upper case, without blanks.
func certList(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.ToUpper(strings.TrimSpace(f)); f != "" {
			out = append(out, f)
		}
	}
	return out
}
