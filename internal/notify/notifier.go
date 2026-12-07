package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr"
	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/uptrace/bun"
)

type Service struct {
	db     *bun.DB
	key    []byte
	cfg    config.Config
	guard  *netguard.Guard
	assets *ledger.AssetService
}

func NewService(bundb *bun.DB, encKey []byte, cfg config.Config, guard *netguard.Guard, assets *ledger.AssetService) *Service {
	return &Service{
		db:     bundb,
		key:    encKey,
		cfg:    cfg,
		guard:  guard,
		assets: assets,
	}
}

func (s *Service) rowToChannel(r model.NotificationChannelRow) model.NotificationChannel {
	rawMap := map[string]any{}
	_ = db.DecryptJSON(s.key, r.EncryptedConfig, r.UserID, &rawMap)
	return model.NotificationChannel{
		ID:           r.ID,
		UserID:       r.UserID,
		Type:         r.Type,
		Name:         r.Name,
		MaskedConfig: db.RedactMap(rawMap),
		Enabled:      r.Enabled,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

func (s *Service) ListChannels(ctx context.Context, userID string) ([]model.NotificationChannel, error) {
	var rows []model.NotificationChannelRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("created_at DESC").Scan(ctx); err != nil {
		return nil, err
	}
	out := make([]model.NotificationChannel, len(rows))
	for i, r := range rows {
		out[i] = s.rowToChannel(r)
	}
	return out, nil
}

type CreateChannelInput struct {
	Name    string         `json:"name"`
	Config  map[string]any `json:"config"`
	Enabled *bool          `json:"enabled,omitempty"`
}

func (s *Service) CreateChannel(ctx context.Context, userID string, in CreateChannelInput) (model.NotificationChannel, error) {
	name := strings.TrimSpace(in.Name)
	chType, _ := in.Config["type"].(string)
	if name == "" || chType == "" {
		return model.NotificationChannel{}, ledger.NewError(http.StatusBadRequest, "INVALID_CHANNEL", "请填写通知渠道名称与类型")
	}
	if err := s.validateOutboundChannelConfig(ctx, in.Config); err != nil {
		return model.NotificationChannel{}, err
	}
	enc, err := db.EncryptJSON(s.key, in.Config, userID)
	if err != nil {
		return model.NotificationChannel{}, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := time.Now().UTC().Format(time.RFC3339)
	row := model.NotificationChannelRow{
		ID:              db.GenerateID("nch"),
		UserID:          userID,
		Type:            chType,
		Name:            name,
		EncryptedConfig: enc,
		Enabled:         enabled,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	_, err = s.db.NewInsert().Model(&row).Exec(ctx)
	return s.rowToChannel(row), err
}

func (s *Service) UpdateChannel(ctx context.Context, userID, channelID string, patch map[string]any) (model.NotificationChannel, error) {
	var row model.NotificationChannelRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", channelID, userID).Scan(ctx); err != nil {
		return model.NotificationChannel{}, ledger.NewError(http.StatusNotFound, "CHANNEL_NOT_FOUND", "通知渠道不存在")
	}
	if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
		row.Name = strings.TrimSpace(v)
	}
	if v, ok := patch["enabled"].(bool); ok {
		row.Enabled = v
	}
	if cfgMap, ok := patch["config"].(map[string]any); ok {
		if err := s.validateOutboundChannelConfig(ctx, cfgMap); err != nil {
			return model.NotificationChannel{}, err
		}
		if t, ok := cfgMap["type"].(string); ok && t != "" {
			row.Type = t
		}
		enc, err := db.EncryptJSON(s.key, cfgMap, userID)
		if err != nil {
			return model.NotificationChannel{}, err
		}
		row.EncryptedConfig = enc
	}
	row.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.NewUpdate().Model(&row).WherePK().Exec(ctx)
	return s.rowToChannel(row), err
}

func (s *Service) DeleteChannel(ctx context.Context, userID, channelID string) error {
	res, err := s.db.NewDelete().Model((*model.NotificationChannelRow)(nil)).Where("id = ? AND user_id = ?", channelID, userID).Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ledger.NewError(http.StatusNotFound, "CHANNEL_NOT_FOUND", "通知渠道不存在")
	}
	return nil
}

func (s *Service) validateOutboundChannelConfig(ctx context.Context, cfg map[string]any) error {
	for _, key := range []string{"webhookUrl", "url", "serverUrl", "host"} {
		if raw, ok := cfg[key].(string); ok && strings.TrimSpace(raw) != "" {
			if err := s.guard.ValidateTarget(ctx, raw); err != nil {
				return ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
			}
		}
	}
	return nil
}

func (s *Service) TestChannel(ctx context.Context, userID, channelID string) (map[string]any, error) {
	var row model.NotificationChannelRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", channelID, userID).Scan(ctx); err != nil {
		return nil, ledger.NewError(http.StatusNotFound, "CHANNEL_NOT_FOUND", "通知渠道不存在")
	}
	title := "Renewa 通知通道连通性测试"
	body := fmt.Sprintf("这是一条来自 Renewa 的测试通知（渠道：%s，时间：%s）。", row.Name, time.Now().In(s.cfg.Location).Format("2006-01-02 15:04:05"))
	summary, sendErr := s.deliverToChannelRow(ctx, row, title, body)
	status := "sent"
	if sendErr != nil {
		status = "failed"
		summary = sendErr.Error()
	}
	logRow := model.NotificationLog{
		ID:              db.GenerateID("nlog"),
		UserID:          userID,
		ChannelID:       &row.ID,
		EventType:       "test",
		DedupeKey:       fmt.Sprintf("test:%s:%d", row.ID, time.Now().UnixNano()),
		Status:          status,
		ResponseSummary: &summary,
		SentAt:          time.Now().UTC().Format(time.RFC3339),
	}
	_, _ = s.db.NewInsert().Model(&logRow).Exec(ctx)
	if sendErr != nil {
		return nil, ledger.NewError(http.StatusBadGateway, "NOTIFICATION_SEND_FAILED", summary)
	}
	return map[string]any{
		"ok":              true,
		"message":         summary,
		"responseSummary": summary,
	}, nil
}

