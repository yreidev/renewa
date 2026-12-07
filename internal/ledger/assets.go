package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/model"
	"github.com/uptrace/bun"
)

type AssetService struct {
	db    *bun.DB
	rates *RateService
	loc   *time.Location
}

func NewAssetService(bundb *bun.DB, rates *RateService, loc *time.Location) *AssetService {
	if loc == nil {
		loc = time.UTC
	}
	return &AssetService{db: bundb, rates: rates, loc: loc}
}

type AssetFilter struct {
	Kind     string
	Status   string
	Category string
	Search   string
}

type VpsProfileInput struct {
	IPAddress       *string  `json:"ipAddress,omitempty"`
	IPv6Address     *string  `json:"ipv6Address,omitempty"`
	RegionCode      *string  `json:"regionCode,omitempty"`
	Datacenter      *string  `json:"datacenter,omitempty"`
	RouteTags       []string `json:"routeTags,omitempty"`
	CPUCores        *float64 `json:"cpuCores,omitempty"`
	MemoryMB        *int     `json:"memoryMb,omitempty"`
	DiskGB          *int     `json:"diskGb,omitempty"`
	DiskType        *string  `json:"diskType,omitempty"`
	BandwidthMbps   *int     `json:"bandwidthMbps,omitempty"`
	TrafficLimitGB  *int     `json:"trafficLimitGb,omitempty"`
	TrafficResetDay *int     `json:"trafficResetDay,omitempty"`
	PanelURL        *string  `json:"panelUrl,omitempty"`
}

type DomainProfileInput struct {
	DomainName   string   `json:"domainName"`
	Registrar    *string  `json:"registrar,omitempty"`
	Nameservers  []string `json:"nameservers,omitempty"`
	AutoSyncRdap *bool    `json:"autoSyncRdap,omitempty"`
	SSLHost      *string  `json:"sslHost,omitempty"`
	SSLPort      *int     `json:"sslPort,omitempty"`
	AutoSyncSSL  *bool    `json:"autoSyncSsl,omitempty"`
}

type CostShareInput struct {
	MemberName       string  `json:"memberName"`
	Contact          *string `json:"contact,omitempty"`
	ShareAmountMinor int64   `json:"shareAmountMinor"`
	Currency         string  `json:"currency"`
	NextCollectAt    *string `json:"nextCollectAt,omitempty"`
	PaidStatus       string  `json:"paidStatus,omitempty"`
	Notes            *string `json:"notes,omitempty"`
}

type CreateAssetInput struct {
	Name                string              `json:"name"`
	Kind                string              `json:"kind"`
	ProviderName        *string             `json:"providerName,omitempty"`
	Category            *string             `json:"category,omitempty"`
	Tags                []string            `json:"tags,omitempty"`
	IconURL             *string             `json:"iconUrl,omitempty"`
	BrandColor          *string             `json:"brandColor,omitempty"`
	RenewalURL          *string             `json:"renewalUrl,omitempty"`
	Notes               *string             `json:"notes,omitempty"`
	AmountMinor         int64               `json:"amountMinor"`
	Currency            string              `json:"currency"`
	BillingMode         string              `json:"billingMode"`
	CycleUnit           *string             `json:"cycleUnit,omitempty"`
	CycleCount          *int                `json:"cycleCount,omitempty"`
	StartedAt           *string             `json:"startedAt,omitempty"`
	NextRenewalAt       *string             `json:"nextRenewalAt,omitempty"`
	AutoRenew           *bool               `json:"autoRenew,omitempty"`
	CancelByAt          *string             `json:"cancelByAt,omitempty"`
	Status              string              `json:"status,omitempty"`
	DisposedAt          *string             `json:"disposedAt,omitempty"`
	DisposedAmountMinor *int64              `json:"disposedAmountMinor,omitempty"`
	DisposedCurrency    *string             `json:"disposedCurrency,omitempty"`
	VpsProfile          *VpsProfileInput    `json:"vpsProfile,omitempty"`
	DomainProfile       *DomainProfileInput `json:"domainProfile,omitempty"`
	CostShares          []CostShareInput    `json:"costShares,omitempty"`
}

func (s *AssetService) userPrimaryCurrency(ctx context.Context, userID string) string {
	var cur string
	err := s.db.NewSelect().Model((*model.User)(nil)).Column("primary_currency").Where("id = ?", userID).Scan(ctx, &cur)
	if err != nil || len(cur) != 3 {
		return "CNY"
	}
	return strings.ToUpper(cur)
}

func (s *AssetService) ListAssets(ctx context.Context, userID string, filter AssetFilter) ([]model.AssetEnriched, string, error) {
	primaryCur := s.userPrimaryCurrency(ctx, userID)
	quotes := s.rates.QuotesForUser(ctx, userID)

	q := s.db.NewSelect().Model((*model.AssetRow)(nil)).Where("user_id = ?", userID)
	if filter.Kind != "" && filter.Kind != "all" {
		q = q.Where("kind = ?", filter.Kind)
	}
	if filter.Status != "" && filter.Status != "all" {
		q = q.Where("status = ?", filter.Status)
	}
	if filter.Category != "" {
		q = q.Where("category = ?", filter.Category)
	}

	var rows []model.AssetRow
	if err := q.OrderExpr("CASE WHEN next_renewal_at IS NULL OR next_renewal_at = '' THEN 1 ELSE 0 END ASC, next_renewal_at ASC, created_at DESC").Scan(ctx, &rows); err != nil {
		return nil, primaryCur, err
	}

	enriched, err := s.enrichAssetRows(ctx, userID, rows, primaryCur, quotes)
	if err != nil {
		return nil, primaryCur, err
	}

	if search := strings.ToLower(strings.TrimSpace(filter.Search)); search != "" {
		filtered := make([]model.AssetEnriched, 0, len(enriched))
		for _, item := range enriched {
			if matchesSearch(item, search) {
				filtered = append(filtered, item)
			}
		}
		enriched = filtered
	}

	return enriched, primaryCur, nil
}

