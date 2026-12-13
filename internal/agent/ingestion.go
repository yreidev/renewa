package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
)

// IngestInput accepts multimodal inputs (single/multi images, PDFs, text, URLs, or MIME emails).
type IngestInput struct {
	Source         string           `json:"source"`
	Text           string           `json:"text"`
	ImageBase64    string           `json:"imageBase64"`
	MIMEType       string           `json:"mimeType"`
	Images         []ChatAttachment `json:"images,omitempty"`
	PDFs           []PDFAttachment  `json:"pdfs,omitempty"`
	URL            string           `json:"url"`
	RawEmail       string           `json:"rawEmail"`
	AttachmentPath *string          `json:"attachmentPath,omitempty"`
}

type extractedItem struct {
	SuggestedAction  string   `json:"suggestedAction"`
	MatchedAssetID   *string  `json:"matchedAssetId,omitempty"`
	Confidence       float64  `json:"confidence"`
	ReasoningSummary string   `json:"reasoningSummary"`
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	ProviderName     *string  `json:"providerName,omitempty"`
	Category         *string  `json:"category,omitempty"`
	Tags             []string `json:"tags,omitempty"`
	AmountMajor      *string  `json:"amountMajor,omitempty"`
	AmountMinor      *int64   `json:"amountMinor,omitempty"`
	Currency         string   `json:"currency"`
	BillingMode      string   `json:"billingMode"`
	CycleUnit        *string  `json:"cycleUnit,omitempty"`
	CycleCount       *int     `json:"cycleCount,omitempty"`
	StartedAt        *string  `json:"startedAt,omitempty"`
	NextRenewalAt    *string  `json:"nextRenewalAt,omitempty"`
	AutoRenew        *bool    `json:"autoRenew,omitempty"`
	CancelByAt       *string  `json:"cancelByAt,omitempty"`
	RenewalURL       *string  `json:"renewalUrl,omitempty"`
	IconKeywords     []string `json:"iconKeywords,omitempty"`
	Notes            *string  `json:"notes,omitempty"`
	VPS              *struct {
		IPAddress       *string  `json:"ipAddress,omitempty"`
		IPv6Address     *string  `json:"ipv6Address,omitempty"`
		RegionCode      *string  `json:"regionCode,omitempty"`
		Datacenter      *string  `json:"datacenter,omitempty"`
		RouteTags       []string `json:"routeTags,omitempty"`
		CPUCores        *float64 `json:"cpuCores,omitempty"`
		MemoryMB        *int     `json:"memoryMb,omitempty"`
		DiskGB          *int     `json:"diskGb,omitempty"`
		DiskType        *string  `json:"diskType,omitempty"`
		BandwidthMbps   *int     `json:"bandwidthMbps,omitempty"`
		TrafficLimitGB  *int     `json:"trafficLimitGb,omitempty"`
		TrafficResetDay *int     `json:"trafficResetDay,omitempty"`
		PanelURL        *string  `json:"panelUrl,omitempty"`
	} `json:"vps,omitempty"`
	Domain *struct {
		DomainName *string `json:"domainName,omitempty"`
		Registrar  *string `json:"registrar,omitempty"`
	} `json:"domain,omitempty"`
}

