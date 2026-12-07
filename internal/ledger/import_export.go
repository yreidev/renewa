package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/uptrace/bun"
)

type ImportRequest struct {
	Format         string          `json:"format"`
	Payload        json.RawMessage `json:"payload"`
	DryRun         *bool           `json:"dryRun,omitempty"`
	SkipDuplicates *bool           `json:"skipDuplicates,omitempty"`
}

type ImportErrorItem struct {
	Index   int    `json:"index"`
	Name    string `json:"name,omitempty"`
	Message string `json:"message"`
}

type ImportResult struct {
	Format         string             `json:"format"`
	TotalParsed    int                `json:"totalParsed"`
	ReadyToImport  int                `json:"readyToImport"`
	DuplicateCount int                `json:"duplicateCount"`
	ImportedCount  int                `json:"importedCount"`
	Errors         []ImportErrorItem  `json:"errors"`
	PreviewAssets  []CreateAssetInput `json:"previewAssets"`
}

func (s *AssetService) ExportBundle(ctx context.Context, userID string) (map[string]any, error) {
	items, primaryCur, err := s.ListAssets(ctx, userID, AssetFilter{})
	if err != nil {
		return nil, err
	}
	exported := make([]CreateAssetInput, 0, len(items))
	for _, a := range items {
		autoRenew := a.AutoRenew
		in := CreateAssetInput{
			Name:                a.Name,
			Kind:                a.Kind,
			ProviderName:        a.ProviderName,
			Category:            a.Category,
			Tags:                a.Tags,
			IconURL:             a.IconURL,
			BrandColor:          a.BrandColor,
			RenewalURL:          a.RenewalURL,
			Notes:               a.Notes,
			AmountMinor:         a.AmountMinor,
			Currency:            a.Currency,
			BillingMode:         a.BillingMode,
			CycleUnit:           a.CycleUnit,
			CycleCount:          a.CycleCount,
			StartedAt:           a.StartedAt,
			NextRenewalAt:       a.NextRenewalAt,
			AutoRenew:           &autoRenew,
			CancelByAt:          a.CancelByAt,
			Status:              a.Status,
			DisposedAt:          a.DisposedAt,
			DisposedAmountMinor: a.DisposedAmountMinor,
			DisposedCurrency:    a.DisposedCurrency,
		}
		if a.VpsProfile != nil {
			in.VpsProfile = &VpsProfileInput{
				IPAddress:       a.VpsProfile.IPAddress,
				IPv6Address:     a.VpsProfile.IPv6Address,
				RegionCode:      a.VpsProfile.RegionCode,
				Datacenter:      a.VpsProfile.Datacenter,
				RouteTags:       a.VpsProfile.RouteTags,
				CPUCores:        a.VpsProfile.CPUCores,
				MemoryMB:        a.VpsProfile.MemoryMB,
				DiskGB:          a.VpsProfile.DiskGB,
				DiskType:        a.VpsProfile.DiskType,
				BandwidthMbps:   a.VpsProfile.BandwidthMbps,
				TrafficLimitGB:  a.VpsProfile.TrafficLimitGB,
				TrafficResetDay: a.VpsProfile.TrafficResetDay,
				PanelURL:        a.VpsProfile.PanelURL,
			}
		}
		if a.DomainProfile != nil {
			rdap := a.DomainProfile.AutoSyncRdap
			ssl := a.DomainProfile.AutoSyncSSL
			port := a.DomainProfile.SSLPort
			in.DomainProfile = &DomainProfileInput{
				DomainName:   a.DomainProfile.DomainName,
				Registrar:    a.DomainProfile.Registrar,
				Nameservers:  a.DomainProfile.Nameservers,
				AutoSyncRdap: &rdap,
				SSLHost:      a.DomainProfile.SSLHost,
				SSLPort:      &port,
				AutoSyncSSL:  &ssl,
			}
		}
		exported = append(exported, in)
	}
	return map[string]any{
		"format":          "renewa",
		"version":         1,
		"exportedAt":      time.Now().UTC().Format(time.RFC3339),
		"primaryCurrency": primaryCur,
		"assets":          exported,
	}, nil
}