func matchesSearch(a model.AssetEnriched, q string) bool {
	if strings.Contains(strings.ToLower(a.Name), q) {
		return true
	}
	if a.ProviderName != nil && strings.Contains(strings.ToLower(*a.ProviderName), q) {
		return true
	}
	if a.Category != nil && strings.Contains(strings.ToLower(*a.Category), q) {
		return true
	}
	for _, t := range a.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	if a.VpsProfile != nil {
		if a.VpsProfile.IPAddress != nil && strings.Contains(strings.ToLower(*a.VpsProfile.IPAddress), q) {
			return true
		}
		if a.VpsProfile.Datacenter != nil && strings.Contains(strings.ToLower(*a.VpsProfile.Datacenter), q) {
			return true
		}
	}
	if a.DomainProfile != nil && strings.Contains(strings.ToLower(a.DomainProfile.DomainName), q) {
		return true
	}
	return false
}

func (s *AssetService) GetAsset(ctx context.Context, userID, assetID string) (model.AssetEnriched, error) {
	var row model.AssetRow
	err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", assetID, userID).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AssetEnriched{}, NewError(http.StatusNotFound, "ASSET_NOT_FOUND", "资产不存在")
		}
		return model.AssetEnriched{}, err
	}
	primaryCur := s.userPrimaryCurrency(ctx, userID)
	quotes := s.rates.QuotesForUser(ctx, userID)
	list, err := s.enrichAssetRows(ctx, userID, []model.AssetRow{row}, primaryCur, quotes)
	if err != nil || len(list) == 0 {
		return model.AssetEnriched{}, err
	}
	return list[0], nil
}

func (s *AssetService) enrichAssetRows(
	ctx context.Context,
	userID string,
	rows []model.AssetRow,
	primaryCur string,
	quotes []RateQuote,
) ([]model.AssetEnriched, error) {
	if len(rows) == 0 {
		return []model.AssetEnriched{}, nil
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}

	var vpsRows []model.AssetVpsProfileRow
	_ = s.db.NewSelect().Model(&vpsRows).Where("user_id = ? AND asset_id IN (?)", userID, bun.In(ids)).Scan(ctx)
	vpsMap := make(map[string]model.AssetVpsProfile, len(vpsRows))
	for _, v := range vpsRows {
		tags := []string{}
		_ = json.Unmarshal([]byte(v.RouteTagsJSON), &tags)
		vpsMap[v.AssetID] = model.AssetVpsProfile{
			AssetID:         v.AssetID,
			UserID:          v.UserID,
			IPAddress:       v.IPAddress,
			IPv6Address:     v.IPv6Address,
			RegionCode:      v.RegionCode,
			Datacenter:      v.Datacenter,
			RouteTags:       tags,
			CPUCores:        v.CPUCores,
			MemoryMB:        v.MemoryMB,
			DiskGB:          v.DiskGB,
			DiskType:        v.DiskType,
			BandwidthMbps:   v.BandwidthMbps,
			TrafficLimitGB:  v.TrafficLimitGB,
			TrafficResetDay: v.TrafficResetDay,
			PanelURL:        v.PanelURL,
		}
	}

	var domRows []model.AssetDomainProfileRow
	_ = s.db.NewSelect().Model(&domRows).Where("user_id = ? AND asset_id IN (?)", userID, bun.In(ids)).Scan(ctx)
	domMap := make(map[string]model.AssetDomainProfile, len(domRows))
	for _, d := range domRows {
		ns := []string{}
		_ = json.Unmarshal([]byte(d.NameserversJSON), &ns)
		domMap[d.AssetID] = model.AssetDomainProfile{
			AssetID:       d.AssetID,
			UserID:        d.UserID,
			DomainName:    d.DomainName,
			Registrar:     d.Registrar,
			Nameservers:   ns,
			AutoSyncRdap:  d.AutoSyncRdap,
			SSLHost:       d.SSLHost,
			SSLPort:       d.SSLPort,
			AutoSyncSSL:   d.AutoSyncSSL,
			LastSyncedAt:  d.LastSyncedAt,
			LastSyncError: d.LastSyncError,
		}
	}

	var shareRows []model.AssetCostShare
	_ = s.db.NewSelect().Model(&shareRows).Where("user_id = ? AND asset_id IN (?)", userID, bun.In(ids)).Order("created_at ASC").Scan(ctx)
	sharesMap := make(map[string][]model.AssetCostShare)
	for _, sh := range shareRows {
		sharesMap[sh.AssetID] = append(sharesMap[sh.AssetID], sh)
	}

	var monRows []model.Monitor
	_ = s.db.NewSelect().Model(&monRows).Where("user_id = ? AND asset_id IN (?)", userID, bun.In(ids)).Order("created_at ASC").Scan(ctx)
	monByAsset := make(map[string]model.Monitor)
	monIDs := make([]string, 0, len(monRows))
	for _, m := range monRows {
		if m.AssetID != nil {
			if _, exists := monByAsset[*m.AssetID]; !exists {
				monByAsset[*m.AssetID] = m
				monIDs = append(monIDs, m.ID)
			}
		}
	}

	hbByMon := make(map[string][]model.MonitorHeartbeat)
	if len(monIDs) > 0 {
		for _, mid := range monIDs {
			var hbs []model.MonitorHeartbeat
			_ = s.db.NewSelect().Model(&hbs).Where("monitor_id = ?", mid).Order("checked_at DESC").Limit(48).Scan(ctx)
			reverseHeartbeats(hbs)
			hbByMon[mid] = hbs
		}
	}

	today := TodayInLocation(s.loc)
	out := make([]model.AssetEnriched, 0, len(rows))
	for _, r := range rows {
		tags := []string{}
		_ = json.Unmarshal([]byte(r.TagsJSON), &tags)

		converted := ConvertMinor(r.AmountMinor, r.Currency, primaryCur, quotes)
		monthly, yearly := NormalizeCycleAmounts(converted, r.BillingMode, r.CycleUnit, r.CycleCount)

		var vpPtr *model.AssetVpsProfile
		if vp, ok := vpsMap[r.ID]; ok {
			vpCopy := vp
			vpPtr = &vpCopy
		}
		var dpPtr *model.AssetDomainProfile
		if dp, ok := domMap[r.ID]; ok {
			dpCopy := dp
			dpPtr = &dpCopy
		}
		csList := sharesMap[r.ID]
		if csList == nil {
			csList = []model.AssetCostShare{}
		}

		var remPtr *model.VpsRemainingValueResult
		if r.Kind == "vps" || (r.NextRenewalAt != nil && r.BillingMode == "recurring") {
			rem := CalculateVpsRemainingValue(
				r.AmountMinor, r.Currency, r.BillingMode,
				r.CycleUnit, r.CycleCount, r.StartedAt, r.NextRenewalAt,
				today, primaryCur, quotes, nil, nil,
			)
			remPtr = &rem
		}

		var csSummaryPtr *model.CostShareSummary
		if len(csList) > 0 {
			csSum := CalculateCostShareSummary(r.AmountMinor, r.Currency, primaryCur, quotes, csList)
			csSummaryPtr = &csSum
		}

		var monSummaryPtr *model.AssetMonitorSummary
		if mon, ok := monByAsset[r.ID]; ok {
			hbs := hbByMon[mon.ID]
			if hbs == nil {
				hbs = []model.MonitorHeartbeat{}
			}
			up24, avgLat := ComputeHeartbeatStats(hbs)
			monSummaryPtr = &model.AssetMonitorSummary{
				ID:            mon.ID,
				Name:          mon.Name,
				Type:          mon.Type,
				CurrentState:  mon.CurrentState,
				Uptime24h:     up24,
				AvgLatencyMs:  avgLat,
				LastCheckedAt: mon.LastCheckedAt,
				Heartbeats:    hbs,
			}
		}

		out = append(out, model.AssetEnriched{
			ID:                     r.ID,
			UserID:                 r.UserID,
			Name:                   r.Name,
			Kind:                   r.Kind,
			ProviderName:           r.ProviderName,
			Category:               r.Category,
			Tags:                   tags,
			IconURL:                r.IconURL,
			BrandColor:             r.BrandColor,
			RenewalURL:             r.RenewalURL,
			Notes:                  r.Notes,
			AmountMinor:            r.AmountMinor,
			Currency:               r.Currency,
			BillingMode:            r.BillingMode,
			CycleUnit:              r.CycleUnit,
			CycleCount:             r.CycleCount,
			StartedAt:              r.StartedAt,
			NextRenewalAt:          r.NextRenewalAt,
			AutoRenew:              r.AutoRenew,
			CancelByAt:             r.CancelByAt,
			Status:                 r.Status,
			DisposedAt:             r.DisposedAt,
			DisposedAmountMinor:    r.DisposedAmountMinor,
			DisposedCurrency:       r.DisposedCurrency,
			CreatedAt:              r.CreatedAt,
			UpdatedAt:              r.UpdatedAt,
			VpsProfile:             vpPtr,
			DomainProfile:          dpPtr,
			CostShares:             csList,
			ConvertedAmountMinor:   converted,
			MonthlyEquivalentMinor: monthly,
			YearlyEquivalentMinor:  yearly,
			RemainingValue:         remPtr,
			CostShareSummary:       csSummaryPtr,
			MonitorSummary:         monSummaryPtr,
		})
	}
	return out, nil
}

