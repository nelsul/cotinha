package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// The Games Night app (iOS and Android, same nelsul.com login) can carry Cotinha's pushes for
// people who don't have the Cotinha app: each notification goes, once, to Games Night's internal
// API on the shared Docker network, with the token every app shares with the account service,
// and Games Night pushes it to the person's phones; a tap opens Cotinha's page there
// (pushes.go decides which way each push goes).
//
// GAMESNIGHT_INTERNAL_URL (http://gamesnight:8081) turns it on.

// gnPush is one push, as Games Night's POST /internal/cotinha/push takes it.
type gnPush struct {
	To       string `json:"to"` // the account id
	Title    string `json:"title"`
	Body     string `json:"body"`
	Open     string `json:"open"`     // the Cotinha page a tap opens, like /pagamento/<id>
	Collapse string `json:"collapse"` // a later push with the same one replaces this one
}

// GamesNight sends a push through the Games Night app. Tests use a fake.
type GamesNight interface {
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
