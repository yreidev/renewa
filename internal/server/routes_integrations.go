package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/integrations"
)

func (a *App) registerIntegrationRoutes(authed chi.Router) {
	// Mail & Telegram Integrations
	authed.Get("/integrations/mail-sources", func(w http.ResponseWriter, r *http.Request) {
		items, err := a.Mail.ListSources(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	authed.Post("/integrations/mail-sources", func(w http.ResponseWriter, r *http.Request) {
		var in integrations.CreateMailSourceInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Mail.CreateSource(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"item": item})
	})

	authed.Patch("/integrations/mail-sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Mail.UpdateSource(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item})
	})

	authed.Delete("/integrations/mail-sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Mail.DeleteSource(r.Context(), currentUser(r).ID, chi.URLParam(r, "id")); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	authed.Post("/integrations/mail-sources/{id}/poll", func(w http.ResponseWriter, r *http.Request) {
		res, err := a.Mail.PollSource(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	authed.Get("/integrations/telegram", func(w http.ResponseWriter, r *http.Request) {
		state, err := a.Telegram.GetState(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, state)
	})

	authed.Post("/integrations/telegram/config", func(w http.ResponseWriter, r *http.Request) {
		var in integrations.SaveTelegramConfigInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		state, err := a.Telegram.SaveConfig(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, state)
	})

	authed.Post("/integrations/telegram/bind-code", func(w http.ResponseWriter, r *http.Request) {
		res, err := a.Telegram.CreateBindCode(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	authed.Delete("/integrations/telegram/binding", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Telegram.Unbind(r.Context(), currentUser(r).ID); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}
