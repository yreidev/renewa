package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/jhillyerd/enmime"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"golang.org/x/net/html"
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
		rawExcerpt = fmt.Sprintf("[多模态图片截图输入 × %d 张]", len(images))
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

var (
	reIPv4       = regexp.MustCompile(`\b(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\b`)
	reDateISO    = regexp.MustCompile(`\b(20\d{2})[-/.](0?[1-9]|1[0-2])[-/.](0?[1-9]|[12]\d|3[01])\b`)
	reMoneySym   = regexp.MustCompile(`(?i)(HK\$|NT\$|US\$|\$|¥|￥|€|£)\s*([0-9]+(?:\.[0-9]{1,2})?)`)
	reMoneyCode  = regexp.MustCompile(`(?i)\b([0-9]+(?:\.[0-9]{1,2})?)\s*(USD|CNY|RMB|EUR|GBP|HKD|TWD|JPY|SGD|CAD|AUD)\b`)
	reCodeMoney  = regexp.MustCompile(`(?i)\b(USD|CNY|RMB|EUR|GBP|HKD|TWD|JPY|SGD|CAD|AUD)\s*([0-9]+(?:\.[0-9]{1,2})?)\b`)
	reCpuRam     = regexp.MustCompile(`(?i)\b(\d+(?:\.\d+)?)\s*(?:v?cpu|c|核)\s*[/+ -]*(\d+(?:\.\d+)?)\s*(g|gb|m|mb)\b`)
	reDisk       = regexp.MustCompile(`(?i)\b(\d+)\s*(?:g|gb)\s*(nvme|ssd|hdd)\b`)
	reDomainName = regexp.MustCompile(`(?i)\b([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.(?:com|net|org|io|dev|app|ai|xyz|me|co|cc|top|hk|tw|jp|uk|de|cloud|tech))\b`)
)

type brandRule struct {
	keywords []string
	name     string
	provider string
	kind     string
	category string
	iconKey  string
	url      string
}

var knownBrands = []brandRule{
	{[]string{"chatgpt", "openai"}, "ChatGPT Plus", "OpenAI", "subscription", "AI 工具", "openai", "https://chatgpt.com"},
	{[]string{"claude", "anthropic"}, "Claude Pro", "Anthropic", "subscription", "AI 工具", "anthropic", "https://claude.ai"},
	{[]string{"cursor"}, "Cursor Pro", "Anysphere", "subscription", "AI 工具", "cursor", "https://cursor.com"},
	{[]string{"github copilot", "github"}, "GitHub Copilot", "GitHub", "subscription", "开发工具", "github", "https://github.com"},
	{[]string{"netflix", "奈飞", "网飞"}, "Netflix Premium", "Netflix", "subscription", "流媒体", "netflix", "https://www.netflix.com"},
	{[]string{"spotify", "声破天"}, "Spotify Premium", "Spotify", "subscription", "流媒体", "spotify", "https://www.spotify.com"},
	{[]string{"youtube", "油管"}, "YouTube Premium", "Google", "subscription", "流媒体", "youtube", "https://www.youtube.com"},
	{[]string{"icloud", "apple one", "apple music"}, "iCloud+", "Apple", "subscription", "云存储", "icloud", "https://www.icloud.com"},
	{[]string{"bilibili", "大会员", "哔哩哔哩"}, "哔哩哔哩大会员", "Bilibili", "subscription", "流媒体", "bilibili", "https://www.bilibili.com"},
	{[]string{"1password"}, "1Password", "1Password", "subscription", "效率安全", "1password", "https://1password.com"},
	{[]string{"hetzner"}, "Hetzner Cloud VPS", "Hetzner", "vps", "海外云主机", "hetzner", "https://console.hetzner.cloud"},
	{[]string{"ovhcloud", "ovh"}, "OVHcloud VPS", "OVHcloud", "vps", "海外云主机", "ovh", "https://www.ovhcloud.com"},
	{[]string{"bandwagon", "搬瓦工", "bwh"}, "BandwagonHOST CN2 GIA", "BandwagonHOST", "vps", "海外云主机", "bandwagonhost", "https://bwh81.net"},
	{[]string{"dmit"}, "DMIT Premium VPS", "DMIT", "vps", "海外云主机", "dmit", "https://www.dmit.io"},
	{[]string{"racknerd"}, "RackNerd KVM VPS", "RackNerd", "vps", "海外云主机", "racknerd", "https://my.racknerd.com"},
	{[]string{"cloudcone"}, "CloudCone VPS", "CloudCone", "vps", "海外云主机", "cloudcone", "https://app.cloudcone.com"},
	{[]string{"digitalocean"}, "DigitalOcean Droplet", "DigitalOcean", "vps", "海外云主机", "digitalocean", "https://cloud.digitalocean.com"},
	{[]string{"vultr"}, "Vultr Cloud Compute", "Vultr", "vps", "海外云主机", "vultr", "https://my.vultr.com"},
	{[]string{"cloudflare"}, "Cloudflare Domain", "Cloudflare", "domain", "域名服务", "cloudflare", "https://dash.cloudflare.com"},
	{[]string{"namecheap"}, "Namecheap Domain", "Namecheap", "domain", "域名服务", "namecheap", "https://www.namecheap.com"},
	{[]string{"porkbun"}, "Porkbun Domain", "Porkbun", "domain", "域名服务", "porkbun", "https://porkbun.com"},
}

