package monitor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/renewa/renewa/internal/notify"
	"github.com/uptrace/bun"
)

type PulseService struct {
	db       *bun.DB
	guard    *netguard.Guard
	notifier *notify.Service
}

func NewPulseService(bundb *bun.DB, guard *netguard.Guard, notifier *notify.Service) *PulseService {
	return &PulseService{db: bundb, guard: guard, notifier: notifier}
}

func (s *PulseService) ListMonitors(ctx context.Context, userID string) ([]model.MonitorEnriched, error) {
	var mons []model.Monitor
	if err := s.db.NewSelect().Model(&mons).Where("user_id = ?", userID).Order("created_at DESC").Scan(ctx); err != nil {
		return nil, err
	}

	var assets []model.AssetRow
	_ = s.db.NewSelect().Model(&assets).Column("id", "name").Where("user_id = ?", userID).Scan(ctx)
	assetNames := make(map[string]string, len(assets))
	for _, a := range assets {
		assetNames[a.ID] = a.Name
	}

	out := make([]model.MonitorEnriched, 0, len(mons))
	for _, m := range mons {
		out = append(out, s.enrichMonitor(ctx, m, assetNames))
	}
	return out, nil
}

func (s *PulseService) enrichMonitor(ctx context.Context, m model.Monitor, assetNames map[string]string) model.MonitorEnriched {
	var hbs []model.MonitorHeartbeat
	_ = s.db.NewSelect().Model(&hbs).Where("monitor_id = ?", m.ID).Order("checked_at DESC").Limit(48).Scan(ctx)
	for i, j := 0, len(hbs)-1; i < j; i, j = i+1, j-1 {
		hbs[i], hbs[j] = hbs[j], hbs[i]
	}
	if hbs == nil {
		hbs = []model.MonitorHeartbeat{}
	}
	up24, avgLat := ledger.ComputeHeartbeatStats(hbs)
	var aName *string
	if m.AssetID != nil {
		if name, ok := assetNames[*m.AssetID]; ok {
			aName = &name
		}
	}
	return model.MonitorEnriched{
		Monitor:      m,
		AssetName:    aName,
		Uptime24h:    up24,
		AvgLatencyMs: avgLat,
		Heartbeats:   hbs,
	}
}

type CreateMonitorInput struct {
	AssetID         *string `json:"assetId,omitempty"`
	Name            string  `json:"name"`
	Type            string  `json:"type"`
	Target          string  `json:"target"`
	IntervalSeconds *int    `json:"intervalSeconds,omitempty"`
	TimeoutMs       *int    `json:"timeoutMs,omitempty"`
	ExpectedStatus  *int    `json:"expectedStatus,omitempty"`
	Enabled         *bool   `json:"enabled,omitempty"`
}

