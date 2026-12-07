package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/uptrace/bun"
)

type ProposalDiffField struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

type CreateProposalInput struct {
	Source           string
	ActionType       string
	TargetAssetID    *string
	BeforeSnapshot   map[string]any
	ProposedPayload  any
	Confidence       float64
	ReasoningSummary string
	RawExcerpt       *string
	AttachmentPath   *string
}

func rowToProposal(r model.AgentProposalRow) model.AgentProposal {
	var before map[string]any
	if r.BeforeSnapshotJSON != nil && strings.TrimSpace(*r.BeforeSnapshotJSON) != "" {
		_ = json.Unmarshal([]byte(*r.BeforeSnapshotJSON), &before)
	}
	rawPayload := json.RawMessage(r.ProposedPayloadJSON)
	if len(rawPayload) == 0 {
		rawPayload = json.RawMessage("{}")
	}
	return model.AgentProposal{
		ID:               r.ID,
		UserID:           r.UserID,
		Source:           r.Source,
		ActionType:       r.ActionType,
		TargetAssetID:    r.TargetAssetID,
		BeforeSnapshot:   before,
		ProposedPayload:  rawPayload,
		Confidence:       r.Confidence,
		ReasoningSummary: r.ReasoningSummary,
		RawExcerpt:       r.RawExcerpt,
		AttachmentPath:   r.AttachmentPath,
		Status:           r.Status,
		CreatedAt:        r.CreatedAt,
		ResolvedAt:       r.ResolvedAt,
	}
}

// CreateProposal records a pending Human-in-the-loop proposal without mutating formal ledger tables.
func (s *Service) CreateProposal(ctx context.Context, userID string, in CreateProposalInput) (model.AgentProposal, error) {
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "web_cmdk"
	}
	actionType := strings.TrimSpace(in.ActionType)
	switch actionType {
	case "create_asset", "update_asset", "renew_asset", "archive_asset", "batch_update_rules":
	default:
		return model.AgentProposal{}, ledger.NewError(http.StatusBadRequest, "INVALID_PROPOSAL_ACTION", "不支持的提案动作类型")
	}

	var payloadBytes []byte
	switch v := in.ProposedPayload.(type) {
	case json.RawMessage:
		payloadBytes = v
	case []byte:
		payloadBytes = v
	case string:
		payloadBytes = []byte(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return model.AgentProposal{}, err
		}
		payloadBytes = b
	}

	var beforePtr *string
	if in.BeforeSnapshot != nil {
		if b, err := json.Marshal(in.BeforeSnapshot); err == nil {
			str := string(b)
			beforePtr = &str
		}
	}

	conf := in.Confidence
	if conf <= 0 {
		conf = 0.85
	}
	if conf > 1 {
		conf = 1
	}
	summary := strings.TrimSpace(in.ReasoningSummary)
	if summary == "" {
		summary = "AI 解析生成的待确认账本变更提案"
	}

	var excerptPtr *string
	if in.RawExcerpt != nil && strings.TrimSpace(*in.RawExcerpt) != "" {
		ex := strings.TrimSpace(*in.RawExcerpt)
		if len(ex) > 8000 {
			ex = ex[:8000]
		}
		excerptPtr = &ex
	}

	now := time.Now().UTC().Format(time.RFC3339)
	row := model.AgentProposalRow{
		ID:                  db.GenerateID("prp"),
		UserID:              userID,
		Source:              source,
		ActionType:          actionType,
		TargetAssetID:       in.TargetAssetID,
		BeforeSnapshotJSON:  beforePtr,
		ProposedPayloadJSON: string(payloadBytes),
		Confidence:          conf,
		ReasoningSummary:    summary,
		RawExcerpt:          excerptPtr,
		AttachmentPath:      in.AttachmentPath,
		Status:              "pending",
		CreatedAt:           now,
	}

	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return model.AgentProposal{}, err
	}
	return rowToProposal(row), nil
}