func (s *Service) deterministicExtractAssetsBatch(text, sourceURL string, images []ChatAttachment) []extractedItem {
	// If multiple PDF sections exist in deterministic fallback mode, extract each PDF invoice independently.
	const pdfMarker = "[PDF 账单附件:"
	if strings.Count(text, pdfMarker) > 1 {
		rawChunks := strings.Split(text, pdfMarker)
		var out []extractedItem
		for idx, chunk := range rawChunks {
			trimmed := strings.TrimSpace(chunk)
			if trimmed == "" {
				continue
			}
			if idx > 0 {
				trimmed = pdfMarker + " " + trimmed
			}
			out = append(out, s.deterministicExtractAssets(trimmed, sourceURL, len(images) > 0)...)
		}
		if len(out) > 0 {
			return out
		}
	}
	// If only images (no text) and multiple distinct images were uploaded in fallback mode, create one placeholder per image (up to 4)
	if strings.TrimSpace(text) == "" && len(images) > 1 {
		limit := len(images)
		if limit > 4 {
			limit = 4
		}
		out := make([]extractedItem, 0, limit)
		for i := 0; i < limit; i++ {
			hint := strings.TrimSpace(images[i].Name)
			items := s.deterministicExtractAssets(hint, sourceURL, true)
			out = append(out, items...)
		}
		return out
	}
	return s.deterministicExtractAssets(text, sourceURL, len(images) > 0)
}

