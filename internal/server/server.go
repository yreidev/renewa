package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/renewa/renewa/internal/agent"
	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/demo"
	"github.com/renewa/renewa/internal/icons"
	"github.com/renewa/renewa/internal/integrations"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/monitor"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/renewa/renewa/internal/notify"
	"github.com/renewa/renewa/internal/share"
	"github.com/renewa/renewa/web"
	"github.com/robfig/cron/v3"
)

const SessionCookieName = "renewa_session"

type ctxKey int

const userCtxKey ctxKey = 1

// App encapsulates all wired services, Chi HTTP/SSE routes, and deterministic background schedulers.
type App struct {
	Config     config.Config
	DB         *db.Handle
	EncKey     []byte
	Guard      *netguard.Guard
	Auth       *ledger.AuthSettingsService
	Rates      *ledger.RateService
	Assets     *ledger.AssetService
	Pulse      *monitor.PulseService
	DomainSync *monitor.DomainSyncService
	Notify     *notify.Service
	Share      *share.Service
	Icons      *icons.Service
	Agent      *agent.Service
	Telegram   *integrations.TelegramService
	Mail       *integrations.MailService
	Cron       *cron.Cron
	Router     chi.Router
}

// NewApp opens SQLite WAL, resolves encryption keys, seeds baseline rates/demo data, and builds the Chi router.
func NewApp(ctx context.Context, cfg config.Config) (*App, error) {
	if cfg.Location == nil {
		cfg.Location = time.FixedZone("UTC+8", 8*3600)
	}

	dbHandle, err := db.Open(ctx, cfg.DatabasePath, cfg.DataDir)
	if err != nil {
		return nil, err
	}

	encKey, _, err := db.ResolveEncryptionKey(cfg.AppEncryptionKey, dbHandle.DataDir)
	if err != nil {
		_ = dbHandle.Close()
		return nil, err
	}

	authSvc := ledger.NewAuthSettingsService(dbHandle.Bun, cfg)
	guard := netguard.New(func() bool {
		return authSvc.AllowPrivateNetwork(context.Background())
	})

	rateSvc := ledger.NewRateService(dbHandle.Bun, guard, cfg.ExchangeRateSourceURL)
	_ = rateSvc.EnsureBaselineRates(ctx)

	assetSvc := ledger.NewAssetService(dbHandle.Bun, rateSvc, cfg.Location)
	notifySvc := notify.NewService(dbHandle.Bun, encKey, cfg, guard, assetSvc)
	pulseSvc := monitor.NewPulseService(dbHandle.Bun, guard, notifySvc)
	domainSvc := monitor.NewDomainSyncService(dbHandle.Bun, guard, assetSvc)
	shareSvc := share.NewService(dbHandle.Bun, assetSvc, rateSvc, cfg.Location)
	iconSvc := icons.NewService(dbHandle.DataDir, cfg.DemoMode, guard)
	agentSvc := agent.NewService(dbHandle.Bun, encKey, cfg, guard, assetSvc, rateSvc, iconSvc, notifySvc)
	tgSvc := integrations.NewTelegramService(dbHandle.Bun, encKey, cfg, guard, assetSvc, agentSvc)
	mailSvc := integrations.NewMailService(dbHandle.Bun, encKey, cfg, guard, agentSvc, notifySvc)

	if cfg.DemoMode {
		if err := demo.EnsureSeeded(ctx, dbHandle.Bun, encKey, cfg, rateSvc, iconSvc, agentSvc); err != nil {
			_ = dbHandle.Close()
			return nil, fmt.Errorf("seed demo data: %w", err)
		}
	}

	app := &App{
		Config:     cfg,
		DB:         dbHandle,
		EncKey:     encKey,
		Guard:      guard,
		Auth:       authSvc,
		Rates:      rateSvc,
		Assets:     assetSvc,
		Pulse:      pulseSvc,
		DomainSync: domainSvc,
		Notify:     notifySvc,
		Share:      shareSvc,
		Icons:      iconSvc,
		Agent:      agentSvc,
		Telegram:   tgSvc,
		Mail:       mailSvc,
		Cron:       cron.New(cron.WithLocation(cfg.Location)),
	}
	app.Router = app.buildRouter()
	return app, nil
}

