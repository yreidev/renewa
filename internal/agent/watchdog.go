package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/notify"
)

type WatchdogFinding struct {
	ID          string  `json:"id"`
	Severity    string  `json:"severity"` // "high" | "medium" | "low"
	Category    string  `json:"category"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	AssetID     *string `json:"assetId,omitempty"`
	AssetName   *string `json:"assetName,omitempty"`
	Suggestion  string  `json:"suggestion,omitempty"`
}

type WatchdogRunResult struct {
	Summary          string                `json:"summary"`
	Findings         []WatchdogFinding     `json:"findings"`
	CreatedProposals []model.AgentProposal `json:"createdProposals"`
}

// RunWatchdog deterministically audits idle offline VPS, trial cancel-by traps, and overdue cost-shares.
func (s *Service) RunWatchdog(ctx context.Context, userID string) (WatchdogRunResult, error) {
	items, primaryCur, err := s.assets.ListAssets(ctx, userID, ledger.AssetFilter{})
	if err != nil {
		return WatchdogRunResult{}, err
	}

	var existingPendingIDs []string
	_ = s.db.NewSelect().
		Model((*model.AgentProposalRow)(nil)).
		Column("target_asset_id").
		Where("user_id = ? AND status = 'pending' AND target_asset_id IS NOT NULL", userID).
		Scan(ctx, &existingPendingIDs)
	pendingByAsset := make(map[string]bool, len(existingPendingIDs))
	for _, id := range existingPendingIDs {
		pendingByAsset[id] = true
	}

	today := ledger.TodayInLocation(s.cfg.Location)
	findings := []WatchdogFinding{}
	created := []model.AgentProposal{}

	var monthlyTotal int64
	for _, a := range items {
		if a.Status == "active" || a.Status == "trialing" {
			monthlyTotal += a.MonthlyEquivalentMinor
		}

		// 1. Offline / Idle VPS still set to autoRenew
		if a.Kind == "vps" && a.Status == "active" && a.MonitorSummary != nil && a.MonitorSummary.CurrentState == "down" {
			aid := a.ID
			aname := a.Name
			remNote := ""
			if a.RemainingValue != nil && a.RemainingValue.IsCalculable {
				remNote = fmt.Sprintf("（当前剩余价值约 %s）", ledger.FormatMoney(a.RemainingValue.RemainingValuePrimaryMinor, primaryCur))
			}
			findings = append(findings, WatchdogFinding{
				ID:          db.GenerateID("wdf"),
				Severity:    "high",
				Category:    "离线闲置服务器",
				Title:       fmt.Sprintf("VPS「%s」当前处于离线状态", a.Name),
				Description: fmt.Sprintf("在线监控显示该服务器持续无法连接%s，且自动续费状态为 %v。", remNote, a.AutoRenew),
				AssetID:     &aid,
				AssetName:   &aname,
				Suggestion:  "如已闲置不用，建议关闭自动续费或生成转让分享卡。",
			})

			if a.AutoRenew && !pendingByAsset[a.ID] {
				payload := updateAssetProposalPayload{
					ActionType:    "update_asset",
					TargetAssetID: a.ID,
					Patch: map[string]any{
						"autoRenew": false,
						"status":    "pending_cancel",
					},
					DiffFields: []ProposalDiffField{
						{Field: "autoRenew", Label: "自动续费", Before: true, After: false},
						{Field: "status", Label: "资产状态", Before: a.Status, After: "pending_cancel"},
					},
				}
				prop, pErr := s.CreateProposal(ctx, userID, CreateProposalInput{
					Source:           "watchdog",
					ActionType:       "update_asset",
					TargetAssetID:    &aid,
					BeforeSnapshot:   map[string]any{"name": a.Name, "autoRenew": a.AutoRenew, "status": a.Status},
					ProposedPayload:  payload,
					Confidence:       0.89,
					ReasoningSummary: fmt.Sprintf("检查发现 VPS「%s」当前离线且仍开启自动续费，建议标记为待取消以免自动扣款%s", a.Name, remNote),
				})
				if pErr == nil {
					created = append(created, prop)
					pendingByAsset[a.ID] = true
				}
			}
		}

		// 2. Trial / Cancel-by trap within 7 days
		if (a.Status == "active" || a.Status == "trialing") && a.CancelByAt != nil && *a.CancelByAt != "" {
			days := ledger.DaysBetween(today, *a.CancelByAt)
			if days >= 0 && days <= 7 {
				aid := a.ID
				aname := a.Name
				findings = append(findings, WatchdogFinding{
					ID:          db.GenerateID("wdf"),
					Severity:    "high",
					Category:    "试用到期退订提醒",
					Title:       fmt.Sprintf("「%s」距离最晚退订日仅剩 %d 天", a.Name, days),
					Description: fmt.Sprintf("须在 %s 前取消才可避免自动扣费 %s。", *a.CancelByAt, ledger.FormatMoney(a.AmountMinor, a.Currency)),
					AssetID:     &aid,
					AssetName:   &aname,
					Suggestion:  "如不打算继续使用，请尽快前往服务商后台退订，并在下方确认改为待取消状态。",
				})

				if a.AutoRenew && !pendingByAsset[a.ID] {
					payload := updateAssetProposalPayload{
						ActionType:    "update_asset",
						TargetAssetID: a.ID,
						Patch: map[string]any{
							"autoRenew": false,
							"status":    "pending_cancel",
						},
						DiffFields: []ProposalDiffField{
							{Field: "autoRenew", Label: "自动续费", Before: true, After: false},
							{Field: "status", Label: "资产状态", Before: a.Status, After: "pending_cancel"},
						},
					}
					prop, pErr := s.CreateProposal(ctx, userID, CreateProposalInput{
						Source:           "watchdog",
						ActionType:       "update_asset",
						TargetAssetID:    &aid,
						BeforeSnapshot:   map[string]any{"name": a.Name, "cancelByAt": a.CancelByAt, "autoRenew": a.AutoRenew},
						ProposedPayload:  payload,
						Confidence:       0.92,
						ReasoningSummary: fmt.Sprintf("距离最晚取消日 %s 仅剩 %d 天，建议切换为待取消状态", *a.CancelByAt, days),
					})
					if pErr == nil {
						created = append(created, prop)
						pendingByAsset[a.ID] = true
					}
				}
			}
		}

		// 3. Uncollected cost-share seats
		if a.CostShareSummary != nil && a.CostShareSummary.UnpaidSharedPrimaryMinor > 0 {
			aid := a.ID
			aname := a.Name
			findings = append(findings, WatchdogFinding{
				ID:          db.GenerateID("wdf"),
				Severity:    "medium",
				Category:    "合租待收款",
				Title:       fmt.Sprintf("「%s」尚有合租分摊款待收回", a.Name),
				Description: fmt.Sprintf("待收合租款折合 %s。", ledger.FormatMoney(a.CostShareSummary.UnpaidSharedPrimaryMinor, primaryCur)),
				AssetID:     &aid,
				AssetName:   &aname,
				Suggestion:  "收款后可在详情页将对应成员标记为已收款。",
			})
		}
	}

	summary := fmt.Sprintf(
		"已检查 %d 项订阅与资产（本月预计净支出 %s）：发现 %d 项需要注意，生成 %d 条待确认建议。",
		len(items),
		ledger.FormatMoney(monthlyTotal, primaryCur),
		len(findings),
		len(created),
	)

	// Optional brief AI polish if user configured an active LLM key
	if cm, _, mErr := s.BuildChatModel(ctx, userID, false); mErr == nil && cm != nil && len(findings) > 0 {
		titles := make([]string, 0, len(findings))
		for _, f := range findings {
			titles = append(titles, f.Title)
		}
		pCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		resp, gErr := cm.Generate(pCtx, []*schema.Message{
			schema.SystemMessage("用两句简明扼要的中文总结以下订阅与 VPS 巡检发现，提醒用户前往待确认收件箱审核提案。"),
			schema.UserMessage(strings.Join(titles, "；")),
		})
		cancel()
		if gErr == nil && resp != nil && strings.TrimSpace(resp.Content) != "" {
			summary = strings.TrimSpace(resp.Content)
		}
	}

	return WatchdogRunResult{
		Summary:          summary,
		Findings:         findings,
		CreatedProposals: created,
	}, nil
}

// RunScheduledWatchdogAllUsers runs weekly patrol across all users and pushes a notification when high-severity findings exist.
func (s *Service) RunScheduledWatchdogAllUsers(ctx context.Context) {
	var userIDs []string
	if err := s.db.NewSelect().Model((*model.User)(nil)).Column("id").Scan(ctx, &userIDs); err != nil {
		return
	}
	today := ledger.TodayInLocation(s.cfg.Location)
	for _, uid := range userIDs {
		res, err := s.RunWatchdog(ctx, uid)
		if err != nil || len(res.Findings) == 0 || s.notifier == nil {
			continue
		}
		_ = s.notifier.NotifyUser(ctx, notify.NotifyPayload{
			UserID:    uid,
			EventType: "watchdog_digest",
			Title:     "Renewa 每周支出与闲置服务器检查简报",
			Body:      res.Summary,
			DedupeKey: fmt.Sprintf("watchdog:%s", today),
		})
	}
}
