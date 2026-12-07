package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/model"
	"github.com/uptrace/bun"
)

const systemSettingsKey = "instance_settings"

// AppError represents a structured HTTP API error with status code and machine-readable code.
type AppError struct {
	Status  int
	Code    string
	Message string
}

func (e *AppError) Error() string { return e.Message }

func NewError(status int, code, msg string) *AppError {
	return &AppError{Status: status, Code: code, Message: msg}
}

type AuthSettingsService struct {
	db  *bun.DB
	cfg config.Config
}

func NewAuthSettingsService(bundb *bun.DB, cfg config.Config) *AuthSettingsService {
	return &AuthSettingsService{db: bundb, cfg: cfg}
}

func (s *AuthSettingsService) GetSettings(ctx context.Context) model.SystemSettings {
	def := model.SystemSettings{
		AllowRegistration:             false,
		ExchangeRateSource:            "open_er_api",
		ExchangeRateSyncIntervalHours: 12,
		OutboundProxyNote:             nil,
		AllowLanMonitoring:            s.cfg.AllowPrivateNetworkMonitoring,
		DemoMode:                      s.cfg.DemoMode,
		DemoResetCron:                 s.cfg.DemoResetCron,
	}
	var row model.SystemSettingRow
	err := s.db.NewSelect().Model(&row).Where("key = ?", systemSettingsKey).Scan(ctx)
	if err != nil {
		return def
	}
	_ = json.Unmarshal([]byte(row.ValueJSON), &def)
	def.DemoMode = s.cfg.DemoMode
	if s.cfg.AllowPrivateNetworkMonitoring {
		def.AllowLanMonitoring = true
	}
	def.UpdatedAt = row.UpdatedAt
	return def
}

func (s *AuthSettingsService) AllowPrivateNetwork(ctx context.Context) bool {
	if s.cfg.DemoMode {
		return false
	}
	if s.cfg.AllowPrivateNetworkMonitoring {
		return true
	}
	return s.GetSettings(ctx).AllowLanMonitoring
}

