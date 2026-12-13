package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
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
