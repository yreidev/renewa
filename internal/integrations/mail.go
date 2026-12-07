package integrations

import (
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/jhillyerd/enmime"
	"github.com/renewa/renewa/internal/agent"
	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/renewa/renewa/internal/notify"
	"github.com/uptrace/bun"
)

type CreateMailSourceInput struct {
	Name    string         `json:"name"`
	Config  map[string]any `json:"config"`
	Enabled *bool          `json:"enabled,omitempty"`
}

type MailService struct {
	db       *bun.DB
	key      []byte
	cfg      config.Config
	guard    *netguard.Guard
	agent    *agent.Service
	notifier *notify.Service
}

func NewMailService(
	bundb *bun.DB,
	encKey []byte,
	cfg config.Config,
	guard *netguard.Guard,
	agentSvc *agent.Service,
	notifier *notify.Service,
) *MailService {
	return &MailService{
		db:       bundb,
		key:      encKey,
		cfg:      cfg,
		guard:    guard,
		agent:    agentSvc,
		notifier: notifier,
	}
}

func (s *MailService) rowToMailSource(r model.MailSourceRow) model.MailSource {
	rawCfg := map[string]any{}
	_ = db.DecryptJSON(s.key, r.EncryptedConfig, r.UserID, &rawCfg)
	return model.MailSource{
		ID:           r.ID,
		UserID:       r.UserID,
		Type:         r.Type,
		Name:         r.Name,
		MaskedConfig: db.RedactMap(rawCfg),
		LastUID:      r.LastUID,
		LastPolledAt: r.LastPolledAt,
		LastError:    r.LastError,
		Enabled:      r.Enabled,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

func (s *MailService) ListSources(ctx context.Context, userID string) ([]model.MailSource, error) {
	var rows []model.MailSourceRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("created_at DESC").Scan(ctx); err != nil {
		return nil, err
	}
	out := make([]model.MailSource, len(rows))
	for i, r := range rows {
		out[i] = s.rowToMailSource(r)
	}
	return out, nil
}

func (s *MailService) validateMailConfig(ctx context.Context, cfg map[string]any) (string, error) {
	srcType, _ := cfg["type"].(string)
	switch srcType {
	case "imap":
		host, _ := cfg["host"].(string)
		user, _ := cfg["username"].(string)
		pass, _ := cfg["password"].(string)
		if strings.TrimSpace(host) == "" || strings.TrimSpace(user) == "" || strings.TrimSpace(pass) == "" {
			return "", ledger.NewError(http.StatusBadRequest, "INVALID_IMAP_CONFIG", "请完整填写 IMAP 服务器、账号与密码")
		}
		if err := s.guard.ValidateTarget(ctx, host); err != nil {
			return "", ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
		}
		return "imap", nil

	case "webhook":
		sec, _ := cfg["webhookSecret"].(string)
		if len(strings.TrimSpace(sec)) < 16 {
			return "", ledger.NewError(http.StatusBadRequest, "WEAK_WEBHOOK_SECRET", "入站邮件 Webhook 密钥长度至少需要 16 位")
		}
		return "webhook", nil

	default:
		return "", ledger.NewError(http.StatusBadRequest, "INVALID_MAIL_SOURCE_TYPE", "不支持的邮件源类型")
	}
}

func (s *MailService) CreateSource(ctx context.Context, userID string, in CreateMailSourceInput) (model.MailSource, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return model.MailSource{}, ledger.NewError(http.StatusBadRequest, "INVALID_NAME", "请填写邮件源名称")
	}
	srcType, err := s.validateMailConfig(ctx, in.Config)
	if err != nil {
		return model.MailSource{}, err
	}
	enc, err := db.EncryptJSON(s.key, in.Config, userID)
	if err != nil {
		return model.MailSource{}, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	now := time.Now().UTC().Format(time.RFC3339)
	row := model.MailSourceRow{
		ID:              db.GenerateID("mls"),
		UserID:          userID,
		Type:            srcType,
		Name:            name,
		EncryptedConfig: enc,
		Enabled:         enabled,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return model.MailSource{}, err
	}
	return s.rowToMailSource(row), nil
}

func (s *MailService) UpdateSource(ctx context.Context, userID, sourceID string, patch map[string]any) (model.MailSource, error) {
	var row model.MailSourceRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", sourceID, userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.MailSource{}, ledger.NewError(http.StatusNotFound, "MAIL_SOURCE_NOT_FOUND", "邮件源不存在")
		}
		return model.MailSource{}, err
	}
	if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
		row.Name = strings.TrimSpace(v)
	}
	if v, ok := patch["enabled"].(bool); ok {
		row.Enabled = v
	}
	if cfgMap, ok := patch["config"].(map[string]any); ok {
		srcType, err := s.validateMailConfig(ctx, cfgMap)
		if err != nil {
			return model.MailSource{}, err
		}
		enc, err := db.EncryptJSON(s.key, cfgMap, userID)
		if err != nil {
			return model.MailSource{}, err
		}
		row.Type = srcType
		row.EncryptedConfig = enc
	}
	row.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.NewUpdate().Model(&row).WherePK().Exec(ctx); err != nil {
		return model.MailSource{}, err
	}
	return s.rowToMailSource(row), nil
}