func reverseHeartbeats(hbs []model.MonitorHeartbeat) {
	for i, j := 0, len(hbs)-1; i < j; i, j = i+1, j-1 {
		hbs[i], hbs[j] = hbs[j], hbs[i]
	}
}

// ComputeHeartbeatStats computes 24h uptime % and average latency ms from recent heartbeats.
func ComputeHeartbeatStats(hbs []model.MonitorHeartbeat) (*float64, *float64) {
	if len(hbs) == 0 {
		return nil, nil
	}
	upCnt := 0
	latSum := 0
	latCnt := 0
	for _, h := range hbs {
		if h.Status == "up" {
			upCnt++
		}
		if h.LatencyMs != nil && *h.LatencyMs >= 0 {
			latSum += *h.LatencyMs
			latCnt++
		}
	}
	upPct := math.Round((float64(upCnt)/float64(len(hbs)))*1000) / 10
	var avgPtr *float64
	if latCnt > 0 {
		avg := math.Round((float64(latSum)/float64(latCnt))*10) / 10
		avgPtr = &avg
	}
	return &upPct, avgPtr
}

func (s *AssetService) CreateAsset(ctx context.Context, userID string, in CreateAssetInput) (model.AssetEnriched, error) {
	var createdID string
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		id, txErr := InsertAssetTx(ctx, tx, userID, in)
		createdID = id
		return txErr
	})
	if err != nil {
		return model.AssetEnriched{}, err
	}
	return s.GetAsset(ctx, userID, createdID)
}

