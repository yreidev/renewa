package server

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/ledger"
)

func (a *App) registerAssetRoutes(authed chi.Router) {
	// Unified Assets & Cost Shares
	authed.Get("/assets", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		items, primaryCur, err := a.Assets.ListAssets(r.Context(), currentUser(r).ID, ledger.AssetFilter{
			Kind:     q.Get("kind"),
			Status:   q.Get("status"),
			Category: q.Get("category"),
			Search:   q.Get("search"),
		})
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":           items,
			"primaryCurrency": primaryCur,
		})
	})

	authed.Post("/assets", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CreateAssetInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		if in.IconURL != nil && strings.TrimSpace(*in.IconURL) != "" {
			if localURL, _, lErr := a.Icons.Localize(r.Context(), *in.IconURL); lErr == nil && localURL != "" {
				in.IconURL = &localURL
			}
		}
		item, err := a.Assets.CreateAsset(r.Context(), currentUser(r).ID, in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"item": item, "asset": item})
	})

	authed.Get("/assets/{id}", func(w http.ResponseWriter, r *http.Request) {
		item, err := a.Assets.GetAsset(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item, "asset": item})
	})

	authed.Patch("/assets/{id}", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		if rawIcon, ok := patch["iconUrl"].(string); ok && strings.TrimSpace(rawIcon) != "" {
			if localURL, _, lErr := a.Icons.Localize(r.Context(), rawIcon); lErr == nil && localURL != "" {
				patch["iconUrl"] = localURL
			}
		}
		item, err := a.Assets.UpdateAsset(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item, "asset": item})
	})

	authed.Delete("/assets/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Assets.DeleteAsset(r.Context(), currentUser(r).ID, chi.URLParam(r, "id")); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	authed.Post("/assets/{id}/renew", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.RenewInput
		if r.ContentLength > 0 {
			if err := decodeJSON(r, &in); err != nil {
				writeError(w, err)
				return
			}
		}
		if in.Cycles < 1 {
			in.Cycles = 1
		}
		item, err := a.Assets.RenewAsset(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item, "asset": item})
	})

	authed.Post("/assets/{id}/dispose", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.DisposeInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Assets.DisposeAsset(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item, "asset": item})
	})

	authed.Post("/assets/{id}/sync-domain", func(w http.ResponseWriter, r *http.Request) {
		if a.Config.DemoMode {
			item, err := a.Assets.GetAsset(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":      true,
				"item":    item,
				"asset":   item,
				"message": "演示模式下已模拟完成 RDAP / SSL 到期同步",
			})
			return
		}
		item, err := a.DomainSync.SyncAssetDomain(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": item, "asset": item})
	})

	authed.Post("/assets/{id}/cost-shares", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.CostShareInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		cs, err := a.Assets.CreateCostShare(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), in)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"item": cs})
	})

	authed.Patch("/assets/{id}/cost-shares/{shareId}", func(w http.ResponseWriter, r *http.Request) {
		var patch map[string]any
		if err := decodeJSON(r, &patch); err != nil {
			writeError(w, err)
			return
		}
		cs, err := a.Assets.UpdateCostShare(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), chi.URLParam(r, "shareId"), patch)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": cs})
	})

	authed.Delete("/assets/{id}/cost-shares/{shareId}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Assets.DeleteCostShare(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), chi.URLParam(r, "shareId")); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}