func (s *MailService) DeleteSource(ctx context.Context, userID, sourceID string) error {
	res, err := s.db.NewDelete().Model((*model.MailSourceRow)(nil)).Where("id = ? AND user_id = ?", sourceID, userID).Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ledger.NewError(http.StatusNotFound, "MAIL_SOURCE_NOT_FOUND", "邮件源不存在")
	}
	return nil
}

// PollSource incrementally fetches unread/newer billing emails over IMAP and generates pending proposals.
func (s *MailService) PollSource(ctx context.Context, userID, sourceID string) (map[string]any, error) {
	var row model.MailSourceRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND user_id = ?", sourceID, userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ledger.NewError(http.StatusNotFound, "MAIL_SOURCE_NOT_FOUND", "邮件源不存在")
		}
		return nil, err
	}
	if row.Type != "imap" {
		return nil, ledger.NewError(http.StatusBadRequest, "NOT_IMAP_SOURCE", "仅 IMAP 类型邮件源支持主动拉取")
	}
	if s.cfg.DemoMode {
		now := time.Now().UTC().Format(time.RFC3339)
		row.LastPolledAt = &now
		_, _ = s.db.NewUpdate().Model(&row).Column("last_polled_at").WherePK().Exec(ctx)
		return map[string]any{
			"polled":           0,
			"createdProposals": 0,
			"message":          "演示模式下已模拟完成 IMAP 轮询检查（未向外网发起真实连接）",
		}, nil
	}
	return s.pollImapRow(ctx, row)
}

// PollAllEnabledImap runs scheduled IMAP polling across all active IMAP mail sources.
func (s *MailService) PollAllEnabledImap(ctx context.Context) {
	if s.cfg.DemoMode {
		return
	}
	var rows []model.MailSourceRow
	if err := s.db.NewSelect().Model(&rows).Where("type = 'imap' AND enabled = 1").Scan(ctx); err != nil {
		return
	}
	for _, r := range rows {
		_, _ = s.pollImapRow(ctx, r)
	}
}