// InsertAssetTx inserts an asset and its polymorphic profiles inside an existing transaction (shared by REST & Agent Proposals).
func InsertAssetTx(ctx context.Context, tx bun.IDB, userID string, in CreateAssetInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return "", NewError(http.StatusBadRequest, "INVALID_NAME", "资产名称不能为空")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		kind = "subscription"
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if len(cur) != 3 {
		cur = "USD"
	}
	mode := strings.TrimSpace(in.BillingMode)
	if mode == "" {
		mode = "recurring"
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		if mode == "trial" {
			status = "trialing"
		} else {
			status = "active"
		}
	}
	autoRenew := true
	if in.AutoRenew != nil {
		autoRenew = *in.AutoRenew
	}
	cycleUnit := in.CycleUnit
	cycleCount := in.CycleCount
	if mode == "recurring" || mode == "trial" {
		if cycleUnit == nil || *cycleUnit == "" {
			def := "month"
			cycleUnit = &def
		}
		if cycleCount == nil || *cycleCount < 1 {
			one := 1
			cycleCount = &one
		}
	}

	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}
	tagsBytes, _ := json.Marshal(tags)
	now := time.Now().UTC().Format(time.RFC3339)
	assetID := db.GenerateID("ast")

	row := model.AssetRow{
		ID:                  assetID,
		UserID:              userID,
		Name:                name,
		Kind:                kind,
		ProviderName:        trimPtr(in.ProviderName),
		Category:            trimPtr(in.Category),
		TagsJSON:            string(tagsBytes),
		IconURL:             trimPtr(in.IconURL),
		BrandColor:          trimPtr(in.BrandColor),
		RenewalURL:          trimPtr(in.RenewalURL),
		Notes:               trimPtr(in.Notes),
		AmountMinor:         in.AmountMinor,
		Currency:            cur,
		BillingMode:         mode,
		CycleUnit:           cycleUnit,
		CycleCount:          cycleCount,
		StartedAt:           trimPtr(in.StartedAt),
		NextRenewalAt:       trimPtr(in.NextRenewalAt),
		AutoRenew:           autoRenew,
		CancelByAt:          trimPtr(in.CancelByAt),
		Status:              status,
		DisposedAt:          trimPtr(in.DisposedAt),
		DisposedAmountMinor: in.DisposedAmountMinor,
		DisposedCurrency:    trimPtr(in.DisposedCurrency),
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
		return "", err
	}

	if kind == "vps" && in.VpsProfile != nil {
		rt := in.VpsProfile.RouteTags
		if rt == nil {
			rt = []string{}
		}
		rtBytes, _ := json.Marshal(rt)
		vp := model.AssetVpsProfileRow{
			AssetID:         assetID,
			UserID:          userID,
			IPAddress:       trimPtr(in.VpsProfile.IPAddress),
			IPv6Address:     trimPtr(in.VpsProfile.IPv6Address),
			RegionCode:      trimPtr(in.VpsProfile.RegionCode),
			Datacenter:      trimPtr(in.VpsProfile.Datacenter),
			RouteTagsJSON:   string(rtBytes),
			CPUCores:        in.VpsProfile.CPUCores,
			MemoryMB:        in.VpsProfile.MemoryMB,
			DiskGB:          in.VpsProfile.DiskGB,
			DiskType:        trimPtr(in.VpsProfile.DiskType),
			BandwidthMbps:   in.VpsProfile.BandwidthMbps,
			TrafficLimitGB:  in.VpsProfile.TrafficLimitGB,
			TrafficResetDay: in.VpsProfile.TrafficResetDay,
			PanelURL:        trimPtr(in.VpsProfile.PanelURL),
			UpdatedAt:       now,
		}
		if _, err := tx.NewInsert().Model(&vp).Exec(ctx); err != nil {
			return "", err
		}
	}

	if (kind == "domain" || kind == "ssl") && in.DomainProfile != nil && strings.TrimSpace(in.DomainProfile.DomainName) != "" {
		ns := in.DomainProfile.Nameservers
		if ns == nil {
			ns = []string{}
		}
		nsBytes, _ := json.Marshal(ns)
		autoRdap := true
		if in.DomainProfile.AutoSyncRdap != nil {
			autoRdap = *in.DomainProfile.AutoSyncRdap
		}
		autoSSL := true
		if in.DomainProfile.AutoSyncSSL != nil {
			autoSSL = *in.DomainProfile.AutoSyncSSL
		}
		port := 443
		if in.DomainProfile.SSLPort != nil && *in.DomainProfile.SSLPort > 0 {
			port = *in.DomainProfile.SSLPort
		}
		domName := strings.ToLower(strings.TrimSpace(in.DomainProfile.DomainName))
		sslHost := trimPtr(in.DomainProfile.SSLHost)
		if sslHost == nil {
			sslHost = &domName
		}
		dp := model.AssetDomainProfileRow{
			AssetID:         assetID,
			UserID:          userID,
			DomainName:      domName,
			Registrar:       trimPtr(in.DomainProfile.Registrar),
			NameserversJSON: string(nsBytes),
			AutoSyncRdap:    autoRdap,
			SSLHost:         sslHost,
			SSLPort:         port,
			AutoSyncSSL:     autoSSL,
			UpdatedAt:       now,
		}
		if _, err := tx.NewInsert().Model(&dp).Exec(ctx); err != nil {
			return "", err
		}
	}

	for _, cs := range in.CostShares {
		if strings.TrimSpace(cs.MemberName) == "" {
			continue
		}
		ps := cs.PaidStatus
		if ps == "" {
			ps = "pending"
		}
		csCur := strings.ToUpper(strings.TrimSpace(cs.Currency))
		if len(csCur) != 3 {
			csCur = cur
		}
		csRow := model.AssetCostShare{
			ID:               db.GenerateID("cs"),
			UserID:           userID,
			AssetID:          assetID,
			MemberName:       strings.TrimSpace(cs.MemberName),
			Contact:          trimPtr(cs.Contact),
			ShareAmountMinor: cs.ShareAmountMinor,
			Currency:         csCur,
			NextCollectAt:    trimPtr(cs.NextCollectAt),
			PaidStatus:       ps,
			Notes:            trimPtr(cs.Notes),
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if _, err := tx.NewInsert().Model(&csRow).Exec(ctx); err != nil {
			return "", err
		}
	}

	return assetID, nil
}

func (s *AssetService) UpdateAsset(ctx context.Context, userID, assetID string, patch map[string]any) (model.AssetEnriched, error) {
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		return UpdateAssetTx(ctx, tx, userID, assetID, patch)
	})
	if err != nil {
		return model.AssetEnriched{}, err
	}
	return s.GetAsset(ctx, userID, assetID)
}