func (s *AssetService) ImportBundle(ctx context.Context, userID string, req ImportRequest) (ImportResult, error) {
	dryRun := false
	if req.DryRun != nil {
		dryRun = *req.DryRun
	}
	skipDup := true
	if req.SkipDuplicates != nil {
		skipDup = *req.SkipDuplicates
	}

	var parsed []CreateAssetInput
	var errs []ImportErrorItem

	switch req.Format {
	case "renewa":
		var bundle struct {
			Assets []CreateAssetInput `json:"assets"`
		}
		if err := json.Unmarshal(req.Payload, &bundle); err != nil {
			return ImportResult{}, NewError(http.StatusBadRequest, "INVALID_IMPORT_PAYLOAD", "无法解析 Renewa 备份 JSON")
		}
		parsed = bundle.Assets
	case "wallos":
		parsed, errs = parseWallosPayload(req.Payload)
	case "renewlet":
		parsed, errs = parseRenewletPayload(req.Payload)
	default:
		return ImportResult{}, NewError(http.StatusBadRequest, "UNSUPPORTED_FORMAT", "不支持的导入格式")
	}

	if errs == nil {
		errs = []ImportErrorItem{}
	}

	existing, _, err := s.ListAssets(ctx, userID, AssetFilter{})
	if err != nil {
		return ImportResult{}, err
	}
	existingNames := map[string]bool{}
	for _, ex := range existing {
		existingNames[strings.ToLower(strings.TrimSpace(ex.Name))] = true
	}

	ready := make([]CreateAssetInput, 0, len(parsed))
	dupCount := 0
	for _, item := range parsed {
		key := strings.ToLower(strings.TrimSpace(item.Name))
		if key == "" {
			continue
		}
		if existingNames[key] {
			dupCount++
			if skipDup {
				continue
			}
		}
		ready = append(ready, item)
	}

	importedCount := 0
	if !dryRun && len(ready) > 0 {
		err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
			for _, item := range ready {
				if _, txErr := InsertAssetTx(ctx, tx, userID, item); txErr != nil {
					return txErr
				}
				importedCount++
			}
			return nil
		})
		if err != nil {
			return ImportResult{}, err
		}
	}

	return ImportResult{
		Format:         req.Format,
		TotalParsed:    len(parsed) + len(errs),
		ReadyToImport:  len(ready),
		DuplicateCount: dupCount,
		ImportedCount:  importedCount,
		Errors:         errs,
		PreviewAssets:  ready,
	}, nil
}