func (s *MailService) pollImapRow(ctx context.Context, row model.MailSourceRow) (map[string]any, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	recordErr := func(err error) (map[string]any, error) {
		msg := err.Error()
		row.LastPolledAt = &now
		row.LastError = &msg
		row.UpdatedAt = now
		_, _ = s.db.NewUpdate().Model(&row).Column("last_polled_at", "last_error", "updated_at").WherePK().Exec(ctx)
		return nil, ledger.NewError(http.StatusBadGateway, "IMAP_POLL_FAILED", "IMAP 拉取失败: "+msg)
	}

	cfg := map[string]any{}
	if err := db.DecryptJSON(s.key, row.EncryptedConfig, row.UserID, &cfg); err != nil {
		return recordErr(err)
	}
	host, _ := cfg["host"].(string)
	host = strings.TrimSpace(host)
	if err := s.guard.ValidateTarget(ctx, host); err != nil {
		return recordErr(err)
	}

	port := 993
	if p, ok := cfg["port"].(float64); ok && p > 0 {
		port = int(p)
	}
	secure := true
	if sec, ok := cfg["secure"].(bool); ok {
		secure = sec
	}
	username, _ := cfg["username"].(string)
	password, _ := cfg["password"].(string)
	mailbox, _ := cfg["mailbox"].(string)
	if strings.TrimSpace(mailbox) == "" {
		mailbox = "INBOX"
	}

	senderFilters := toStringSlice(cfg["senderFilter"])
	keywords := toStringSlice(cfg["subjectKeywords"])
	if len(keywords) == 0 {
		keywords = []string{"invoice", "receipt", "renewal", "billing", "order", "账单", "续费", "发票"}
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	imapOpts := &imapclient.Options{
		Dialer:    s.guard.Dialer(15 * time.Second),
		TLSConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
	}

	var client *imapclient.Client
	var err error
	if secure {
		client, err = imapclient.DialTLS(addr, imapOpts)
	} else {
		client, err = imapclient.DialStartTLS(addr, imapOpts)
	}
	if err != nil {
		return recordErr(err)
	}
	defer client.Close()

	if err := client.Login(username, password).Wait(); err != nil {
		return recordErr(err)
	}
	defer client.Logout()

	mbox, err := client.Select(mailbox, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return recordErr(err)
	}
	if mbox.NumMessages == 0 {
		row.LastPolledAt = &now
		row.LastError = nil
		_, _ = s.db.NewUpdate().Model(&row).Column("last_polled_at", "last_error").WherePK().Exec(ctx)
		return map[string]any{"polled": 0, "createdProposals": 0, "message": "邮箱中暂无邮件"}, nil
	}

	var fetchSet imap.NumSet
	if row.LastUID != nil && *row.LastUID > 0 {
		var uidSet imap.UIDSet
		uidSet.AddRange(imap.UID(*row.LastUID+1), 0) // <lastUID+1>:*
		fetchSet = uidSet
	} else {
		// Initial poll: inspect at most the latest 10 messages
		startSeq := uint32(1)
		if mbox.NumMessages > 10 {
			startSeq = mbox.NumMessages - 9
		}
		var seqSet imap.SeqSet
		seqSet.AddRange(startSeq, mbox.NumMessages)
		fetchSet = seqSet
	}

	bodySec := &imap.FetchItemBodySection{Peek: true}
	fetchOpts := &imap.FetchOptions{
		UID:         true,
		Envelope:    true,
		BodySection: []*imap.FetchItemBodySection{bodySec},
	}

	msgs, err := client.Fetch(fetchSet, fetchOpts).Collect()
	if err != nil {
		return recordErr(err)
	}

	maxUID := int64(0)
	if row.LastUID != nil {
		maxUID = *row.LastUID
	}
	polledCnt := 0
	createdCnt := 0

	for _, msg := range msgs {
		uidVal := int64(msg.UID)
		if row.LastUID != nil && uidVal <= *row.LastUID {
			continue
		}
		if uidVal > maxUID {
			maxUID = uidVal
		}
		if len(msg.BodySection) == 0 || len(msg.BodySection[0].Bytes) == 0 {
			continue
		}

		rawBytes := msg.BodySection[0].Bytes
		env, pErr := enmime.ReadEnvelope(bytes.NewReader(rawBytes))
		subj := ""
		from := ""
		if pErr == nil && env != nil {
			subj = env.GetHeader("Subject")
			from = env.GetHeader("From")
		} else if msg.Envelope != nil {
			subj = msg.Envelope.Subject
		}

		if !matchesMailFilter(from, subj, senderFilters, keywords) {
			continue
		}
		polledCnt++
		if polledCnt > 12 {
			break
		}

		props, iErr := s.agent.IngestMultimodal(ctx, row.UserID, agent.IngestInput{
			Source:   "imap",
			RawEmail: string(rawBytes),
		})
		if iErr == nil {
			createdCnt += len(props)
		}
	}

	row.LastUID = &maxUID
	row.LastPolledAt = &now
	row.LastError = nil
	row.UpdatedAt = now
	_, _ = s.db.NewUpdate().Model(&row).Column("last_uid", "last_polled_at", "last_error", "updated_at").WherePK().Exec(ctx)

	if createdCnt > 0 && s.notifier != nil {
		_ = s.notifier.NotifyUser(ctx, notify.NotifyPayload{
			UserID:    row.UserID,
			EventType: "new_agent_proposal",
			Title:     fmt.Sprintf("收到 %d 条新账单邮件待确认提案", createdCnt),
			Body:      fmt.Sprintf("邮件源「%s」提取到 %d 条新提案，请前往 Renewa 待确认收件箱审核入库。", row.Name, createdCnt),
			DedupeKey: fmt.Sprintf("imap:%s:%d", row.ID, maxUID),
		})
	}

	return map[string]any{
		"polled":           polledCnt,
		"createdProposals": createdCnt,
		"message":          fmt.Sprintf("扫描匹配 %d 封账单邮件，新增 %d 条待确认提案", polledCnt, createdCnt),
	}, nil
}

// HandleInboundWebhook verifies constant-time webhook secret and parses forwarded emails into pending proposals.
func (s *MailService) HandleInboundWebhook(ctx context.Context, sourceID, providedSecret string, rawBody []byte) (map[string]any, error) {
	var row model.MailSourceRow
	if err := s.db.NewSelect().Model(&row).Where("id = ? AND type = 'webhook' AND enabled = 1", sourceID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ledger.NewError(http.StatusNotFound, "MAIL_SOURCE_NOT_FOUND", "未找到启用中的入站邮件 Webhook 源")
		}
		return nil, err
	}

	cfg := map[string]any{}
	if err := db.DecryptJSON(s.key, row.EncryptedConfig, row.UserID, &cfg); err != nil {
		return nil, err
	}
	expectedSec, _ := cfg["webhookSecret"].(string)
	if expectedSec == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(providedSecret)), []byte(strings.TrimSpace(expectedSec))) != 1 {
		return nil, ledger.NewError(http.StatusUnauthorized, "INVALID_WEBHOOK_SECRET", "入站邮件 Webhook 密钥无效")
	}

	allowedSenders := toStringSlice(cfg["allowedSenders"])

	var jsonBody struct {
		From     string `json:"from"`
		Subject  string `json:"subject"`
		Text     string `json:"text"`
		HTML     string `json:"html"`
		RawEmail string `json:"rawEmail"`
	}

	var ingestIn agent.IngestInput
	ingestIn.Source = "webhook"
	senderToCheck := ""

	if json.Unmarshal(rawBody, &jsonBody) == nil && (jsonBody.RawEmail != "" || jsonBody.Text != "" || jsonBody.HTML != "" || jsonBody.Subject != "") {
		senderToCheck = jsonBody.From
		if jsonBody.RawEmail != "" {
			ingestIn.RawEmail = jsonBody.RawEmail
		} else {
			combined := fmt.Sprintf("From: %s\nSubject: %s\n\n%s\n%s", jsonBody.From, jsonBody.Subject, jsonBody.Text, jsonBody.HTML)
			ingestIn.Text = combined
		}
	} else {
		if env, err := enmime.ReadEnvelope(bytes.NewReader(rawBody)); err == nil && env != nil {
			senderToCheck = env.GetHeader("From")
		}
		ingestIn.RawEmail = string(rawBody)
	}

	if len(allowedSenders) > 0 && senderToCheck != "" {
		matched := false
		lowerFrom := strings.ToLower(senderToCheck)
		for _, allow := range allowedSenders {
			if strings.Contains(lowerFrom, strings.ToLower(allow)) {
				matched = true
				break
			}
		}
		if !matched {
			return nil, ledger.NewError(http.StatusForbidden, "SENDER_NOT_ALLOWED", "发件人不在白名单中")
		}
	}

	props, err := s.agent.IngestMultimodal(ctx, row.UserID, ingestIn)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	row.LastPolledAt = &now
	row.LastError = nil
	_, _ = s.db.NewUpdate().Model(&row).Column("last_polled_at", "last_error").WherePK().Exec(ctx)

	if len(props) > 0 && s.notifier != nil {
		_ = s.notifier.NotifyUser(ctx, notify.NotifyPayload{
			UserID:    row.UserID,
			EventType: "new_agent_proposal",
			Title:     fmt.Sprintf("Webhook 收到 %d 条新账单提案", len(props)),
			Body:      fmt.Sprintf("入站邮件源「%s」已生成 %d 条待确认提案。", row.Name, len(props)),
		})
	}

	return map[string]any{
		"ok":               true,
		"createdProposals": len(props),
	}, nil
}

func toStringSlice(v any) []string {
	out := []string{}
	switch arr := v.(type) {
	case []string:
		for _, s := range arr {
			if strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []any:
		for _, item := range arr {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}

func matchesMailFilter(from, subject string, senderFilters, keywords []string) bool {
	if len(senderFilters) > 0 {
		ok := false
		lf := strings.ToLower(from)
		for _, sf := range senderFilters {
			if strings.Contains(lf, strings.ToLower(sf)) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if len(keywords) == 0 {
		return true
	}
	ls := strings.ToLower(subject)
	for _, kw := range keywords {
		if strings.Contains(ls, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}