func (s *Service) deterministicExtractAssets(text, sourceURL string, hadImage bool) []extractedItem {
	lower := strings.ToLower(text)
	today := ledger.TodayInLocation(s.cfg.Location)

	currency := "USD"
	amountMajor := "0.00"
	if m := reMoneySym.FindStringSubmatch(text); len(m) == 3 {
		switch strings.ToUpper(m[1]) {
		case "¥", "￥":
			currency = "CNY"
		case "HK$":
			currency = "HKD"
		case "NT$":
			currency = "TWD"
		case "€":
			currency = "EUR"
		case "£":
			currency = "GBP"
		default:
			currency = "USD"
		}
		amountMajor = m[2]
	} else if m := reMoneyCode.FindStringSubmatch(text); len(m) == 3 {
		amountMajor = m[1]
		currency = strings.ToUpper(m[2])
		if currency == "RMB" {
			currency = "CNY"
		}
	} else if m := reCodeMoney.FindStringSubmatch(text); len(m) == 3 {
		currency = strings.ToUpper(m[1])
		if currency == "RMB" {
			currency = "CNY"
		}
		amountMajor = m[2]
	}

	cycleUnit := "month"
	cycleCount := 1
	switch {
	case strings.Contains(lower, "三年") || strings.Contains(lower, "3 year") || strings.Contains(lower, "triennial"):
		cycleUnit = "year"
		cycleCount = 3
	case strings.Contains(lower, "两年") || strings.Contains(lower, "2 year") || strings.Contains(lower, "biennial"):
		cycleUnit = "year"
		cycleCount = 2
	case strings.Contains(lower, "年付") || strings.Contains(lower, "/yr") || strings.Contains(lower, "/year") || strings.Contains(lower, "annual") || strings.Contains(lower, "yearly") || strings.Contains(lower, "每年"):
		cycleUnit = "year"
		cycleCount = 1
	case strings.Contains(lower, "半年") || strings.Contains(lower, "semi-annual"):
		cycleUnit = "month"
		cycleCount = 6
	case strings.Contains(lower, "季付") || strings.Contains(lower, "quarter") || strings.Contains(lower, "每季"):
		cycleUnit = "month"
		cycleCount = 3
	case strings.Contains(lower, "周付") || strings.Contains(lower, "weekly"):
		cycleUnit = "week"
		cycleCount = 1
	}

	billingMode := "recurring"
	if strings.Contains(lower, "试用") || strings.Contains(lower, "trial") {
		billingMode = "trial"
	} else if strings.Contains(lower, "买断") || strings.Contains(lower, "lifetime") || strings.Contains(lower, "one-time") {
		billingMode = "one_time"
	}

	var matchedBrand *brandRule
	for i := range knownBrands {
		for _, kw := range knownBrands[i].keywords {
			if strings.Contains(lower, kw) {
				matchedBrand = &knownBrands[i]
				break
			}
		}
		if matchedBrand != nil {
			break
		}
	}

	ipMatch := reIPv4.FindString(text)
	domMatch := ""
	for _, m := range reDomainName.FindAllStringSubmatch(text, 5) {
		cand := strings.ToLower(m[1])
		if !strings.HasSuffix(cand, ".png") && !strings.HasSuffix(cand, ".jpg") {
			domMatch = cand
			break
		}
	}

	kind := "subscription"
	name := "待确认订阅资产"
	var providerPtr, categoryPtr, renewalURLPtr *string
	iconKeywords := []string{}

	if matchedBrand != nil {
		name = matchedBrand.name
		kind = matchedBrand.kind
		p := matchedBrand.provider
		c := matchedBrand.category
		u := matchedBrand.url
		providerPtr = &p
		categoryPtr = &c
		renewalURLPtr = &u
		iconKeywords = append(iconKeywords, matchedBrand.iconKey)
	} else if ipMatch != "" || strings.Contains(lower, "vps") || strings.Contains(lower, "kvm") || strings.Contains(lower, "cn2") || strings.Contains(lower, "nvme") {
		kind = "vps"
		c := "海外云主机"
		categoryPtr = &c
		name = firstNonEmptyLineTitle(text, "VPS 云服务器")
	} else if (strings.Contains(lower, "domain") || strings.Contains(lower, "域名") || strings.Contains(lower, "registrar")) && domMatch != "" {
		kind = "domain"
		c := "域名服务"
		categoryPtr = &c
		name = domMatch
	} else if text != "" {
		name = firstNonEmptyLineTitle(text, "新识别订阅服务")
	} else if hadImage {
		name = "截图待核对订阅资产"
	}

	if sourceURL != "" && renewalURLPtr == nil {
		renewalURLPtr = &sourceURL
	}

	var nextRenewalPtr *string
	if dm := reDateISO.FindStringSubmatch(text); len(dm) == 4 {
		mNum, _ := strconv.Atoi(dm[2])
		dNum, _ := strconv.Atoi(dm[3])
		formatted := fmt.Sprintf("%s-%02d-%02d", dm[1], mNum, dNum)
		nextRenewalPtr = &formatted
	} else if billingMode != "one_time" {
		adv := ledger.AdvanceRenewalDate(today, cycleUnit, cycleCount, 1, 0)
		nextRenewalPtr = &adv
	}

	action := "create_asset"
	if strings.Contains(lower, "续费") || strings.Contains(lower, "renewal") || strings.Contains(lower, "renewed") {
		action = "renew_asset"
	}

	autoRenew := true
	item := extractedItem{
		SuggestedAction:  action,
		Confidence:       0.78,
		ReasoningSummary: fmt.Sprintf("基于规则引擎提取：%s（%s %s / %d %s）", name, currency, amountMajor, cycleCount, cycleUnit),
		Name:             name,
		Kind:             kind,
		ProviderName:     providerPtr,
		Category:         categoryPtr,
		AmountMajor:      &amountMajor,
		Currency:         currency,
		BillingMode:      billingMode,
		CycleUnit:        &cycleUnit,
		CycleCount:       &cycleCount,
		StartedAt:        &today,
		NextRenewalAt:    nextRenewalPtr,
		AutoRenew:        &autoRenew,
		RenewalURL:       renewalURLPtr,
		IconKeywords:     iconKeywords,
	}

	if kind == "vps" {
		var vps struct {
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
		}
		if ipMatch != "" {
			vps.IPAddress = &ipMatch
		}
		if cm := reCpuRam.FindStringSubmatch(text); len(cm) == 4 {
			if cores, err := strconv.ParseFloat(cm[1], 64); err == nil {
				vps.CPUCores = &cores
			}
			if ramVal, err := strconv.ParseFloat(cm[2], 64); err == nil {
				unit := strings.ToLower(cm[3])
				mb := int(ramVal)
				if strings.HasPrefix(unit, "g") {
					mb = int(ramVal * 1024)
				}
				vps.MemoryMB = &mb
			}
		}
		if dk := reDisk.FindStringSubmatch(text); len(dk) == 3 {
			if gb, err := strconv.Atoi(dk[1]); err == nil {
				vps.DiskGB = &gb
			}
			dt := strings.ToUpper(dk[2])
			vps.DiskType = &dt
		}
		routes := []string{}
		for _, tag := range []string{"CN2 GIA", "CMIN2", "9929", "4837", "BGP", "IPLC"} {
			if strings.Contains(strings.ToUpper(text), tag) {
				routes = append(routes, tag)
			}
		}
		vps.RouteTags = routes
		item.VPS = &vps
	}

	if kind == "domain" && domMatch != "" {
		var dom struct {
			DomainName *string `json:"domainName,omitempty"`
			Registrar  *string `json:"registrar,omitempty"`
		}
		dom.DomainName = &domMatch
		dom.Registrar = providerPtr
		item.Domain = &dom
	}

	return []extractedItem{item}
}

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