// IngestMultimodal parses unstructured text, screenshots, PDFs, URLs, or billing emails into pending proposals.
func (s *Service) IngestMultimodal(ctx context.Context, userID string, in IngestInput) ([]model.AgentProposal, error) {
	source := strings.TrimSpace(in.Source)
	if source == "" {
		source = "web_cmdk"
	}

	combinedParts := []string{}
	if strings.TrimSpace(in.Text) != "" {
		combinedParts = append(combinedParts, strings.TrimSpace(in.Text))
	}

	var emailImages []ChatAttachment
	if strings.TrimSpace(in.RawEmail) != "" {
		emailText, parsedImgs := parseRawEmailEnvelope(in.RawEmail)
		if emailText != "" {
			combinedParts = append(combinedParts, emailText)
		}
		emailImages = parsedImgs
	}

	pdfBlocks, scannedNoTextCount, pdfErr := resolvePDFTextBlocks(in.PDFs)
	if pdfErr != nil {
		return nil, pdfErr
	}
	if len(pdfBlocks) > 0 {
		combinedParts = append(combinedParts, pdfBlocks...)
	}

	if strings.TrimSpace(in.URL) != "" {
		if s.cfg.DemoMode {
			return nil, ledger.NewError(http.StatusForbidden, "DEMO_MODE_RESTRICTED", "演示模式下已禁止抓取外部网页，请直接粘贴账单文本、PDF 或截图")
		}
		pageText, err := s.fetchSafeWebpageText(ctx, strings.TrimSpace(in.URL))
		if err != nil {
			return nil, err
		}
		combinedParts = append(combinedParts, fmt.Sprintf("Source URL: %s\n%s", strings.TrimSpace(in.URL), pageText))
	}

	mergedImagesInput := make([]ChatAttachment, 0, len(in.Images)+len(emailImages))
	mergedImagesInput = append(mergedImagesInput, in.Images...)
	mergedImagesInput = append(mergedImagesInput, emailImages...)

	images, imgErr := collectNormalizedImages(in.ImageBase64, in.MIMEType, mergedImagesInput)
	if imgErr != nil {
		return nil, imgErr
	}
	hasImages := len(images) > 0
	combinedText := strings.TrimSpace(strings.Join(combinedParts, "\n\n"))

	if combinedText == "" && !hasImages {
		if scannedNoTextCount > 0 {
			return nil, ledger.NewError(
				http.StatusUnprocessableEntity,
				"SCANNED_PDF_NO_TEXT",
				"该 PDF 为纯扫描图片且无文字层；请通过 Web 页面上传（自动渲染页面交由视觉模型识别）或直接上传账单截图",
			)
		}
		return nil, ledger.NewError(http.StatusBadRequest, "EMPTY_INGEST_INPUT", "请提供文本、PDF 账单、账单邮件、网页链接或截图")
	}

	existingAssets, _, err := s.assets.ListAssets(ctx, userID, ledger.AssetFilter{})
	if err != nil {
		return nil, err
	}

	var extracted []extractedItem
	if llmItems, llmErr := s.extractWithModelTyped(ctx, userID, combinedText, images, existingAssets); llmErr == nil && len(llmItems) > 0 {
		extracted = llmItems
	} else if llmErr != nil && !errors.Is(llmErr, ErrNoActiveModel) && combinedText == "" {
		return nil, ledger.NewError(http.StatusBadGateway, "VISION_EXTRACT_FAILED", fmt.Sprintf("视觉模型解析截图失败: %v", llmErr))
	}

	if len(extracted) == 0 {
		extracted = s.deterministicExtractAssetsBatch(combinedText, strings.TrimSpace(in.URL), images)
	}

	rawExcerpt := combinedText
	if rawExcerpt == "" && hasImages {
		rawExcerpt = fmt.Sprintf("[账单图片 × %d 张]", len(images))
	}
	if len(rawExcerpt) > 4000 {
		rawExcerpt = rawExcerpt[:4000]
	}

	proposals := make([]model.AgentProposal, 0, len(extracted))
	for _, item := range extracted {
		prop, pErr := s.buildAndSaveProposalFromExtracted(ctx, userID, source, item, existingAssets, rawExcerpt, in.AttachmentPath)
		if pErr != nil {
			return nil, pErr
		}
		proposals = append(proposals, prop)
	}
	return proposals, nil
}

