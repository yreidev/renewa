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
	"strconv"
	"strings"
	"sync"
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

		// --- Session-Authenticated Routes ------------------------------------
		api.Group(func(authed chi.Router) {
			authed.Use(a.requireAuthMiddleware)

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

			// Dashboard & Calendar
			authed.Get("/dashboard/summary", func(w http.ResponseWriter, r *http.Request) {
				sum, err := a.Assets.GetDashboardSummary(r.Context(), currentUser(r).ID)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, sum)
			})

			authed.Get("/calendar", func(w http.ResponseWriter, r *http.Request) {
				yr, _ := strconv.Atoi(r.URL.Query().Get("year"))
				mo, _ := strconv.Atoi(r.URL.Query().Get("month"))
				cal, err := a.Assets.GetCalendarMonth(r.Context(), currentUser(r).ID, yr, mo)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, cal)
			})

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

			// AI Agent, Copilot SSE, Watchdog & Human-in-the-loop Inbox
			authed.Get("/agent/config", func(w http.ResponseWriter, r *http.Request) {
				cfgDTO, err := a.Agent.GetAiConfig(r.Context(), currentUser(r).ID)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"config": cfgDTO})
			})

			authed.Put("/agent/config", func(w http.ResponseWriter, r *http.Request) {
				var in agent.UpsertAiConfigInput
				if err := decodeJSON(r, &in); err != nil {
					writeError(w, err)
					return
				}
				cfgDTO, err := a.Agent.UpsertAiConfig(r.Context(), currentUser(r).ID, in)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"config": cfgDTO})
			})

			authed.Post("/agent/config/test", func(w http.ResponseWriter, r *http.Request) {
				res, err := a.Agent.TestAiConfig(r.Context(), currentUser(r).ID)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, res)
			})

			authed.Post("/agent/ingest", func(w http.ResponseWriter, r *http.Request) {
				var in agent.IngestInput
				if err := decodeJSONLimit(r, &in, 25*1024*1024); err != nil {
					writeError(w, err)
					return
				}
				props, err := a.Agent.IngestMultimodal(r.Context(), currentUser(r).ID, in)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"proposals": props})
			})

			authed.Post("/agent/chat", func(w http.ResponseWriter, r *http.Request) {
				var in agent.ChatInput
				if err := decodeJSONLimit(r, &in, 25*1024*1024); err != nil {
					writeError(w, err)
					return
				}
				if !in.Stream {
					res, err := a.Agent.Chat(r.Context(), currentUser(r).ID, in, nil)
					if err != nil {
						writeError(w, err)
						return
					}
					writeJSON(w, http.StatusOK, res)
					return
				}

				flusher, canFlush := w.(http.Flusher)
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("Connection", "keep-alive")
				w.Header().Set("X-Accel-Buffering", "no")
				w.WriteHeader(http.StatusOK)

				var writeMu sync.Mutex
				sendSSE := func(event string, payload any) {
					writeMu.Lock()
					defer writeMu.Unlock()
					b, _ := json.Marshal(payload)
					_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b))
					if canFlush {
						flusher.Flush()
					}
				}

				res, err := a.Agent.Chat(r.Context(), currentUser(r).ID, in, &agent.ChatStreamCallbacks{
					OnDelta: func(chunk string) {
						sendSSE("delta", map[string]any{"type": "delta", "delta": chunk})
					},
					OnCard: func(card agent.ChatCard) {
						sendSSE("card", map[string]any{"type": "card", "card": card})
					},
					OnProposal: func(proposal model.AgentProposal) {
						sendSSE("proposal", map[string]any{"type": "proposal", "proposal": proposal})
					},
				})
				if err != nil {
					sendSSE("error", map[string]any{"type": "error", "message": err.Error()})
					return
				}
				sendSSE("done", map[string]any{"type": "done", "reply": res.Reply})
			})

			authed.Post("/agent/watchdog/run", func(w http.ResponseWriter, r *http.Request) {
				res, err := a.Agent.RunWatchdog(r.Context(), currentUser(r).ID)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, res)
			})

			authed.Get("/inbox/proposals", func(w http.ResponseWriter, r *http.Request) {
				status := r.URL.Query().Get("status")
				items, pendingCnt, err := a.Agent.ListProposals(r.Context(), currentUser(r).ID, status)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"items":        items,
					"pendingCount": pendingCnt,
				})
			})

			authed.Post("/inbox/proposals/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					OverridePayload json.RawMessage `json:"overridePayload"`
					EditedPayload   json.RawMessage `json:"editedPayload"`
				}
				if r.ContentLength > 0 {
					_ = decodeJSON(r, &body)
				}
				override := body.OverridePayload
				if len(override) == 0 {
					override = body.EditedPayload
				}
				prop, applied, err := a.Agent.ApproveProposal(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"), override)
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"proposal":      prop,
					"appliedResult": applied,
				})
			})

			authed.Post("/inbox/proposals/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
				prop, err := a.Agent.RejectProposal(r.Context(), currentUser(r).ID, chi.URLParam(r, "id"))
				if err != nil {
					writeError(w, err)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"proposal": prop})
			})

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
		})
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