// --- Notification Rules & Logs ----------------------------------------------

func rowToRule(r model.NotificationRuleRow) model.NotificationRule {
	renDays := []int{7, 3, 1, 0}
	canDays := []int{3, 2, 1, 0}
	chIDs := []string{}
	_ = json.Unmarshal([]byte(r.RenewalDaysBeforeJSON), &renDays)
	_ = json.Unmarshal([]byte(r.CancelByDaysBeforeJSON), &canDays)
	_ = json.Unmarshal([]byte(r.ChannelIDsJSON), &chIDs)
	return model.NotificationRule{
		ID:                      r.ID,
		UserID:                  r.UserID,
		AssetID:                 r.AssetID,
		Name:                    r.Name,
		RenewalDaysBefore:       renDays,
		CancelByDaysBefore:      canDays,
		MonitorFailureThreshold: r.MonitorFailureThreshold,
		NotifyOnMonitorRecover:  r.NotifyOnMonitorRecover,
		AllowedWindowStart:      r.AllowedWindowStart,
		AllowedWindowEnd:        r.AllowedWindowEnd,
		ChannelIDs:              chIDs,
		Enabled:                 r.Enabled,
		CreatedAt:               r.CreatedAt,
		UpdatedAt:               r.UpdatedAt,
	}
}

