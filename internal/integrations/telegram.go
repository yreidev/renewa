package integrations

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/renewa/renewa/internal/agent"
	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/uptrace/bun"
	tele "gopkg.in/telebot.v4"
)

const tgSystemSettingKey = "telegram_bot_config"
const tgSettingAAD = "system:telegram_bot_config"

type storedTelegramConfig struct {
	EncryptedBotToken string `json:"encryptedBotToken"`
	Mode              string `json:"mode"` // "polling" | "webhook"
	WebhookBaseURL    string `json:"webhookBaseUrl,omitempty"`
	WebhookSecret     string `json:"webhookSecret,omitempty"`
	BotUsername       string `json:"botUsername,omitempty"`
	Enabled           bool   `json:"enabled"`
}

type TelegramIntegrationState struct {
	Configured     bool                   `json:"configured"`
	Enabled        bool                   `json:"enabled"`
	Mode           string                 `json:"mode"`
	BotUsername    *string                `json:"botUsername"`
	MaskedBotToken *string                `json:"maskedBotToken,omitempty"`
	WebhookURL     *string                `json:"webhookUrl,omitempty"`
	Binding        *model.TelegramBinding `json:"binding"`
}

type SaveTelegramConfigInput struct {
	BotToken       *string `json:"botToken"`
	Mode           string  `json:"mode"`
	WebhookBaseURL *string `json:"webhookBaseUrl"`
	Enabled        *bool   `json:"enabled"`
}

type BindCodeResponse struct {
	BindCode    string  `json:"bindCode"`
	ExpiresAt   string  `json:"expiresAt"`
	BotUsername *string `json:"botUsername"`
}

type pendingBindEntry struct {
	UserID    string
	ExpiresAt time.Time
}

type TelegramService struct {
	db     *bun.DB
	key    []byte
	cfg    config.Config
	guard  *netguard.Guard
	assets *ledger.AssetService
	agent  *agent.Service

	mu         sync.Mutex
	bot        *tele.Bot
	polling    bool
	webhookSec string
	bindCodes  map[string]pendingBindEntry
}

func NewTelegramService(
	bundb *bun.DB,
	encKey []byte,
	cfg config.Config,
	guard *netguard.Guard,
	assets *ledger.AssetService,
	agentSvc *agent.Service,
) *TelegramService {
	return &TelegramService{
		db:        bundb,
		key:       encKey,
		cfg:       cfg,
		guard:     guard,
		assets:    assets,
		agent:     agentSvc,
		bindCodes: make(map[string]pendingBindEntry),
	}
}

func (s *TelegramService) loadStoredConfig(ctx context.Context) (storedTelegramConfig, string, bool) {
	var row model.SystemSettingRow
	err := s.db.NewSelect().Model(&row).Where("key = ?", tgSystemSettingKey).Scan(ctx)
	if err == nil {
		var st storedTelegramConfig
		if json.Unmarshal([]byte(row.ValueJSON), &st) == nil {
			plain := ""
			if st.EncryptedBotToken != "" {
				plain, _ = db.DecryptSecret(s.key, st.EncryptedBotToken, tgSettingAAD)
			}
			if st.Mode == "" {
				st.Mode = "polling"
			}
			return st, plain, plain != ""
		}
	}
	if strings.TrimSpace(s.cfg.DefaultTelegramBotToken) != "" {
		return storedTelegramConfig{
			Mode:    "polling",
			Enabled: !s.cfg.DemoMode,
		}, strings.TrimSpace(s.cfg.DefaultTelegramBotToken), true
	}
	return storedTelegramConfig{Mode: "polling", Enabled: false}, "", false
}