// UpdateAssetTx updates only explicitly present keys in patch inside a transaction.
func UpdateAssetTx(ctx context.Context, tx bun.IDB, userID, assetID string, patch map[string]any) error {
	var row model.AssetRow
	if err := tx.NewSelect().Model(&row).Where("id = ? AND user_id = ?", assetID, userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return NewError(http.StatusNotFound, "ASSET_NOT_FOUND", "资产不存在")
		}
		return err
	}

	if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
		row.Name = strings.TrimSpace(v)
	}
	if v, ok := patch["kind"].(string); ok && v != "" {
		row.Kind = v
	}
	applyOptString(patch, "providerName", &row.ProviderName)
	applyOptString(patch, "category", &row.Category)
	applyOptString(patch, "iconUrl", &row.IconURL)
	applyOptString(patch, "brandColor", &row.BrandColor)
	applyOptString(patch, "renewalUrl", &row.RenewalURL)
	applyOptString(patch, "notes", &row.Notes)
	applyOptString(patch, "cycleUnit", &row.CycleUnit)
	applyOptString(patch, "startedAt", &row.StartedAt)
	applyOptString(patch, "nextRenewalAt", &row.NextRenewalAt)
	applyOptString(patch, "cancelByAt", &row.CancelByAt)
	applyOptString(patch, "disposedAt", &row.DisposedAt)
	applyOptString(patch, "disposedCurrency", &row.DisposedCurrency)

	if rawTags, exists := patch["tags"]; exists {
		b, _ := json.Marshal(rawTags)
		row.TagsJSON = string(b)
	}
	if v, ok := numToInt64(patch["amountMinor"]); ok {
		row.AmountMinor = v
	}
	if v, ok := patch["currency"].(string); ok && len(strings.TrimSpace(v)) == 3 {
		row.Currency = strings.ToUpper(strings.TrimSpace(v))
	}
	if v, ok := patch["billingMode"].(string); ok && v != "" {
		row.BillingMode = v
	}
	if _, exists := patch["cycleCount"]; exists {
		if v, ok := numToInt(patch["cycleCount"]); ok && v > 0 {
			row.CycleCount = &v
		} else if patch["cycleCount"] == nil {
			row.CycleCount = nil
		}
	}
	if v, ok := patch["autoRenew"].(bool); ok {
		row.AutoRenew = v
	}
	if v, ok := patch["status"].(string); ok && v != "" {
		row.Status = v
	}
	if _, exists := patch["disposedAmountMinor"]; exists {
		if v, ok := numToInt64(patch["disposedAmountMinor"]); ok {
			row.DisposedAmountMinor = &v
		} else if patch["disposedAmountMinor"] == nil {
			row.DisposedAmountMinor = nil
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	row.UpdatedAt = now
	if _, err := tx.NewUpdate().Model(&row).WherePK().Exec(ctx); err != nil {
		return err
	}

	if vpRaw, ok := patch["vpsProfile"].(map[string]any); ok && row.Kind == "vps" {
		var vp model.AssetVpsProfileRow
		err := tx.NewSelect().Model(&vp).Where("asset_id = ? AND user_id = ?", assetID, userID).Scan(ctx)
		isNew := errors.Is(err, sql.ErrNoRows)
		if isNew {
			vp = model.AssetVpsProfileRow{AssetID: assetID, UserID: userID, RouteTagsJSON: "[]"}
		}
		applyOptString(vpRaw, "ipAddress", &vp.IPAddress)
		applyOptString(vpRaw, "ipv6Address", &vp.IPv6Address)
		applyOptString(vpRaw, "regionCode", &vp.RegionCode)
		applyOptString(vpRaw, "datacenter", &vp.Datacenter)
		applyOptString(vpRaw, "diskType", &vp.DiskType)
		applyOptString(vpRaw, "panelUrl", &vp.PanelURL)
		if rt, exists := vpRaw["routeTags"]; exists {
			b, _ := json.Marshal(rt)
			vp.RouteTagsJSON = string(b)
		}
		applyOptFloat(vpRaw, "cpuCores", &vp.CPUCores)
		applyOptInt(vpRaw, "memoryMb", &vp.MemoryMB)
		applyOptInt(vpRaw, "diskGb", &vp.DiskGB)
		applyOptInt(vpRaw, "bandwidthMbps", &vp.BandwidthMbps)
		applyOptInt(vpRaw, "trafficLimitGb", &vp.TrafficLimitGB)
		applyOptInt(vpRaw, "trafficResetDay", &vp.TrafficResetDay)
		vp.UpdatedAt = now
		if isNew {
			_, err = tx.NewInsert().Model(&vp).Exec(ctx)
		} else {
			_, err = tx.NewUpdate().Model(&vp).WherePK().Exec(ctx)
		}
		if err != nil {
			return err
		}
	}

	if dpRaw, ok := patch["domainProfile"].(map[string]any); ok && (row.Kind == "domain" || row.Kind == "ssl") {
		var dp model.AssetDomainProfileRow
		err := tx.NewSelect().Model(&dp).Where("asset_id = ? AND user_id = ?", assetID, userID).Scan(ctx)
		isNew := errors.Is(err, sql.ErrNoRows)
		if isNew {
			dp = model.AssetDomainProfileRow{
				AssetID:         assetID,
				UserID:          userID,
				DomainName:      strings.ToLower(row.Name),
				NameserversJSON: "[]",
				AutoSyncRdap:    true,
				SSLPort:         443,
				AutoSyncSSL:     true,
			}
		}
		if v, ok := dpRaw["domainName"].(string); ok && strings.TrimSpace(v) != "" {
			dp.DomainName = strings.ToLower(strings.TrimSpace(v))
		}
		applyOptString(dpRaw, "registrar", &dp.Registrar)
		applyOptString(dpRaw, "sslHost", &dp.SSLHost)
		if ns, exists := dpRaw["nameservers"]; exists {
			b, _ := json.Marshal(ns)
			dp.NameserversJSON = string(b)
		}
		if v, ok := dpRaw["autoSyncRdap"].(bool); ok {
			dp.AutoSyncRdap = v
		}
		if v, ok := dpRaw["autoSyncSsl"].(bool); ok {
			dp.AutoSyncSSL = v
		}
		if v, ok := numToInt(dpRaw["sslPort"]); ok && v > 0 {
			dp.SSLPort = v
		}
		dp.UpdatedAt = now
		if isNew {
			_, err = tx.NewInsert().Model(&dp).Exec(ctx)
		} else {
			_, err = tx.NewUpdate().Model(&dp).WherePK().Exec(ctx)
		}
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *AssetService) DeleteAsset(ctx context.Context, userID, assetID string) error {
	res, err := s.db.NewDelete().Model((*model.AssetRow)(nil)).Where("id = ? AND user_id = ?", assetID, userID).Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NewError(http.StatusNotFound, "ASSET_NOT_FOUND", "资产不存在")
	}
	return nil
}

type RenewInput struct {
	Cycles        int     `json:"cycles"`
	NextRenewalAt *string `json:"nextRenewalAt,omitempty"`
	AmountMinor   *int64  `json:"amountMinor,omitempty"`
	Currency      *string `json:"currency,omitempty"`
	Notes         *string `json:"notes,omitempty"`
}

func (s *AssetService) RenewAsset(ctx context.Context, userID, assetID string, in RenewInput) (model.AssetEnriched, error) {
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		_, txErr := RenewAssetTx(ctx, tx, userID, assetID, in, s.loc)
		return txErr
	})
	if err != nil {
		return model.AssetEnriched{}, err
	}
	return s.GetAsset(ctx, userID, assetID)
}

