package share

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/uptrace/bun"
)

type Service struct {
	db     *bun.DB
	assets *ledger.AssetService
	rates  *ledger.RateService
	loc    *time.Location
}

func NewService(bundb *bun.DB, assets *ledger.AssetService, rates *ledger.RateService, loc *time.Location) *Service {
	if loc == nil {
		loc = time.UTC
	}
	return &Service{db: bundb, assets: assets, rates: rates, loc: loc}
}

func rowToShareLink(r model.ShareLinkRow) model.ShareLink {
	cfg := model.ShareLinkConfig{
		HideAmounts:     true,
		HideIPAddresses: true,
		ShowPulseBars:   true,
	}
	_ = json.Unmarshal([]byte(r.ConfigJSON), &cfg)
	return model.ShareLink{
		ID:        r.ID,
		UserID:    r.UserID,
		Type:      r.Type,
		Token:     r.Token,
		AssetID:   r.AssetID,
		Config:    cfg,
		Enabled:   r.Enabled,
		ExpiresAt: r.ExpiresAt,
		CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt,
	}
}

func (s *Service) ListShares(ctx context.Context, userID string) ([]model.ShareLink, error) {
	var rows []model.ShareLinkRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("created_at DESC").Scan(ctx); err != nil {
		return nil, err
	}
	out := make([]model.ShareLink, len(rows))
	for i, r := range rows {
		out[i] = rowToShareLink(r)
	}
	return out, nil
}

type CreateShareInput struct {
	Type      string                 `json:"type"`
	AssetID   *string                `json:"assetId,omitempty"`
	Config    *model.ShareLinkConfig `json:"config,omitempty"`
	Enabled   *bool                  `json:"enabled,omitempty"`
	ExpiresAt *string                `json:"expiresAt,omitempty"`
}

func (s *Service) CreateShare(ctx context.Context, userID string, in CreateShareInput) (model.ShareLink, error) {
	if in.Type != "status_wall" && in.Type != "vps_card" && in.Type != "ical" {
		return model.ShareLink{}, ledger.NewError(http.StatusBadRequest, "INVALID_SHARE_TYPE", "不支持的分享类型")
	}
	if in.Type == "vps_card" && (in.AssetID == nil || strings.TrimSpace(*in.AssetID) == "") {
		return model.ShareLink{}, ledger.NewError(http.StatusBadRequest, "MISSING_ASSET_ID", "生成 VPS 出机名片需指定目标 VPS 资产")
	}
	if in.AssetID != nil && *in.AssetID != "" {
		if _, err := s.assets.GetAsset(ctx, userID, *in.AssetID); err != nil {
			return model.ShareLink{}, err
		}
	}

	cfg := model.ShareLinkConfig{
		HideAmounts:     true,
		HideIPAddresses: true,
		ShowPulseBars:   true,
	}
	if in.Config != nil {
		cfg = *in.Config
	}
	cfgBytes, _ := json.Marshal(cfg)
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := time.Now().UTC().Format(time.RFC3339)
	row := model.ShareLinkRow{
		ID:         db.GenerateID("shr"),
		UserID:     userID,
		Type:       in.Type,
		Token:      db.GenerateToken(20),
		AssetID:    in.AssetID,
		ConfigJSON: string(cfgBytes),
		Enabled:    enabled,
		ExpiresAt:  in.ExpiresAt,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	_, err := s.db.NewInsert().Model(&row).Exec(ctx)
	return rowToShareLink(row), err
}

func (s *Service) UpdateShare(ctx context.Context, userID, shareID string, patch map[string]any) (model.ShareLink, error) {
	var row model.ShareLinkRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", shareID, userID).Scan(ctx); err != nil {
		return model.ShareLink{}, ledger.NewError(http.StatusNotFound, "SHARE_NOT_FOUND", "分享链接不存在")
	}
	cur := rowToShareLink(row)
	if cfgPatch, ok := patch["config"].(map[string]any); ok {
		if v, ok := cfgPatch["title"].(string); ok {
			cur.Config.Title = strings.TrimSpace(v)
		}
		if v, ok := cfgPatch["subtitle"].(string); ok {
			cur.Config.Subtitle = strings.TrimSpace(v)
		}
		if v, ok := cfgPatch["hideAmounts"].(bool); ok {
			cur.Config.HideAmounts = v
		}
		if v, ok := cfgPatch["hideIpAddresses"].(bool); ok {
			cur.Config.HideIPAddresses = v
		}
		if v, ok := cfgPatch["showPulseBars"].(bool); ok {
			cur.Config.ShowPulseBars = v
		}
		if v, ok := cfgPatch["contactNote"].(string); ok {
			cur.Config.ContactNote = strings.TrimSpace(v)
		}
		if v, ok := cfgPatch["askingPriceMinor"].(float64); ok {
			iv := int64(v)
			cur.Config.AskingPriceMinor = &iv
		} else if _, exists := cfgPatch["askingPriceMinor"]; exists && cfgPatch["askingPriceMinor"] == nil {
			cur.Config.AskingPriceMinor = nil
		}
		if v, ok := cfgPatch["askingCurrency"].(string); ok && len(v) == 3 {
			u := strings.ToUpper(v)
			cur.Config.AskingCurrency = &u
		}
		b, _ := json.Marshal(cur.Config)
		row.ConfigJSON = string(b)
	}
	if v, ok := patch["enabled"].(bool); ok {
		row.Enabled = v
	}
	row.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.NewUpdate().Model(&row).WherePK().Exec(ctx)
	return rowToShareLink(row), err
}