func (s *Service) EnsureDefaultRule(ctx context.Context, userID string) (model.NotificationRule, error) {
	var row model.NotificationRuleRow
	err := s.db.NewSelect().Model(&row).Where("user_id = ? AND asset_id IS NULL", userID).Limit(1).Scan(ctx)
	if err == nil {
		return rowToRule(row), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return model.NotificationRule{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	start, end := "08:00", "22:00"
	row = model.NotificationRuleRow{
		ID:                      db.GenerateID("nrul"),
		UserID:                  userID,
		AssetID:                 nil,
		Name:                    "全局默认提醒策略",
		RenewalDaysBeforeJSON:   "[7,3,1,0]",
		CancelByDaysBeforeJSON:  "[3,2,1,0]",
		MonitorFailureThreshold: 3,
		NotifyOnMonitorRecover:  true,
		AllowedWindowStart:      &start,
		AllowedWindowEnd:        &end,
		ChannelIDsJSON:          "[]",
		Enabled:                 true,
		CreatedAt:               now,
		UpdatedAt:               now,
	}
	_, err = s.db.NewInsert().Model(&row).Exec(ctx)
	return rowToRule(row), err
}

func (s *Service) ListRules(ctx context.Context, userID string) ([]model.NotificationRule, error) {
	_, _ = s.EnsureDefaultRule(ctx, userID)
	var rows []model.NotificationRuleRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).OrderExpr("CASE WHEN asset_id IS NULL THEN 0 ELSE 1 END ASC, created_at ASC").Scan(ctx); err != nil {
		return nil, err
	}
	out := make([]model.NotificationRule, len(rows))
	for i, r := range rows {
		out[i] = rowToRule(r)
	}
	return out, nil
}

func (s *Service) UpsertGlobalRule(ctx context.Context, userID string, patch map[string]any) (model.NotificationRule, error) {
	_, _ = s.EnsureDefaultRule(ctx, userID)
	var row model.NotificationRuleRow
	if err := s.db.NewSelect().Model(&row).Where("user_id = ? AND asset_id IS NULL", userID).Limit(1).Scan(ctx); err != nil {
		return model.NotificationRule{}, err
	}
	applyRulePatch(&row, patch)
	row.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.NewUpdate().Model(&row).WherePK().Exec(ctx)
	return rowToRule(row), err
}

func applyRulePatch(row *model.NotificationRuleRow, patch map[string]any) {
	if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
		row.Name = strings.TrimSpace(v)
	}
	if v, exists := patch["renewalDaysBefore"]; exists && v != nil {
		b, _ := json.Marshal(v)
		row.RenewalDaysBeforeJSON = string(b)
	}
	if v, exists := patch["cancelByDaysBefore"]; exists && v != nil {
		b, _ := json.Marshal(v)
		row.CancelByDaysBeforeJSON = string(b)
	}
	if v, ok := patch["monitorFailureThreshold"].(float64); ok && v >= 1 {
		row.MonitorFailureThreshold = int(v)
	}
	if v, ok := patch["notifyOnMonitorRecover"].(bool); ok {
		row.NotifyOnMonitorRecover = v
	}
	if v, exists := patch["allowedWindowStart"]; exists {
		if s, ok := v.(string); ok && s != "" {
			row.AllowedWindowStart = &s
		} else if v == nil {
			row.AllowedWindowStart = nil
		}
	}
	if v, exists := patch["allowedWindowEnd"]; exists {
		if s, ok := v.(string); ok && s != "" {
			row.AllowedWindowEnd = &s
		} else if v == nil {
			row.AllowedWindowEnd = nil
		}
	}
	if v, exists := patch["channelIds"]; exists && v != nil {
		b, _ := json.Marshal(v)
		row.ChannelIDsJSON = string(b)
	}
	if v, ok := patch["enabled"].(bool); ok {
		row.Enabled = v
	}
}

func (s *Service) ListLogs(ctx context.Context, userID string, limit int) ([]model.NotificationLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows []model.NotificationLog
	err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("sent_at DESC").Limit(int64(limit)).Scan(ctx)
	if rows == nil {
		rows = []model.NotificationLog{}
	}
	return rows, err
}

// --- Dispatch via Shoutrrr & Signed Chinese Webhooks ------------------------

type NotifyPayload struct {
	UserID    string
	EventType string
	Title     string
	Body      string
	AssetID   *string
	MonitorID *string
	DedupeKey string
}

func (s *Service) EffectiveRuleForAsset(ctx context.Context, userID string, assetID *string) model.NotificationRule {
	if assetID != nil && *assetID != "" {
		var row model.NotificationRuleRow
		if err := s.db.NewSelect().Model(&row).Where("user_id = ? AND asset_id = ? AND enabled = 1", userID, *assetID).Limit(1).Scan(ctx); err == nil {
			return rowToRule(row)
		}
	}
	r, _ := s.EnsureDefaultRule(ctx, userID)
	return r
}