func RenewAssetTx(ctx context.Context, tx bun.IDB, userID, assetID string, in RenewInput, loc *time.Location) (string, error) {
	var row model.AssetRow
	if err := tx.NewSelect().Model(&row).Where("id = ? AND user_id = ?", assetID, userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", NewError(http.StatusNotFound, "ASSET_NOT_FOUND", "资产不存在")
		}
		return "", err
	}
	cycles := in.Cycles
	if cycles < 1 {
		cycles = 1
	}

	var nextDate string
	if in.NextRenewalAt != nil && strings.TrimSpace(*in.NextRenewalAt) != "" {
		nextDate = strings.TrimSpace(*in.NextRenewalAt)
	} else {
		base := TodayInLocation(loc)
		if row.NextRenewalAt != nil && *row.NextRenewalAt != "" {
			base = *row.NextRenewalAt
		} else if row.StartedAt != nil && *row.StartedAt != "" {
			base = *row.StartedAt
		}
		unit := "month"
		if row.CycleUnit != nil && *row.CycleUnit != "" {
			unit = *row.CycleUnit
		}
		cnt := 1
		if row.CycleCount != nil && *row.CycleCount > 0 {
			cnt = *row.CycleCount
		}
		anchor := 0
		if row.StartedAt != nil && *row.StartedAt != "" {
			if st, err := ParseDate(*row.StartedAt); err == nil {
				anchor = st.Day()
			}
		}
		nextDate = AdvanceRenewalDate(base, unit, cnt, cycles, anchor)
	}

	row.NextRenewalAt = &nextDate
	if in.AmountMinor != nil {
		row.AmountMinor = *in.AmountMinor
	}
	if in.Currency != nil && len(strings.TrimSpace(*in.Currency)) == 3 {
		row.Currency = strings.ToUpper(strings.TrimSpace(*in.Currency))
	}
	if in.Notes != nil && strings.TrimSpace(*in.Notes) != "" {
		if row.Notes != nil && *row.Notes != "" {
			combined := *row.Notes + "\n" + strings.TrimSpace(*in.Notes)
			row.Notes = &combined
		} else {
			n := strings.TrimSpace(*in.Notes)
			row.Notes = &n
		}
	}
	if row.Status == "expired" || row.Status == "trialing" {
		row.Status = "active"
	}
	row.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err := tx.NewUpdate().Model(&row).WherePK().Exec(ctx)
	return nextDate, err
}

type DisposeInput struct {
	DisposedAt          string  `json:"disposedAt"`
	DisposedAmountMinor int64   `json:"disposedAmountMinor"`
	DisposedCurrency    string  `json:"disposedCurrency"`
	Notes               *string `json:"notes,omitempty"`
}

func (s *AssetService) DisposeAsset(ctx context.Context, userID, assetID string, in DisposeInput) (model.AssetEnriched, error) {
	patch := map[string]any{
		"status":              "archived_sold",
		"autoRenew":           false,
		"disposedAt":          in.DisposedAt,
		"disposedAmountMinor": in.DisposedAmountMinor,
		"disposedCurrency":    strings.ToUpper(strings.TrimSpace(in.DisposedCurrency)),
	}
	if in.Notes != nil && strings.TrimSpace(*in.Notes) != "" {
		patch["notes"] = strings.TrimSpace(*in.Notes)
	}
	return s.UpdateAsset(ctx, userID, assetID, patch)
}