func (s *PulseService) CreateMonitor(ctx context.Context, userID string, in CreateMonitorInput) (model.MonitorEnriched, error) {
	name := strings.TrimSpace(in.Name)
	target := strings.TrimSpace(in.Target)
	if name == "" || target == "" {
		return model.MonitorEnriched{}, ledger.NewError(http.StatusBadRequest, "INVALID_MONITOR", "监控名称与探测目标不能为空")
	}
	if in.Type != "http" && in.Type != "tcp" {
		return model.MonitorEnriched{}, ledger.NewError(http.StatusBadRequest, "INVALID_MONITOR_TYPE", "监控类型仅支持 http 或 tcp")
	}
	if in.Type == "http" && !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return model.MonitorEnriched{}, ledger.NewError(http.StatusBadRequest, "INVALID_TARGET", "HTTP 监控地址必须以 http:// 或 https:// 开头")
	}
	if err := s.guard.ValidateTarget(ctx, target); err != nil {
		return model.MonitorEnriched{}, ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
	}

	interval := 300
	if in.IntervalSeconds != nil && *in.IntervalSeconds >= 30 {
		interval = *in.IntervalSeconds
	}
	timeout := 5000
	if in.TimeoutMs != nil && *in.TimeoutMs >= 500 {
		timeout = *in.TimeoutMs
	}
	expStatus := in.ExpectedStatus
	if in.Type == "http" && expStatus == nil {
		twoHundred := 200
		expStatus = &twoHundred
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	now := time.Now().UTC().Format(time.RFC3339)
	mon := model.Monitor{
		ID:              db.GenerateID("mon"),
		UserID:          userID,
		AssetID:         in.AssetID,
		Name:            name,
		Type:            in.Type,
		Target:          target,
		IntervalSeconds: interval,
		TimeoutMs:       timeout,
		ExpectedStatus:  expStatus,
		Enabled:         enabled,
		CurrentState:    "unknown",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if _, err := s.db.NewInsert().Model(&mon).Exec(ctx); err != nil {
		return model.MonitorEnriched{}, err
	}
	return s.enrichMonitor(ctx, mon, map[string]string{}), nil
}

func (s *PulseService) UpdateMonitor(ctx context.Context, userID, monitorID string, patch map[string]any) (model.MonitorEnriched, error) {
	var mon model.Monitor
	if err := s.db.NewSelect().Model(&mon).Where("id = ? AND user_id = ?", monitorID, userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.MonitorEnriched{}, ledger.NewError(http.StatusNotFound, "MONITOR_NOT_FOUND", "监控项不存在")
		}
		return model.MonitorEnriched{}, err
	}
	if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
		mon.Name = strings.TrimSpace(v)
	}
	if v, ok := patch["type"].(string); ok && (v == "http" || v == "tcp") {
		mon.Type = v
	}
	if v, ok := patch["target"].(string); ok && strings.TrimSpace(v) != "" {
		if err := s.guard.ValidateTarget(ctx, v); err != nil {
			return model.MonitorEnriched{}, ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
		}
		mon.Target = strings.TrimSpace(v)
	}
	if v, ok := patch["intervalSeconds"].(float64); ok && v >= 30 {
		mon.IntervalSeconds = int(v)
	}
	if v, ok := patch["timeoutMs"].(float64); ok && v >= 500 {
		mon.TimeoutMs = int(v)
	}
	if v, ok := patch["expectedStatus"].(float64); ok && v >= 100 {
		iv := int(v)
		mon.ExpectedStatus = &iv
	}
	if v, ok := patch["enabled"].(bool); ok {
		mon.Enabled = v
	}
	if v, exists := patch["assetId"]; exists {
		if sVal, ok := v.(string); ok && sVal != "" {
			mon.AssetID = &sVal
		} else {
			mon.AssetID = nil
		}
	}
	mon.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.NewUpdate().Model(&mon).WherePK().Exec(ctx)
	return s.enrichMonitor(ctx, mon, map[string]string{}), err
}

func (s *PulseService) DeleteMonitor(ctx context.Context, userID, monitorID string) error {
	res, err := s.db.NewDelete().Model((*model.Monitor)(nil)).Where("id = ? AND user_id = ?", monitorID, userID).Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ledger.NewError(http.StatusNotFound, "MONITOR_NOT_FOUND", "监控项不存在")
	}
	return nil
}

func (s *PulseService) CheckMonitorNow(ctx context.Context, userID, monitorID string) (model.MonitorEnriched, model.MonitorHeartbeat, error) {
	var mon model.Monitor
	if err := s.db.NewSelect().Model(&mon).Where("id = ? AND user_id = ?", monitorID, userID).Scan(ctx); err != nil {
		return model.MonitorEnriched{}, model.MonitorHeartbeat{}, ledger.NewError(http.StatusNotFound, "MONITOR_NOT_FOUND", "监控项不存在")
	}
	updatedMon, hb := s.probeAndRecord(ctx, mon)
	return s.enrichMonitor(ctx, updatedMon, map[string]string{}), hb, nil
}

func (s *PulseService) RunDueMonitors(ctx context.Context) int {
	var mons []model.Monitor
	if err := s.db.NewSelect().Model(&mons).Where("enabled = 1").Scan(ctx); err != nil {
		return 0
	}
	now := time.Now().UTC()
	checked := 0
	for _, m := range mons {
		if m.LastCheckedAt != nil && *m.LastCheckedAt != "" {
			if last, err := time.Parse(time.RFC3339, *m.LastCheckedAt); err == nil {
				if now.Sub(last) < time.Duration(m.IntervalSeconds)*time.Second {
					continue
				}
			}
		}
		s.probeAndRecord(ctx, m)
		checked++
	}
	return checked
}