func rowToBinding(r model.TelegramBindingRow) model.TelegramBinding {
	ctxMap := map[string]any{}
	_ = json.Unmarshal([]byte(r.SessionContextJSON), &ctxMap)
	return model.TelegramBinding{
		ID:               r.ID,
		UserID:           r.UserID,
		ChatID:           r.ChatID,
		TelegramUserID:   r.TelegramUserID,
		TelegramUsername: r.TelegramUsername,
		SessionContext:   ctxMap,
		Enabled:          r.Enabled,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

func (s *TelegramService) GetState(ctx context.Context, userID string) (TelegramIntegrationState, error) {
	st, plainToken, configured := s.loadStoredConfig(ctx)

	var maskedPtr, usernamePtr, webhookPtr *string
	if configured && plainToken != "" {
		m := db.MaskSecret(plainToken)
		maskedPtr = &m
	}
	if st.BotUsername != "" {
		u := st.BotUsername
		usernamePtr = &u
	}
	if st.Mode == "webhook" && st.WebhookBaseURL != "" && st.WebhookSecret != "" {
		w := strings.TrimRight(st.WebhookBaseURL, "/") + "/api/public/telegram-webhook/" + st.WebhookSecret
		webhookPtr = &w
	}

	var bindPtr *model.TelegramBinding
	var bRow model.TelegramBindingRow
	if err := s.db.NewSelect().Model(&bRow).Where("user_id = ?", userID).Order("updated_at DESC").Limit(1).Scan(ctx); err == nil {
		b := rowToBinding(bRow)
		bindPtr = &b
	}

	return TelegramIntegrationState{
		Configured:     configured,
		Enabled:        st.Enabled,
		Mode:           st.Mode,
		BotUsername:    usernamePtr,
		MaskedBotToken: maskedPtr,
		WebhookURL:     webhookPtr,
		Binding:        bindPtr,
	}, nil
}

func (s *TelegramService) SaveConfig(ctx context.Context, userID string, in SaveTelegramConfigInput) (TelegramIntegrationState, error) {
	if s.cfg.DemoMode {
		return TelegramIntegrationState{}, ledger.NewError(http.StatusForbidden, "DEMO_MODE_RESTRICTED", "演示模式下已锁定 Telegram Bot 全局密钥配置")
	}

	st, existingToken, _ := s.loadStoredConfig(ctx)
	mode := strings.TrimSpace(in.Mode)
	if mode != "polling" && mode != "webhook" {
		mode = st.Mode
		if mode == "" {
			mode = "polling"
		}
	}
	st.Mode = mode

	if in.WebhookBaseURL != nil {
		st.WebhookBaseURL = strings.TrimRight(strings.TrimSpace(*in.WebhookBaseURL), "/")
	}
	if st.WebhookSecret == "" {
		st.WebhookSecret = db.GenerateToken(18)
	}
	if in.Enabled != nil {
		st.Enabled = *in.Enabled
	}

	tokenToUse := existingToken
	if in.BotToken != nil && strings.TrimSpace(*in.BotToken) != "" {
		tokenToUse = strings.TrimSpace(*in.BotToken)
		enc, err := db.EncryptSecret(s.key, tokenToUse, tgSettingAAD)
		if err != nil {
			return TelegramIntegrationState{}, err
		}
		st.EncryptedBotToken = enc
	} else if st.EncryptedBotToken == "" && existingToken != "" {
		enc, err := db.EncryptSecret(s.key, existingToken, tgSettingAAD)
		if err != nil {
			return TelegramIntegrationState{}, err
		}
		st.EncryptedBotToken = enc
	}

	if st.Enabled && tokenToUse == "" {
		return TelegramIntegrationState{}, ledger.NewError(http.StatusBadRequest, "BOT_TOKEN_REQUIRED", "请填写有效的 Telegram Bot Token")
	}

	rawJSON, err := json.Marshal(st)
	if err != nil {
		return TelegramIntegrationState{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	settingRow := model.SystemSettingRow{
		Key:       tgSystemSettingKey,
		ValueJSON: string(rawJSON),
		UpdatedAt: now,
	}
	_, err = s.db.NewInsert().
		Model(&settingRow).
		On("CONFLICT (key) DO UPDATE SET value_json = EXCLUDED.value_json, updated_at = EXCLUDED.updated_at").
		Exec(ctx)
	if err != nil {
		return TelegramIntegrationState{}, err
	}

	if err := s.ReloadBot(ctx); err != nil {
		slog.Warn("telegram bot reload warning", "err", err)
	}
	return s.GetState(ctx, userID)
}

func (s *TelegramService) CreateBindCode(ctx context.Context, userID string) (BindCodeResponse, error) {
	buf := make([]byte, 5)
	_, _ = rand.Read(buf)
	code := strings.ToUpper(hex.EncodeToString(buf))[:8]
	exp := time.Now().UTC().Add(10 * time.Minute)
	codeHash := db.HashToken(code)

	s.mu.Lock()
	for k, v := range s.bindCodes {
		if time.Now().UTC().After(v.ExpiresAt) {
			delete(s.bindCodes, k)
		}
	}
	s.bindCodes[codeHash] = pendingBindEntry{
		UserID:    userID,
		ExpiresAt: exp,
	}
	s.mu.Unlock()

	st, _, _ := s.loadStoredConfig(ctx)
	var usernamePtr *string
	if st.BotUsername != "" {
		u := st.BotUsername
		usernamePtr = &u
	}
	return BindCodeResponse{
		BindCode:    code,
		ExpiresAt:   exp.Format(time.RFC3339),
		BotUsername: usernamePtr,
	}, nil
}

// RedeemBindCode consumes a one-time bind code and links chatID to the owning Renewa user.
func (s *TelegramService) RedeemBindCode(ctx context.Context, rawCode, chatID string, tgUserID, tgUsername *string) (model.TelegramBinding, error) {
	clean := strings.ToUpper(strings.TrimSpace(rawCode))
	if clean == "" || strings.TrimSpace(chatID) == "" {
		return model.TelegramBinding{}, ledger.NewError(http.StatusBadRequest, "INVALID_BIND_CODE", "绑定码不能为空")
	}
	codeHash := db.HashToken(clean)

	s.mu.Lock()
	entry, exists := s.bindCodes[codeHash]
	if exists {
		delete(s.bindCodes, codeHash)
	}
	s.mu.Unlock()

	if !exists || time.Now().UTC().After(entry.ExpiresAt) {
		return model.TelegramBinding{}, ledger.NewError(http.StatusBadRequest, "BIND_CODE_EXPIRED", "绑定码无效或已过期，请在 Web 设置页重新生成")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = s.db.NewDelete().Model((*model.TelegramBindingRow)(nil)).Where("user_id = ? OR chat_id = ?", entry.UserID, chatID).Exec(ctx)

	row := model.TelegramBindingRow{
		ID:                 db.GenerateID("tgb"),
		UserID:             entry.UserID,
		ChatID:             chatID,
		TelegramUserID:     tgUserID,
		TelegramUsername:   tgUsername,
		SessionContextJSON: "{}",
		Enabled:            true,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return model.TelegramBinding{}, err
	}
	return rowToBinding(row), nil
}

func (s *TelegramService) Unbind(ctx context.Context, userID string) error {
	_, err := s.db.NewDelete().Model((*model.TelegramBindingRow)(nil)).Where("user_id = ?", userID).Exec(ctx)
	return err
}

func (s *TelegramService) resolveBoundUserID(ctx context.Context, chatID string) (string, error) {
	var row model.TelegramBindingRow
	err := s.db.NewSelect().Model(&row).Where("chat_id = ? AND enabled = 1", chatID).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", errors.New("chat not bound")
		}
		return "", err
	}
	return row.UserID, nil
}

// StartIfConfigured boots the Telegram Bot when configured and enabled (no-op in DEMO_MODE).
func (s *TelegramService) StartIfConfigured(ctx context.Context) {
	if s.cfg.DemoMode {
		return
	}
	if err := s.ReloadBot(ctx); err != nil {
		slog.Warn("telegram startup skipped", "err", err)
	}
}

// Stop gracefully halts active Long Polling.
func (s *TelegramService) Stop() {
	s.mu.Lock()
	bot := s.bot
	wasPolling := s.polling
	s.bot = nil
	s.polling = false
	s.mu.Unlock()

	if bot != nil && wasPolling {
		bot.Stop()
	}
}

func (s *TelegramService) ReloadBot(ctx context.Context) error {
	s.Stop()
	if s.cfg.DemoMode {
		return nil
	}

	st, token, configured := s.loadStoredConfig(ctx)
	if !configured || !st.Enabled || token == "" {
		return nil
	}

	pref := tele.Settings{
		Token:  token,
		Client: s.guard.HTTPClient(35 * time.Second),
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}
	bot, err := tele.NewBot(pref)
	if err != nil {
		return fmt.Errorf("init telegram bot: %w", err)
	}

	if bot.Me != nil && bot.Me.Username != "" && bot.Me.Username != st.BotUsername {
		st.BotUsername = bot.Me.Username
		if b, mErr := json.Marshal(st); mErr == nil {
			_, _ = s.db.NewUpdate().
				Model((*model.SystemSettingRow)(nil)).
				Set("value_json = ?", string(b)).
				Set("updated_at = ?", time.Now().UTC().Format(time.RFC3339)).
				Where("key = ?", tgSystemSettingKey).
				Exec(ctx)
		}
	}

	s.registerHandlers(bot)

	s.mu.Lock()
	s.bot = bot
	s.webhookSec = st.WebhookSecret
	if st.Mode == "polling" {
		s.polling = true
		go bot.Start()
	} else if st.Mode == "webhook" && st.WebhookBaseURL != "" && st.WebhookSecret != "" {
		whURL := strings.TrimRight(st.WebhookBaseURL, "/") + "/api/public/telegram-webhook/" + st.WebhookSecret
		_ = bot.SetWebhook(&tele.Webhook{
			Endpoint: &tele.WebhookEndpoint{PublicURL: whURL},
		})
	}
	s.mu.Unlock()
	return nil
}

// HandleWebhookUpdate processes incoming Telegram webhook updates after constant-time secret verification.
func (s *TelegramService) HandleWebhookUpdate(_ context.Context, providedSecret string, rawBody []byte) error {
	s.mu.Lock()
	bot := s.bot
	expected := s.webhookSec
	s.mu.Unlock()

	if bot == nil || expected == "" {
		return ledger.NewError(http.StatusServiceUnavailable, "BOT_NOT_ACTIVE", "Telegram Webhook 未启用")
	}
	if subtle.ConstantTimeCompare([]byte(providedSecret), []byte(expected)) != 1 {
		return ledger.NewError(http.StatusUnauthorized, "INVALID_WEBHOOK_SECRET", "Telegram Webhook 密钥校验失败")
	}

	var upd tele.Update
	if err := json.Unmarshal(rawBody, &upd); err != nil {
		return ledger.NewError(http.StatusBadRequest, "INVALID_UPDATE_JSON", "无效的 Telegram Update 负载")
	}
	bot.ProcessUpdate(upd)
	return nil
}

func (s *TelegramService) registerHandlers(bot *tele.Bot) {
	bot.Handle("/start", func(c tele.Context) error {
		return c.Send("👋 欢迎使用 Renewa 智能订阅与 VPS 资产助手！\n\n• 在 Web「设置 → TG/邮箱接入」生成绑定码并发送 `/bind <绑定码>` 完成绑定\n• 直接转发付款截图或账单文字即可自动生成待确认入库卡片\n• 发送 `/upcoming` 查看近期续费，发送 `/vps` 查看主机在线率与剩余价值")
	})

	bot.Handle("/bind", func(c tele.Context) error {
		code := strings.TrimSpace(c.Message().Payload)
		if code == "" {
			return c.Send("用法：`/bind <8位绑定码>`（请在 Renewa Web 设置页生成）")
		}
		chatID := strconv.FormatInt(c.Chat().ID, 10)
		var tgUID, tgUname *string
		if c.Sender() != nil {
			uid := strconv.FormatInt(c.Sender().ID, 10)
			tgUID = &uid
			if c.Sender().Username != "" {
				un := c.Sender().Username
				tgUname = &un
			}
		}
		_, err := s.RedeemBindCode(context.Background(), code, chatID, tgUID, tgUname)
		if err != nil {
			return c.Send("❌ 绑定失败：" + err.Error())
		}
		return c.Send("✅ Telegram 绑定成功！现在你可以直接转发账单截图或 PDF 发票，或发送 `/upcoming`、`/vps` 查询近期续费与服务器状态。")
	})

	bot.Handle("/upcoming", func(c tele.Context) error {
		userID, err := s.resolveBoundUserID(context.Background(), strconv.FormatInt(c.Chat().ID, 10))
		if err != nil {
			return c.Send("请先在 Web 设置页生成绑定码并发送 `/bind <绑定码>` 绑定账号。")
		}
		res, err := s.agent.Chat(context.Background(), userID, agent.ChatInput{
			Messages: []agent.ChatMessage{{Role: "user", Content: "未来30天有哪些即将续费的资产？"}},
		}, nil)
		if err != nil {
			return c.Send("查询失败：" + err.Error())
		}
		return c.Send("📅 " + res.Reply)
	})

	bot.Handle("/vps", func(c tele.Context) error {
		userID, err := s.resolveBoundUserID(context.Background(), strconv.FormatInt(c.Chat().ID, 10))
		if err != nil {
			return c.Send("请先发送 `/bind <绑定码>` 绑定 Renewa 账号。")
		}
		res, err := s.agent.Chat(context.Background(), userID, agent.ChatInput{
			Messages: []agent.ChatMessage{{Role: "user", Content: "查一下我的 VPS 在线状态和剩余价值"}},
		}, nil)
		if err != nil {
			return c.Send("查询失败：" + err.Error())
		}
		return c.Send("🖥 " + res.Reply)
	})

	bot.Handle(tele.OnPhoto, func(c tele.Context) error {
		userID, err := s.resolveBoundUserID(context.Background(), strconv.FormatInt(c.Chat().ID, 10))
		if err != nil {
			return c.Send("请先发送 `/bind <绑定码>` 绑定账号后再转发账单截图。")
		}
		photo := c.Message().Photo
		if photo == nil {
			return nil
		}
		rc, err := bot.File(&photo.File)
		if err != nil {
			return c.Send("下载图片失败：" + err.Error())
		}
		rawBytes, rErr := io.ReadAll(io.LimitReader(rc, 6*1024*1024))
		_ = rc.Close()
		if rErr != nil {
			return c.Send("读取图片失败：" + rErr.Error())
		}

		b64 := base64.StdEncoding.EncodeToString(rawBytes)
		props, err := s.agent.IngestMultimodal(context.Background(), userID, agent.IngestInput{
			Source: "telegram",
			Text:   c.Message().Caption,
			Images: []agent.ChatAttachment{
				{ImageBase64: b64, MIMEType: "image/jpeg"},
			},
		})
		if err != nil {
			return c.Send("解析图片失败：" + err.Error())
		}
		return sendProposalsToTelegram(c, props)
	})

	bot.Handle(tele.OnDocument, func(c tele.Context) error {
		userID, err := s.resolveBoundUserID(context.Background(), strconv.FormatInt(c.Chat().ID, 10))
		if err != nil {
			return c.Send("请先发送 `/bind <绑定码>` 绑定账号后再转发 PDF 账单或原图文件。")
		}
		doc := c.Message().Document
		if doc == nil {
			return nil
		}
		fileName := strings.TrimSpace(doc.FileName)
		lowerName := strings.ToLower(fileName)
		mimeType := strings.ToLower(strings.TrimSpace(doc.MIME))

		isPDF := mimeType == "application/pdf" || strings.HasSuffix(lowerName, ".pdf")
		isImage := mimeType == "image/png" || mimeType == "image/jpeg" || mimeType == "image/webp" || mimeType == "image/gif" ||
			strings.HasSuffix(lowerName, ".png") || strings.HasSuffix(lowerName, ".jpg") || strings.HasSuffix(lowerName, ".jpeg") || strings.HasSuffix(lowerName, ".webp")

		if !isPDF && !isImage {
			return c.Send("暂仅支持识别 PDF 电子账单（.pdf）或图片原图文件（PNG / JPG / WebP）。")
		}
		const maxDocBytes = 15 * 1024 * 1024
		if doc.FileSize > maxDocBytes {
			return c.Send("账单附件大小不能超过 15 MiB。")
		}

		rc, err := bot.File(&doc.File)
		if err != nil {
			return c.Send("下载附件失败：" + err.Error())
		}
		rawBytes, rErr := io.ReadAll(io.LimitReader(rc, maxDocBytes+1))
		_ = rc.Close()
		if rErr != nil {
			return c.Send("读取附件失败：" + rErr.Error())
		}
		if len(rawBytes) > maxDocBytes {
			return c.Send("账单附件大小不能超过 15 MiB。")
		}

		b64 := base64.StdEncoding.EncodeToString(rawBytes)
		ingestIn := agent.IngestInput{
			Source: "telegram",
			Text:   c.Message().Caption,
		}
		if isPDF {
			ingestIn.PDFs = []agent.PDFAttachment{
				{Name: fileName, Base64: b64},
			}
		} else {
			resolvedMime := mimeType
			if !strings.HasPrefix(resolvedMime, "image/") {
				resolvedMime = "image/png"
				if strings.HasSuffix(lowerName, ".jpg") || strings.HasSuffix(lowerName, ".jpeg") {
					resolvedMime = "image/jpeg"
				} else if strings.HasSuffix(lowerName, ".webp") {
					resolvedMime = "image/webp"
				}
			}
			ingestIn.Images = []agent.ChatAttachment{
				{Name: fileName, ImageBase64: b64, MIMEType: resolvedMime},
			}
		}

		props, err := s.agent.IngestMultimodal(context.Background(), userID, ingestIn)
		if err != nil {
			return c.Send("解析账单附件失败：" + err.Error())
		}
		return sendProposalsToTelegram(c, props)
	})

	bot.Handle(tele.OnText, func(c tele.Context) error {
		text := strings.TrimSpace(c.Text())
		if text == "" || strings.HasPrefix(text, "/") {
			return nil
		}
		userID, err := s.resolveBoundUserID(context.Background(), strconv.FormatInt(c.Chat().ID, 10))
		if err != nil {
			return c.Send("请先在 Renewa Web 设置页生成绑定码，并发送 `/bind <绑定码>` 完成绑定。")
		}

		lower := strings.ToLower(text)
		isQuery := strings.HasSuffix(text, "?") || strings.HasSuffix(text, "？") ||
			strings.Contains(lower, "多少") || strings.Contains(lower, "哪些") || strings.Contains(lower, "查")
		if isQuery {
			res, qErr := s.agent.Chat(context.Background(), userID, agent.ChatInput{
				Messages: []agent.ChatMessage{{Role: "user", Content: text}},
			}, nil)
			if qErr != nil {
				return c.Send("请求失败：" + qErr.Error())
			}
			if len(res.Proposals) > 0 {
				return sendProposalsToTelegram(c, res.Proposals)
			}
			return c.Send(res.Reply)
		}

		props, err := s.agent.IngestMultimodal(context.Background(), userID, agent.IngestInput{
			Source: "telegram",
			Text:   text,
		})
		if err != nil {
			return c.Send("解析失败：" + err.Error())
		}
		return sendProposalsToTelegram(c, props)
	})

	bot.Handle(tele.OnCallback, func(c tele.Context) error {
		cb := c.Callback()
		if cb == nil {
			return nil
		}
		userID, err := s.resolveBoundUserID(context.Background(), strconv.FormatInt(c.Chat().ID, 10))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "当前会话未绑定账号", ShowAlert: true})
		}

		data := strings.TrimSpace(strings.TrimPrefix(cb.Data, "\f"))
		parts := strings.SplitN(data, ":", 2)
		if len(parts) != 2 {
			return c.Respond(&tele.CallbackResponse{Text: "无效的操作指令"})
		}
		action, propID := parts[0], parts[1]

		switch action {
		case "approve":
			prop, _, aErr := s.agent.ApproveProposal(context.Background(), userID, propID, nil)
			if aErr != nil {
				return c.Respond(&tele.CallbackResponse{Text: "入库失败：" + aErr.Error(), ShowAlert: true})
			}
			_ = c.Respond(&tele.CallbackResponse{Text: "已确认入库并保存图标！"})
			return c.Edit(fmt.Sprintf("✅ 已确认入库：%s\n提案 ID: %s", prop.ReasoningSummary, prop.ID))

		case "reject":
			prop, rErr := s.agent.RejectProposal(context.Background(), userID, propID)
			if rErr != nil {
				return c.Respond(&tele.CallbackResponse{Text: "操作失败：" + rErr.Error(), ShowAlert: true})
			}
			_ = c.Respond(&tele.CallbackResponse{Text: "已忽略该提案"})
			return c.Edit(fmt.Sprintf("🗑 已忽略提案：%s (%s)", prop.ReasoningSummary, prop.ID))
		}
		return nil
	})
}

func sendProposalsToTelegram(c tele.Context, props []model.AgentProposal) error {
	if len(props) == 0 {
		return c.Send("未识别到可入库的账单或资产信息。")
	}
	for _, p := range props {
		markup := &tele.ReplyMarkup{}
		markup.InlineKeyboard = [][]tele.InlineButton{
			{
				{Text: "✅ 确认保存", Data: "approve:" + p.ID},
				{Text: "❌ 忽略", Data: "reject:" + p.ID},
			},
		}
		msg := fmt.Sprintf("📥 *待确认账单* (`%s`)\n类型：`%s`\n内容：%s\n\n确认无误后点击下方按钮即可保存（如需更换图标可在网页端「待确认」页面切换）：",
			p.ID, p.ActionType, p.ReasoningSummary)
		if err := c.Send(msg, markup); err != nil {
			return err
		}
	}
	return nil
}