func (s *AssetService) CreateCostShare(ctx context.Context, userID, assetID string, in CostShareInput) (model.AssetCostShare, error) {
	var exists int
	cnt, err := s.db.NewSelect().Model((*model.AssetRow)(nil)).Where("id = ? AND user_id = ?", assetID, userID).Count(ctx)
	if err != nil || cnt == 0 {
		_ = exists
		return model.AssetCostShare{}, NewError(http.StatusNotFound, "ASSET_NOT_FOUND", "资产不存在")
	}
	ps := strings.TrimSpace(in.PaidStatus)
	if ps == "" {
		ps = "pending"
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if len(cur) != 3 {
		cur = "CNY"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	row := model.AssetCostShare{
		ID:               db.GenerateID("cs"),
		UserID:           userID,
		AssetID:          assetID,
		MemberName:       strings.TrimSpace(in.MemberName),
		Contact:          trimPtr(in.Contact),
		ShareAmountMinor: in.ShareAmountMinor,
		Currency:         cur,
		NextCollectAt:    trimPtr(in.NextCollectAt),
		PaidStatus:       ps,
		Notes:            trimPtr(in.Notes),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	_, err = s.db.NewInsert().Model(&row).Exec(ctx)
	return row, err
}

func (s *AssetService) UpdateCostShare(ctx context.Context, userID, assetID, shareID string, patch map[string]any) (model.AssetCostShare, error) {
	var row model.AssetCostShare
	err := s.db.NewSelect().Model(&row).Where("id = ? AND asset_id = ? AND user_id = ?", shareID, assetID, userID).Scan(ctx)
	if err != nil {
		return model.AssetCostShare{}, NewError(http.StatusNotFound, "COST_SHARE_NOT_FOUND", "合租席位不存在")
	}
	if v, ok := patch["memberName"].(string); ok && strings.TrimSpace(v) != "" {
		row.MemberName = strings.TrimSpace(v)
	}
	applyOptString(patch, "contact", &row.Contact)
	applyOptString(patch, "nextCollectAt", &row.NextCollectAt)
	applyOptString(patch, "notes", &row.Notes)
	if v, ok := numToInt64(patch["shareAmountMinor"]); ok {
		row.ShareAmountMinor = v
	}
	if v, ok := patch["currency"].(string); ok && len(strings.TrimSpace(v)) == 3 {
		row.Currency = strings.ToUpper(strings.TrimSpace(v))
	}
	if v, ok := patch["paidStatus"].(string); ok && v != "" {
		row.PaidStatus = v
	}
	row.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.NewUpdate().Model(&row).WherePK().Exec(ctx)
	return row, err
}

func (s *AssetService) DeleteCostShare(ctx context.Context, userID, assetID, shareID string) error {
	res, err := s.db.NewDelete().Model((*model.AssetCostShare)(nil)).Where("id = ? AND asset_id = ? AND user_id = ?", shareID, assetID, userID).Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NewError(http.StatusNotFound, "COST_SHARE_NOT_FOUND", "合租席位不存在")
	}
	return nil
}

// --- Dashboard & Monthly Calendar Aggregation -------------------------------

func (s *AssetService) GetDashboardSummary(ctx context.Context, userID string) (map[string]any, error) {
	items, primaryCur, err := s.ListAssets(ctx, userID, AssetFilter{})
	if err != nil {
		return nil, err
	}
	today := TodayInLocation(s.loc)

	var monthlyTotal, yearlyTotal, vpsTotalRem int64
	var activeCnt, trialCnt, pendingCancelCnt int

	type bucket struct {
		Key          string `json:"key"`
		Label        string `json:"label"`
		MonthlyMinor int64  `json:"monthlyMinor"`
		YearlyMinor  int64  `json:"yearlyMinor"`
		Count        int    `json:"count"`
	}
	catMap := map[string]*bucket{}
	kindMap := map[string]*bucket{}
	curMap := map[string]*bucket{}

	upcoming := []map[string]any{}
	trialWarnings := []map[string]any{}

	for _, a := range items {
		isCounted := a.Status == "active" || a.Status == "trialing" || a.Status == "pending_cancel"
		switch a.Status {
		case "active":
			activeCnt++
		case "trialing":
			trialCnt++
		case "pending_cancel":
			pendingCancelCnt++
		}

		if isCounted {
			monthlyTotal += a.MonthlyEquivalentMinor
			yearlyTotal += a.YearlyEquivalentMinor
			if a.Kind == "vps" && a.RemainingValue != nil && a.RemainingValue.IsCalculable {
				vpsTotalRem += a.RemainingValue.RemainingValuePrimaryMinor
			}

			catKey := "未分类"
			if a.Category != nil && strings.TrimSpace(*a.Category) != "" {
				catKey = strings.TrimSpace(*a.Category)
			}
			if _, ok := catMap[catKey]; !ok {
				catMap[catKey] = &bucket{Key: catKey, Label: catKey}
			}
			catMap[catKey].MonthlyMinor += a.MonthlyEquivalentMinor
			catMap[catKey].YearlyMinor += a.YearlyEquivalentMinor
			catMap[catKey].Count++

			if _, ok := kindMap[a.Kind]; !ok {
				kindMap[a.Kind] = &bucket{Key: a.Kind, Label: a.Kind}
			}
			kindMap[a.Kind].MonthlyMinor += a.MonthlyEquivalentMinor
			kindMap[a.Kind].YearlyMinor += a.YearlyEquivalentMinor
			kindMap[a.Kind].Count++

			if _, ok := curMap[a.Currency]; !ok {
				curMap[a.Currency] = &bucket{Key: a.Currency, Label: a.Currency}
			}
			curMap[a.Currency].MonthlyMinor += a.MonthlyEquivalentMinor
			curMap[a.Currency].YearlyMinor += a.YearlyEquivalentMinor
			curMap[a.Currency].Count++

			if a.NextRenewalAt != nil && *a.NextRenewalAt != "" {
				daysUntil := DaysBetween(today, *a.NextRenewalAt)
				if daysUntil >= 0 && daysUntil <= 30 {
					upcoming = append(upcoming, map[string]any{
						"assetId":              a.ID,
						"name":                 a.Name,
						"kind":                 a.Kind,
						"providerName":         a.ProviderName,
						"brandColor":           a.BrandColor,
						"nextRenewalAt":        *a.NextRenewalAt,
						"daysUntil":            daysUntil,
						"amountMinor":          a.AmountMinor,
						"currency":             a.Currency,
						"convertedAmountMinor": a.ConvertedAmountMinor,
						"autoRenew":            a.AutoRenew,
						"status":               a.Status,
					})
				}
			}

			if a.CancelByAt != nil && *a.CancelByAt != "" {
				daysCancel := DaysBetween(today, *a.CancelByAt)
				if daysCancel <= 7 {
					trialWarnings = append(trialWarnings, map[string]any{
						"assetId":              a.ID,
						"name":                 a.Name,
						"kind":                 a.Kind,
						"providerName":         a.ProviderName,
						"cancelByAt":           *a.CancelByAt,
						"daysUntil":            daysCancel,
						"amountMinor":          a.AmountMinor,
						"currency":             a.Currency,
						"convertedAmountMinor": a.ConvertedAmountMinor,
						"status":               a.Status,
					})
				}
			}
		}
	}

	sort.Slice(upcoming, func(i, j int) bool {
		return upcoming[i]["daysUntil"].(int) < upcoming[j]["daysUntil"].(int)
	})
	sort.Slice(trialWarnings, func(i, j int) bool {
		return trialWarnings[i]["daysUntil"].(int) < trialWarnings[j]["daysUntil"].(int)
	})

	sortBuckets := func(m map[string]*bucket) []*bucket {
		list := make([]*bucket, 0, len(m))
		for _, b := range m {
			list = append(list, b)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].MonthlyMinor > list[j].MonthlyMinor })
		return list
	}

	pendingProposals, _ := s.db.NewSelect().
		Model((*model.AgentProposalRow)(nil)).
		Where("user_id = ? AND status = 'pending'", userID).
		Count(ctx)

	var monitors []model.Monitor
	_ = s.db.NewSelect().Model(&monitors).Where("user_id = ?", userID).Order("created_at ASC").Scan(ctx)
	assetNameByID := map[string]string{}
	for _, a := range items {
		assetNameByID[a.ID] = a.Name
	}

	var upCnt, downCnt, unkCnt int
	var latSum float64
	var latCnt int
	pulseMonitors := make([]map[string]any, 0, len(monitors))
	for _, mon := range monitors {
		switch mon.CurrentState {
		case "up":
			upCnt++
		case "down":
			downCnt++
		default:
			unkCnt++
		}
		var hbs []model.MonitorHeartbeat
		_ = s.db.NewSelect().Model(&hbs).Where("monitor_id = ?", mon.ID).Order("checked_at DESC").Limit(32).Scan(ctx)
		reverseHeartbeats(hbs)
		up24, avgLat := ComputeHeartbeatStats(hbs)
		if avgLat != nil {
			latSum += *avgLat
			latCnt++
		}
		var aName *string
		if mon.AssetID != nil {
			if n, ok := assetNameByID[*mon.AssetID]; ok {
				aName = &n
			}
		}
		pulseMonitors = append(pulseMonitors, map[string]any{
			"id":           mon.ID,
			"name":         mon.Name,
			"assetId":      mon.AssetID,
			"assetName":    aName,
			"type":         mon.Type,
			"target":       mon.Target,
			"currentState": mon.CurrentState,
			"uptime24h":    up24,
			"avgLatencyMs": avgLat,
			"heartbeats":   hbs,
		})
	}
	var overallAvgLat *float64
	if latCnt > 0 {
		v := math.Round((latSum/float64(latCnt))*10) / 10
		overallAvgLat = &v
	}

	return map[string]any{
		"primaryCurrency":       primaryCur,
		"monthlyTotalMinor":     monthlyTotal,
		"yearlyTotalMinor":      yearlyTotal,
		"activeCount":           activeCnt,
		"trialingCount":         trialCnt,
		"pendingCancelCount":    pendingCancelCnt,
		"vpsTotalRemainingMinor": vpsTotalRem,
		"pendingProposalsCount": pendingProposals,
		"upcomingRenewals":      upcoming,
		"categoryBreakdown":     sortBuckets(catMap),
		"kindBreakdown":         sortBuckets(kindMap),
		"currencyBreakdown":     sortBuckets(curMap),
		"pulseSummary": map[string]any{
			"total":        len(monitors),
			"up":           upCnt,
			"down":         downCnt,
			"unknown":      unkCnt,
			"avgLatencyMs": overallAvgLat,
			"monitors":     pulseMonitors,
		},
		"trialWarnings": trialWarnings,
	}, nil
}

