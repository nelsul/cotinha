package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Cotinha has no phone app of its own: the Games Night app (iOS and Android, same nelsul.com
// login) carries its pushes. Each new notification goes, once, to Games Night's internal API
// on the shared Docker network, with the token every app shares with the account service, and
// Games Night pushes it to the person's phones; a tap opens Cotinha's page there. Friend
// requests are left out: the account service already tells Games Night about those.
//
// GAMESNIGHT_INTERNAL_URL (http://gamesnight:8081) turns it on.

const (
	pushEvery   = 2 * time.Second
	pushBatch   = 50
	pushTimeout = 5 * time.Second
	// A notification older than this when its turn comes isn't news any more: it's skipped.
	pushFreshFor = time.Hour
)

// gnPush is one push, as Games Night's POST /internal/cotinha/push takes it.
type gnPush struct {
	To       string `json:"to"` // the account id
	Title    string `json:"title"`
	Body     string `json:"body"`
	Open     string `json:"open"`     // the Cotinha page a tap opens, like /pagamento/<id>
	Collapse string `json:"collapse"` // a later push with the same one replaces this one
}

// Pusher sends a push through Games Night. Tests use a fake.
type Pusher interface {
	Push(ctx context.Context, p gnPush) error
}

type gamesNightClient struct {
	base, token string
	http        *http.Client
}

func newGamesNightClient(base, token string) *gamesNightClient {
	return &gamesNightClient{base: strings.TrimRight(base, "/"), token: token, http: &http.Client{Timeout: pushTimeout}}
}

func (c *gamesNightClient) Push(ctx context.Context, p gnPush) error {
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/cotinha/push", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("games night: status %d", res.StatusCode)
	}
	return nil
}

// pushLoop sends new notifications every couple of seconds until ctx ends.
func (a *App) pushLoop(ctx context.Context) {
	t := time.NewTicker(pushEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			a.sendPushes(ctx, time.Now())
		}
	}
}

// unpushed is a notification with what its push says.
type unpushed struct {
	created                       time.Time
	kind, account, actorID, actor string
	cotinha, payment, title       string
	amount                        int64
}

// sendPushes sends the notifications not pushed yet. Each is claimed before it is sent: a
// push that fails isn't tried again (the notification still waits in Cotinha).
func (a *App) sendPushes(ctx context.Context, now time.Time) int {
	rows, err := a.db.Query(ctx, `
		WITH claimed AS (
			UPDATE notifications SET pushed_at = $1 WHERE id IN (
				SELECT id FROM notifications WHERE pushed_at IS NULL ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)
			RETURNING created_at, kind, user_id, actor_id, cotinha_id, payment_id, amount_cents, title)
		SELECT c.created_at, c.kind, coalesce(u.account_id::text, ''), coalesce(c.actor_id::text, ''), coalesce(act.name, ''),
			coalesce(c.cotinha_id::text, ''), coalesce(c.payment_id::text, ''), coalesce(ct.title, c.title, ''), coalesce(c.amount_cents, 0)
		FROM claimed c
		JOIN users u ON u.id = c.user_id
		LEFT JOIN users act ON act.id = c.actor_id
		LEFT JOIN cotinhas ct ON ct.id = c.cotinha_id
		ORDER BY c.created_at`, now, pushBatch)
	if err != nil {
		a.log.Error("push: claim", "err", err)
		return 0
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (unpushed, error) {
		var n unpushed
		return n, row.Scan(&n.created, &n.kind, &n.account, &n.actorID, &n.actor, &n.cotinha, &n.payment, &n.title, &n.amount)
	})
	if err != nil {
		a.log.Error("push: claim", "err", err)
		return 0
	}
	sent := 0
	for _, n := range list {
		if n.account == "" || now.Sub(n.created) > pushFreshFor {
			continue
		}
		p, ok := pushFor(n)
		if !ok {
			continue
		}
		p.To = n.account
		pctx, cancel := context.WithTimeout(ctx, pushTimeout)
		err := a.pusher.Push(pctx, p)
		cancel()
		if err != nil {
			a.log.Warn("push: games night", "kind", n.kind, "err", err)
			continue
		}
		sent++
	}
	return sent
}

// pushFor is what a notification's push says (pt-BR), and the page a tap opens; false for the
// kinds that aren't pushed.
func pushFor(n unpushed) (gnPush, bool) {
	who := firstName(n.actor)
	if who == "" {
		who = "Alguém"
	}
	switch n.kind {
	case "cotinha_added":
		title := n.title
		if title == "" {
			title = "Nova cotinha"
		}
		return gnPush{Title: title, Body: fmt.Sprintf("%s dividiu com você: sua parte é %s.", who, brl(n.amount)),
			Open: "/cotinha/" + n.cotinha, Collapse: "cotinha-" + n.cotinha}, n.cotinha != ""
	case "cotinha_deleted":
		return gnPush{Title: "Cotinha apagada", Body: fmt.Sprintf("%s apagou a cotinha “%s”.", who, n.title), Open: "/"}, true
	case "payment_sent":
		return gnPush{Title: "Pagamento para conferir", Body: fmt.Sprintf("%s diz que te pagou %s. Toque para conferir.", who, brl(n.amount)),
			Open: "/pagamento/" + n.payment, Collapse: "payment-" + n.payment}, n.payment != ""
	case "payment_confirmed":
		p := gnPush{Title: "Pagamento confirmado", Body: fmt.Sprintf("%s confirmou o seu pagamento de %s.", who, brl(n.amount)), Open: "/"}
		if n.payment != "" {
			p.Collapse = "payment-" + n.payment
		}
		return p, true
	case "payment_rejected":
		return gnPush{Title: "Pagamento não confirmado", Body: fmt.Sprintf("%s não confirmou o seu pagamento de %s. Veja o que houve.", who, brl(n.amount)),
			Open: "/pagamento/" + n.payment, Collapse: "payment-" + n.payment}, n.payment != ""
	case "compensated":
		return gnPush{Title: "Dívidas compensadas", Body: fmt.Sprintf("%s compensou %s entre vocês.", who, brl(n.amount)),
			Open: "/pagar/" + n.actorID}, n.actorID != ""
	}
	return gnPush{}, false // friend requests: the account service tells Games Night itself
}

func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

// brl writes cents as the site does: "R$ 1.234,56".
func brl(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	whole := fmt.Sprint(cents / 100)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	return fmt.Sprintf("%sR$ %s,%02d", sign, whole, cents%100)
}
