package main

import (
	"context"
	"net/http"
)

type PublicUser struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Handle    string `json:"handle"`
	AvatarURL string `json:"avatar_url"`
}

type Me struct {
	PublicUser
	Email      string `json:"email"`
	PixKeyType string `json:"pix_key_type"`
	PixKey     string `json:"pix_key"`
	Onboarded  bool   `json:"onboarded"`
}

func (a *App) loadMe(ctx context.Context, id string) (Me, error) {
	var m Me
	var handle, avatar, pixType, pix *string
	err := a.db.QueryRow(ctx, `SELECT id, email, name, handle, avatar_url, pix_key_type, pix_key FROM users WHERE id = $1`, id).
		Scan(&m.ID, &m.Email, &m.Name, &handle, &avatar, &pixType, &pix)
	if err != nil {
		return m, err
	}
	m.Handle = deref(handle)
	m.AvatarURL = deref(avatar)
	m.PixKeyType = deref(pixType)
	m.PixKey = deref(pix)
	m.Onboarded = m.Name != "" && m.Handle != "" && m.PixKey != ""
	return m, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// publicUser builds the JSON for another user from scanned columns. Name, @ and photo are
// the local copy of the person's account (see linkUser).
func (a *App) publicUser(_ context.Context, id, name string, handle, avatar *string) PublicUser {
	return PublicUser{ID: id, Name: name, Handle: deref(handle), AvatarURL: deref(avatar)}
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	me, err := a.loadMe(r.Context(), currentUser(r.Context()))
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, me)
}

// handleUpdateMe saves the Pix key, the one part of the profile that lives in Cotinha.
// Name, @ and photo belong to the account service.
func (a *App) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PixKeyType *string `json:"pix_key_type"`
		PixKey     *string `json:"pix_key"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	uid := currentUser(ctx)
	if in.PixKeyType != nil || in.PixKey != nil {
		if in.PixKeyType == nil || in.PixKey == nil {
			writeError(w, 400, "Informe o tipo e a chave Pix.")
			return
		}
		key, ok := normalizePixKey(*in.PixKeyType, *in.PixKey)
		if !ok {
			writeError(w, 400, "Essa chave Pix não parece válida para o tipo escolhido.")
			return
		}
		if _, err := a.db.Exec(ctx, `UPDATE users SET pix_key_type = $1, pix_key = $2 WHERE id = $3`, *in.PixKeyType, key, uid); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	a.handleMe(w, r)
}