// ListProposals lists user proposals filtered by status ("pending" or "all") and returns the total pending count.
func (s *Service) ListProposals(ctx context.Context, userID, status string) ([]model.AgentProposal, int, error) {
	q := s.db.NewSelect().Model((*model.AgentProposalRow)(nil)).Where("user_id = ?", userID)
	if status != "" && status != "all" {
		q = q.Where("status = ?", status)
	}
	var rows []model.AgentProposalRow
	if err := q.Order("created_at DESC").Limit(int64(200)).Scan(ctx, &rows); err != nil {
		return nil, 0, err
	}

	pendingCount, err := s.db.NewSelect().
		Model((*model.AgentProposalRow)(nil)).
		Where("user_id = ? AND status = 'pending'", userID).
		Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	items := make([]model.AgentProposal, len(rows))
	for i, r := range rows {
		items[i] = rowToProposal(r)
	}
	return items, int(pendingCount), nil
}

// GetProposal fetches a single proposal scoped to userID.
func (s *Service) GetProposal(ctx context.Context, userID, proposalID string) (model.AgentProposal, error) {
	var row model.AgentProposalRow
	err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", proposalID, userID).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AgentProposal{}, ledger.NewError(http.StatusNotFound, "PROPOSAL_NOT_FOUND", "待确认提案不存在")
		}
		return model.AgentProposal{}, err
	}
	return rowToProposal(row), nil
}

type createAssetProposalPayload struct {
	ActionType     string                  `json:"actionType"`
	Asset          ledger.CreateAssetInput `json:"asset"`
	IconCandidates []model.IconCandidate   `json:"iconCandidates,omitempty"`
}

type updateAssetProposalPayload struct {
	ActionType     string                `json:"actionType"`
	TargetAssetID  string                `json:"targetAssetId"`
	Patch          map[string]any        `json:"patch"`
	DiffFields     []ProposalDiffField   `json:"diffFields,omitempty"`
	IconCandidates []model.IconCandidate `json:"iconCandidates,omitempty"`
}

type renewAssetProposalPayload struct {
	ActionType    string              `json:"actionType"`
	TargetAssetID string              `json:"targetAssetId"`
	Renewal       ledger.RenewInput   `json:"renewal"`
	DiffFields    []ProposalDiffField `json:"diffFields,omitempty"`
}

type archiveAssetProposalPayload struct {
	ActionType    string               `json:"actionType"`
	TargetAssetID string               `json:"targetAssetId"`
	ArchiveStatus string               `json:"archiveStatus"`
	Disposal      *ledger.DisposeInput `json:"disposal,omitempty"`
	DiffFields    []ProposalDiffField  `json:"diffFields,omitempty"`
}

type batchUpdateRulesProposalPayload struct {
	ActionType string              `json:"actionType"`
	AssetIDs   []string            `json:"assetIds"`
	RulePatch  map[string]any      `json:"rulePatch"`
	DiffFields []ProposalDiffField `json:"diffFields,omitempty"`
}

