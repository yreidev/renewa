package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
)

func (s *Service) buildAndSaveProposalFromExtracted(
	ctx context.Context,
	userID, source string,
	item extractedItem,
	existing []model.AssetEnriched,
	rawExcerpt string,
	attachmentPath *string,
) (model.AgentProposal, error) {
	cur := strings.ToUpper(strings.TrimSpace(item.Currency))
	if len(cur) != 3 {
		cur = "USD"
	}
	var amountMinor int64
	if item.AmountMinor != nil && *item.AmountMinor >= 0 {
		amountMinor = *item.AmountMinor
	} else if item.AmountMajor != nil && strings.TrimSpace(*item.AmountMajor) != "" {
		if m, err := ledger.MajorToMinor(*item.AmountMajor, cur); err == nil && m >= 0 {
			amountMinor = m
		}
	}

	kind := strings.TrimSpace(item.Kind)
	switch kind {
	case "subscription", "vps", "domain", "ssl", "software_license":
	default:
		kind = "subscription"
	}

	mode := strings.TrimSpace(item.BillingMode)
	switch mode {
	case "recurring", "one_time", "trial":
	default:
		mode = "recurring"
	}

	providerStr := ""
	if item.ProviderName != nil {
		providerStr = strings.TrimSpace(*item.ProviderName)
	}
	renewalURL := ""
	if item.RenewalURL != nil {
		renewalURL = strings.TrimSpace(*item.RenewalURL)
	}

	var candidates []model.IconCandidate
	if s.icons != nil {
		candidates = s.icons.Recommend(
			ctx,
			item.Name,
			providerStr,
			item.IconKeywords,
			renewalURL,
			6,
			!s.cfg.DemoMode,
			!s.cfg.DemoMode && renewalURL != "",
		)
	}

	var defaultIconURL, defaultBrandColor *string
	if len(candidates) > 0 {
		u := candidates[0].IconURL
		defaultIconURL = &u
		if candidates[0].BrandColor != nil && !candidates[0].Monochrome {
			c := *candidates[0].BrandColor
			defaultBrandColor = &c
		}
	}

	matched := findMatchingExistingAsset(item, existing)
	rawSnippet := rawExcerpt

	if matched != nil && (item.SuggestedAction == "renew_asset" || item.SuggestedAction == "update_asset") {
		beforeSnap := map[string]any{
			"id":            matched.ID,
			"name":          matched.Name,
			"amountMinor":   matched.AmountMinor,
			"currency":      matched.Currency,
			"nextRenewalAt": matched.NextRenewalAt,
			"status":        matched.Status,
		}
		targetID := matched.ID

		if item.SuggestedAction == "renew_asset" {
			var nextDate string
			if item.NextRenewalAt != nil && strings.TrimSpace(*item.NextRenewalAt) != "" && (matched.NextRenewalAt == nil || *item.NextRenewalAt > *matched.NextRenewalAt) {
				nextDate = strings.TrimSpace(*item.NextRenewalAt)
			} else {
				base := ledger.TodayInLocation(s.cfg.Location)
				if matched.NextRenewalAt != nil && *matched.NextRenewalAt != "" {
					base = *matched.NextRenewalAt
				}
				unit := "month"
				if matched.CycleUnit != nil && *matched.CycleUnit != "" {
					unit = *matched.CycleUnit
				}
				cnt := 1
				if matched.CycleCount != nil && *matched.CycleCount > 0 {
					cnt = *matched.CycleCount
				}
				nextDate = ledger.AdvanceRenewalDate(base, unit, cnt, 1, 0)
			}

			diffs := []ProposalDiffField{
				{Field: "nextRenewalAt", Label: "下次续费日", Before: matched.NextRenewalAt, After: nextDate},
			}
			renewIn := ledger.RenewInput{
				Cycles:        1,
				NextRenewalAt: &nextDate,
			}
			if amountMinor > 0 && amountMinor != matched.AmountMinor {
				renewIn.AmountMinor = &amountMinor
				renewIn.Currency = &cur
				diffs = append(diffs, ProposalDiffField{
					Field:  "amountMinor",
					Label:  "续费金额",
					Before: ledger.FormatMoney(matched.AmountMinor, matched.Currency),
					After:  ledger.FormatMoney(amountMinor, cur),
				})
			}

			payload := renewAssetProposalPayload{
				ActionType:    "renew_asset",
				TargetAssetID: targetID,
				Renewal:       renewIn,
				DiffFields:    diffs,
			}
			return s.CreateProposal(ctx, userID, CreateProposalInput{
				Source:           source,
				ActionType:       "renew_asset",
				TargetAssetID:    &targetID,
				BeforeSnapshot:   beforeSnap,
				ProposedPayload:  payload,
				Confidence:       item.Confidence,
				ReasoningSummary: firstNonEmpty(item.ReasoningSummary, fmt.Sprintf("匹配到已有资产「%s」，生成续费周期推进提案", matched.Name)),
				RawExcerpt:       &rawSnippet,
				AttachmentPath:   attachmentPath,
			})
		}

		// update_asset
		patch := map[string]any{}
		diffs := []ProposalDiffField{}
		if amountMinor > 0 && (amountMinor != matched.AmountMinor || cur != matched.Currency) {
			patch["amountMinor"] = amountMinor
			patch["currency"] = cur
			diffs = append(diffs, ProposalDiffField{
				Field:  "amountMinor",
				Label:  "账单金额",
				Before: ledger.FormatMoney(matched.AmountMinor, matched.Currency),
				After:  ledger.FormatMoney(amountMinor, cur),
			})
		}
		if item.NextRenewalAt != nil && strings.TrimSpace(*item.NextRenewalAt) != "" && (matched.NextRenewalAt == nil || *matched.NextRenewalAt != *item.NextRenewalAt) {
			patch["nextRenewalAt"] = strings.TrimSpace(*item.NextRenewalAt)
			diffs = append(diffs, ProposalDiffField{
				Field:  "nextRenewalAt",
				Label:  "下次续费日",
				Before: matched.NextRenewalAt,
				After:  strings.TrimSpace(*item.NextRenewalAt),
			})
		}
		if matched.IconURL == nil && defaultIconURL != nil {
			patch["iconUrl"] = *defaultIconURL
		}
		if len(patch) == 0 {
			patch["notes"] = fmt.Sprintf("AI 账单核对更新 (%s)", ledger.TodayInLocation(s.cfg.Location))
		}
		payload := updateAssetProposalPayload{
			ActionType:     "update_asset",
			TargetAssetID:  targetID,
			Patch:          patch,
			DiffFields:     diffs,
			IconCandidates: candidates,
		}
		return s.CreateProposal(ctx, userID, CreateProposalInput{
			Source:           source,
			ActionType:       "update_asset",
			TargetAssetID:    &targetID,
			BeforeSnapshot:   beforeSnap,
			ProposedPayload:  payload,
			Confidence:       item.Confidence,
			ReasoningSummary: firstNonEmpty(item.ReasoningSummary, fmt.Sprintf("匹配到已有资产「%s」，生成属性变更提案", matched.Name)),
			RawExcerpt:       &rawSnippet,
			AttachmentPath:   attachmentPath,
		})
	}

	// Default: create_asset proposal
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	createAsset := ledger.CreateAssetInput{
		Name:          strings.TrimSpace(item.Name),
		Kind:          kind,
		ProviderName:  item.ProviderName,
		Category:      item.Category,
		Tags:          tags,
		IconURL:       defaultIconURL,
		BrandColor:    defaultBrandColor,
		RenewalURL:    item.RenewalURL,
		Notes:         item.Notes,
		AmountMinor:   amountMinor,
		Currency:      cur,
		BillingMode:   mode,
		CycleUnit:     item.CycleUnit,
		CycleCount:    item.CycleCount,
		StartedAt:     item.StartedAt,
		NextRenewalAt: item.NextRenewalAt,
		AutoRenew:     item.AutoRenew,
		CancelByAt:    item.CancelByAt,
	}
	if createAsset.Name == "" {
		createAsset.Name = "未命名订阅资产"
	}

	if kind == "vps" && item.VPS != nil {
		createAsset.VpsProfile = &ledger.VpsProfileInput{
			IPAddress:       item.VPS.IPAddress,
			IPv6Address:     item.VPS.IPv6Address,
			RegionCode:      item.VPS.RegionCode,
			Datacenter:      item.VPS.Datacenter,
			RouteTags:       item.VPS.RouteTags,
			CPUCores:        item.VPS.CPUCores,
			MemoryMB:        item.VPS.MemoryMB,
			DiskGB:          item.VPS.DiskGB,
			DiskType:        item.VPS.DiskType,
			BandwidthMbps:   item.VPS.BandwidthMbps,
			TrafficLimitGB:  item.VPS.TrafficLimitGB,
			TrafficResetDay: item.VPS.TrafficResetDay,
			PanelURL:        item.VPS.PanelURL,
		}
	}
	if (kind == "domain" || kind == "ssl") && item.Domain != nil && item.Domain.DomainName != nil && strings.TrimSpace(*item.Domain.DomainName) != "" {
		createAsset.DomainProfile = &ledger.DomainProfileInput{
			DomainName: strings.ToLower(strings.TrimSpace(*item.Domain.DomainName)),
			Registrar:  item.Domain.Registrar,
		}
	}

	payload := createAssetProposalPayload{
		ActionType:     "create_asset",
		Asset:          createAsset,
		IconCandidates: candidates,
	}
	return s.CreateProposal(ctx, userID, CreateProposalInput{
		Source:           source,
		ActionType:       "create_asset",
		ProposedPayload:  payload,
		Confidence:       item.Confidence,
		ReasoningSummary: firstNonEmpty(item.ReasoningSummary, fmt.Sprintf("识别新资产「%s」，确认后入库并自动保存所选图标到本地", createAsset.Name)),
		RawExcerpt:       &rawSnippet,
		AttachmentPath:   attachmentPath,
	})
}