func (s *AuthSettingsService) UpdateSettings(ctx context.Context, patch map[string]any) (model.SystemSettings, error) {
	cur := s.GetSettings(ctx)
	if v, ok := patch["allowRegistration"].(bool); ok {
		cur.AllowRegistration = v
	}
	if v, ok := patch["exchangeRateSource"].(string); ok && v != "" {
		cur.ExchangeRateSource = v
	}
	if v, ok := patch["exchangeRateSyncIntervalHours"].(float64); ok && v >= 1 && v <= 168 {
		cur.ExchangeRateSyncIntervalHours = int(v)
	}
	if v, exists := patch["outboundProxyNote"]; exists {
		if str, ok := v.(string); ok {
			trimmed := strings.TrimSpace(str)
			cur.OutboundProxyNote = &trimmed
		} else {
			cur.OutboundProxyNote = nil
		}
	}
	if v, ok := patch["allowLanMonitoring"].(bool); ok && !s.cfg.DemoMode {
		cur.AllowLanMonitoring = v
	}
	if v, ok := patch["demoResetCron"].(string); ok && strings.TrimSpace(v) != "" {
		cur.DemoResetCron = strings.TrimSpace(v)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	cur.UpdatedAt = now
	raw, err := json.Marshal(cur)
	if err != nil {
		return cur, err
	}
	row := model.SystemSettingRow{
		Key:       systemSettingsKey,
		ValueJSON: string(raw),
		UpdatedAt: now,
	}
	_, err = s.db.NewInsert().
		Model(&row).
		On("CONFLICT (key) DO UPDATE").
		Set("value_json = EXCLUDED.value_json").
		Set("updated_at = EXCLUDED.updated_at").
		Exec(ctx)
	return cur, err
}

func (s *AuthSettingsService) IsInitialized(ctx context.Context) (bool, error) {
	cnt, err := s.db.NewSelect().Model((*model.User)(nil)).Count(ctx)
	return cnt > 0, err
}

type SetupOrRegisterInput struct {
	Email           string `json:"email"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	PrimaryCurrency string `json:"primaryCurrency"`
	Timezone        string `json:"timezone"`
	Locale          string `json:"locale"`
}

func (s *AuthSettingsService) SetupAdmin(ctx context.Context, in SetupOrRegisterInput, userAgent string) (model.User, string, error) {
	initialized, err := s.IsInitialized(ctx)
	if err != nil {
		return model.User{}, "", err
	}
	if initialized {
		return model.User{}, "", NewError(http.StatusConflict, "ALREADY_INITIALIZED", "系统已完成管理员初始化，请直接登录")
	}
	return s.createUserWithSession(ctx, in, "admin", userAgent)
}

func (s *AuthSettingsService) Register(ctx context.Context, in SetupOrRegisterInput, userAgent string) (model.User, string, error) {
	settings := s.GetSettings(ctx)
	if !settings.AllowRegistration {
		return model.User{}, "", NewError(http.StatusForbidden, "REGISTRATION_DISABLED", "当前实例未开放新用户注册")
	}
	return s.createUserWithSession(ctx, in, "member", userAgent)
}

func (s *AuthSettingsService) createUserWithSession(ctx context.Context, in SetupOrRegisterInput, role, userAgent string) (model.User, string, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	username := strings.TrimSpace(in.Username)
	if email == "" || !strings.Contains(email, "@") {
		return model.User{}, "", NewError(http.StatusBadRequest, "INVALID_EMAIL", "请输入有效的邮箱地址")
	}
	if len(username) < 2 || len(username) > 40 {
		return model.User{}, "", NewError(http.StatusBadRequest, "INVALID_USERNAME", "用户名长度需在 2-40 个字符之间")
	}
	if len(in.Password) < 8 {
		return model.User{}, "", NewError(http.StatusBadRequest, "WEAK_PASSWORD", "密码长度至少需要 8 位")
	}

	cur := strings.ToUpper(strings.TrimSpace(in.PrimaryCurrency))
	if len(cur) != 3 {
		cur = "CNY"
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = s.cfg.TZ
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = "zh-CN"
	}

	hash, err := db.HashPassword(in.Password)
	if err != nil {
		return model.User{}, "", err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	user := model.User{
		ID:              db.GenerateID("usr"),
		Email:           email,
		Username:        username,
		PasswordHash:    hash,
		Role:            role,
		PrimaryCurrency: cur,
		Timezone:        tz,
		Locale:          locale,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	rawToken := db.GenerateToken(32)
	sess := s.buildSession(user.ID, rawToken, userAgent)

	err = s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if role == "admin" {
			cnt, cErr := tx.NewSelect().Model((*model.User)(nil)).Count(ctx)
			if cErr != nil {
				return cErr
			}
			if cnt > 0 {
				return NewError(http.StatusConflict, "ALREADY_INITIALIZED", "系统已完成初始化")
			}
		}
		if _, iErr := tx.NewInsert().Model(&user).Exec(ctx); iErr != nil {
			if strings.Contains(strings.ToLower(iErr.Error()), "unique") {
				return NewError(http.StatusConflict, "USER_EXISTS", "邮箱或用户名已被占用")
			}
			return iErr
		}
		_, sErr := tx.NewInsert().Model(&sess).Exec(ctx)
		return sErr
	})
	if err != nil {
		return model.User{}, "", err
	}
	return user, rawToken, nil
}

func (s *AuthSettingsService) Login(ctx context.Context, identifier, password, userAgent string) (model.User, string, error) {
	ident := strings.TrimSpace(identifier)
	if ident == "" || password == "" {
		return model.User{}, "", NewError(http.StatusBadRequest, "INVALID_CREDENTIALS", "请输入账号与密码")
	}
	var user model.User
	err := s.db.NewSelect().
		Model(&user).
		Where("LOWER(email) = LOWER(?) OR LOWER(username) = LOWER(?)", ident, ident).
		Limit(1).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.User{}, "", NewError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "账号或密码错误")
		}
		return model.User{}, "", err
	}
	if !db.VerifyPassword(password, user.PasswordHash) {
		return model.User{}, "", NewError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "账号或密码错误")
	}

	rawToken := db.GenerateToken(32)
	sess := s.buildSession(user.ID, rawToken, userAgent)
	if _, err := s.db.NewInsert().Model(&sess).Exec(ctx); err != nil {
		return model.User{}, "", err
	}
	return user, rawToken, nil
}

func (s *AuthSettingsService) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	hash := db.HashToken(rawToken)
	_, err := s.db.NewDelete().Model((*model.Session)(nil)).Where("token_hash = ?", hash).Exec(ctx)
	return err
}

func (s *AuthSettingsService) AuthenticateToken(ctx context.Context, rawToken string) (model.User, error) {
	if strings.TrimSpace(rawToken) == "" {
		return model.User{}, NewError(http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
	}
	hash := db.HashToken(rawToken)
	var sess model.Session
	err := s.db.NewSelect().Model(&sess).Where("token_hash = ?", hash).Scan(ctx)
	if err != nil {
		return model.User{}, NewError(http.StatusUnauthorized, "UNAUTHORIZED", "会话无效或已过期")
	}
	exp, parseErr := time.Parse(time.RFC3339, sess.ExpiresAt)
	if parseErr != nil || time.Now().UTC().After(exp) {
		_, _ = s.db.NewDelete().Model((*model.Session)(nil)).Where("id = ?", sess.ID).Exec(ctx)
		return model.User{}, NewError(http.StatusUnauthorized, "SESSION_EXPIRED", "登录会话已过期，请重新登录")
	}

	var user model.User
	if err := s.db.NewSelect().Model(&user).Where("id = ?", sess.UserID).Scan(ctx); err != nil {
		return model.User{}, NewError(http.StatusUnauthorized, "UNAUTHORIZED", "用户不存在")
	}
	return user, nil
}

func (s *AuthSettingsService) UpdateProfile(ctx context.Context, userID string, patch map[string]any) (model.User, error) {
	var user model.User
	if err := s.db.NewSelect().Model(&user).Where("id = ?", userID).Scan(ctx); err != nil {
		return model.User{}, NewError(http.StatusNotFound, "USER_NOT_FOUND", "用户不存在")
	}

	if v, ok := patch["username"].(string); ok && strings.TrimSpace(v) != "" {
		u := strings.TrimSpace(v)
		if len(u) < 2 || len(u) > 40 {
			return model.User{}, NewError(http.StatusBadRequest, "INVALID_USERNAME", "用户名长度需在 2-40 个字符之间")
		}
		user.Username = u
	}
	if v, ok := patch["primaryCurrency"].(string); ok && len(strings.TrimSpace(v)) == 3 {
		user.PrimaryCurrency = strings.ToUpper(strings.TrimSpace(v))
	}
	if v, ok := patch["timezone"].(string); ok && strings.TrimSpace(v) != "" {
		user.Timezone = strings.TrimSpace(v)
	}
	if v, ok := patch["locale"].(string); ok && strings.TrimSpace(v) != "" {
		user.Locale = strings.TrimSpace(v)
	}

	newPass, hasNewPass := patch["newPassword"].(string)
	if hasNewPass && strings.TrimSpace(newPass) != "" {
		if s.cfg.DemoMode {
			return model.User{}, NewError(http.StatusForbidden, "DEMO_MODE_RESTRICTED", "演示模式下不支持修改演示账号密码")
		}
		curPass, _ := patch["currentPassword"].(string)
		if !db.VerifyPassword(curPass, user.PasswordHash) {
			return model.User{}, NewError(http.StatusBadRequest, "INVALID_PASSWORD", "当前密码不正确")
		}
		if len(newPass) < 8 {
			return model.User{}, NewError(http.StatusBadRequest, "WEAK_PASSWORD", "新密码长度至少需要 8 位")
		}
		h, err := db.HashPassword(newPass)
		if err != nil {
			return model.User{}, err
		}
		user.PasswordHash = h
	}

	user.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.NewUpdate().Model(&user).WherePK().Exec(ctx); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return model.User{}, NewError(http.StatusConflict, "USERNAME_TAKEN", "该用户名已被占用")
		}
		return model.User{}, fmt.Errorf("update user profile: %w", err)
	}
	return user, nil
}

func (s *AuthSettingsService) PruneExpiredSessions(ctx context.Context) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.NewDelete().Model((*model.Session)(nil)).Where("expires_at < ?", now).Exec(ctx)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *AuthSettingsService) buildSession(userID, rawToken, userAgent string) model.Session {
	now := time.Now().UTC()
	var uaPtr *string
	if ua := strings.TrimSpace(userAgent); ua != "" {
		if len(ua) > 200 {
			ua = ua[:200]
		}
		uaPtr = &ua
	}
	return model.Session{
		ID:            db.GenerateID("ses"),
		UserID:        userID,
		TokenHash:     db.HashToken(rawToken),
		DeviceSummary: uaPtr,
		ExpiresAt:     now.Add(s.cfg.SessionTTL).Format(time.RFC3339),
		CreatedAt:     now.Format(time.RFC3339),
	}
}
