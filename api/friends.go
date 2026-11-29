package main

import (
	"net/http"
)

type FriendOut struct {
	PublicUser
	NetCents int64 `json:"net_cents"` // > 0: they owe me; < 0: I owe them
}

func (a *App) handleListFriends(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	me := currentUser(ctx)
	// Friends live at the account service; each gets a local row so cotinhas can include them.
	ids, err := a.friendUsers(ctx)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	rows, err := a.db.Query(ctx, `
		SELECT u.id, u.name, u.handle, u.avatar_url FROM users u
		WHERE u.id = ANY($1::uuid[])
		ORDER BY lower(u.name)`, ids)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer rows.Close()
	out := []FriendOut{}
	for rows.Next() {
		var id, name string
		var handle, avatar *string
		if err := rows.Scan(&id, &name, &handle, &avatar); err != nil {
			a.serverError(w, r, err)
			return
		}
		out = append(out, FriendOut{PublicUser: a.publicUser(ctx, id, name, handle, avatar)})
	}
	rows.Close()
	bal, err := a.pairBalances(ctx, me)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	for i := range out {
		if b, ok := bal[out[i].ID]; ok {
			out[i].NetCents = b.TheyOwe - b.IOwe
		}
	}
	writeJSON(w, 200, out)
}
