package agent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/cloudwego/eino-ext/components/model/gemini"
	"github.com/cloudwego/eino-ext/components/model/openai"
	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/icons"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/renewa/renewa/internal/netguard"
	"github.com/renewa/renewa/internal/notify"
	"github.com/uptrace/bun"
	"google.golang.org/genai"
)

// ErrNoActiveModel indicates the user has not configured or enabled an AI BYOK provider.
var ErrNoActiveModel = errors.New("ai model not configured or disabled")

// AiConfigDTO matches the frontend AiConfig contract with non-null string fields and masked secret.
type AiConfigDTO struct {
	ID           string  `json:"id"`
	UserID       string  `json:"userId"`
	ProviderType string  `json:"providerType"`
	BaseURL      *string `json:"baseUrl"`
	MaskedAPIKey string  `json:"maskedApiKey"`
	HasAPIKey    bool    `json:"hasApiKey"`
	ChatModel    string  `json:"chatModel"`
	VisionModel  string  `json:"visionModel"`
	Enabled      bool    `json:"enabled"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
}

// UpsertAiConfigInput represents PUT /api/agent/config input.
type UpsertAiConfigInput struct {
	ProviderType string  `json:"providerType"`
	BaseURL      *string `json:"baseUrl"`
	APIKey       *string `json:"apiKey"`
	ChatModel    string  `json:"chatModel"`
	VisionModel  string  `json:"visionModel"`
	Enabled      *bool   `json:"enabled"`
}

// Service coordinates BYOK LLM models, Human-in-the-loop proposals, multimodal ingestion, Copilot chat, and Watchdog scans.
type Service struct {
	db       *bun.DB
	key      []byte
	cfg      config.Config
	guard    *netguard.Guard
	assets   *ledger.AssetService
	rates    *ledger.RateService
	icons    *icons.Service
	notifier *notify.Service

	// ModelOverride allows deterministic injection of a mock Eino ToolCallingChatModel in unit/integration tests.
	ModelOverride func(ctx context.Context, userID string, forVision bool) (einomodel.ToolCallingChatModel, string, error)
}

func NewService(
	bundb *bun.DB,
	encKey []byte,
	cfg config.Config,
	guard *netguard.Guard,
	assets *ledger.AssetService,
	rates *ledger.RateService,
	iconSvc *icons.Service,
	notifier *notify.Service,
) *Service {
	return &Service{
		db:       bundb,
		key:      encKey,
		cfg:      cfg,
		guard:    guard,
		assets:   assets,
		rates:    rates,
		icons:    iconSvc,
		notifier: notifier,
	}
}

func (s *Service) rowToAiConfigDTO(row model.AiConfigRow) *AiConfigDTO {
	plain, err := db.DecryptSecret(s.key, row.EncryptedAPIKey, row.UserID)
	masked := ""
	hasKey := false
	if err == nil && strings.TrimSpace(plain) != "" {
		masked = db.MaskSecret(plain)
		hasKey = true
	}
	vision := row.ChatModel
	if row.VisionModel != nil && strings.TrimSpace(*row.VisionModel) != "" {
		vision = strings.TrimSpace(*row.VisionModel)
	}
	return &AiConfigDTO{
		ID:           "aic_" + row.UserID,
		UserID:       row.UserID,
		ProviderType: row.ProviderType,
		BaseURL:      row.BaseURL,
		MaskedAPIKey: masked,
		HasAPIKey:    hasKey,
		ChatModel:    row.ChatModel,
		VisionModel:  vision,
		Enabled:      row.Enabled,
		CreatedAt:    row.UpdatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
}

// GetAiConfig returns the masked BYOK configuration for userID, or nil when none is saved.
func (s *Service) GetAiConfig(ctx context.Context, userID string) (*AiConfigDTO, error) {
	var row model.AiConfigRow
	err := s.db.NewSelect().Model(&row).Where("user_id = ?", userID).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return s.rowToAiConfigDTO(row), nil
}

// UpsertAiConfig validates, encrypts, and stores the user's BYOK AI provider settings.
func (s *Service) UpsertAiConfig(ctx context.Context, userID string, in UpsertAiConfigInput) (*AiConfigDTO, error) {
	provider := strings.TrimSpace(in.ProviderType)
	switch provider {
	case "openai", "anthropic", "gemini", "openai_compatible":
	default:
		return nil, ledger.NewError(http.StatusBadRequest, "INVALID_PROVIDER", "不支持的模型提供商类型")
	}

	chatModel := strings.TrimSpace(in.ChatModel)
	if chatModel == "" {
		return nil, ledger.NewError(http.StatusBadRequest, "INVALID_MODEL", "请填写 Chat Model 名称")
	}
	visionModel := strings.TrimSpace(in.VisionModel)
	if visionModel == "" {
		visionModel = chatModel
	}

	var baseURLPtr *string
	if in.BaseURL != nil && strings.TrimSpace(*in.BaseURL) != "" {
		trimmedURL := strings.TrimRight(strings.TrimSpace(*in.BaseURL), "/")
		if err := s.guard.ValidateTarget(ctx, trimmedURL); err != nil {
			return nil, ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
		}
		baseURLPtr = &trimmedURL
	} else if provider == "openai_compatible" {
		return nil, ledger.NewError(http.StatusBadRequest, "BASE_URL_REQUIRED", "OpenAI-Compatible 模式必须填写自定义 Base URL")
	}

	var existing model.AiConfigRow
	err := s.db.NewSelect().Model(&existing).Where("user_id = ?", userID).Scan(ctx)
	hasExisting := err == nil

	var encryptedKey string
	if in.APIKey != nil && strings.TrimSpace(*in.APIKey) != "" {
		enc, encErr := db.EncryptSecret(s.key, strings.TrimSpace(*in.APIKey), userID)
		if encErr != nil {
			return nil, encErr
		}
		encryptedKey = enc
	} else if hasExisting && existing.EncryptedAPIKey != "" {
		encryptedKey = existing.EncryptedAPIKey
	} else {
		return nil, ledger.NewError(http.StatusBadRequest, "API_KEY_REQUIRED", "首次保存请提供有效的 API Key")
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	now := time.Now().UTC().Format(time.RFC3339)
	row := model.AiConfigRow{
		UserID:          userID,
		ProviderType:    provider,
		BaseURL:         baseURLPtr,
		EncryptedAPIKey: encryptedKey,
		ChatModel:       chatModel,
		VisionModel:     &visionModel,
		Enabled:         enabled,
		UpdatedAt:       now,
	}

	if hasExisting {
		_, err = s.db.NewUpdate().Model(&row).WherePK().Exec(ctx)
	} else {
		_, err = s.db.NewInsert().Model(&row).Exec(ctx)
	}
	if err != nil {
		return nil, err
	}
	return s.rowToAiConfigDTO(row), nil
}

// BuildChatModel instantiates an Eino ToolCallingChatModel for the user's configured provider.
func (s *Service) BuildChatModel(ctx context.Context, userID string, forVision bool) (einomodel.ToolCallingChatModel, string, error) {
	if s.ModelOverride != nil {
		return s.ModelOverride(ctx, userID, forVision)
	}
	if s.cfg.DemoMode {
		return nil, "", ErrNoActiveModel
	}

	var row model.AiConfigRow
	if err := s.db.NewSelect().Model(&row).Where("user_id = ?", userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", ErrNoActiveModel
		}
		return nil, "", err
	}
	if !row.Enabled {
		return nil, "", ErrNoActiveModel
	}

	apiKey, err := db.DecryptSecret(s.key, row.EncryptedAPIKey, userID)
	if err != nil || strings.TrimSpace(apiKey) == "" {
		return nil, "", ErrNoActiveModel
	}

	modelName := strings.TrimSpace(row.ChatModel)
	if forVision && row.VisionModel != nil && strings.TrimSpace(*row.VisionModel) != "" {
		modelName = strings.TrimSpace(*row.VisionModel)
	}

	if row.BaseURL != nil && strings.TrimSpace(*row.BaseURL) != "" {
		if err := s.guard.ValidateTarget(ctx, *row.BaseURL); err != nil {
			return nil, "", ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
		}
	}

	httpClient := s.guard.HTTPClient(45 * time.Second)
	temp := float32(0.2)

	switch row.ProviderType {
	case "openai", "openai_compatible":
		baseURL := ""
		if row.BaseURL != nil {
			baseURL = strings.TrimSpace(*row.BaseURL)
		}
		cm, cErr := openai.NewChatModel(ctx, &openai.ChatModelConfig{
			APIKey:      apiKey,
			BaseURL:     baseURL,
			Model:       modelName,
			HTTPClient:  httpClient,
			Temperature: &temp,
		})
		if cErr != nil {
			return nil, "", fmt.Errorf("init openai chat model: %w", cErr)
		}
		return cm, modelName, nil

	case "anthropic":
		cm, cErr := claude.NewChatModel(ctx, &claude.Config{
			APIKey:      apiKey,
			BaseURL:     row.BaseURL,
			Model:       modelName,
			MaxTokens:   2048,
			HTTPClient:  httpClient,
			Temperature: &temp,
		})
		if cErr != nil {
			return nil, "", fmt.Errorf("init claude chat model: %w", cErr)
		}
		return cm, modelName, nil

	case "gemini":
		httpOpts := genai.HTTPOptions{}
		if row.BaseURL != nil && strings.TrimSpace(*row.BaseURL) != "" {
			httpOpts.BaseURL = strings.TrimSpace(*row.BaseURL)
		}
		gClient, gErr := genai.NewClient(ctx, &genai.ClientConfig{
			APIKey:      apiKey,
			Backend:     genai.BackendGeminiAPI,
			HTTPClient:  httpClient,
			HTTPOptions: httpOpts,
		})
		if gErr != nil {
			return nil, "", fmt.Errorf("init gemini client: %w", gErr)
		}
		cm, cErr := gemini.NewChatModel(ctx, &gemini.Config{
			Client:      gClient,
			Model:       modelName,
			Temperature: &temp,
		})
		if cErr != nil {
			return nil, "", fmt.Errorf("init gemini chat model: %w", cErr)
		}
		return cm, modelName, nil

	default:
		return nil, "", fmt.Errorf("unsupported provider %s", row.ProviderType)
	}
}

// TestAiConfig performs a live round-trip health check against the user's configured LLM provider.
func (s *Service) TestAiConfig(ctx context.Context, userID string) (map[string]any, error) {
	if s.cfg.DemoMode && s.ModelOverride == nil {
		return map[string]any{
			"ok":        true,
			"latencyMs": 12,
			"model":     "demo-deterministic-engine",
			"message":   "演示模式下已启用内置确定性解析与模拟副驾，无需外部 Token",
		}, nil
	}

	var row model.AiConfigRow
	if err := s.db.NewSelect().Model(&row).Where("user_id = ?", userID).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ledger.NewError(http.StatusBadRequest, "AI_NOT_CONFIGURED", "请先保存 AI BYOK 模型配置再执行连通性测试")
		}
		return nil, err
	}

	// Temporarily build even if row.Enabled is false so user can test before enabling
	origEnabled := row.Enabled
	if !origEnabled && s.ModelOverride == nil {
		row.Enabled = true
		_, _ = s.db.NewUpdate().Model(&row).Column("enabled").WherePK().Exec(ctx)
		defer func() {
			row.Enabled = false
			_, _ = s.db.NewUpdate().Model(&row).Column("enabled").WherePK().Exec(context.Background())
		}()
	}

	start := time.Now()
	testCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	cm, modelName, err := s.BuildChatModel(testCtx, userID, false)
	if err != nil {
		return map[string]any{
			"ok":      false,
			"message": fmt.Sprintf("初始化模型失败: %v", err),
		}, nil
	}

	resp, err := cm.Generate(testCtx, []*schema.Message{
		schema.SystemMessage("You are a connectivity check endpoint. Reply strictly with 'OK'."),
		schema.UserMessage("Ping"),
	})
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return map[string]any{
			"ok":        false,
			"latencyMs": latency,
			"model":     modelName,
			"message":   fmt.Sprintf("模型请求失败: %v", err),
		}, nil
	}

	reply := strings.TrimSpace(resp.Content)
	if len(reply) > 80 {
		reply = reply[:80]
	}
	return map[string]any{
		"ok":        true,
		"latencyMs": latency,
		"model":     modelName,
		"message":   fmt.Sprintf("模型 %s 响应正常 (%s)", modelName, reply),
	}, nil
}
