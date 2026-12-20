package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Pushes for each new notification, sent once by one loop, so a slow push service never holds
// a request up. Each goes one way:
//
//   - to the person's phones with the Cotinha app (devices, mobile/), straight through APNs and
//     FCM (push.go), with the unread count as the iPhone icon's badge;
//   - else, through the Games Night app (gamesnight.go), which carries Cotinha's pushes for
//     people who only have that one. Friend requests never go that way: the account service
//     already tells Games Night about them.
//
// Without any of those settings nothing is pushed (notifications still wait in the app).

const (
	pushEvery   = 2 * time.Second
	pushBatch   = 50
	pushTimeout = 5 * time.Second
	// A notification older than this when its turn comes isn't news any more: it's skipped.
	pushFreshFor = time.Hour
	// How long a push is worth delivering to a phone that is off.
	pushTTL = 24 * time.Hour
)

// Android notification channels, created by the app (mobile/android Notifications.kt).
const (
	channelCotinhas = "cotinhas"   // a cotinha with you, one deleted
	channelPayments = "pagamentos" // payments to confirm, yours confirmed or refused, compensations
	channelFriends  = "amigos"     // friend requests
)

// newPhonePusher sets up APNs and FCM from the settings, logging once what is off. It returns
// nil when both are off. A setting that is there but broken turns its side off too: the site
// stays up.
func newPhonePusher(cfg Config, log *slog.Logger) PhonePusher {
	apns, err := newAPNs(cfg.APNsKey, cfg.APNsKeyID, cfg.APNsTeamID)
	switch {
	case err != nil:
		log.Error("APNs settings are broken: no iOS pushes", "err", err)
	case apns == nil:
		log.Info("APNS_KEY, APNS_KEY_ID or APNS_TEAM_ID not set: no iOS pushes from the Cotinha app")
	}
	fcm, err := newFCM(cfg.FCMServiceAccount)
	switch {
	case err != nil:
		log.Error("FCM settings are broken: no Android pushes", "err", err)
	case fcm == nil:
		log.Info("FCM_SERVICE_ACCOUNT not set: no Android pushes from the Cotinha app")
	}
	if apns == nil && fcm == nil {
		return nil
	}
	return pushRouter{apns: apns, fcm: fcm}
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
	created                 time.Time
	kind, user, account     string
	actorID, actor          string
	cotinha, payment, title string
	amount                  int64
}

// pushText is what a notification's push says (pt-BR), and the Cotinha page a tap opens.
type pushText struct {
	Title, Body, Open, Collapse string
	Channel, Thread             string
	// The Cotinha app only: Games Night hears about these from the account service itself.
	AppOnly bool
}