func (s *Service) DeleteShare(ctx context.Context, userID, shareID string) error {
	res, err := s.db.NewDelete().Model((*model.ShareLinkRow)(nil)).Where("id = ? AND user_id = ?", shareID, userID).Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ledger.NewError(http.StatusNotFound, "SHARE_NOT_FOUND", "分享链接不存在")
	}
	return nil
}

func (s *Service) resolveActiveShare(ctx context.Context, token, expectedType string) (model.ShareLink, error) {
	var row model.ShareLinkRow
	err := s.db.NewSelect().Model(&row).Where("token = ? AND type = ? AND enabled = 1", token, expectedType).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ShareLink{}, ledger.NewError(http.StatusNotFound, "SHARE_NOT_FOUND", "公开分享链接不存在或已停用")
		}
		return model.ShareLink{}, err
	}
	link := rowToShareLink(row)
	if link.ExpiresAt != nil && *link.ExpiresAt != "" {
		if exp, pErr := time.Parse(time.RFC3339, *link.ExpiresAt); pErr == nil && time.Now().UTC().After(exp) {
			return model.ShareLink{}, ledger.NewError(http.StatusGone, "SHARE_EXPIRED", "该分享链接已过期")
		}
	}
	return link, nil
}

// GetPublicWall builds the sanitized public asset status wall JSON payload.
func (s *Service) GetPublicWall(ctx context.Context, token string) (map[string]any, error) {
	link, err := s.resolveActiveShare(ctx, token, "status_wall")
	if err != nil {
		return nil, err
	}
	items, primaryCur, err := s.assets.ListAssets(ctx, link.UserID, ledger.AssetFilter{})
	if err != nil {
		return nil, err
	}

	includeSet := map[string]bool{}
	for _, id := range link.Config.IncludedAssetIDs {
		includeSet[id] = true
	}

	wallAssets := []map[string]any{}
	var monthlyTotal int64
	activeCount := 0

	for _, a := range items {
		if len(includeSet) > 0 && !includeSet[a.ID] {
			continue
		}
		if a.Status == "archived_sold" {
			continue
		}
		if a.Status == "active" || a.Status == "trialing" || a.Status == "pending_cancel" {
			activeCount++
			monthlyTotal += a.MonthlyEquivalentMinor
		}

		var displayAmt *string
		if !link.Config.HideAmounts {
			formatted := ledger.FormatMoney(a.AmountMinor, a.Currency)
			displayAmt = &formatted
		}

		var maskedIP *string
		var regionCode *string
		routeTags := []string{}
		if a.VpsProfile != nil {
			regionCode = a.VpsProfile.RegionCode
			if a.VpsProfile.RouteTags != nil {
				routeTags = a.VpsProfile.RouteTags
			}
			if a.VpsProfile.IPAddress != nil && *a.VpsProfile.IPAddress != "" {
				if link.Config.HideIPAddresses {
					m := ledger.MaskIPAddress(*a.VpsProfile.IPAddress)
					maskedIP = &m
				} else {
					ip := *a.VpsProfile.IPAddress
					maskedIP = &ip
				}
			}
		}

		var monState *string
		var up24 *float64
		bars := []map[string]any{}
		if a.MonitorSummary != nil {
			st := a.MonitorSummary.CurrentState
			monState = &st
			up24 = a.MonitorSummary.Uptime24h
			if link.Config.ShowPulseBars {
				for _, hb := range a.MonitorSummary.Heartbeats {
					bars = append(bars, map[string]any{
						"status":    hb.Status,
						"latencyMs": hb.LatencyMs,
						"checkedAt": hb.CheckedAt,
					})
				}
			}
		}

		wallAssets = append(wallAssets, map[string]any{
			"id":               a.ID,
			"name":             a.Name,
			"kind":             a.Kind,
			"providerName":     a.ProviderName,
			"category":         a.Category,
			"brandColor":       a.BrandColor,
			"status":           a.Status,
			"nextRenewalAt":    a.NextRenewalAt,
			"displayAmount":    displayAmt,
			"maskedIpAddress":  maskedIP,
			"regionCode":       regionCode,
			"routeTags":        routeTags,
			"monitorState":     monState,
			"uptime24hPercent": up24,
			"pulseBars":        bars,
		})
	}

	title := link.Config.Title
	if title == "" {
		title = "Renewa 数字资产与节点状态墙"
	}
	var subtitle *string
	if link.Config.Subtitle != "" {
		sub := link.Config.Subtitle
		subtitle = &sub
	}
	var monthlyDisplay *string
	if !link.Config.HideAmounts {
		m := ledger.FormatMoney(monthlyTotal, primaryCur)
		monthlyDisplay = &m
	}

	return map[string]any{
		"title":              title,
		"subtitle":           subtitle,
		"generatedAt":        time.Now().UTC().Format(time.RFC3339),
		"hideAmounts":        link.Config.HideAmounts,
		"hideIpAddresses":    link.Config.HideIPAddresses,
		"showPulseBars":      link.Config.ShowPulseBars,
		"totalActiveAssets":  activeCount,
		"monthlyTotalDisplay": monthlyDisplay,
		"assets":             wallAssets,
	}, nil
}

