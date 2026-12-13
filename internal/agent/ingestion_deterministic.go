package agent

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/renewa/renewa/internal/ledger"
)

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
