package main

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type fakePusher struct {
	mu   sync.Mutex
	sent []gnPush
}

func (f *fakePusher) Push(_ context.Context, p gnPush) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, p)
	return nil
}

func TestPushFor(t *testing.T) {
	cases := []struct {
		n    unpushed
		want gnPush
		ok   bool
	}{
		{unpushed{kind: "cotinha_added", actor: "Ana Souza", cotinha: "c1", title: "Pizza", amount: 3000},
			gnPush{Title: "Pizza", Body: "Ana dividiu com você: sua parte é R$ 30,00.", Open: "/cotinha/c1", Collapse: "cotinha-c1"}, true},
		{unpushed{kind: "payment_sent", actor: "Davi", payment: "p1", amount: 123456},
			gnPush{Title: "Pagamento para conferir", Body: "Davi diz que te pagou R$ 1.234,56. Toque para conferir.", Open: "/pagamento/p1", Collapse: "payment-p1"}, true},
		{unpushed{kind: "payment_confirmed", actor: "Ana", payment: "p1", amount: 500},
			gnPush{Title: "Pagamento confirmado", Body: "Ana confirmou o seu pagamento de R$ 5,00.", Open: "/", Collapse: "payment-p1"}, true},
		{unpushed{kind: "payment_rejected", actor: "Ana", payment: "p1", amount: 500},
			gnPush{Title: "Pagamento não confirmado", Body: "Ana não confirmou o seu pagamento de R$ 5,00. Veja o que houve.", Open: "/pagamento/p1", Collapse: "payment-p1"}, true},
		{unpushed{kind: "compensated", actor: "Bruno", actorID: "u2", amount: 1000},
			gnPush{Title: "Dívidas compensadas", Body: "Bruno compensou R$ 10,00 entre vocês.", Open: "/pagar/u2"}, true},
		{unpushed{kind: "cotinha_deleted", actor: "", title: "Uber"},
			gnPush{Title: "Cotinha apagada", Body: "Alguém apagou a cotinha “Uber”.", Open: "/"}, true},
		{unpushed{kind: "friend_request", actor: "Ana"}, gnPush{}, false},
		{unpushed{kind: "friend_accepted", actor: "Ana"}, gnPush{}, false},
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
	fake := &fakePusher{}
	a := &App{db: db, pusher: fake, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	var ana, bruno, lone string
	if err := db.QueryRow(ctx, `INSERT INTO users (email, name, account_id) VALUES ('ana@example.test', 'Ana Souza', '00000000-0000-4000-8000-00000000000a') RETURNING id`).Scan(&ana); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO users (email, name, account_id) VALUES ('bruno@example.test', 'Bruno', '00000000-0000-4000-8000-00000000000b') RETURNING id`).Scan(&bruno); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ('lone@example.test', 'Sem conta') RETURNING id`).Scan(&lone); err != nil {
		t.Fatal(err)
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
	add(ana, "payment_confirmed", now.Add(-30*time.Second), 500)
	add(ana, "friend_request", now.Add(-20*time.Second), 0) // Games Night hears about these from the account service
	add(ana, "compensated", now.Add(-2*time.Hour), 700)     // old news
	add(lone, "compensated", now.Add(-10*time.Second), 300) // no account: nowhere to push

	if n := a.sendPushes(ctx, now); n != 2 {
		t.Fatalf("sent %d, want 2: %+v", n, fake.sent)
	}
	if fake.sent[0].To != "00000000-0000-4000-8000-00000000000a" || fake.sent[0].Body != "Bruno compensou R$ 10,00 entre vocês." || fake.sent[0].Open != "/pagar/"+bruno ||
		fake.sent[1].Body != "Bruno confirmou o seu pagamento de R$ 5,00." {
		t.Fatalf("sent %+v", fake.sent)
	}
	// Each goes once: everything was claimed, sent or not.
	if n := a.sendPushes(ctx, now); n != 0 {
		t.Fatalf("sent again: %d", n)
	}
	var left int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE pushed_at IS NULL`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d left unclaimed (%v)", left, err)
	}
}
