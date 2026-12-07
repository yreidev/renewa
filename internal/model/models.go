package model

import (
	"encoding/json"

	"github.com/uptrace/bun"
)

// --- 4.1 Users, Sessions, System Settings & Exchange Rates ------------------

type User struct {
	bun.BaseModel `bun:"table:users"`

	ID              string `bun:"id,pk" json:"id"`
	Email           string `bun:"email,notnull" json:"email"`
	Username        string `bun:"username,notnull" json:"username"`
	PasswordHash    string `bun:"password_hash,notnull" json:"-"`
	Role            string `bun:"role,notnull" json:"role"`
	PrimaryCurrency string `bun:"primary_currency,notnull" json:"primaryCurrency"`
	Timezone        string `bun:"timezone,notnull" json:"timezone"`
	Locale          string `bun:"locale,notnull" json:"locale"`
	CreatedAt       string `bun:"created_at,notnull" json:"createdAt"`
	UpdatedAt       string `bun:"updated_at,notnull" json:"updatedAt,omitempty"`
}

type Session struct {
	bun.BaseModel `bun:"table:sessions"`

	ID            string  `bun:"id,pk" json:"id"`
	UserID        string  `bun:"user_id,notnull" json:"userId"`
	TokenHash     string  `bun:"token_hash,notnull" json:"-"`
	DeviceSummary *string `bun:"device_summary" json:"deviceSummary"`
	ExpiresAt     string  `bun:"expires_at,notnull" json:"expiresAt"`
	CreatedAt     string  `bun:"created_at,notnull" json:"createdAt"`
}

type SystemSettingRow struct {
	bun.BaseModel `bun:"table:system_settings"`

	Key       string `bun:"key,pk"`
	ValueJSON string `bun:"value_json,notnull"`
	UpdatedAt string `bun:"updated_at,notnull"`
}

type SystemSettings struct {
	AllowRegistration             bool    `json:"allowRegistration"`
	ExchangeRateSource            string  `json:"exchangeRateSource"`
	ExchangeRateSyncIntervalHours int     `json:"exchangeRateSyncIntervalHours"`
	OutboundProxyNote             *string `json:"outboundProxyNote"`
	AllowLanMonitoring            bool    `json:"allowLanMonitoring"`
	DemoMode                      bool    `json:"demoMode"`
	DemoResetCron                 string  `json:"demoResetCron"`
	UpdatedAt                     string  `json:"updatedAt,omitempty"`
}

type ExchangeRate struct {
	bun.BaseModel `bun:"table:exchange_rates"`

	ID               string  `bun:"id,pk" json:"id"`
	UserID           *string `bun:"user_id" json:"userId"`
	BaseCurrency     string  `bun:"base_currency,notnull" json:"baseCurrency"`
	QuoteCurrency    string  `bun:"quote_currency,notnull" json:"quoteCurrency"`
	Rate             float64 `bun:"rate,notnull" json:"rate"`
	IsManualOverride bool    `bun:"is_manual_override,notnull" json:"isManualOverride"`
	FetchedAt        string  `bun:"fetched_at,notnull" json:"fetchedAt"`
}

// --- 4.2 Unified Assets & Polymorphic Extensions ----------------------------

type AssetRow struct {
	bun.BaseModel `bun:"table:assets"`

	ID                  string  `bun:"id,pk"`
	UserID              string  `bun:"user_id,notnull"`
	Name                string  `bun:"name,notnull"`
	Kind                string  `bun:"kind,notnull"`
	ProviderName        *string `bun:"provider_name"`
	Category            *string `bun:"category"`
	TagsJSON            string  `bun:"tags_json,notnull"`
	IconURL             *string `bun:"icon_url"`
	BrandColor          *string `bun:"brand_color"`
	RenewalURL          *string `bun:"renewal_url"`
	Notes               *string `bun:"notes"`
	AmountMinor         int64   `bun:"amount_minor,notnull"`
	Currency            string  `bun:"currency,notnull"`
	BillingMode         string  `bun:"billing_mode,notnull"`
	CycleUnit           *string `bun:"cycle_unit"`
	CycleCount          *int    `bun:"cycle_count"`
	StartedAt           *string `bun:"started_at"`
	NextRenewalAt       *string `bun:"next_renewal_at"`
	AutoRenew           bool    `bun:"auto_renew,notnull"`
	CancelByAt          *string `bun:"cancel_by_at"`
	Status              string  `bun:"status,notnull"`
	DisposedAt          *string `bun:"disposed_at"`
	DisposedAmountMinor *int64  `bun:"disposed_amount_minor"`
	DisposedCurrency    *string `bun:"disposed_currency"`
	CreatedAt           string  `bun:"created_at,notnull"`
	UpdatedAt           string  `bun:"updated_at,notnull"`
}

