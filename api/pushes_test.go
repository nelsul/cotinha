package main

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakeGamesNight struct {
	mu   sync.Mutex
	sent []gnPush
}

func (f *fakeGamesNight) Push(_ context.Context, p gnPush) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, p)
	return nil
}

// fakePhones records each phone push; tokens in gone answer like an uninstalled app.
type fakePhones struct {
	mu   sync.Mutex
	sent []phonePush
	gone map[string]bool
}

type phonePush struct {
	d Device
	m PushMessage
}

func (f *fakePhones) Push(_ context.Context, d Device, m PushMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone[d.Token] {
		return errGoneDevice
	}
	f.sent = append(f.sent, phonePush{d, m})
	return nil
}

func TestPushFor(t *testing.T) {
	cases := []struct {
		n    unpushed
		want pushText
		ok   bool
	}{
		{unpushed{kind: "cotinha_added", actor: "Ana Souza", cotinha: "c1", title: "Pizza", amount: 3000},
			pushText{Title: "Pizza", Body: "Ana dividiu com você: sua parte é R$ 30,00.", Open: "/cotinha/c1", Collapse: "cotinha-c1", Channel: "cotinhas", Thread: "cotinhas"}, true},
		{unpushed{kind: "payment_sent", actor: "Davi", payment: "p1", amount: 123456},
			pushText{Title: "Pagamento para conferir", Body: "Davi diz que te pagou R$ 1.234,56. Toque para conferir.", Open: "/pagamento/p1", Collapse: "payment-p1", Channel: "pagamentos", Thread: "pagamentos"}, true},
		{unpushed{kind: "payment_confirmed", actor: "Ana", payment: "p1", amount: 500},
			pushText{Title: "Pagamento confirmado", Body: "Ana confirmou o seu pagamento de R$ 5,00.", Open: "/", Collapse: "payment-p1", Channel: "pagamentos", Thread: "pagamentos"}, true},
		{unpushed{kind: "payment_rejected", actor: "Ana", payment: "p1", amount: 500},
			pushText{Title: "Pagamento não confirmado", Body: "Ana não confirmou o seu pagamento de R$ 5,00. Veja o que houve.", Open: "/pagamento/p1", Collapse: "payment-p1", Channel: "pagamentos", Thread: "pagamentos"}, true},
		{unpushed{kind: "compensated", actor: "Bruno", actorID: "u2", amount: 1000},
			pushText{Title: "Dívidas compensadas", Body: "Bruno compensou R$ 10,00 entre vocês.", Open: "/pagar/u2", Channel: "pagamentos", Thread: "pagamentos"}, true},
		{unpushed{kind: "cotinha_deleted", actor: "", title: "Uber"},
			pushText{Title: "Cotinha apagada", Body: "Alguém apagou a cotinha “Uber”.", Open: "/", Channel: "cotinhas", Thread: "cotinhas"}, true},
		{unpushed{kind: "friend_request", actor: "Ana", actorID: "u1"},
			pushText{Title: "Pedido de amizade", Body: "Ana quer ser seu amigo no Cotinha.", Open: "/amigos", Collapse: "friend-u1", Channel: "amigos", Thread: "amigos", AppOnly: true}, true},
		{unpushed{kind: "friend_accepted", actor: "Ana", actorID: "u1"},
			pushText{Title: "Pedido aceito", Body: "Ana aceitou seu pedido de amizade.", Open: "/amigos", Collapse: "friend-u1", Channel: "amigos", Thread: "amigos", AppOnly: true}, true},
		{unpushed{kind: "something_new"}, pushText{}, false},
	}
	for _, c := range cases {
		got, ok := pushFor(c.n)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: %+v %v, want %+v %v", c.n.kind, got, ok, c.want, c.ok)
		}
	}
}