// ApproveProposal persists any selected icon locally and atomically applies the proposal inside a single SQLite transaction.
func (s *Service) ApproveProposal(
	ctx context.Context,
	userID, proposalID string,
	overridePayload json.RawMessage,
) (model.AgentProposal, any, error) {
	var row model.AgentProposalRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", proposalID, userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AgentProposal{}, nil, ledger.NewError(http.StatusNotFound, "PROPOSAL_NOT_FOUND", "待确认提案不存在")
		}
		return model.AgentProposal{}, nil, err
	}
	if row.Status != "pending" {
		return model.AgentProposal{}, nil, ledger.NewError(http.StatusConflict, "PROPOSAL_ALREADY_RESOLVED", "该提案已处理，请勿重复确认")
	}

	effectiveJSON := []byte(row.ProposedPayloadJSON)
	if len(bytesTrimSpace(overridePayload)) > 0 && string(bytesTrimSpace(overridePayload)) != "null" {
		effectiveJSON = overridePayload
	}

	var envelope struct {
		ActionType string `json:"actionType"`
	}
	if err := json.Unmarshal(effectiveJSON, &envelope); err != nil {
		return model.AgentProposal{}, nil, ledger.NewError(http.StatusBadRequest, "INVALID_PROPOSAL_PAYLOAD", "提案内容 JSON 格式无效")
	}
	actionType := strings.TrimSpace(envelope.ActionType)
	if actionType == "" {
		actionType = row.ActionType
	}

	// Localize selected brand/iconify/favicon icon to DATA_DIR/uploads/icons/ prior to entering SQLite write transaction.
	effectiveJSON = s.localizeProposalIconIfNeeded(ctx, actionType, effectiveJSON)

	var appliedAssetID string
	var appliedSummary map[string]any

	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		now := time.Now().UTC().Format(time.RFC3339)
		res, uErr := tx.NewUpdate().
			Model((*model.AgentProposalRow)(nil)).
			Set("status = ?", "approved").
			Set("action_type = ?", actionType).
			Set("proposed_payload_json = ?", string(effectiveJSON)).
			Set("resolved_at = ?", now).
			Where("id = ? AND user_id = ? AND status = 'pending'", proposalID, userID).
			Exec(ctx)
		if uErr != nil {
			return uErr
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			return ledger.NewError(http.StatusConflict, "PROPOSAL_ALREADY_RESOLVED", "该提案已被并发处理")
		}

		switch actionType {
		case "create_asset":
			var p createAssetProposalPayload
			if err := json.Unmarshal(effectiveJSON, &p); err != nil {
				return ledger.NewError(http.StatusBadRequest, "INVALID_CREATE_PAYLOAD", "创建资产提案参数无效")
			}
			id, err := ledger.InsertAssetTx(ctx, tx, userID, p.Asset)
			if err != nil {
				return err
			}
			appliedAssetID = id
			_, _ = tx.NewUpdate().
				Model((*model.AgentProposalRow)(nil)).
				Set("target_asset_id = ?", id).
				Where("id = ? AND user_id = ?", proposalID, userID).
				Exec(ctx)

		case "update_asset":
			var p updateAssetProposalPayload
			if err := json.Unmarshal(effectiveJSON, &p); err != nil {
				return ledger.NewError(http.StatusBadRequest, "INVALID_UPDATE_PAYLOAD", "更新资产提案参数无效")
			}
			targetID := strings.TrimSpace(p.TargetAssetID)
			if targetID == "" && row.TargetAssetID != nil {
				targetID = *row.TargetAssetID
			}
			if targetID == "" {
				return ledger.NewError(http.StatusBadRequest, "TARGET_ASSET_REQUIRED", "缺少目标资产 ID")
			}
			if err := ledger.UpdateAssetTx(ctx, tx, userID, targetID, p.Patch); err != nil {
				return err
			}
			appliedAssetID = targetID

		case "renew_asset":
			var p renewAssetProposalPayload
			if err := json.Unmarshal(effectiveJSON, &p); err != nil {
				return ledger.NewError(http.StatusBadRequest, "INVALID_RENEW_PAYLOAD", "续费资产提案参数无效")
			}
			targetID := strings.TrimSpace(p.TargetAssetID)
			if targetID == "" && row.TargetAssetID != nil {
				targetID = *row.TargetAssetID
			}
			if targetID == "" {
				return ledger.NewError(http.StatusBadRequest, "TARGET_ASSET_REQUIRED", "缺少目标资产 ID")
			}
			if _, err := ledger.RenewAssetTx(ctx, tx, userID, targetID, p.Renewal, s.cfg.Location); err != nil {
				return err
			}
			appliedAssetID = targetID

		case "archive_asset":
			var p archiveAssetProposalPayload
			if err := json.Unmarshal(effectiveJSON, &p); err != nil {
				return ledger.NewError(http.StatusBadRequest, "INVALID_ARCHIVE_PAYLOAD", "归档资产提案参数无效")
			}
			targetID := strings.TrimSpace(p.TargetAssetID)
			if targetID == "" && row.TargetAssetID != nil {
				targetID = *row.TargetAssetID
			}
			if targetID == "" {
				return ledger.NewError(http.StatusBadRequest, "TARGET_ASSET_REQUIRED", "缺少目标资产 ID")
			}
			st := strings.TrimSpace(p.ArchiveStatus)
			if st == "" {
				st = "archived_sold"
			}
			patch := map[string]any{
				"status":    st,
				"autoRenew": false,
			}
			if p.Disposal != nil {
				if p.Disposal.DisposedAt != "" {
					patch["disposedAt"] = p.Disposal.DisposedAt
				}
				patch["disposedAmountMinor"] = p.Disposal.DisposedAmountMinor
				if p.Disposal.DisposedCurrency != "" {
					patch["disposedCurrency"] = p.Disposal.DisposedCurrency
				}
				if p.Disposal.Notes != nil && strings.TrimSpace(*p.Disposal.Notes) != "" {
					patch["notes"] = strings.TrimSpace(*p.Disposal.Notes)
				}
			}
			if err := ledger.UpdateAssetTx(ctx, tx, userID, targetID, patch); err != nil {
				return err
			}
			appliedAssetID = targetID

		case "batch_update_rules":
			var p batchUpdateRulesProposalPayload
			if err := json.Unmarshal(effectiveJSON, &p); err != nil || len(p.AssetIDs) == 0 {
				return ledger.NewError(http.StatusBadRequest, "INVALID_BATCH_RULES_PAYLOAD", "批量通知规则参数无效")
			}
			if err := applyBatchRulesTx(ctx, tx, userID, p.AssetIDs, p.RulePatch, now); err != nil {
				return err
			}
			appliedSummary = map[string]any{"updatedAssets": len(p.AssetIDs)}

		default:
			return ledger.NewError(http.StatusBadRequest, "INVALID_PROPOSAL_ACTION", "不支持的提案动作类型")
		}
		return nil
	})
	if err != nil {
		return model.AgentProposal{}, nil, err
	}

	updatedProposal, err := s.GetProposal(ctx, userID, proposalID)
	if err != nil {
		return model.AgentProposal{}, nil, err
	}

	var appliedResult any = appliedSummary
	if appliedAssetID != "" && s.assets != nil {
		if asset, aErr := s.assets.GetAsset(ctx, userID, appliedAssetID); aErr == nil {
			appliedResult = asset
		}
	}
	return updatedProposal, appliedResult, nil
}