func findMatchingExistingAsset(item extractedItem, existing []model.AssetEnriched) *model.AssetEnriched {
	if item.MatchedAssetID != nil && strings.TrimSpace(*item.MatchedAssetID) != "" {
		id := strings.TrimSpace(*item.MatchedAssetID)
		for i := range existing {
			if existing[i].ID == id {
				return &existing[i]
			}
		}
	}
	if item.VPS != nil && item.VPS.IPAddress != nil && strings.TrimSpace(*item.VPS.IPAddress) != "" {
		ip := strings.TrimSpace(*item.VPS.IPAddress)
		for i := range existing {
			if existing[i].VpsProfile != nil && existing[i].VpsProfile.IPAddress != nil && strings.TrimSpace(*existing[i].VpsProfile.IPAddress) == ip {
				return &existing[i]
			}
		}
	}
	if item.Domain != nil && item.Domain.DomainName != nil && strings.TrimSpace(*item.Domain.DomainName) != "" {
		dom := strings.ToLower(strings.TrimSpace(*item.Domain.DomainName))
		for i := range existing {
			if existing[i].DomainProfile != nil && strings.EqualFold(existing[i].DomainProfile.DomainName, dom) {
				return &existing[i]
			}
		}
	}
	normTarget := normalizeMatchKey(item.Name)
	if normTarget != "" {
		for i := range existing {
			if normalizeMatchKey(existing[i].Name) == normTarget {
				return &existing[i]
			}
		}
	}
	return nil
}