type AssetVpsProfileRow struct {
	bun.BaseModel `bun:"table:asset_vps_profiles"`

	AssetID         string   `bun:"asset_id,pk"`
	UserID          string   `bun:"user_id,notnull"`
	IPAddress       *string  `bun:"ip_address"`
	IPv6Address     *string  `bun:"ipv6_address"`
	RegionCode      *string  `bun:"region_code"`
	Datacenter      *string  `bun:"datacenter"`
	RouteTagsJSON   string   `bun:"route_tags_json,notnull"`
	CPUCores        *float64 `bun:"cpu_cores"`
	MemoryMB        *int     `bun:"memory_mb"`
	DiskGB          *int     `bun:"disk_gb"`
	DiskType        *string  `bun:"disk_type"`
	BandwidthMbps   *int     `bun:"bandwidth_mbps"`
	TrafficLimitGB  *int     `bun:"traffic_limit_gb"`
	TrafficResetDay *int     `bun:"traffic_reset_day"`
	PanelURL        *string  `bun:"panel_url"`
	UpdatedAt       string   `bun:"updated_at,notnull"`
}

type AssetVpsProfile struct {
	AssetID         string   `json:"assetId"`
	UserID          string   `json:"userId"`
	IPAddress       *string  `json:"ipAddress"`
	IPv6Address     *string  `json:"ipv6Address"`
	RegionCode      *string  `json:"regionCode"`
	Datacenter      *string  `json:"datacenter"`
	RouteTags       []string `json:"routeTags"`
	CPUCores        *float64 `json:"cpuCores"`
	MemoryMB        *int     `json:"memoryMb"`
	DiskGB          *int     `json:"diskGb"`
	DiskType        *string  `json:"diskType"`
	BandwidthMbps   *int     `json:"bandwidthMbps"`
	TrafficLimitGB  *int     `json:"trafficLimitGb"`
	TrafficResetDay *int     `json:"trafficResetDay"`
	PanelURL        *string  `json:"panelUrl"`
}

type AssetDomainProfileRow struct {
	bun.BaseModel `bun:"table:asset_domain_profiles"`

	AssetID         string  `bun:"asset_id,pk"`
	UserID          string  `bun:"user_id,notnull"`
	DomainName      string  `bun:"domain_name,notnull"`
	Registrar       *string `bun:"registrar"`
	NameserversJSON string  `bun:"nameservers_json,notnull"`
	AutoSyncRdap    bool    `bun:"auto_sync_rdap,notnull"`
	SSLHost         *string `bun:"ssl_host"`
	SSLPort         int     `bun:"ssl_port,notnull"`
	AutoSyncSSL     bool    `bun:"auto_sync_ssl,notnull"`
	LastSyncedAt    *string `bun:"last_synced_at"`
	LastSyncError   *string `bun:"last_sync_error"`
	UpdatedAt       string  `bun:"updated_at,notnull"`
}

type AssetDomainProfile struct {
	AssetID       string   `json:"assetId"`
	UserID        string   `json:"userId"`
	DomainName    string   `json:"domainName"`
	Registrar     *string  `json:"registrar"`
	Nameservers   []string `json:"nameservers"`
	AutoSyncRdap  bool     `json:"autoSyncRdap"`
	SSLHost       *string  `json:"sslHost"`
	SSLPort       int      `json:"sslPort"`
	AutoSyncSSL   bool     `json:"autoSyncSsl"`
	LastSyncedAt  *string  `json:"lastSyncedAt"`
	LastSyncError *string  `json:"lastSyncError"`
}

