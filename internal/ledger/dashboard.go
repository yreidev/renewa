package ledger

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/model"
)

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
		"primaryCurrency":        primaryCur,
		"monthlyTotalMinor":      monthlyTotal,
		"yearlyTotalMinor":       yearlyTotal,
		"activeCount":            activeCnt,
		"trialingCount":          trialCnt,
		"pendingCancelCount":     pendingCancelCnt,
		"vpsTotalRemainingMinor": vpsTotalRem,
		"pendingProposalsCount":  pendingProposals,
		"upcomingRenewals":       upcoming,
		"categoryBreakdown":      sortBuckets(catMap),
		"kindBreakdown":          sortBuckets(kindMap),
		"currencyBreakdown":      sortBuckets(curMap),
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