func normalizeMatchKey(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeBase64Image(rawB64, rawMime string) (string, string) {
	trimmed := strings.TrimSpace(rawB64)
	mime := strings.TrimSpace(rawMime)
	if trimmed == "" {
		return "", ""
	}
	if strings.HasPrefix(trimmed, "data:") {
		if comma := strings.Index(trimmed, ","); comma > 0 {
			header := trimmed[5:comma]
			if semi := strings.Index(header, ";"); semi > 0 {
				if mime == "" {
					mime = header[:semi]
				}
			}
			trimmed = trimmed[comma+1:]
		}
	}
	if mime == "" {
		mime = "image/png"
	}
	return strings.TrimSpace(trimmed), mime
}

func parseRawEmailText(raw string) string {
	txt, _ := parseRawEmailEnvelope(raw)
	return txt
}

func parseRawEmailEnvelope(raw string) (string, []ChatAttachment) {
	env, err := enmime.ReadEnvelope(strings.NewReader(raw))
	if err != nil || env == nil {
		return strings.TrimSpace(raw), nil
	}
	parts := []string{}
	if subj := strings.TrimSpace(env.GetHeader("Subject")); subj != "" {
		parts = append(parts, "Subject: "+subj)
	}
	if from := strings.TrimSpace(env.GetHeader("From")); from != "" {
		parts = append(parts, "From: "+from)
	}
	if date := strings.TrimSpace(env.GetHeader("Date")); date != "" {
		parts = append(parts, "Date: "+date)
	}
	body := strings.TrimSpace(env.Text)
	if body == "" && strings.TrimSpace(env.HTML) != "" {
		body = extractVisibleHTMLText([]byte(env.HTML))
	}
	if body != "" {
		parts = append(parts, body)
	}

	var emailImages []ChatAttachment
	allParts := make([]*enmime.Part, 0, len(env.Attachments)+len(env.Inlines))
	allParts = append(allParts, env.Attachments...)
	allParts = append(allParts, env.Inlines...)

	pdfCount := 0
	for _, att := range allParts {
		if att == nil || len(att.Content) == 0 {
			continue
		}
		ct := strings.ToLower(strings.TrimSpace(att.ContentType))
		fn := strings.TrimSpace(att.FileName)
		lowerFn := strings.ToLower(fn)

		if (ct == "application/pdf" || strings.HasSuffix(lowerFn, ".pdf")) && pdfCount < MaxPDFsPerRequest && len(att.Content) <= MaxPDFBytes {
			pdfCount++
			if fn == "" {
				fn = fmt.Sprintf("attachment-%d.pdf", pdfCount)
			}
			if pdfText, pages, pErr := ExtractPDFText(att.Content, 10); pErr == nil && countNonSpaceRunes(pdfText) > 0 {
				parts = append(parts, fmt.Sprintf("[邮件 PDF 账单附件: %s (共 %d 页)]\n%s", fn, pages, pdfText))
			}
			continue
		}

		isSupportedImg := ct == "image/png" || ct == "image/jpeg" || ct == "image/webp" ||
			strings.HasSuffix(lowerFn, ".png") || strings.HasSuffix(lowerFn, ".jpg") || strings.HasSuffix(lowerFn, ".jpeg") || strings.HasSuffix(lowerFn, ".webp")
		if isSupportedImg && len(emailImages) < 4 && len(att.Content) >= 2048 && len(att.Content) <= 6*1024*1024 {
			mime := ct
			if !strings.HasPrefix(mime, "image/") {
				mime = "image/png"
				if strings.HasSuffix(lowerFn, ".jpg") || strings.HasSuffix(lowerFn, ".jpeg") {
					mime = "image/jpeg"
				} else if strings.HasSuffix(lowerFn, ".webp") {
					mime = "image/webp"
				}
			}
			emailImages = append(emailImages, ChatAttachment{
				Name:        fn,
				ImageBase64: base64.StdEncoding.EncodeToString(att.Content),
				MIMEType:    mime,
			})
		}
	}

	return strings.TrimSpace(strings.Join(parts, "\n\n")), emailImages
}

func (s *Service) fetchSafeWebpageText(ctx context.Context, targetURL string) (string, error) {
	if err := s.guard.ValidateTarget(ctx, targetURL); err != nil {
		return "", ledger.NewError(http.StatusBadRequest, "SSRF_BLOCKED", err.Error())
	}
	client := s.guard.HTTPClient(8 * time.Second)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", ledger.NewError(http.StatusBadRequest, "INVALID_URL", "无效的 URL")
	}
	req.Header.Set("User-Agent", "Renewa-AgentFetcher/0.2")
	resp, err := client.Do(req)
	if err != nil {
		return "", ledger.NewError(http.StatusBadGateway, "URL_FETCH_FAILED", fmt.Sprintf("抓取网页失败: %v", err))
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", ledger.NewError(http.StatusBadGateway, "URL_FETCH_FAILED", fmt.Sprintf("目标网页返回 HTTP %d", resp.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", err
	}
	text := extractVisibleHTMLText(raw)
	if len(text) > 12000 {
		text = text[:12000]
	}
	return text, nil
}