// RejectProposal marks a pending proposal as rejected without touching any ledger records.
func (s *Service) RejectProposal(ctx context.Context, userID, proposalID string) (model.AgentProposal, error) {
	var row model.AgentProposalRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", proposalID, userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.AgentProposal{}, ledger.NewError(http.StatusNotFound, "PROPOSAL_NOT_FOUND", "待确认提案不存在")
		}
		return model.AgentProposal{}, err
	}
	if row.Status != "pending" {
		return model.AgentProposal{}, ledger.NewError(http.StatusConflict, "PROPOSAL_ALREADY_RESOLVED", "该提案已处理")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	row.Status = "rejected"
	row.ResolvedAt = &now
	if _, err := s.db.NewUpdate().Model(&row).Column("status", "resolved_at").WherePK().Exec(ctx); err != nil {
		return model.AgentProposal{}, err
	}
	return rowToProposal(row), nil
}

func (s *Service) localizeProposalIconIfNeeded(ctx context.Context, actionType string, rawPayload []byte) []byte {
	if s.icons == nil {
		return rawPayload
	}
	var obj map[string]any
	if err := json.Unmarshal(rawPayload, &obj); err != nil {
		return rawPayload
	}

	switch actionType {
	case "create_asset":
		if assetMap, ok := obj["asset"].(map[string]any); ok {
			if iconURL, ok := assetMap["iconUrl"].(string); ok && strings.TrimSpace(iconURL) != "" {
				if localURL, _, err := s.icons.Localize(ctx, iconURL); err == nil && localURL != "" {
					assetMap["iconUrl"] = localURL
					if b, mErr := json.Marshal(obj); mErr == nil {
						return b
					}
				}
			}
		}
	case "update_asset":
		if patchMap, ok := obj["patch"].(map[string]any); ok {
			if iconURL, ok := patchMap["iconUrl"].(string); ok && strings.TrimSpace(iconURL) != "" {
				if localURL, _, err := s.icons.Localize(ctx, iconURL); err == nil && localURL != "" {
					patchMap["iconUrl"] = localURL
					if b, mErr := json.Marshal(obj); mErr == nil {
						return b
					}
				}
			}
		}
	}
	return rawPayload
}