// GetPublicVpsCard builds the real-time VPS remaining value trade card payload.
func (s *Service) GetPublicVpsCard(ctx context.Context, token string) (map[string]any, error) {
	link, err := s.resolveActiveShare(ctx, token, "vps_card")
	if err != nil {
		return nil, err
	}
	if link.AssetID == nil {
		return nil, ledger.NewError(http.StatusNotFound, "ASSET_NOT_FOUND", "关联 VPS 资产未配置")
	}
	asset, err := s.assets.GetAsset(ctx, link.UserID, *link.AssetID)
	if err != nil {
		return nil, err
	}

	var primaryCur string
	_ = s.db.NewSelect().Model((*model.User)(nil)).Column("primary_currency").Where("id = ?", link.UserID).Scan(ctx, &primaryCur)
	if len(primaryCur) != 3 {
		primaryCur = "CNY"
	}
	quotes := s.rates.QuotesForUser(ctx, link.UserID)
	today := ledger.TodayInLocation(s.loc)

	val := ledger.CalculateVpsRemainingValue(
		asset.AmountMinor, asset.Currency, asset.BillingMode,
		asset.CycleUnit, asset.CycleCount, asset.StartedAt, asset.NextRenewalAt,
		today, primaryCur, quotes,
		link.Config.AskingPriceMinor, link.Config.AskingCurrency,
	)

	var maskedIP *string
	var regionCode, datacenter *string
	routeTags := []string{}
	specs := map[string]any{
		"cpuCores":        nil,
		"memoryMb":        nil,
		"diskGb":          nil,
		"diskType":        nil,
		"bandwidthMbps":   nil,
		"trafficLimitGb":  nil,
		"trafficResetDay": nil,
	}
	if asset.VpsProfile != nil {
		vp := asset.VpsProfile
		regionCode = vp.RegionCode
		datacenter = vp.Datacenter
		if vp.RouteTags != nil {
			routeTags = vp.RouteTags
		}
		if vp.IPAddress != nil && *vp.IPAddress != "" {
			m := ledger.MaskIPAddress(*vp.IPAddress)
			maskedIP = &m
		}
		specs = map[string]any{
			"cpuCores":        vp.CPUCores,
			"memoryMb":        vp.MemoryMB,
			"diskGb":          vp.DiskGB,
			"diskType":        vp.DiskType,
			"bandwidthMbps":   vp.BandwidthMbps,
			"trafficLimitGb":  vp.TrafficLimitGB,
			"trafficResetDay": vp.TrafficResetDay,
		}
	}

	var pulse any
	if link.Config.ShowPulseBars && asset.MonitorSummary != nil {
		bars := make([]map[string]any, 0, len(asset.MonitorSummary.Heartbeats))
		for _, hb := range asset.MonitorSummary.Heartbeats {
			bars = append(bars, map[string]any{
				"status":    hb.Status,
				"latencyMs": hb.LatencyMs,
				"checkedAt": hb.CheckedAt,
			})
		}
		pulse = map[string]any{
			"state":            asset.MonitorSummary.CurrentState,
			"uptime24hPercent": asset.MonitorSummary.Uptime24h,
			"avgLatencyMs":     asset.MonitorSummary.AvgLatencyMs,
			"bars":             bars,
		}
	}

	title := link.Config.Title
	if title == "" {
		title = fmt.Sprintf("%s · VPS 剩余价值名片", asset.Name)
	}
	var contactNote *string
	if link.Config.ContactNote != "" {
		cn := link.Config.ContactNote
		contactNote = &cn
	}

	return map[string]any{
		"title":           title,
		"assetName":       asset.Name,
		"providerName":    asset.ProviderName,
		"brandColor":      asset.BrandColor,
		"maskedIpAddress": maskedIP,
		"regionCode":      regionCode,
		"datacenter":      datacenter,
		"routeTags":       routeTags,
		"specs":           specs,
		"billing": map[string]any{
			"amountMinor":   asset.AmountMinor,
			"currency":      asset.Currency,
			"cycleUnit":     asset.CycleUnit,
			"cycleCount":    asset.CycleCount,
			"nextRenewalAt": asset.NextRenewalAt,
		},
		"valuation": map[string]any{
			"asOfDate":                   val.AsOfDate,
			"remainingDays":              val.RemainingDays,
			"totalCycleDays":             val.TotalCycleDays,
			"remainingRatio":             val.RemainingRatio,
			"originalCurrency":           val.OriginalCurrency,
			"primaryCurrency":            val.PrimaryCurrency,
			"exchangeRate":               val.ExchangeRate,
			"remainingValueMinor":        val.RemainingValueMinor,
			"remainingValuePrimaryMinor": val.RemainingValuePrimaryMinor,
			"askingPricePrimaryMinor":    val.AskingPricePrimaryMinor,
			"premiumDeltaPrimaryMinor":   val.PremiumDeltaPrimaryMinor,
			"premiumPercent":             val.PremiumPercent,
		},
		"pulse":       pulse,
		"contactNote": contactNote,
		"generatedAt": time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// GenerateICal serializes an RFC 5545 calendar feed via github.com/arran4/golang-ical.
func (s *Service) GenerateICal(ctx context.Context, token string) (string, error) {
	link, err := s.resolveActiveShare(ctx, token, "ical")
	if err != nil {
		return "", err
	}
	items, _, err := s.assets.ListAssets(ctx, link.UserID, ledger.AssetFilter{})
	if err != nil {
		return "", err
	}

	cal := ics.NewCalendar()
	cal.SetMethod(ics.MethodPublish)
	cal.SetProductId("-//Renewa//Subscription & Asset Ledger//CN")
	cal.SetName("Renewa 续费与到期提醒")
	cal.SetXWRCalName("Renewa 续费与到期提醒")

	now := time.Now().UTC()
	for _, a := range items {
		if a.Status == "archived_sold" || a.Status == "expired" || a.Status == "paused" {
			continue
		}
		if a.NextRenewalAt != nil && *a.NextRenewalAt != "" {
			if dt, pErr := ledger.ParseDate(*a.NextRenewalAt); pErr == nil {
				ev := cal.AddEvent(fmt.Sprintf("renewa-renewal-%s@renewa.local", a.ID))
				ev.SetDtStampTime(now)
				ev.SetAllDayStartAt(dt)
				ev.SetAllDayEndAt(dt.AddDate(0, 0, 1))
				summary := fmt.Sprintf("💳 续费：%s", a.Name)
				if !link.Config.HideAmounts {
					summary = fmt.Sprintf("💳 续费：%s (%s)", a.Name, ledger.FormatMoney(a.AmountMinor, a.Currency))
				}
				ev.SetSummary(summary)
				ev.SetDescription(fmt.Sprintf("Renewa 资产续费提醒 · 状态：%s · 自动续费：%v", a.Status, a.AutoRenew))
			}
		}
		if a.CancelByAt != nil && *a.CancelByAt != "" {
			if dt, pErr := ledger.ParseDate(*a.CancelByAt); pErr == nil {
				ev := cal.AddEvent(fmt.Sprintf("renewa-cancelby-%s@renewa.local", a.ID))
				ev.SetDtStampTime(now)
				ev.SetAllDayStartAt(dt)
				ev.SetAllDayEndAt(dt.AddDate(0, 0, 1))
				ev.SetSummary(fmt.Sprintf("⚠️ 最晚退订截止：%s", a.Name))
				ev.SetDescription("Renewa 试用防反薅最晚取消提醒")
			}
		}
	}

	return cal.Serialize(), nil
}