type AssetCostShare struct {
	bun.BaseModel `bun:"table:asset_cost_shares"`

	ID               string  `bun:"id,pk" json:"id"`
	UserID           string  `bun:"user_id,notnull" json:"userId"`
	AssetID          string  `bun:"asset_id,notnull" json:"assetId"`
	MemberName       string  `bun:"member_name,notnull" json:"memberName"`
	Contact          *string `bun:"contact" json:"contact"`
	ShareAmountMinor int64   `bun:"share_amount_minor,notnull" json:"shareAmountMinor"`
	Currency         string  `bun:"currency,notnull" json:"currency"`
	NextCollectAt    *string `bun:"next_collect_at" json:"nextCollectAt"`
	PaidStatus       string  `bun:"paid_status,notnull" json:"paidStatus"`
	Notes            *string `bun:"notes" json:"notes"`
	CreatedAt        string  `bun:"created_at,notnull" json:"createdAt"`
	UpdatedAt        string  `bun:"updated_at,notnull" json:"updatedAt"`
}

// --- 4.3 Pulse Monitors & Heartbeats ----------------------------------------

type Monitor struct {
	bun.BaseModel `bun:"table:monitors"`

	ID                  string  `bun:"id,pk" json:"id"`
	UserID              string  `bun:"user_id,notnull" json:"userId"`
	AssetID             *string `bun:"asset_id" json:"assetId"`
	Name                string  `bun:"name,notnull" json:"name"`
	Type                string  `bun:"type,notnull" json:"type"`
	Target              string  `bun:"target,notnull" json:"target"`
	IntervalSeconds     int     `bun:"interval_seconds,notnull" json:"intervalSeconds"`
	TimeoutMs           int     `bun:"timeout_ms,notnull" json:"timeoutMs"`
	ExpectedStatus      *int    `bun:"expected_status" json:"expectedStatus"`
	Enabled             bool    `bun:"enabled,notnull" json:"enabled"`
	CurrentState        string  `bun:"current_state,notnull" json:"currentState"`
	ConsecutiveFailures int     `bun:"consecutive_failures,notnull" json:"consecutiveFailures"`
	LastCheckedAt       *string `bun:"last_checked_at" json:"lastCheckedAt"`
	LastStateChangedAt  *string `bun:"last_state_changed_at" json:"lastStateChangedAt"`
	CreatedAt           string  `bun:"created_at,notnull" json:"createdAt"`
	UpdatedAt           string  `bun:"updated_at,notnull" json:"updatedAt"`
}

type MonitorHeartbeat struct {
	bun.BaseModel `bun:"table:monitor_heartbeats"`

	ID           string  `bun:"id,pk" json:"id"`
	UserID       string  `bun:"user_id,notnull" json:"userId"`
	MonitorID    string  `bun:"monitor_id,notnull" json:"monitorId"`
	Status       string  `bun:"status,notnull" json:"status"`
	LatencyMs    *int    `bun:"latency_ms" json:"latencyMs"`
	ErrorMessage *string `bun:"error_message" json:"errorMessage"`
	CheckedAt    string  `bun:"checked_at,notnull" json:"checkedAt"`
}

type MonitorEnriched struct {
	Monitor
	AssetName    *string            `json:"assetName"`
	Uptime24h    *float64           `json:"uptime24h"`
	AvgLatencyMs *float64           `json:"avgLatencyMs"`
	Heartbeats   []MonitorHeartbeat `json:"heartbeats"`
}

type AssetMonitorSummary struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	Type          string             `json:"type"`
	CurrentState  string             `json:"currentState"`
	Uptime24h     *float64           `json:"uptime24h"`
	AvgLatencyMs  *float64           `json:"avgLatencyMs"`
	LastCheckedAt *string            `json:"lastCheckedAt"`
	Heartbeats    []MonitorHeartbeat `json:"heartbeats"`
}

// --- 4.4 Notifications & Share Links ----------------------------------------