func parseWallosPayload(raw json.RawMessage) ([]CreateAssetInput, []ImportErrorItem) {
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		var wrapped struct {
			Subscriptions []map[string]any `json:"subscriptions"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 == nil {
			items = wrapped.Subscriptions
		}
	}

	out := make([]CreateAssetInput, 0, len(items))
	errs := []ImportErrorItem{}
	for idx, rawIt := range items {
		it := make(map[string]any, len(rawIt))
		for k, v := range rawIt {
			it[strings.ToLower(k)] = v
		}
		name, _ := it["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			errs = append(errs, ImportErrorItem{Index: idx, Message: "缺少订阅名称"})
			continue
		}
		cur := "USD"
		if c, ok := it["currency_code"].(string); ok && len(strings.TrimSpace(c)) == 3 {
			cur = strings.ToUpper(strings.TrimSpace(c))
		} else if c, ok := it["currency"].(string); ok && len(strings.TrimSpace(c)) == 3 {
			cur = strings.ToUpper(strings.TrimSpace(c))
		}
		priceStr := fmt.Sprintf("%v", it["price"])
		minor, err := MajorToMinor(priceStr, cur)
		if err != nil {
			errs = append(errs, ImportErrorItem{Index: idx, Name: name, Message: "价格格式无效"})
			continue
		}
		unit := "month"
		cycVal := it["cycle"]
		if cycVal == nil {
			cycVal = it["paymentcycle"]
		}
		switch v := cycVal.(type) {
		case float64:
			switch int(v) {
			case 1:
				unit = "day"
			case 2:
				unit = "week"
			case 4:
				unit = "year"
			}
		case string:
			l := strings.ToLower(v)
			if strings.HasPrefix(l, "day") || l == "daily" {
				unit = "day"
			} else if strings.HasPrefix(l, "week") {
				unit = "week"
			} else if strings.HasPrefix(l, "year") {
				unit = "year"
			}
		}
		freq := 1
		if f, ok := numToInt(it["frequency"]); ok && f > 0 {
			freq = f
		}
		autoRenew := true
		var nextAt *string
		if np, ok := it["next_payment"].(string); ok && len(strings.TrimSpace(np)) >= 10 {
			d := strings.TrimSpace(np)[:10]
			nextAt = &d
		} else if np, ok := it["nextpayment"].(string); ok && len(strings.TrimSpace(np)) >= 10 {
			d := strings.TrimSpace(np)[:10]
			nextAt = &d
		}
		var cat *string
		if c, ok := it["category_name"].(string); ok && strings.TrimSpace(c) != "" {
			t := strings.TrimSpace(c)
			cat = &t
		} else if c, ok := it["category"].(string); ok && strings.TrimSpace(c) != "" {
			t := strings.TrimSpace(c)
			cat = &t
		}
		out = append(out, CreateAssetInput{
			Name:          name,
			Kind:          "subscription",
			Category:      cat,
			AmountMinor:   minor,
			Currency:      cur,
			BillingMode:   "recurring",
			CycleUnit:     &unit,
			CycleCount:    &freq,
			NextRenewalAt: nextAt,
			AutoRenew:     &autoRenew,
			Status:        "active",
		})
	}
	return out, errs
}

func parseRenewletPayload(raw json.RawMessage) ([]CreateAssetInput, []ImportErrorItem) {
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		var wrapped struct {
			Items         []map[string]any `json:"items"`
			Subscriptions []map[string]any `json:"subscriptions"`
			Assets        []map[string]any `json:"assets"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 == nil {
			switch {
			case len(wrapped.Items) > 0:
				items = wrapped.Items
			case len(wrapped.Assets) > 0:
				items = wrapped.Assets
			default:
				items = wrapped.Subscriptions
			}
		}
	}

	out := make([]CreateAssetInput, 0, len(items))
	errs := []ImportErrorItem{}
	for idx, it := range items {
		name, _ := it["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			errs = append(errs, ImportErrorItem{Index: idx, Message: "缺少资产名称"})
			continue
		}
		cur := "USD"
		if c, ok := it["currency"].(string); ok && len(strings.TrimSpace(c)) == 3 {
			cur = strings.ToUpper(strings.TrimSpace(c))
		}
		rawAmt := it["amount"]
		if rawAmt == nil {
			rawAmt = it["price"]
		}
		minor := int64(0)
		if rawAmt != nil {
			m, err := MajorToMinor(fmt.Sprintf("%v", rawAmt), cur)
			if err != nil {
				errs = append(errs, ImportErrorItem{Index: idx, Name: name, Message: "金额无效"})
				continue
			}
			minor = m
		}
		kind := "subscription"
		if k, ok := it["kind"].(string); ok && k != "" {
			kind = k
		}
		unit := "month"
		if u, ok := it["cycleUnit"].(string); ok && u != "" {
			unit = u
		} else if bc, ok := it["billingCycle"].(string); ok {
			switch strings.ToLower(bc) {
			case "daily", "day":
				unit = "day"
			case "weekly", "week":
				unit = "week"
			case "quarterly", "quarter":
				unit = "quarter"
			case "yearly", "year":
				unit = "year"
			}
		}
		cnt := 1
		if c, ok := numToInt(it["cycleCount"]); ok && c > 0 {
			cnt = c
		}
		autoRenew := true
		if ar, ok := it["autoRenew"].(bool); ok {
			autoRenew = ar
		}
		var nextAt *string
		if nd, ok := it["nextRenewalAt"].(string); ok && len(strings.TrimSpace(nd)) >= 10 {
			d := strings.TrimSpace(nd)[:10]
			nextAt = &d
		} else if nd, ok := it["nextRenewalDate"].(string); ok && len(strings.TrimSpace(nd)) >= 10 {
			d := strings.TrimSpace(nd)[:10]
			nextAt = &d
		}
		var prov *string
		if p, ok := it["providerName"].(string); ok && strings.TrimSpace(p) != "" {
			t := strings.TrimSpace(p)
			prov = &t
		} else if p, ok := it["provider"].(string); ok && strings.TrimSpace(p) != "" {
			t := strings.TrimSpace(p)
			prov = &t
		}
		out = append(out, CreateAssetInput{
			Name:          name,
			Kind:          kind,
			ProviderName:  prov,
			AmountMinor:   minor,
			Currency:      cur,
			BillingMode:   "recurring",
			CycleUnit:     &unit,
			CycleCount:    &cnt,
			NextRenewalAt: nextAt,
			AutoRenew:     &autoRenew,
			Status:        "active",
		})
	}
	return out, errs
}