func (s *Service) NotifyUser(ctx context.Context, p NotifyPayload) error {
	rule := s.EffectiveRuleForAsset(ctx, p.UserID, p.AssetID)
	if !rule.Enabled {
		return nil
	}
	if !isWithinWindow(time.Now().In(s.cfg.Location), rule.AllowedWindowStart, rule.AllowedWindowEnd) {
		return nil
	}

	var channels []model.NotificationChannelRow
	q := s.db.NewSelect().Model(&channels).Where("user_id = ? AND enabled = 1", p.UserID)
	if len(rule.ChannelIDs) > 0 {
		q = q.Where("id IN (?)", bun.In(rule.ChannelIDs))
	}
	if err := q.Scan(ctx); err != nil || len(channels) == 0 {
		return err
	}

	for _, ch := range channels {
		dedupe := p.DedupeKey
		if dedupe == "" {
			dedupe = fmt.Sprintf("%s:%s:%d", p.EventType, ch.ID, time.Now().UnixNano())
		} else {
			dedupe = fmt.Sprintf("%s:ch:%s", dedupe, ch.ID)
		}

		exists, _ := s.db.NewSelect().
			Model((*model.NotificationLog)(nil)).
			Where("user_id = ? AND dedupe_key = ?", p.UserID, dedupe).
			Count(ctx)
		if exists > 0 {
			continue
		}

		summary, err := s.deliverToChannelRow(ctx, ch, p.Title, p.Body)
		status := "sent"
		if err != nil {
			status = "failed"
			summary = err.Error()
		}
		chID := ch.ID
		logRow := model.NotificationLog{
			ID:              db.GenerateID("nlog"),
			UserID:          p.UserID,
			ChannelID:       &chID,
			AssetID:         p.AssetID,
			MonitorID:       p.MonitorID,
			EventType:       p.EventType,
			DedupeKey:       dedupe,
			Status:          status,
			ResponseSummary: &summary,
			SentAt:          time.Now().UTC().Format(time.RFC3339),
		}
		_, _ = s.db.NewInsert().Model(&logRow).On("CONFLICT (user_id, dedupe_key) DO NOTHING").Exec(ctx)
	}
	return nil
}

func isWithinWindow(now time.Time, startStr, endStr *string) bool {
	if startStr == nil || endStr == nil || *startStr == "" || *endStr == "" {
		return true
	}
	curHm := now.Format("15:04")
	if *startStr <= *endStr {
		return curHm >= *startStr && curHm <= *endStr
	}
	return curHm >= *startStr || curHm <= *endStr
}

func (s *Service) deliverToChannelRow(ctx context.Context, ch model.NotificationChannelRow, title, body string) (string, error) {
	if s.cfg.DemoMode {
		return fmt.Sprintf("[DEMO_MODE] Simulated delivery via %s (%s)", ch.Type, ch.Name), nil
	}

	cfg := map[string]any{}
	if err := db.DecryptJSON(s.key, ch.EncryptedConfig, ch.UserID, &cfg); err != nil {
		return "", fmt.Errorf("decrypt channel config: %w", err)
	}
	if err := s.validateOutboundChannelConfig(ctx, cfg); err != nil {
		return "", err
	}

	message := title + "\n\n" + body
	switch ch.Type {
	case "wecom":
		return s.sendWecom(ctx, cfg, message)
	case "feishu":
		return s.sendFeishu(ctx, cfg, title, body)
	case "webhook":
		return s.sendCustomWebhook(ctx, cfg, title, body)
	default:
		shURL, err := buildShoutrrrURL(ch.Type, cfg, title)
		if err != nil {
			return "", err
		}
		if err := shoutrrr.SendContext(ctx, shURL, message, nil); err != nil {
			return "", err
		}
		return fmt.Sprintf("Delivered via shoutrrr (%s)", ch.Type), nil
	}
}