// StartBackgroundJobs starts deterministic cron jobs and optional Telegram Long Polling.
func (a *App) StartBackgroundJobs(ctx context.Context) {
	// 1. Pulse TCP/HTTP probes every minute (skipped outbound spam in DEMO_MODE)
	_, _ = a.Cron.AddFunc("* * * * *", func() {
		if a.Config.DemoMode {
			return
		}
		cCtx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
		defer cancel()
		a.Pulse.RunDueMonitors(cCtx)
	})

	// 2. Renewal & Cancel-by reminder dispatch every 15 minutes
	_, _ = a.Cron.AddFunc("*/15 * * * *", func() {
		cCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = a.Notify.ScanAndDispatchReminders(cCtx)
	})

	// 3. IMAP billing mail poll every 15 minutes
	_, _ = a.Cron.AddFunc("5,20,35,50 * * * *", func() {
		if a.Config.DemoMode {
			return
		}
		cCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		a.Mail.PollAllEnabledImap(cCtx)
	})

	// 4. Exchange rate sync every 12 hours
	_, _ = a.Cron.AddFunc("10 */12 * * *", func() {
		if a.Config.DemoMode {
			return
		}
		cCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = a.Rates.SyncGlobalRates(cCtx)
	})

	// 5. Daily RDAP/SSL sync & 7-day heartbeat/session pruning at 03:30
	_, _ = a.Cron.AddFunc("30 3 * * *", func() {
		cCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, _ = a.Pulse.PruneHeartbeats(cCtx, 7)
		_, _ = a.Auth.PruneExpiredSessions(cCtx)
		if !a.Config.DemoMode {
			a.DomainSync.SyncAllEnabled(cCtx)
		}
	})

	// 6. Weekly Watchdog patrol on Mondays at 09:00
	_, _ = a.Cron.AddFunc("0 9 * * 1", func() {
		cCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		a.Agent.RunScheduledWatchdogAllUsers(cCtx)
	})

	// 7. Periodic DEMO_MODE reset
	if a.Config.DemoMode && strings.TrimSpace(a.Config.DemoResetCron) != "" {
		_, _ = a.Cron.AddFunc(a.Config.DemoResetCron, func() {
			cCtx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if err := demo.ResetDemoData(cCtx, a.DB.Bun, a.EncKey, a.Config, a.Rates, a.Icons, a.Agent); err != nil {
				slog.Error("demo reset cron failed", "err", err)
			}
		})
	}

	a.Cron.Start()
	a.Telegram.StartIfConfigured(ctx)
}

// Close gracefully stops background jobs, Telegram bot, and SQLite WAL connection.
func (a *App) Close() error {
	if a.Cron != nil {
		<-a.Cron.Stop().Done()
	}
	if a.Telegram != nil {
		a.Telegram.Stop()
	}
	if a.DB != nil {
		return a.DB.Close()
	}
	return nil
}

func (a *App) buildRouter() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(securityHeadersMiddleware)

	r.Route("/api", func(api chi.Router) {
		a.registerPublicSystemRoutes(api)
		a.registerPublicIconRoutes(api)
		a.registerPublicShareRoutes(api)
		a.registerAuthenticatedRoutes(api)
	})

	// Embedded React SPA Static Hosting & Deep-Link Fallback
	staticHandler := a.buildSPAHandler()
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") || req.URL.Path == "/api" {
			writeError(w, ledger.NewError(http.StatusNotFound, "API_ROUTE_NOT_FOUND", "API 路径不存在: "+req.URL.Path))
			return
		}
		staticHandler.ServeHTTP(w, req)
	})

	return r
}

func (a *App) buildSPAHandler() http.Handler {
	var distFS fs.FS
	if strings.TrimSpace(a.Config.WebDistDir) != "" {
		distFS = os.DirFS(a.Config.WebDistDir)
	} else {
		sub, err := web.DistFS()
		if err == nil {
			distFS = sub
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if distFS == nil {
			http.Error(w, "Frontend dist not embedded", http.StatusServiceUnavailable)
			return
		}
		cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if cleanPath == "" || cleanPath == "." {
			cleanPath = "index.html"
		}

		// Try exact file match first
		if info, err := fs.Stat(distFS, cleanPath); err == nil && !info.IsDir() {
			serveFSFile(w, r, distFS, cleanPath)
			return
		}

		// Fallback to index.html for React Router SPA paths
		serveFSFile(w, r, distFS, "index.html")
	})
}

func serveFSFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, relPath string) {
	data, err := fs.ReadFile(fsys, relPath)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	ext := strings.ToLower(filepath.Ext(relPath))
	var ct string
	switch ext {
	case ".js", ".mjs":
		ct = "text/javascript; charset=utf-8"
	case ".css":
		ct = "text/css; charset=utf-8"
	case ".svg":
		ct = "image/svg+xml"
	case ".wasm":
		ct = "application/wasm"
	case ".woff2":
		ct = "font/woff2"
	default:
		ct = mime.TypeByExtension(ext)
		if ct == "" {
			ct = http.DetectContentType(data)
		}
	}
	w.Header().Set("Content-Type", ct)
	if strings.HasPrefix(relPath, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if relPath == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (a *App) requireAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, err := r.Cookie(SessionCookieName); err == nil {
			token = c.Value
		}
		if token == "" {
			if authHdr := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
				token = strings.TrimSpace(authHdr[7:])
			}
		}
		user, err := a.Auth.AuthenticateToken(r.Context(), token)
		if err != nil {
			writeError(w, err)
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func currentUser(r *http.Request) model.User {
	u, _ := r.Context().Value(userCtxKey).(model.User)
	return u
}

func (a *App) setSessionCookie(w http.ResponseWriter, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.Config.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(a.Config.SessionTTL.Seconds()),
	})
}

func (a *App) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   a.Config.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func decodeJSON(r *http.Request, dst any) error {
	return decodeJSONLimit(r, dst, 2*1024*1024)
}

func decodeJSONLimit(r *http.Request, dst any, maxBytes int64) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	if err := dec.Decode(dst); err != nil {
		return ledger.NewError(http.StatusBadRequest, "INVALID_JSON", "请求体 JSON 解析失败: "+err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	var appErr *ledger.AppError
	if errors.As(err, &appErr) {
		writeJSON(w, appErr.Status, map[string]any{
			"error": map[string]any{
				"code":    appErr.Code,
				"message": appErr.Message,
			},
		})
		return
	}
	slog.Error("unhandled server error", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": map[string]any{
			"code":    "INTERNAL_ERROR",
			"message": "服务器内部错误: " + err.Error(),
		},
	})
}
