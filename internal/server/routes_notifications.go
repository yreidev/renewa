package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/notify"
)

func (a *App) registerNotificationRoutes(authed chi.Router) {
	// Notifications
	authed.Get("/notifications/channels", func(w http.ResponseWriter, r *http.Request) {
		items, err := a.Notify.ListChannels(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	authed.Post("/notifications/channels", func(w http.ResponseWriter, r *http.Request) {
		var in notify.CreateChannelInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Notify.CreateChannel(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"item": item})
	})

	authed.Patch("/notifications/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Notify.UpdateChannel(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item})
	})

	authed.Delete("/notifications/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Notify.DeleteChannel(r.Context(), currentUser(r).ID, chi.URLParam(r, "id")); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	authed.Post("/notifications/channels/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		res, err := a.Notify.TestChannel(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	authed.Get("/notifications/rules", func(w http.ResponseWriter, r *http.Request) {
		items, err := a.Notify.ListRules(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "rules": items})
	})

	authed.Put("/notifications/rules", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		rule, err := a.Notify.UpsertGlobalRule(r.Context(), currentUser(r).ID, patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": rule, "rule": rule})
	})

	authed.Get("/notifications/logs", func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		items, err := a.Notify.ListLogs(r.Context(), currentUser(r).ID, limit)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
}