func buildShoutrrrURL(chType string, cfg map[string]any, title string) (string, error) {
	str := func(k string) string {
		v, _ := cfg[k].(string)
		return strings.TrimSpace(v)
	}
	switch chType {
	case "telegram":
		token := str("botToken")
		chatID := str("chatId")
		if token == "" || chatID == "" {
			return "", errors.New("missing telegram botToken or chatId")
		}
		q := url.Values{}
		q.Set("chats", chatID)
		q.Set("title", title)
		return fmt.Sprintf("telegram://%s@telegram?%s", token, q.Encode()), nil
	case "bark":
		serverURL := str("serverUrl")
		if serverURL == "" {
			serverURL = "https://api.day.app"
		}
		u, err := url.Parse(serverURL)
		if err != nil {
			return "", err
		}
		deviceKey := str("deviceKey")
		q := url.Values{}
		q.Set("title", title)
		if u.Scheme == "http" {
			q.Set("scheme", "http")
		}
		if g := str("group"); g != "" {
			q.Set("group", g)
		}
		if snd := str("sound"); snd != "" {
			q.Set("sound", snd)
		}
		return fmt.Sprintf("bark://:%s@%s?%s", url.PathEscape(deviceKey), u.Host, q.Encode()), nil
	case "smtp":
		host := str("host")
		port := 465
		if p, ok := cfg["port"].(float64); ok && p > 0 {
			port = int(p)
		}
		user := url.UserPassword(str("username"), str("password"))
		from := str("from")
		var toList []string
		if arr, ok := cfg["to"].([]any); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					toList = append(toList, strings.TrimSpace(s))
				}
			}
		}
		q := url.Values{}
		q.Set("fromAddress", from)
		q.Set("toAddresses", strings.Join(toList, ","))
		q.Set("subject", title)
		return fmt.Sprintf("smtp://%s@%s:%d/?%s", user.String(), host, port, q.Encode()), nil
	case "ntfy":
		serverURL := str("serverUrl")
		if serverURL == "" {
			serverURL = "https://ntfy.sh"
		}
		u, err := url.Parse(serverURL)
		if err != nil {
			return "", err
		}
		topic := str("topic")
		q := url.Values{}
		q.Set("title", title)
		if u.Scheme == "http" {
			q.Set("scheme", "http")
		}
		userInfo := ""
		if tok := str("token"); tok != "" {
			userInfo = ":" + url.PathEscape(tok) + "@"
		} else if usr := str("username"); usr != "" {
			userInfo = url.UserPassword(usr, str("password")).String() + "@"
		}
		return fmt.Sprintf("ntfy://%s%s/%s?%s", userInfo, u.Host, url.PathEscape(topic), q.Encode()), nil
	default:
		return "", fmt.Errorf("unsupported notification channel type: %s", chType)
	}
}

func (s *Service) sendWecom(ctx context.Context, cfg map[string]any, message string) (string, error) {
	webhookURL, _ := cfg["webhookUrl"].(string)
	payload := map[string]any{
		"msgtype": "text",
		"text":    map[string]any{"content": message},
	}
	return s.postJSON(ctx, webhookURL, http.MethodPost, payload, nil)
}

func (s *Service) sendFeishu(ctx context.Context, cfg map[string]any, title, body string) (string, error) {
	webhookURL, _ := cfg["webhookUrl"].(string)
	payload := map[string]any{
		"msg_type": "text",
		"content":  map[string]any{"text": title + "\n" + body},
	}
	if secret, _ := cfg["secret"].(string); strings.TrimSpace(secret) != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		strToSign := ts + "\n" + strings.TrimSpace(secret)
		mac := hmac.New(sha256.New, []byte(strToSign))
		sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		payload["timestamp"] = ts
		payload["sign"] = sig
	}
	return s.postJSON(ctx, webhookURL, http.MethodPost, payload, nil)
}