func (s *AssetService) GetCalendarMonth(ctx context.Context, userID string, year, month int) (map[string]any, error) {
	now := time.Now().In(s.loc)
	if year < 1970 || year > 2100 {
		year = now.Year()
	}
	if month < 1 || month > 12 {
		month = int(now.Month())
	}

	items, primaryCur, err := s.ListAssets(ctx, userID, AssetFilter{})
	if err != nil {
		return nil, err
	}

	monthStart := fmt.Sprintf("%04d-%02d-01", year, month)
	monthEnd := fmt.Sprintf("%04d-%02d-%02d", year, month, daysInMonth(year, time.Month(month)))

	type dayBucket struct {
		TotalMinor int64            `json:"totalMinor"`
		Events     []map[string]any `json:"events"`
	}
	days := map[string]*dayBucket{}
	addEvent := func(dateStr string, ev map[string]any, addMinor int64) {
		b, ok := days[dateStr]
		if !ok {
			b = &dayBucket{Events: []map[string]any{}}
			days[dateStr] = b
		}
		b.TotalMinor += addMinor
		b.Events = append(b.Events, ev)
	}

	for _, a := range items {
		if a.Status == "archived_sold" || a.Status == "expired" || a.Status == "paused" {
			continue
		}
		if a.CancelByAt != nil && *a.CancelByAt >= monthStart && *a.CancelByAt <= monthEnd {
			addEvent(*a.CancelByAt, map[string]any{
				"assetId":              a.ID,
				"name":                 a.Name,
				"kind":                 a.Kind,
				"providerName":         a.ProviderName,
				"brandColor":           a.BrandColor,
				"eventType":            "cancel_by",
				"amountMinor":          a.AmountMinor,
				"currency":             a.Currency,
				"convertedAmountMinor": a.ConvertedAmountMinor,
				"status":               a.Status,
				"autoRenew":            a.AutoRenew,
			}, 0)
		}

		if a.NextRenewalAt == nil || *a.NextRenewalAt == "" {
			continue
		}
		// Project recurring renewals into the target month window
		dates := projectRenewalDatesInRange(*a.NextRenewalAt, a.StartedAt, a.BillingMode, a.CycleUnit, a.CycleCount, monthStart, monthEnd)
		for _, dt := range dates {
			addEvent(dt, map[string]any{
				"assetId":              a.ID,
				"name":                 a.Name,
				"kind":                 a.Kind,
				"providerName":         a.ProviderName,
				"brandColor":           a.BrandColor,
				"eventType":            "renewal",
				"amountMinor":          a.AmountMinor,
				"currency":             a.Currency,
				"convertedAmountMinor": a.ConvertedAmountMinor,
				"status":               a.Status,
				"autoRenew":            a.AutoRenew,
			}, a.ConvertedAmountMinor)
		}
	}

	return map[string]any{
		"year":            year,
		"month":           month,
		"primaryCurrency": primaryCur,
		"days":            days,
	}, nil
}

func projectRenewalDatesInRange(nextRenewal string, startedAt *string, billingMode string, cycleUnit *string, cycleCount *int, startRange, endRange string) []string {
	if nextRenewal >= startRange && nextRenewal <= endRange {
		if billingMode != "recurring" || cycleUnit == nil {
			return []string{nextRenewal}
		}
	}
	if billingMode != "recurring" || cycleUnit == nil || *cycleUnit == "" {
		if nextRenewal >= startRange && nextRenewal <= endRange {
			return []string{nextRenewal}
		}
		return nil
	}
	cnt := 1
	if cycleCount != nil && *cycleCount > 0 {
		cnt = *cycleCount
	}
	anchor := 0
	if startedAt != nil && *startedAt != "" {
		if st, err := ParseDate(*startedAt); err == nil {
			anchor = st.Day()
		}
	}

	cur := nextRenewal
	for guard := 0; guard < 400 && cur < startRange; guard++ {
		next := AddCycle(cur, *cycleUnit, cnt, anchor)
		if next <= cur {
			break
		}
		cur = next
	}
	var hits []string
	for guard := 0; guard < 40 && cur <= endRange; guard++ {
		if cur >= startRange {
			hits = append(hits, cur)
		}
		next := AddCycle(cur, *cycleUnit, cnt, anchor)
		if next <= cur {
			break
		}
		cur = next
	}
	return hits
}

// --- Helpers ----------------------------------------------------------------

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	if t == "" {
		return nil
	}
	return &t
}

func applyOptString(m map[string]any, key string, dst **string) {
	v, exists := m[key]
	if !exists {
		return
	}
	if v == nil {
		*dst = nil
		return
	}
	if s, ok := v.(string); ok {
		t := strings.TrimSpace(s)
		if t == "" {
			*dst = nil
		} else {
			*dst = &t
		}
	}
}

func applyOptInt(m map[string]any, key string, dst **int) {
	v, exists := m[key]
	if !exists {
		return
	}
	if v == nil {
		*dst = nil
		return
	}
	if n, ok := numToInt(v); ok {
		*dst = &n
	}
}

func applyOptFloat(m map[string]any, key string, dst **float64) {
	v, exists := m[key]
	if !exists {
		return
	}
	if v == nil {
		*dst = nil
		return
	}
	if f, ok := v.(float64); ok {
		*dst = &f
	}
}

func numToInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(math.Round(n)), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

func numToInt(v any) (int, bool) {
	i, ok := numToInt64(v)
	return int(i), ok
}
