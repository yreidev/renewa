package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/share"
)

func (a *App) registerShareRoutes(authed chi.Router) {
	// Share Links & Data Export/Import
	authed.Get("/shares", func(w http.ResponseWriter, r *http.Request) {
		items, err := a.Share.ListShares(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	authed.Post("/shares", func(w http.ResponseWriter, r *http.Request) {
		var in share.CreateShareInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Share.CreateShare(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"item": item, "share": item})
	})

	authed.Patch("/shares/{id}", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Share.UpdateShare(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item})
	})

	authed.Delete("/shares/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Share.DeleteShare(r.Context(), currentUser(r).ID, chi.URLParam(r, "id")); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	authed.Get("/data/export", func(w http.ResponseWriter, r *http.Request) {
		bundle, err := a.Assets.ExportBundle(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, bundle)
	})

	authed.Post("/data/import", func(w http.ResponseWriter, r *http.Request) {
		var req ledger.ImportRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, err)
			return
		}
		res, err := a.Assets.ImportBundle(r.Context(), currentUser(r).ID, req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
}
