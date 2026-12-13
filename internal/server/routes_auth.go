package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/ledger"
)

func (a *App) registerAuthenticatedRoutes(api chi.Router) {
	api.Group(func(authed chi.Router) {
		authed.Use(a.requireAuthMiddleware)
		a.registerAccountRoutes(authed)
		a.registerRateRoutes(authed)
		a.registerDashboardRoutes(authed)
		a.registerAssetRoutes(authed)
		a.registerIconRoutes(authed)
		a.registerPulseRoutes(authed)
		a.registerNotificationRoutes(authed)
		a.registerShareRoutes(authed)
		a.registerAgentRoutes(authed)
		a.registerIntegrationRoutes(authed)
	})
}

func (a *App) registerAccountRoutes(authed chi.Router) {
	authed.Get("/auth/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"user": currentUser(r)})
	})

	authed.Patch("/auth/me", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		updated, err := a.Auth.UpdateProfile(r.Context(), currentUser(r).ID, patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user": updated, "ok": true})
	})

	authed.Get("/system/settings", func(w http.ResponseWriter, r *http.Request) {
		s := a.Auth.GetSettings(r.Context())
		writeJSON(w, http.StatusOK, s)
	})

	authed.Patch("/system/settings", func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u.Role != "admin" {
			writeError(w, ledger.NewError(http.StatusForbidden, "FORBIDDEN", "仅管理员可修改全局实例策略"))
			return
		}
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		updated, err := a.Auth.UpdateSettings(r.Context(), patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
}