func (s *PulseService) probeAndRecord(ctx context.Context, mon model.Monitor) (model.Monitor, model.MonitorHeartbeat) {
	timeout := time.Duration(mon.TimeoutMs) * time.Millisecond
	if timeout < 500*time.Millisecond {
		timeout = 5 * time.Second
	}
	start := time.Now()
	var probeErr error

	if mon.Type == "http" {
		client := s.guard.HTTPClient(timeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, mon.Target, nil)
		if err != nil {
			probeErr = err
		} else {
			req.Header.Set("User-Agent", "Renewa-Pulse/0.2")
			resp, err := client.Do(req)
			if err != nil {
				probeErr = err
			} else {
				_ = resp.Body.Close()
				exp := 200
				if mon.ExpectedStatus != nil {
					exp = *mon.ExpectedStatus
				}
				if resp.StatusCode != exp {
					probeErr = fmt.Errorf("unexpected HTTP status %d (expected %d)", resp.StatusCode, exp)
				}
			}
		}
	} else {
		conn, err := s.guard.Dialer(timeout).DialContext(ctx, "tcp", mon.Target)
		if err != nil {
			probeErr = err
		} else {
			_ = conn.Close()
		}
	}

	elapsedMs := int(time.Since(start).Milliseconds())
	nowIso := time.Now().UTC().Format(time.RFC3339)

	hbStatus := "up"
	var latPtr *int
	var errPtr *string
	if probeErr != nil {
		hbStatus = "down"
		msg := probeErr.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		errPtr = &msg
	} else {
		latPtr = &elapsedMs
	}

	hb := model.MonitorHeartbeat{
		ID:           db.GenerateID("hb"),
		UserID:       mon.UserID,
		MonitorID:    mon.ID,
		Status:       hbStatus,
		LatencyMs:    latPtr,
		ErrorMessage: errPtr,
		CheckedAt:    nowIso,
	}
	_, _ = s.db.NewInsert().Model(&hb).Exec(ctx)

	prevState := mon.CurrentState
	if hbStatus == "up" {
		mon.CurrentState = "up"
		mon.ConsecutiveFailures = 0
	} else {
		mon.ConsecutiveFailures++
		mon.CurrentState = "down"
	}
	mon.LastCheckedAt = &nowIso
	if prevState != mon.CurrentState {
		mon.LastStateChangedAt = &nowIso
	}
	mon.UpdatedAt = nowIso
	_, _ = s.db.NewUpdate().Model(&mon).WherePK().Exec(ctx)

	// Trigger offline / recovery notifications deterministically
	if s.notifier != nil {
		rule := s.notifier.EffectiveRuleForAsset(ctx, mon.UserID, mon.AssetID)
		monID := mon.ID
		if hbStatus == "down" && mon.ConsecutiveFailures == rule.MonitorFailureThreshold {
			_ = s.notifier.NotifyUser(ctx, notify.NotifyPayload{
				UserID:    mon.UserID,
				EventType: "monitor_down",
				Title:     fmt.Sprintf("🔴 节点离线告警：%s", mon.Name),
				Body:      fmt.Sprintf("监控目标 %s (%s) 已连续 %d 次探测失败：%s", mon.Name, mon.Target, mon.ConsecutiveFailures, *errPtr),
				AssetID:   mon.AssetID,
				MonitorID: &monID,
				DedupeKey: fmt.Sprintf("mondown:%s:%s", mon.ID, nowIso[:13]),
			})
		} else if hbStatus == "up" && prevState == "down" && rule.NotifyOnMonitorRecover {
			_ = s.notifier.NotifyUser(ctx, notify.NotifyPayload{
				UserID:    mon.UserID,
				EventType: "monitor_recovered",
				Title:     fmt.Sprintf("🟢 节点恢复在线：%s", mon.Name),
				Body:      fmt.Sprintf("监控目标 %s (%s) 已恢复正常（延迟 %d ms）。", mon.Name, mon.Target, elapsedMs),
				AssetID:   mon.AssetID,
				MonitorID: &monID,
				DedupeKey: fmt.Sprintf("monup:%s:%s", mon.ID, nowIso[:16]),
			})
		}
	}

	return mon, hb
}

func (s *PulseService) PruneHeartbeats(ctx context.Context, retainDays int) (int64, error) {
	if retainDays < 1 {
		retainDays = 7
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retainDays).Format(time.RFC3339)
	res, err := s.db.NewDelete().Model((*model.MonitorHeartbeat)(nil)).Where("checked_at < ?", cutoff).Exec(ctx)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
