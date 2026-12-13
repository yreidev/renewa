package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/model"
	"github.com/uptrace/bun"
)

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