func extractVisibleHTMLText(rawHTML []byte) string {
	doc, err := html.Parse(bytes.NewReader(rawHTML))
	if err != nil {
		return strings.TrimSpace(string(rawHTML))
	}
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if tag == "script" || tag == "style" || tag == "noscript" || tag == "svg" {
				return
			}
			if tag == "p" || tag == "div" || tag == "br" || tag == "li" || tag == "tr" || tag == "h1" || tag == "h2" || tag == "h3" {
				sb.WriteByte('\n')
			}
		}
		if n.Type == html.TextNode {
			t := strings.TrimSpace(n.Data)
			if t != "" {
				sb.WriteString(t)
				sb.WriteByte(' ')
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return strings.TrimSpace(sb.String())
}

func extractJSONBlock(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if startFence := strings.Index(trimmed, "```"); startFence >= 0 {
		rest := trimmed[startFence+3:]
		if nl := strings.Index(rest, "\n"); nl >= 0 {
			rest = rest[nl+1:]
		}
		if endFence := strings.Index(rest, "```"); endFence >= 0 {
			return strings.TrimSpace(rest[:endFence])
		}
	}
	firstBrace := strings.IndexAny(trimmed, "{[")
	lastObj := strings.LastIndex(trimmed, "}")
	lastArr := strings.LastIndex(trimmed, "]")
	lastBrace := lastObj
	if lastArr > lastBrace {
		lastBrace = lastArr
	}
	if firstBrace >= 0 && lastBrace > firstBrace {
		return trimmed[firstBrace : lastBrace+1]
	}
	return trimmed
}

func firstNonEmptyLineTitle(text, fallback string) string {
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(l), "subject:") {
			l = strings.TrimSpace(l[8:])
		}
		if len(l) >= 2 {
			runes := []rune(l)
			if len(runes) > 36 {
				return string(runes[:36])
			}
			return l
		}
	}
	return fallback
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}