type NotificationChannelRow struct {
	bun.BaseModel `bun:"table:notification_channels"`

	ID              string `bun:"id,pk"`
	UserID          string `bun:"user_id,notnull"`
	Type            string `bun:"type,notnull"`
	Name            string `bun:"name,notnull"`
	EncryptedConfig string `bun:"encrypted_config,notnull"`
	Enabled         bool   `bun:"enabled,notnull"`
	CreatedAt       string `bun:"created_at,notnull"`
	UpdatedAt       string `bun:"updated_at,notnull"`
}

type NotificationChannel struct {
	ID           string         `json:"id"`
	UserID       string         `json:"userId"`
	Type         string         `json:"type"`
	Name         string         `json:"name"`
	MaskedConfig map[string]any `json:"maskedConfig"`
	Enabled      bool           `json:"enabled"`
	CreatedAt    string         `json:"createdAt"`
	UpdatedAt    string         `json:"updatedAt"`
}

type NotificationRuleRow struct {
	bun.BaseModel `bun:"table:notification_rules"`

	ID                      string  `bun:"id,pk"`
	UserID                  string  `bun:"user_id,notnull"`
	AssetID                 *string `bun:"asset_id"`
	Name                    string  `bun:"name,notnull"`
	RenewalDaysBeforeJSON   string  `bun:"renewal_days_before_json,notnull"`
	CancelByDaysBeforeJSON  string  `bun:"cancel_by_days_before_json,notnull"`
	MonitorFailureThreshold int     `bun:"monitor_failure_threshold,notnull"`
	NotifyOnMonitorRecover  bool    `bun:"notify_on_monitor_recover,notnull"`
	AllowedWindowStart      *string `bun:"allowed_window_start"`
	AllowedWindowEnd        *string `bun:"allowed_window_end"`
	ChannelIDsJSON          string  `bun:"channel_ids_json,notnull"`
	Enabled                 bool    `bun:"enabled,notnull"`
	CreatedAt               string  `bun:"created_at,notnull"`
	UpdatedAt               string  `bun:"updated_at,notnull"`
}

type NotificationRule struct {
	ID                      string   `json:"id"`
	UserID                  string   `json:"userId"`
	AssetID                 *string  `json:"assetId"`
	Name                    string   `json:"name"`
	RenewalDaysBefore       []int    `json:"renewalDaysBefore"`
	CancelByDaysBefore      []int    `json:"cancelByDaysBefore"`
	MonitorFailureThreshold int      `json:"monitorFailureThreshold"`
	NotifyOnMonitorRecover  bool     `json:"notifyOnMonitorRecover"`
	AllowedWindowStart      *string  `json:"allowedWindowStart"`
	AllowedWindowEnd        *string  `json:"allowedWindowEnd"`
	ChannelIDs              []string `json:"channelIds"`
	Enabled                 bool     `json:"enabled"`
	CreatedAt               string   `json:"createdAt"`
	UpdatedAt               string   `json:"updatedAt"`
}

type NotificationLog struct {
	bun.BaseModel `bun:"table:notification_logs"`

	ID              string  `bun:"id,pk" json:"id"`
	UserID          string  `bun:"user_id,notnull" json:"userId"`
	ChannelID       *string `bun:"channel_id" json:"channelId"`
	AssetID         *string `bun:"asset_id" json:"assetId"`
	MonitorID       *string `bun:"monitor_id" json:"monitorId,omitempty"`
	EventType       string  `bun:"event_type,notnull" json:"eventType"`
	DedupeKey       string  `bun:"dedupe_key,notnull" json:"dedupeKey"`
	Status          string  `bun:"status,notnull" json:"status"`
	ResponseSummary *string `bun:"response_summary" json:"responseSummary"`
	SentAt          string  `bun:"sent_at,notnull" json:"sentAt"`
}

type ShareLinkRow struct {
	bun.BaseModel `bun:"table:share_links"`

	ID         string  `bun:"id,pk"`
	UserID     string  `bun:"user_id,notnull"`
	Type       string  `bun:"type,notnull"`
	Token      string  `bun:"token,notnull"`
	AssetID    *string `bun:"asset_id"`
	ConfigJSON string  `bun:"config_json,notnull"`
	Enabled    bool    `bun:"enabled,notnull"`
	ExpiresAt  *string `bun:"expires_at"`
	CreatedAt  string  `bun:"created_at,notnull"`
	UpdatedAt  string  `bun:"updated_at,notnull"`
}

