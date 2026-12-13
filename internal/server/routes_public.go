package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/renewa/renewa/internal/demo"
	"github.com/renewa/renewa/internal/ledger"
)

func (a *App) registerPublicSystemRoutes(api chi.Router) {
	// --- Public Health, System Status & Auth -----------------------------
	api.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"version":   a.Config.AppVersion,
			"demoMode":  a.Config.DemoMode,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	api.Get("/system/status", func(w http.ResponseWriter, r *http.Request) {
		initFlag, err := a.Auth.IsInitialized(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		settings := a.Auth.GetSettings(r.Context())
		var demoCreds any
		if a.Config.DemoMode {
			demoCreds = map[string]string{
				"identifier": demo.DemoEmail,
				"password":   demo.DemoPassword,
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"initialized":       initFlag,
			"allowRegistration": settings.AllowRegistration,
			"demoMode":          a.Config.DemoMode,
			"version":           a.Config.AppVersion,
			"appName":           a.Config.AppName,
			"demoCredentials":   demoCreds,
		})
	})

	api.Post("/system/demo/reset", func(w http.ResponseWriter, r *http.Request) {
		if !a.Config.DemoMode {
			writeError(w, ledger.NewError(http.StatusForbidden, "NOT_DEMO_MODE", "仅演示模式支持重置演示数据"))
			return
		}
		if err := demo.ResetDemoData(r.Context(), a.DB.Bun, a.EncKey, a.Config, a.Rates, a.Icons, a.Agent); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	api.Post("/auth/setup", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.SetupOrRegisterInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		user, token, err := a.Auth.SetupAdmin(r.Context(), in, r.UserAgent())
		if err != nil {
			writeError(w, err)
			return
		}
		a.setSessionCookie(w, token)
		writeJSON(w, http.StatusCreated, map[string]any{"user": user})
	})

	api.Post("/auth/register", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.SetupOrRegisterInput
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		user, token, err := a.Auth.Register(r.Context(), in, r.UserAgent())
		if err != nil {
			writeError(w, err)
			return
		}
		a.setSessionCookie(w, token)
		writeJSON(w, http.StatusCreated, map[string]any{"user": user})
	})

	api.Post("/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Identifier string `json:"identifier"`
			Email      string `json:"email"`
			Password   string `json:"password"`
		}
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, err)
			return
		}
		ident := strings.TrimSpace(in.Identifier)
		if ident == "" {
			ident = strings.TrimSpace(in.Email)
		}
		user, token, err := a.Auth.Login(r.Context(), ident, in.Password, r.UserAgent())
		if err != nil {
			writeError(w, err)
			return
		}
		a.setSessionCookie(w, token)
		writeJSON(w, http.StatusOK, map[string]any{"user": user})
	})

	api.Post("/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
			_ = a.Auth.Logout(r.Context(), c.Value)
		}
		a.clearSessionCookie(w)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}

func (a *App) registerPublicIconRoutes(api chi.Router) {
	// --- Public Read-Only Brand Icon Assets (rendered on public status wall & cards)
	api.Get("/icons/svg/{slug}", func(w http.ResponseWriter, r *http.Request) {
		svg, ok := a.Icons.GetBuiltinSVG(chi.URLParam(r, "slug"))
		if !ok {
			writeError(w, ledger.NewError(http.StatusNotFound, "ICON_NOT_FOUND", "未找到该内置品牌图标"))
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write([]byte(svg))
	})

	api.Get("/icons/iconify/{prefix}/{name}", func(w http.ResponseWriter, r *http.Request) {
		svg, err := a.Icons.GetIconifySVG(r.Context(), chi.URLParam(r, "prefix"), chi.URLParam(r, "name"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write([]byte(svg))
	})

	api.Get("/icons/uploads/{filename}", func(w http.ResponseWriter, r *http.Request) {
		data, contentType, ok := a.Icons.ReadUploaded(chi.URLParam(r, "filename"))
		if !ok {
			writeError(w, ledger.NewError(http.StatusNotFound, "ICON_NOT_FOUND", "本地持久化图标不存在"))
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Header().Set("Cache-Control", "public, max-age=604800")
		_, _ = w.Write(data)
	})
}

func (a *App) registerPublicShareRoutes(api chi.Router) {
	// --- Public Sanitized Shares, iCal & Inbound Webhooks ----------------
	api.Get("/public/wall/{slug}", func(w http.ResponseWriter, r *http.Request) {
		data, err := a.Share.GetPublicWall(r.Context(), chi.URLParam(r, "slug"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, data)
	})

	api.Get("/public/vps-card/{slug}", func(w http.ResponseWriter, r *http.Request) {
		data, err := a.Share.GetPublicVpsCard(r.Context(), chi.URLParam(r, "slug"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, data)
	})

	serveICal := func(w http.ResponseWriter, r *http.Request) {
		icsText, err := a.Share.GenerateICal(r.Context(), chi.URLParam(r, "token"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="renewals.ics"`)
		_, _ = w.Write([]byte(icsText))
	}
	api.Get("/public/ical/{token}/renewals.ics", serveICal)
	api.Get("/public/ical/{token}", serveICal)

	api.Post("/public/mail-webhook/{sourceId}", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
		if err != nil {
			writeError(w, ledger.NewError(http.StatusBadRequest, "READ_BODY_FAILED", "读取请求体失败"))
			return
		}
		secret := strings.TrimSpace(r.Header.Get("X-Renewa-Webhook-Secret"))
		if secret == "" {
			if authHdr := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
				secret = strings.TrimSpace(authHdr[7:])
			}
		}
		if secret == "" {
			secret = strings.TrimSpace(r.URL.Query().Get("secret"))
		}
		if secret == "" {
			var probe struct {
				Secret string `json:"secret"`
			}
			if json.Unmarshal(raw, &probe) == nil && probe.Secret != "" {
				secret = probe.Secret
			}
		}
		res, err := a.Mail.HandleInboundWebhook(r.Context(), chi.URLParam(r, "sourceId"), secret, raw)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	api.Post("/public/telegram-webhook/{secret}", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
		if err != nil {
			writeError(w, ledger.NewError(http.StatusBadRequest, "READ_BODY_FAILED", "读取请求体失败"))
			return
		}
		if err := a.Telegram.HandleWebhookUpdate(r.Context(), chi.URLParam(r, "secret"), raw); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
}
