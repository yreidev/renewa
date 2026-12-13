package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func (a *App) registerIconRoutes(authed chi.Router) {
	// Icon Search, Recommendation, Website Favicon & Local Persistence
	authed.Get("/icons/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		online := r.URL.Query().Get("online") != "false" && !a.Config.DemoMode
		items := a.Icons.Search(r.Context(), q, limit, online)
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	authed.Post("/icons/recommend", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name           string   `json:"name"`
			ProviderName   string   `json:"providerName"`
			Keywords       []string `json:"keywords"`
			RenewalURL     string   `json:"renewalUrl"`
			Limit          int      `json:"limit"`
			IncludeOnline  *bool    `json:"includeOnline"`
			IncludeFavicon *bool    `json:"includeFavicon"`
		}
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		online := !a.Config.DemoMode
		if in.IncludeOnline != nil {
			online = *in.IncludeOnline && !a.Config.DemoMode
		}
		favicon := false
		if in.IncludeFavicon != nil {
			favicon = *in.IncludeFavicon && !a.Config.DemoMode
		}
		items := a.Icons.Recommend(r.Context(), in.Name, in.ProviderName, in.Keywords, in.RenewalURL, in.Limit, online, favicon)
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	authed.Post("/icons/favicon", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			URL string `json:"url"`
		}
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Icons.FetchFavicon(r.Context(), in.URL)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item})
	})

	authed.Post("/icons/upload", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name     string `json:"name"`
			Base64   string `json:"base64"`
			MIMEType string `json:"mimeType"`
		}
		if err := decodeJSONLimit(r, &in, 2*1024*1024); err != nil {
			writeError(w, err)
			return
		}
		item, err := a.Icons.UploadCustom(in.Name, in.Base64, in.MIMEType)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"item": item})
	})

	authed.Post("/icons/localize", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IconURL string `json:"iconUrl"`
		}
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		localURL, fn, err := a.Icons.Localize(r.Context(), in.IconURL)
		if err != nil {
			writeError(w, err)
			return
		}
		var fnPtr any
		if fn != "" {
			fnPtr = fn
		}
		writeJSON(w, http.StatusOK, map[string]any{"iconUrl": localURL, "filename": fnPtr})
	})
}
