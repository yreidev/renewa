package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/monitor"
)

func (a *App) registerPulseRoutes(authed chi.Router) {
	// Pulse Monitors
	authed.Get("/monitors", func(w http.ResponseWriter, r *http.Request) {
		items, err := a.Pulse.ListMonitors(r.Context(), currentUser(r).ID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	authed.Post("/monitors", func(w http.ResponseWriter, r *http.Request) {
		var in monitor.CreateMonitorInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Pulse.CreateMonitor(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"item": item})
	})

	authed.Patch("/monitors/{id}", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Pulse.UpdateMonitor(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item})
	})

	authed.Delete("/monitors/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Pulse.DeleteMonitor(r.Context(), currentUser(r).ID, chi.URLParam(r, "id")); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	authed.Post("/monitors/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		if a.Config.DemoMode {
			items, err := a.Pulse.ListMonitors(r.Context(), currentUser(r).ID)
			if err != nil {
				writeError(w, err)
				return
			}
			id := chi.URLParam(r, "id")
			for _, m := range items {
				if m.ID == id {
					writeJSON(w, http.StatusOK, map[string]any{"item": m, "simulated": true})
					return
				}
			}
			writeError(w, ledger.NewError(http.StatusNotFound, "MONITOR_NOT_FOUND", "监控项不存在"))
			return
		}
		item, hb, err := a.Pulse.CheckMonitorNow(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item, "heartbeat": hb})
	})
}