func (s *Service) extractWithModelTyped(
	ctx context.Context,
	userID, text string,
	images []ChatAttachment,
	existing []model.AssetEnriched,
) ([]extractedItem, error) {
	cm, _, err := s.BuildChatModel(ctx, userID, len(images) > 0)
	if err != nil {
		return nil, err
	}

	type compactExisting struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		Kind         string  `json:"kind"`
		ProviderName *string `json:"providerName,omitempty"`
		IPAddress    *string `json:"ipAddress,omitempty"`
		DomainName   *string `json:"domainName,omitempty"`
		AmountMinor  int64   `json:"amountMinor"`
		Currency     string  `json:"currency"`
		NextRenewal  *string `json:"nextRenewalAt,omitempty"`
	}
	snapshot := make([]compactExisting, 0, len(existing))
	for i, a := range existing {
		if i >= 60 {
			break
		}
		var ip, dom *string
		if a.VpsProfile != nil {
			ip = a.VpsProfile.IPAddress
		}
		if a.DomainProfile != nil {
			dom = &a.DomainProfile.DomainName
		}
		snapshot = append(snapshot, compactExisting{
			ID:           a.ID,
			Name:         a.Name,
			Kind:         a.Kind,
			ProviderName: a.ProviderName,
			IPAddress:    ip,
			DomainName:   dom,
			AmountMinor:  a.AmountMinor,
			Currency:     a.Currency,
			NextRenewal:  a.NextRenewalAt,
		})
	}
	existingJSON, _ := json.Marshal(snapshot)
	today := ledger.TodayInLocation(s.cfg.Location)

	sysPrompt := fmt.Sprintf(`You are Renewa's deterministic financial & infrastructure extraction engine.
Today's date is %s.
Extract all subscriptions, VPS servers, domains, or SSL certificates from the user's input (which may contain multiple screenshots, scanned PDF invoice pages, or extracted PDF invoice text).
If multiple images show pages of the SAME single invoice, merge them into one item; if multiple images or PDFs show DISTINCT subscriptions/servers, output one item per distinct asset.
Compare against the user's existing assets JSON below to detect renewals or updates (match by IP, domain, or provider+name):
EXISTING_ASSETS=%s

Respond ONLY with valid JSON matching this exact structure (no markdown commentary):
{
  "items": [
    {
      "suggestedAction": "create_asset" | "renew_asset" | "update_asset",
      "matchedAssetId": "ast_xxx or null",
      "confidence": 0.92,
      "reasoningSummary": "简短中文理由说明识别到的商家、价格、周期或匹配到的已有资产",
      "name": "资产名称",
      "kind": "subscription" | "vps" | "domain" | "ssl" | "software_license",
      "providerName": "服务商名称或null",
      "category": "分类如 AI 工具 / 流媒体 / 海外云主机 / 域名服务",
      "tags": ["标签1"],
      "amountMajor": "19.99",
      "currency": "USD",
      "billingMode": "recurring" | "one_time" | "trial",
      "cycleUnit": "day" | "week" | "month" | "year",
      "cycleCount": 1,
      "startedAt": "YYYY-MM-DD or null",
      "nextRenewalAt": "YYYY-MM-DD or null",
      "autoRenew": true,
      "cancelByAt": "YYYY-MM-DD or null",
      "renewalUrl": "https://... or null",
      "iconKeywords": ["english-brand-keyword"],
      "notes": "备注或null",
      "vps": {
        "ipAddress": "x.x.x.x or null",
        "regionCode": "US/HK/JP/DE/SG or null",
        "datacenter": "机房名称 or null",
        "routeTags": ["CN2 GIA"],
        "cpuCores": 2,
        "memoryMb": 2048,
        "diskGb": 40,
        "diskType": "NVMe",
        "bandwidthMbps": 1000,
        "trafficLimitGb": 1000
      },
      "domain": {
        "domainName": "example.com or null",
        "registrar": "Cloudflare or null"
      }
    }
  ]
}`, today, string(existingJSON))

	var userMsg *schema.Message
	if len(images) > 0 {
		promptText := text
		if promptText == "" {
			if len(images) == 1 {
				promptText = "请识别这张账单/订单/VPS面板截图中的订阅或服务器信息并输出结构化 JSON。"
			} else {
				promptText = fmt.Sprintf("请识别这 %d 张账单/订单截图（或 PDF 账单页面）中的所有订阅或服务器信息并输出结构化 JSON。", len(images))
			}
		}
		parts := make([]schema.MessageInputPart, 0, len(images)+1)
		parts = append(parts, schema.MessageInputPart{
			Type: schema.ChatMessagePartTypeText,
			Text: promptText,
		})
		for i := range images {
			b64Copy := images[i].ImageBase64
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{
						Base64Data: &b64Copy,
						MIMEType:   images[i].MIMEType,
					},
					Detail: schema.ImageURLDetailHigh,
				},
			})
		}
		userMsg = &schema.Message{
			Role:                  schema.User,
			UserInputMultiContent: parts,
		}
	} else {
		userMsg = schema.UserMessage(text)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()

	resp, err := cm.Generate(reqCtx, []*schema.Message{
		schema.SystemMessage(sysPrompt),
		userMsg,
	})
	if err != nil {
		return nil, err
	}

	jsonBody := extractJSONBlock(resp.Content)
	var wrapper struct {
		Items []extractedItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(jsonBody), &wrapper); err == nil && len(wrapper.Items) > 0 {
		return wrapper.Items, nil
	}
	var arr []extractedItem
	if err := json.Unmarshal([]byte(jsonBody), &arr); err == nil && len(arr) > 0 {
		return arr, nil
	}
	var single extractedItem
	if err := json.Unmarshal([]byte(jsonBody), &single); err == nil && strings.TrimSpace(single.Name) != "" {
		return []extractedItem{single}, nil
	}
	return nil, fmt.Errorf("unable to parse extracted JSON from model output")
}