func applyBatchRulesTx(ctx context.Context, tx bun.IDB, userID string, assetIDs []string, rulePatch map[string]any, now string) error {
	var validIDs []string
	if err := tx.NewSelect().
		Model((*model.AssetRow)(nil)).
		Column("id").
		Where("user_id = ? AND id IN (?)", userID, bun.In(assetIDs)).
		Scan(ctx, &validIDs); err != nil {
		return err
	}
	if len(validIDs) == 0 {
		return ledger.NewError(http.StatusNotFound, "ASSET_NOT_FOUND", "未找到归属当前用户的目标资产")
	}

	for _, aid := range validIDs {
		assetIDCopy := aid
		var rule model.NotificationRuleRow
		err := tx.NewSelect().Model(&rule).Where("user_id = ? AND asset_id = ?", userID, assetIDCopy).Scan(ctx)
		isNew := errors.Is(err, sql.ErrNoRows)
		if isNew {
			rule = model.NotificationRuleRow{
				ID:                      db.GenerateID("nrl"),
				UserID:                  userID,
				AssetID:                 &assetIDCopy,
				Name:                    "专属资产提醒策略",
				RenewalDaysBeforeJSON:   "[7,3,1,0]",
				CancelByDaysBeforeJSON:  "[3,2,1,0]",
				MonitorFailureThreshold: 3,
				NotifyOnMonitorRecover:  true,
				ChannelIDsJSON:          "[]",
				Enabled:                 true,
				CreatedAt:               now,
			}
		}
		if v, ok := rulePatch["name"].(string); ok && strings.TrimSpace(v) != "" {
			rule.Name = strings.TrimSpace(v)
		}
		if v, exists := rulePatch["renewalDaysBefore"]; exists {
			if b, mErr := json.Marshal(v); mErr == nil {
				rule.RenewalDaysBeforeJSON = string(b)
			}
		}
		if v, exists := rulePatch["cancelByDaysBefore"]; exists {
			if b, mErr := json.Marshal(v); mErr == nil {
				rule.CancelByDaysBeforeJSON = string(b)
			}
		}
		if v, exists := rulePatch["channelIds"]; exists {
			if b, mErr := json.Marshal(v); mErr == nil {
				rule.ChannelIDsJSON = string(b)
			}
		}
		if v, ok := rulePatch["enabled"].(bool); ok {
			rule.Enabled = v
		}
		if v, ok := rulePatch["notifyOnMonitorRecover"].(bool); ok {
			rule.NotifyOnMonitorRecover = v
		}
		rule.UpdatedAt = now
		if isNew {
			_, err = tx.NewInsert().Model(&rule).Exec(ctx)
		} else {
			_, err = tx.NewUpdate().Model(&rule).WherePK().Exec(ctx)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func bytesTrimSpace(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}
