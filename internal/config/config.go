package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DefaultVersion can be overridden at link time via -ldflags "-X github.com/renewa/renewa/internal/config.DefaultVersion=vX.Y.Z".
var DefaultVersion = "0.2.4"

// Config holds all runtime environment settings for Renewa.
type Config struct {
	Host                          string
	Port                          int
	DataDir                       string
	DatabasePath                  string
	WebDistDir                    string
	AppEncryptionKey              string
	AppName                       string
	AppVersion                    string
	PublicBaseURL                 string
	TZ                            string
	Location                      *time.Location
	DemoMode                      bool
	DemoResetCron                 string
	AllowPrivateNetworkMonitoring bool
	CookieSecure                  bool
	SessionTTL                    time.Duration
	ExchangeRateSourceURL         string
	DefaultTelegramBotToken       string
	LogLevel                      string
}

// Load parses configuration from environment variables with sensible defaults.
func Load() Config {
	dataDir := envStr("DATA_DIR", "./data")
	dbPath := envStr("DATABASE_PATH", "")
	if dbPath == "" && dataDir != "" {
		dbPath = filepath.Join(dataDir, "renewa.db")
	}

	tz := envStr("TZ", "Asia/Taipei")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.FixedZone("UTC+8", 8*3600)
	}

	ttlDays := envInt("SESSION_TTL_DAYS", 30)
	if ttlDays < 1 {
		ttlDays = 30
	}
	ttlHours := envInt("SESSION_TTL_HOURS", ttlDays*24)
	if ttlHours < 1 {
		ttlHours = 24 * 30
	}

	return Config{
		Host:                          envStr("HOST", "0.0.0.0"),
		Port:                          envInt("PORT", 3000),
		DataDir:                       dataDir,
		DatabasePath:                  dbPath,
		WebDistDir:                    envStr("WEB_DIST_DIR", ""),
		AppEncryptionKey:              envStr("APP_ENCRYPTION_KEY", ""),
		AppName:                       envStr("APP_NAME", "Renewa"),
		AppVersion:                    envStr("APP_VERSION", DefaultVersion),
		PublicBaseURL:                 strings.TrimRight(envStr("PUBLIC_BASE_URL", ""), "/"),
		TZ:                            tz,
		Location:                      loc,
		DemoMode:                      envBool("DEMO_MODE", false),
		DemoResetCron:                 envStr("DEMO_RESET_CRON", "0 */6 * * *"),
		AllowPrivateNetworkMonitoring: envBool("ALLOW_PRIVATE_NETWORK_MONITORING", false),
		CookieSecure:                  envBool("COOKIE_SECURE", false),
		SessionTTL:                    time.Duration(ttlHours) * time.Hour,
		ExchangeRateSourceURL:         envStr("EXCHANGE_RATE_SOURCE_URL", "https://open.er-api.com/v6/latest/USD"),
		DefaultTelegramBotToken:       envStr("TELEGRAM_BOT_TOKEN", ""),
		LogLevel:                      strings.ToLower(envStr("LOG_LEVEL", "info")),
	}
}

func envStr(key, fallback string) string {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	return val
}

func envInt(key string, fallback int) int {
	val := strings.TrimSpace(os.Getenv(key))
	if val == "" {
		return fallback
	}
	n, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	val := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch val {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