type ShareLinkConfig struct {
	Title              string   `json:"title,omitempty"`
	Subtitle           string   `json:"subtitle,omitempty"`
	HideAmounts        bool     `json:"hideAmounts"`
	HideIPAddresses    bool     `json:"hideIpAddresses"`
	ShowPulseBars      bool     `json:"showPulseBars"`
	IncludedAssetIDs   []string `json:"includedAssetIds,omitempty"`
	AskingPriceMinor   *int64   `json:"askingPriceMinor,omitempty"`
	AskingCurrency     *string  `json:"askingCurrency,omitempty"`
	ContactNote        string   `json:"contactNote,omitempty"`
}

type ShareLink struct {
	ID        string          `json:"id"`
	UserID    string          `json:"userId"`
	Type      string          `json:"type"`
	Token     string          `json:"token"`
	AssetID   *string         `json:"assetId"`
	Config    ShareLinkConfig `json:"config"`
	Enabled   bool            `json:"enabled"`
	ExpiresAt *string         `json:"expiresAt"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

// --- 4.5 AI BYOK, Mail Sources, Telegram Bindings & Agent Proposals ---------

type AiConfigRow struct {
	bun.BaseModel `bun:"table:ai_configs"`

	UserID          string  `bun:"user_id,pk"`
	ProviderType    string  `bun:"provider_type,notnull"`
	BaseURL         *string `bun:"base_url"`
	EncryptedAPIKey string  `bun:"encrypted_api_key,notnull"`
	ChatModel       string  `bun:"chat_model,notnull"`
	VisionModel     *string `bun:"vision_model"`
	Enabled         bool    `bun:"enabled,notnull"`
	UpdatedAt       string  `bun:"updated_at,notnull"`
}

type AiConfig struct {
	UserID       string  `json:"userId"`
	ProviderType string  `json:"providerType"`
	BaseURL      *string `json:"baseUrl"`
	MaskedAPIKey string  `json:"maskedApiKey"`
	HasAPIKey    bool    `json:"hasApiKey"`
	ChatModel    string  `json:"chatModel"`
	VisionModel  *string `json:"visionModel"`
	Enabled      bool    `json:"enabled"`
	UpdatedAt    string  `json:"updatedAt"`
}

type MailSourceRow struct {
	bun.BaseModel `bun:"table:mail_sources"`

	ID              string  `bun:"id,pk"`
	UserID          string  `bun:"user_id,notnull"`
	Type            string  `bun:"type,notnull"`
	Name            string  `bun:"name,notnull"`
	EncryptedConfig string  `bun:"encrypted_config,notnull"`
	LastUID         *int64  `bun:"last_uid"`
	LastPolledAt    *string `bun:"last_polled_at"`
	LastError       *string `bun:"last_error"`
	Enabled         bool    `bun:"enabled,notnull"`
	CreatedAt       string  `bun:"created_at,notnull"`
	UpdatedAt       string  `bun:"updated_at,notnull"`
}

type MailSource struct {
	ID           string         `json:"id"`
	UserID       string         `json:"userId"`
	Type         string         `json:"type"`
	Name         string         `json:"name"`
	MaskedConfig map[string]any `json:"maskedConfig"`
	LastUID      *int64         `json:"lastUid"`
	LastPolledAt *string        `json:"lastPolledAt"`
	LastError    *string        `json:"lastError"`
	Enabled      bool           `json:"enabled"`
	CreatedAt    string         `json:"createdAt"`
	UpdatedAt    string         `json:"updatedAt"`
}

type TelegramBindingRow struct {
	bun.BaseModel `bun:"table:telegram_bindings"`

	ID                 string  `bun:"id,pk"`
	UserID             string  `bun:"user_id,notnull"`
	ChatID             string  `bun:"chat_id,notnull"`
	TelegramUserID     *string `bun:"telegram_user_id"`
	TelegramUsername   *string `bun:"telegram_username"`
	SessionContextJSON string  `bun:"session_context_json,notnull"`
	Enabled            bool    `bun:"enabled,notnull"`
	CreatedAt          string  `bun:"created_at,notnull"`
	UpdatedAt          string  `bun:"updated_at,notnull"`
}

type TelegramBinding struct {
	ID               string         `json:"id"`
	UserID           string         `json:"userId"`
	ChatID           string         `json:"chatId"`
	TelegramUserID   *string        `json:"telegramUserId"`
	TelegramUsername *string        `json:"telegramUsername"`
	SessionContext   map[string]any `json:"sessionContext"`
	Enabled          bool           `json:"enabled"`
	CreatedAt        string         `json:"createdAt"`
	UpdatedAt        string         `json:"updatedAt"`
}

type AgentProposalRow struct {
	bun.BaseModel `bun:"table:agent_proposals"`

	ID                  string  `bun:"id,pk"`
	UserID              string  `bun:"user_id,notnull"`
	Source              string  `bun:"source,notnull"`
	ActionType          string  `bun:"action_type,notnull"`
	TargetAssetID       *string `bun:"target_asset_id"`
	BeforeSnapshotJSON  *string `bun:"before_snapshot_json"`
	ProposedPayloadJSON string  `bun:"proposed_payload_json,notnull"`
	Confidence          float64 `bun:"confidence,notnull"`
	ReasoningSummary    string  `bun:"reasoning_summary,notnull"`
	RawExcerpt          *string `bun:"raw_excerpt"`
	AttachmentPath      *string `bun:"attachment_path"`
	Status              string  `bun:"status,notnull"`
	CreatedAt           string  `bun:"created_at,notnull"`
	ResolvedAt          *string `bun:"resolved_at"`
}

type AgentProposal struct {
	ID               string          `json:"id"`
	UserID           string          `json:"userId"`
	Source           string          `json:"source"`
	ActionType       string          `json:"actionType"`
	TargetAssetID    *string         `json:"targetAssetId"`
	BeforeSnapshot   map[string]any  `json:"beforeSnapshot"`
	ProposedPayload  json.RawMessage `json:"proposedPayload"`
	Confidence       float64         `json:"confidence"`
	ReasoningSummary string          `json:"reasoningSummary"`
	RawExcerpt       *string         `json:"rawExcerpt"`
	AttachmentPath   *string         `json:"attachmentPath"`
	Status           string          `json:"status"`
	CreatedAt        string          `json:"createdAt"`
	ResolvedAt       *string         `json:"resolvedAt"`
}

type IconCandidate struct {
	ID         string  `json:"id"`
	Label      string  `json:"label"`
	Source     string  `json:"source"`
	IconURL    string  `json:"iconUrl"`
	BrandColor *string `json:"brandColor,omitempty"`
	Monochrome bool    `json:"monochrome,omitempty"`
}

// --- Enriched Asset & Valuation DTOs ----------------------------------------

type VpsRemainingValueResult struct {
	IsCalculable               bool     `json:"isCalculable"`
	IsExpired                  bool     `json:"isExpired"`
	AsOfDate                   string   `json:"asOfDate"`
	CycleStartDate             *string  `json:"cycleStartDate"`
	NextRenewalAt              *string  `json:"nextRenewalAt"`
	TotalCycleDays             int      `json:"totalCycleDays"`
	RawRemainingDays           int      `json:"rawRemainingDays"`
	RemainingDays              int      `json:"remainingDays"`
	RemainingRatio             float64  `json:"remainingRatio"`
	OriginalCurrency           string   `json:"originalCurrency"`
	PrimaryCurrency            string   `json:"primaryCurrency"`
	ExchangeRate               float64  `json:"exchangeRate"`
	RemainingValueMinor        int64    `json:"remainingValueMinor"`
	RemainingValuePrimaryMinor int64    `json:"remainingValuePrimaryMinor"`
	AskingPricePrimaryMinor    *int64   `json:"askingPricePrimaryMinor"`
	PremiumDeltaPrimaryMinor   *int64   `json:"premiumDeltaPrimaryMinor"`
	PremiumPercent             *float64 `json:"premiumPercent"`
}

type CostShareBreakdownItem struct {
	ID                      string `json:"id,omitempty"`
	MemberName              string `json:"memberName"`
	OriginalCurrency        string `json:"originalCurrency"`
	ShareAmountMinor        int64  `json:"shareAmountMinor"`
	ShareAmountAssetMinor   int64  `json:"shareAmountAssetMinor"`
	ShareAmountPrimaryMinor int64  `json:"shareAmountPrimaryMinor"`
	PaidStatus              string `json:"paidStatus"`
}

type CostShareSummary struct {
	AssetCurrency               string                   `json:"assetCurrency"`
	PrimaryCurrency             string                   `json:"primaryCurrency"`
	GrossAssetMinor             int64                    `json:"grossAssetMinor"`
	GrossPrimaryMinor           int64                    `json:"grossPrimaryMinor"`
	TotalSharedAssetMinor       int64                    `json:"totalSharedAssetMinor"`
	TotalSharedPrimaryMinor     int64                    `json:"totalSharedPrimaryMinor"`
	PaidSharedPrimaryMinor      int64                    `json:"paidSharedPrimaryMinor"`
	UnpaidSharedPrimaryMinor    int64                    `json:"unpaidSharedPrimaryMinor"`
	NetOwnerAssetMinor          int64                    `json:"netOwnerAssetMinor"`
	NetOwnerPrimaryMinor        int64                    `json:"netOwnerPrimaryMinor"`
	NetOwnerAfterPaidPrimaryMin int64                    `json:"netOwnerAfterPaidPrimaryMinor"`
	ShareCount                  int                      `json:"shareCount"`
	PaidShareCount              int                      `json:"paidShareCount"`
	UnpaidShareCount            int                      `json:"unpaidShareCount"`
	IsOverRecovered             bool                     `json:"isOverRecovered"`
	Breakdown                   []CostShareBreakdownItem `json:"breakdown"`
}

type AssetEnriched struct {
	ID                     string                   `json:"id"`
	UserID                 string                   `json:"userId"`
	Name                   string                   `json:"name"`
	Kind                   string                   `json:"kind"`
	ProviderName           *string                  `json:"providerName"`
	Category               *string                  `json:"category"`
	Tags                   []string                 `json:"tags"`
	IconURL                *string                  `json:"iconUrl"`
	BrandColor             *string                  `json:"brandColor"`
	RenewalURL             *string                  `json:"renewalUrl"`
	Notes                  *string                  `json:"notes"`
	AmountMinor            int64                    `json:"amountMinor"`
	Currency               string                   `json:"currency"`
	BillingMode            string                   `json:"billingMode"`
	CycleUnit              *string                  `json:"cycleUnit"`
	CycleCount             *int                     `json:"cycleCount"`
	StartedAt              *string                  `json:"startedAt"`
	NextRenewalAt          *string                  `json:"nextRenewalAt"`
	AutoRenew              bool                     `json:"autoRenew"`
	CancelByAt             *string                  `json:"cancelByAt"`
	Status                 string                   `json:"status"`
	DisposedAt             *string                  `json:"disposedAt"`
	DisposedAmountMinor    *int64                   `json:"disposedAmountMinor"`
	DisposedCurrency       *string                  `json:"disposedCurrency"`
	CreatedAt              string                   `json:"createdAt"`
	UpdatedAt              string                   `json:"updatedAt"`
	VpsProfile             *AssetVpsProfile         `json:"vpsProfile"`
	DomainProfile          *AssetDomainProfile      `json:"domainProfile"`
	CostShares             []AssetCostShare         `json:"costShares"`
	ConvertedAmountMinor   int64                    `json:"convertedAmountMinor"`
	MonthlyEquivalentMinor int64                    `json:"monthlyEquivalentMinor"`
	YearlyEquivalentMinor  int64                    `json:"yearlyEquivalentMinor"`
	RemainingValue         *VpsRemainingValueResult `json:"remainingValue"`
	CostShareSummary       *CostShareSummary        `json:"costShareSummary"`
	MonitorSummary         *AssetMonitorSummary     `json:"monitorSummary"`
}