func (s *Service) sendCustomWebhook(ctx context.Context, cfg map[string]any, title, body string) (string, error) {
	targetURL, _ := cfg["url"].(string)
	method, _ := cfg["method"].(string)
	if method == "" {
		method = http.MethodPost
	}
	payload := map[string]any{
		"title":     title,
		"message":   body,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.Marshal(payload)
	headers := map[string]string{"Content-Type": "application/json"}
	if hMap, ok := cfg["headers"].(map[string]any); ok {
		for k, v := range hMap {
			if sv, ok := v.(string); ok {
				headers[k] = sv
			}
		}
	}
	if secret, _ := cfg["secret"].(string); strings.TrimSpace(secret) != "" {
		mac := hmac.New(sha256.New, []byte(strings.TrimSpace(secret)))
		mac.Write(raw)
		headers["X-Renewa-Signature"] = "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}
	client := s.guard.HTTPClient(8 * time.Second)
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return fmt.Sprintf("Webhook HTTP %d", resp.StatusCode), nil
}

func (s *Service) postJSON(ctx context.Context, targetURL, method string, payload any, headers map[string]string) (string, error) {
	raw, _ := json.Marshal(payload)
	client := s.guard.HTTPClient(8 * time.Second)
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return fmt.Sprintf("HTTP %d", resp.StatusCode), nil
}

// ScanAndDispatchReminders checks all users' upcoming renewals and cancel-by deadlines deterministically.
func (s *Service) ScanAndDispatchReminders(ctx context.Context) (int, error) {
	var users []model.User
	if err := s.db.NewSelect().Model(&users).Scan(ctx); err != nil {
		return 0, err
	}
	today := ledger.TodayInLocation(s.cfg.Location)
	dispatched := 0

	for _, u := range users {
		items, _, err := s.assets.ListAssets(ctx, u.ID, ledger.AssetFilter{})
		if err != nil {
			continue
		}
		for _, a := range items {
			if a.Status == "archived_sold" || a.Status == "expired" || a.Status == "paused" {
				continue
			}
			rule := s.EffectiveRuleForAsset(ctx, u.ID, &a.ID)
			if !rule.Enabled {
				continue
			}

			if a.NextRenewalAt != nil && *a.NextRenewalAt != "" {
				days := ledger.DaysBetween(today, *a.NextRenewalAt)
				if containsInt(rule.RenewalDaysBefore, days) {
					aID := a.ID
					_ = s.NotifyUser(ctx, NotifyPayload{
						UserID:    u.ID,
						EventType: "renewal_reminder",
						Title:     fmt.Sprintf("💳 续费提醒：%s（%d 天后到期）", a.Name, days),
						Body:      fmt.Sprintf("资产「%s」将于 %s 续费，金额 %s（自动续费：%v）。", a.Name, *a.NextRenewalAt, ledger.FormatMoney(a.AmountMinor, a.Currency), a.AutoRenew),
						AssetID:   &aID,
						DedupeKey: fmt.Sprintf("renewal:%s:%s:d%d", a.ID, *a.NextRenewalAt, days),
					})
					dispatched++
				}
			}

			if a.CancelByAt != nil && *a.CancelByAt != "" {
				days := ledger.DaysBetween(today, *a.CancelByAt)
				if containsInt(rule.CancelByDaysBefore, days) {
					aID := a.ID
					_ = s.NotifyUser(ctx, NotifyPayload{
						UserID:    u.ID,
						EventType: "cancel_by_reminder",
						Title:     fmt.Sprintf("⚠️ 试用防反薅提醒：%s（最晚退订剩 %d 天）", a.Name, days),
						Body:      fmt.Sprintf("资产「%s」最晚取消截止日为 %s，逾期将扣费 %s，请及时处理。", a.Name, *a.CancelByAt, ledger.FormatMoney(a.AmountMinor, a.Currency)),
						AssetID:   &aID,
						DedupeKey: fmt.Sprintf("cancelby:%s:%s:d%d", a.ID, *a.CancelByAt, days),
					})
					dispatched++
				}
			}
		}
	}
	return dispatched, nil
}

func containsInt(slice []int, val int) bool {
	for _, x := range slice {
		if x == val {
			return true
		}
	}
	return false
}
