package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/ledger"
)

func (a *App) registerRateRoutes(authed chi.Router) {
	// Exchange Rates
	authed.Get("/rates", func(w http.ResponseWriter, r *http.Request) {
		rates, overrides, lastSynced, err := a.Rates.ListForUser(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"rates":        rates,
			"overrides":    overrides,
			"lastSyncedAt": lastSynced,
		})
	})

	authed.Post("/rates/sync", func(w http.ResponseWriter, r *http.Request) {
		if !a.Config.DemoMode {
			if _, err := a.Rates.SyncGlobalRates(r.Context()); err != nil {
				writeError(w, ledger.NewError(http.StatusBadGateway, "RATE_SYNC_FAILED", err.Error()))
				return
			}
		}
		rates, overrides, lastSynced, err := a.Rates.ListForUser(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"rates":        rates,
			"overrides":    overrides,
			"lastSyncedAt": lastSynced,
		})
	})

	authed.Put("/rates/override", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			BaseCurrency  string  `json:"baseCurrency"`
			QuoteCurrency string  `json:"quoteCurrency"`
			Rate          float64 `json:"rate"`
		}
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		row, err := a.Rates.UpsertOverride(r.Context(), currentUser(r).ID, in.BaseCurrency, in.QuoteCurrency, in.Rate)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rate": row, "ok": true})
	})

	authed.Delete("/rates/override/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Rates.DeleteOverride(r.Context(), currentUser(r).ID, chi.URLParam(r, "id")); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}