func TestSendPushes(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	gn, phones := &fakeGamesNight{}, &fakePhones{gone: map[string]bool{"gone-token-1": true}}
	a := &App{db: db, gamesNight: gn, phones: phones, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	user := func(email, name, account string) string {
		t.Helper()
		var id string
		var acc *string
		if account != "" {
			acc = &account
		}
		if err := db.QueryRow(ctx, `INSERT INTO users (email, name, account_id) VALUES ($1, $2, $3) RETURNING id`, email, name, acc).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ana := user("ana@example.test", "Ana Souza", "00000000-0000-4000-8000-00000000000a")
	bruno := user("bruno@example.test", "Bruno", "00000000-0000-4000-8000-00000000000b")
	cris := user("cris@example.test", "Cris", "00000000-0000-4000-8000-00000000000c")
	lone := user("lone@example.test", "Sem conta", "")
	// Cris has the Cotinha app on two phones, one of them gone.
	for _, d := range []struct{ token, platform string }{{"apns-token-1", "ios"}, {"gone-token-1", "android"}} {
		if _, err := db.Exec(ctx, `INSERT INTO devices (token, user_id, platform, app) VALUES ($1, $2, $3, $4)`, d.token, cris, d.platform, appID); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	add := func(user, kind string, at time.Time, amount int64) {
		t.Helper()
		if _, err := db.Exec(ctx, `INSERT INTO notifications (user_id, kind, actor_id, amount_cents, created_at) VALUES ($1, $2, $3, $4, $5)`,
			user, kind, bruno, amount, at); err != nil {
			t.Fatal(err)
		}
	}
	add(ana, "compensated", now.Add(-time.Minute), 1000)
	add(ana, "payment_confirmed", now.Add(-50*time.Second), 500)
	add(ana, "friend_request", now.Add(-40*time.Second), 0) // Games Night hears about these from the account service
	add(ana, "compensated", now.Add(-2*time.Hour), 700)     // old news
	add(lone, "compensated", now.Add(-30*time.Second), 300) // no account and no app: nowhere to push
	add(cris, "friend_request", now.Add(-20*time.Second), 0)
	add(cris, "compensated", now.Add(-10*time.Second), 200)

	if n := a.sendPushes(ctx, now); n != 4 {
		t.Fatalf("sent %d, want 4: %+v %+v", n, gn.sent, phones.sent)
	}
	// Ana has no Cotinha app: through Games Night.
	if len(gn.sent) != 2 || gn.sent[0].To != "00000000-0000-4000-8000-00000000000a" || gn.sent[0].Body != "Bruno compensou R$ 10,00 entre vocês." ||
		gn.sent[0].Open != "/pagar/"+bruno || gn.sent[1].Body != "Bruno confirmou o seu pagamento de R$ 5,00." {
		t.Fatalf("games night got %+v", gn.sent)
	}
	// Cris has: straight to the phone, friend request included, with the unread count as the badge
	// (nothing read yet: both of hers).
	if len(phones.sent) != 2 || phones.sent[0].d.Token != "apns-token-1" || phones.sent[0].m.Title != "Pedido de amizade" ||
		phones.sent[1].m.Path != "/pagar/"+bruno || phones.sent[1].m.Channel != "pagamentos" || phones.sent[1].m.Badge != 2 ||
		phones.sent[1].m.Expires.Before(now.Add(23*time.Hour)) {
		t.Fatalf("phones got %+v", phones.sent)
	}
	// The gone phone was forgotten.
	var left int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM devices WHERE user_id = $1`, cris).Scan(&left); err != nil || left != 1 {
		t.Fatalf("%d devices left (%v)", left, err)
	}
	// Each goes once: everything was claimed, sent or not.
	if n := a.sendPushes(ctx, now); n != 0 {
		t.Fatalf("sent again: %d", n)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE pushed_at IS NULL`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d left unclaimed (%v)", left, err)
	}

	// Without the Cotinha app's push settings, Cris's phones can't be reached: Games Night carries it.
	a.phones = nil
	add(cris, "compensated", now, 100)
	if n := a.sendPushes(ctx, now); n != 1 || gn.sent[len(gn.sent)-1].To != "00000000-0000-4000-8000-00000000000c" {
		t.Fatalf("sent %d: %+v", n, gn.sent)
	}
}