// sendPushes sends the notifications not pushed yet and returns how many went out. Each is
// claimed before it is sent: a push that fails isn't tried again (the notification still waits
// in Cotinha).
func (a *App) sendPushes(ctx context.Context, now time.Time) int {
	rows, err := a.db.Query(ctx, `
		WITH claimed AS (
			UPDATE notifications SET pushed_at = $1 WHERE id IN (
				SELECT id FROM notifications WHERE pushed_at IS NULL ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)
			RETURNING created_at, kind, user_id, actor_id, cotinha_id, payment_id, amount_cents, title)
		SELECT c.created_at, c.kind, c.user_id::text, coalesce(u.account_id::text, ''), coalesce(c.actor_id::text, ''), coalesce(act.name, ''),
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
		return n, row.Scan(&n.created, &n.kind, &n.user, &n.account, &n.actorID, &n.actor, &n.cotinha, &n.payment, &n.title, &n.amount)
	})
	if err != nil {
		a.log.Error("push: claim", "err", err)
		return 0
	}
	sent := 0
	for _, n := range list {
		if now.Sub(n.created) > pushFreshFor {
			continue
		}
		p, ok := pushFor(n)
		if !ok {
			continue
		}
		if a.pushOne(ctx, n, p, now) {
			sent++
		}
	}
	return sent
}

// pushOne sends one notification's push the way that reaches the person; false if it went
// nowhere.
func (a *App) pushOne(ctx context.Context, n unpushed, p pushText, now time.Time) bool {
	if a.phones != nil {
		if devices := a.devices(ctx, n.user); len(devices) > 0 {
			badge, err := a.unreadCount(ctx, n.user)
			if err != nil {
				badge = -1
			}
			m := PushMessage{Title: p.Title, Body: p.Body, Path: p.Open, Thread: p.Thread, Collapse: p.Collapse,
				Channel: p.Channel, Badge: badge, Expires: now.Add(pushTTL)}
			for _, d := range devices {
				a.pushDevice(ctx, d, m)
			}
			return true
		}
	}
	if a.gamesNight == nil || p.AppOnly || n.account == "" {
		return false
	}
	pctx, cancel := context.WithTimeout(ctx, pushTimeout)
	err := a.gamesNight.Push(pctx, gnPush{To: n.account, Title: p.Title, Body: p.Body, Open: p.Open, Collapse: p.Collapse})
	cancel()
	if err != nil {
		a.log.Warn("push: games night", "kind", n.kind, "err", err)
		return false
	}
	return true
}

// pushDevice sends to one phone, forgetting it when the push service says it is gone.
func (a *App) pushDevice(ctx context.Context, d Device, m PushMessage) {
	pctx, cancel := context.WithTimeout(ctx, pushTimeout)
	err := a.phones.Push(pctx, d, m)
	cancel()
	if errors.Is(err, errGoneDevice) {
		_, _ = a.db.Exec(ctx, `DELETE FROM devices WHERE token = $1`, d.Token)
	} else if err != nil {
		a.log.Warn("push: send", "platform", d.Platform, "err", err)
	}
}

// pushFor is what a notification's push says; false for the kinds that aren't pushed.
func pushFor(n unpushed) (pushText, bool) {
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
		return pushText{Title: title, Body: fmt.Sprintf("%s dividiu com você: sua parte é %s.", who, brl(n.amount)),
			Open: "/cotinha/" + n.cotinha, Collapse: "cotinha-" + n.cotinha, Channel: channelCotinhas, Thread: "cotinhas"}, n.cotinha != ""
	case "cotinha_deleted":
		return pushText{Title: "Cotinha apagada", Body: fmt.Sprintf("%s apagou a cotinha “%s”.", who, n.title), Open: "/",
			Channel: channelCotinhas, Thread: "cotinhas"}, true
	case "payment_sent":
		return pushText{Title: "Pagamento para conferir", Body: fmt.Sprintf("%s diz que te pagou %s. Toque para conferir.", who, brl(n.amount)),
			Open: "/pagamento/" + n.payment, Collapse: "payment-" + n.payment, Channel: channelPayments, Thread: "pagamentos"}, n.payment != ""
	case "payment_confirmed":
		p := pushText{Title: "Pagamento confirmado", Body: fmt.Sprintf("%s confirmou o seu pagamento de %s.", who, brl(n.amount)), Open: "/",
			Channel: channelPayments, Thread: "pagamentos"}
		if n.payment != "" {
			p.Collapse = "payment-" + n.payment
		}
		return p, true
	case "payment_rejected":
		return pushText{Title: "Pagamento não confirmado", Body: fmt.Sprintf("%s não confirmou o seu pagamento de %s. Veja o que houve.", who, brl(n.amount)),
			Open: "/pagamento/" + n.payment, Collapse: "payment-" + n.payment, Channel: channelPayments, Thread: "pagamentos"}, n.payment != ""
	case "compensated":
		return pushText{Title: "Dívidas compensadas", Body: fmt.Sprintf("%s compensou %s entre vocês.", who, brl(n.amount)),
			Open: "/pagar/" + n.actorID, Channel: channelPayments, Thread: "pagamentos"}, n.actorID != ""
	case "friend_request":
		return pushText{Title: "Pedido de amizade", Body: fmt.Sprintf("%s quer ser seu amigo no Cotinha.", who), Open: "/amigos",
			Collapse: "friend-" + n.actorID, Channel: channelFriends, Thread: "amigos", AppOnly: true}, true
	case "friend_accepted":
		return pushText{Title: "Pedido aceito", Body: fmt.Sprintf("%s aceitou seu pedido de amizade.", who), Open: "/amigos",
			Collapse: "friend-" + n.actorID, Channel: channelFriends, Thread: "amigos", AppOnly: true}, true
	}
	return pushText{}, false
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
