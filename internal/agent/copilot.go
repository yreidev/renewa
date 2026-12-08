package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
)

type ChatMessage struct {
	Role          string           `json:"role"`
	Content       string           `json:"content"`
	ImageBase64   string           `json:"imageBase64,omitempty"`
	ImageMIMEType string           `json:"imageMimeType,omitempty"`
	Images        []ChatAttachment `json:"images,omitempty"`
	PDFs          []PDFAttachment  `json:"pdfs,omitempty"`
}

type ChatAttachment struct {
	Name        string `json:"name,omitempty"`
	ImageBase64 string `json:"imageBase64"`
	MIMEType    string `json:"mimeType"`
}

type ChatInput struct {
	Messages    []ChatMessage    `json:"messages"`
	Attachments []ChatAttachment `json:"attachments,omitempty"`
	PDFs        []PDFAttachment  `json:"pdfs,omitempty"`
	Stream      bool             `json:"stream"`
}

type ChatMetric struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Tone  string `json:"tone,omitempty"`
}

type ChatCardItem struct {
	Label    string `json:"label"`
	Value    string `json:"value"`
	Sublabel string `json:"sublabel,omitempty"`
	AssetID  string `json:"assetId,omitempty"`
}

type ChatCard struct {
	Type     string         `json:"type"`
	Title    string         `json:"title"`
	Subtitle string         `json:"subtitle,omitempty"`
	Metrics  []ChatMetric   `json:"metrics,omitempty"`
	Items    []ChatCardItem `json:"items,omitempty"`
	Data     map[string]any `json:"data,omitempty"`
}

type ChatResponse struct {
	Reply     string                `json:"reply"`
	Cards     []ChatCard            `json:"cards"`
	Proposals []model.AgentProposal `json:"proposals"`
}

type ChatStreamCallbacks struct {
	OnDelta    func(chunk string)
	OnCard     func(card ChatCard)
	OnProposal func(proposal model.AgentProposal)
}

// Chat executes a Copilot conversation turn using Eino Tool-Calling (or deterministic fallback when unconfigured).
func (s *Service) Chat(ctx context.Context, userID string, in ChatInput, cb *ChatStreamCallbacks) (ChatResponse, error) {
	topPDFBlocks, _, pdfErr := resolvePDFTextBlocks(in.PDFs)
	if pdfErr != nil {
		return ChatResponse{}, pdfErr
	}

	hasImage := len(in.Attachments) > 0
	for _, m := range in.Messages {
		if strings.TrimSpace(m.ImageBase64) != "" || len(m.Images) > 0 {
			hasImage = true
		}
	}

	cm, _, err := s.BuildChatModel(ctx, userID, hasImage)
	if err != nil {
		if errors.Is(err, ErrNoActiveModel) {
			return s.deterministicChatFallback(ctx, userID, in, cb)
		}
		return ChatResponse{}, err
	}

	tools := copilotToolDefinitions()
	boundModel, err := cm.WithTools(tools)
	if err != nil {
		return s.deterministicChatFallback(ctx, userID, in, cb)
	}

	today := ledger.TodayInLocation(s.cfg.Location)
	sysMsg := schema.SystemMessage(fmt.Sprintf(`你是 Renewa 的智能资产副驾（Copilot）。今天日期是 %s。
必须严格遵守以下架构边界：
1. 查询类问题（近期续费、月均/年化支出、VPS在线率与二手剩余价值、搜索资产、搜索品牌图标、抓取官网 Favicon）优先调用对应只读 Tool 获取精确确定性数据，严禁凭空捏造金额。
2. 写入类请求（新增、修改、续费、归档/出机资产，或用户上传多张截图/PDF 账单）必须调用 propose_* 系列工具为每项需要变更的资产生成待确认提案（Human-in-the-loop），绝不能声称已经直接修改了正式账本，应提示用户在下方提案卡片中选择合适图标并点击“确认入库”。
3. 回复一律使用简洁、清晰的中文。`, today))

	einoMsgs := make([]*schema.Message, 0, len(in.Messages)+2)
	einoMsgs = append(einoMsgs, sysMsg)

	for idx, m := range in.Messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		isLast := idx == len(in.Messages)-1

		switch role {
		case "assistant":
			einoMsgs = append(einoMsgs, schema.AssistantMessage(m.Content, nil))
		case "system":
			// skip external system injection
		default:
			var extraImgs []ChatAttachment
			extraImgs = append(extraImgs, m.Images...)
			if isLast && len(in.Attachments) > 0 {
				extraImgs = append(extraImgs, in.Attachments...)
			}
			turnImages, imgErr := collectNormalizedImages(m.ImageBase64, m.ImageMIMEType, extraImgs)
			if imgErr != nil {
				return ChatResponse{}, imgErr
			}

			msgPDFBlocks, _, mPdfErr := resolvePDFTextBlocks(m.PDFs)
			if mPdfErr != nil {
				return ChatResponse{}, mPdfErr
			}
			textSlices := []string{}
			if strings.TrimSpace(m.Content) != "" {
				textSlices = append(textSlices, strings.TrimSpace(m.Content))
			}
			if len(msgPDFBlocks) > 0 {
				textSlices = append(textSlices, msgPDFBlocks...)
			}
			if isLast && len(topPDFBlocks) > 0 {
				textSlices = append(textSlices, topPDFBlocks...)
			}
			combinedUserText := strings.TrimSpace(strings.Join(textSlices, "\n\n"))

			if len(turnImages) > 0 {
				if combinedUserText == "" {
					if len(turnImages) == 1 {
						combinedUserText = "请分析这张账单或资产截图并生成待确认提案。"
					} else {
						combinedUserText = fmt.Sprintf("请分析这 %d 张账单或资产截图（或 PDF 页面）并生成待确认提案。", len(turnImages))
					}
				}
				parts := make([]schema.MessageInputPart, 0, len(turnImages)+1)
				parts = append(parts, schema.MessageInputPart{
					Type: schema.ChatMessagePartTypeText,
					Text: combinedUserText,
				})
				for i := range turnImages {
					b64Copy := turnImages[i].ImageBase64
					parts = append(parts, schema.MessageInputPart{
						Type: schema.ChatMessagePartTypeImageURL,
						Image: &schema.MessageInputImage{
							MessagePartCommon: schema.MessagePartCommon{
								Base64Data: &b64Copy,
								MIMEType:   turnImages[i].MIMEType,
							},
							Detail: schema.ImageURLDetailHigh,
						},
					})
				}
				einoMsgs = append(einoMsgs, &schema.Message{
					Role:                  schema.User,
					UserInputMultiContent: parts,
				})
			} else {
				einoMsgs = append(einoMsgs, schema.UserMessage(combinedUserText))
			}
		}
	}

	cards := []ChatCard{}
	proposals := []model.AgentProposal{}

	emitCard := func(c ChatCard) {
		cards = append(cards, c)
		if cb != nil && cb.OnCard != nil {
			cb.OnCard(c)
		}
	}
	emitProposal := func(p model.AgentProposal) {
		proposals = append(proposals, p)
		if cb != nil && cb.OnProposal != nil {
			cb.OnProposal(p)
		}
	}

	var finalReply string
	for step := 0; step < 4; step++ {
		turnCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
		resp, gErr := boundModel.Generate(turnCtx, einoMsgs)
		cancel()
		if gErr != nil {
			return ChatResponse{}, gErr
		}

		if len(resp.ToolCalls) == 0 {
			finalReply = strings.TrimSpace(resp.Content)
			break
		}

		einoMsgs = append(einoMsgs, resp)
		for _, tc := range resp.ToolCalls {
			toolOut := s.executeCopilotTool(ctx, userID, tc.Function.Name, tc.Function.Arguments, emitCard, emitProposal)
			einoMsgs = append(einoMsgs, schema.ToolMessage(toolOut, tc.ID, schema.WithToolName(tc.Function.Name)))
		}
	}

	// If tool loop ended without a final assistant summary, stream or generate the concluding response.
	if finalReply == "" {
		turnCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		if in.Stream && cb != nil && cb.OnDelta != nil {
			sr, sErr := cm.Stream(turnCtx, einoMsgs)
			if sErr == nil {
				defer sr.Close()
				var sb strings.Builder
				for {
					chunk, rErr := sr.Recv()
					if errors.Is(rErr, io.EOF) {
						break
					}
					if rErr != nil {
						break
					}
					if chunk != nil && chunk.Content != "" {
						sb.WriteString(chunk.Content)
						cb.OnDelta(chunk.Content)
					}
				}
				finalReply = strings.TrimSpace(sb.String())
			}
		}
		if finalReply == "" {
			if resp, gErr := cm.Generate(turnCtx, einoMsgs); gErr == nil && resp != nil {
				finalReply = strings.TrimSpace(resp.Content)
				if cb != nil && cb.OnDelta != nil && finalReply != "" {
					cb.OnDelta(finalReply)
				}
			}
		}
	} else if cb != nil && cb.OnDelta != nil {
		cb.OnDelta(finalReply)
	}

	if finalReply == "" {
		if len(proposals) > 0 {
			finalReply = fmt.Sprintf("已为你生成 %d 条待确认提案，请在卡片中选择合适图标并核对无误后点击“确认入库”。", len(proposals))
		} else {
			finalReply = "已完成账本查询。"
		}
		if cb != nil && cb.OnDelta != nil {
			cb.OnDelta(finalReply)
		}
	}

	return ChatResponse{
		Reply:     finalReply,
		Cards:     cards,
		Proposals: proposals,
	}, nil
}

func copilotToolDefinitions() []*schema.ToolInfo {
	strParam := func(desc string, req bool) *schema.ParameterInfo {
		return &schema.ParameterInfo{Type: schema.String, Desc: desc, Required: req}
	}
	intParam := func(desc string, req bool) *schema.ParameterInfo {
		return &schema.ParameterInfo{Type: schema.Integer, Desc: desc, Required: req}
	}
	boolParam := func(desc string, req bool) *schema.ParameterInfo {
		return &schema.ParameterInfo{Type: schema.Boolean, Desc: desc, Required: req}
	}

	return []*schema.ToolInfo{
		{
			Name: "query_upcoming_renewals",
			Desc: "查询未来 N 天内即将续费或试用截止的资产列表（只读）",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"withinDays": intParam("查询天数范围，默认 30", false),
			}),
		},
		{
			Name:        "query_spending_summary",
			Desc:        "查询当前用户的月均/年化总支出、各类型与币种分布及 VPS 剩余总价值（只读）",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}),
		},
		{
			Name: "query_vps_status",
			Desc: "查询用户名下所有 VPS 主机的配置、线路、在线监控状态与实时二手剩余价值（只读）",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"search": strParam("可选关键词过滤（商家、地区、IP、名称）", false),
			}),
		},
		{
			Name: "search_assets",
			Desc: "按名称、商家、标签、IP 或域名搜索用户已有资产（只读）",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"query": strParam("搜索关键词", false),
				"kind":  strParam("可选类型：subscription | vps | domain | ssl | software_license", false),
			}),
		},
		{
			Name: "search_brand_icons",
			Desc: "在内置 3400+ 品牌库与在线 Iconify 图标库中搜索品牌 SVG 图标供用户预览选择（只读）",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"query": strParam("品牌英文或中文名称，如 netflix、hetzner、搬瓦工", true),
			}),
		},
		{
			Name: "fetch_website_favicon",
			Desc: "抓取指定官网 URL 的 Favicon 并消毒保存为本地候选图标（只读）",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"url": strParam("官网完整地址，如 https://hetzner.com", true),
			}),
		},
		{
			Name: "propose_create_asset",
			Desc: "生成新增资产的待确认提案（不会直接写入数据库，会自动附带候选品牌图标供用户确认）",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"name":          strParam("资产名称", true),
				"kind":          strParam("subscription | vps | domain | ssl | software_license", true),
				"providerName":  strParam("服务商名称", false),
				"category":      strParam("分类", false),
				"amountMajor":   strParam("金额十进制字符串，如 19.99", true),
				"currency":      strParam("三位币种代码，如 USD、CNY、HKD、EUR", true),
				"cycleUnit":     strParam("day | week | month | year", false),
				"cycleCount":    intParam("周期数，默认 1", false),
				"nextRenewalAt": strParam("下次续费日 YYYY-MM-DD", false),
				"renewalUrl":    strParam("官网或续费面板地址", false),
				"ipAddress":     strParam("VPS IPv4 地址（仅 vps）", false),
				"domainName":    strParam("域名（仅 domain/ssl）", false),
			}),
		},
		{
			Name: "propose_update_asset",
			Desc: "生成修改已有资产属性或更换图标的待确认 Diff 提案",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"assetId":       strParam("目标资产 ID", true),
				"amountMajor":   strParam("新金额十进制字符串", false),
				"currency":      strParam("新币种代码", false),
				"nextRenewalAt": strParam("新下次续费日 YYYY-MM-DD", false),
				"autoRenew":     boolParam("是否自动续费", false),
				"iconKeyword":   strParam("如需更换图标，传入品牌关键词", false),
				"notes":         strParam("更新备注", false),
			}),
		},
		{
			Name: "propose_renew_asset",
			Desc: "生成已有资产续费推进周期的待确认提案",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"assetId":       strParam("目标资产 ID", true),
				"cycles":        intParam("推进周期个数，默认 1", false),
				"nextRenewalAt": strParam("指定新的到期日 YYYY-MM-DD（可选）", false),
			}),
		},
		{
			Name: "propose_archive_asset",
			Desc: "生成归档、停用或二手出机转让资产的待确认提案",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"assetId":             strParam("目标资产 ID", true),
				"archiveStatus":       strParam("archived_sold | expired | paused | pending_cancel", false),
				"disposedAmountMajor": strParam("二手出机回血金额（可选）", false),
				"disposedCurrency":    strParam("回血币种（可选）", false),
			}),
		},
	}
}

func (s *Service) executeCopilotTool(
	ctx context.Context,
	userID, toolName, rawArgs string,
	emitCard func(ChatCard),
	emitProposal func(model.AgentProposal),
) string {
	args := map[string]any{}
	_ = json.Unmarshal([]byte(rawArgs), &args)

	switch toolName {
	case "query_upcoming_renewals":
		within := 30
		if v, ok := args["withinDays"].(float64); ok && v > 0 {
			within = int(v)
		}
		card, data := s.buildUpcomingCard(ctx, userID, within)
		emitCard(card)
		b, _ := json.Marshal(data)
		return string(b)

	case "query_spending_summary":
		card, data := s.buildSpendingCard(ctx, userID)
		emitCard(card)
		b, _ := json.Marshal(data)
		return string(b)

	case "query_vps_status":
		search, _ := args["search"].(string)
		card, data := s.buildVpsCard(ctx, userID, search)
		emitCard(card)
		b, _ := json.Marshal(data)
		return string(b)

	case "search_assets":
		q, _ := args["query"].(string)
		k, _ := args["kind"].(string)
		items, primaryCur, _ := s.assets.ListAssets(ctx, userID, ledger.AssetFilter{Kind: k, Search: q})
		cardItems := []ChatCardItem{}
		compact := []map[string]any{}
		for i, a := range items {
			if i >= 12 {
				break
			}
			cardItems = append(cardItems, ChatCardItem{
				Label:   a.Name,
				Value:   ledger.FormatMoney(a.AmountMinor, a.Currency),
				AssetID: a.ID,
			})
			compact = append(compact, map[string]any{
				"id":            a.ID,
				"name":          a.Name,
				"kind":          a.Kind,
				"providerName":  a.ProviderName,
				"amount":        ledger.FormatMoney(a.AmountMinor, a.Currency),
				"nextRenewalAt": a.NextRenewalAt,
				"status":        a.Status,
			})
		}
		emitCard(ChatCard{
			Type:     "asset_search",
			Title:    fmt.Sprintf("匹配资产 (%d)", len(items)),
			Subtitle: fmt.Sprintf("主币种 %s", primaryCur),
			Items:    cardItems,
		})
		b, _ := json.Marshal(compact)
		return string(b)

	case "search_brand_icons":
		q, _ := args["query"].(string)
		if s.icons == nil || strings.TrimSpace(q) == "" {
			return `{"candidates":[]}`
		}
		cands := s.icons.Search(ctx, q, 6, !s.cfg.DemoMode)
		emitCard(ChatCard{
			Type:     "icon_candidates",
			Title:    fmt.Sprintf("「%s」候选品牌图标 (%d)", q, len(cands)),
			Subtitle: "内置 3,477+ 品牌库 + Iconify 在线库检索结果",
			Data:     map[string]any{"candidates": cands},
		})
		b, _ := json.Marshal(map[string]any{"candidates": cands})
		return string(b)

	case "fetch_website_favicon":
		u, _ := args["url"].(string)
		if s.icons == nil || strings.TrimSpace(u) == "" {
			return `{"error":"url required"}`
		}
		fav, err := s.icons.FetchFavicon(ctx, u)
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		cands := []model.IconCandidate{fav}
		emitCard(ChatCard{
			Type:     "icon_candidates",
			Title:    "官网 Favicon 抓取结果",
			Subtitle: fav.Label,
			Data:     map[string]any{"candidates": cands},
		})
		b, _ := json.Marshal(fav)
		return string(b)

	case "propose_create_asset":
		name, _ := args["name"].(string)
		kind, _ := args["kind"].(string)
		provider, _ := args["providerName"].(string)
		category, _ := args["category"].(string)
		amtMajor, _ := args["amountMajor"].(string)
		cur, _ := args["currency"].(string)
		unit, _ := args["cycleUnit"].(string)
		if unit == "" {
			unit = "month"
		}
		cnt := 1
		if v, ok := args["cycleCount"].(float64); ok && v >= 1 {
			cnt = int(v)
		}
		nextDate, _ := args["nextRenewalAt"].(string)
		if nextDate == "" {
			nextDate = ledger.AdvanceRenewalDate(ledger.TodayInLocation(s.cfg.Location), unit, cnt, 1, 0)
		}
		renewalURL, _ := args["renewalUrl"].(string)
		ipAddr, _ := args["ipAddress"].(string)
		domName, _ := args["domainName"].(string)

		item := extractedItem{
			SuggestedAction:  "create_asset",
			Confidence:       0.92,
			ReasoningSummary: fmt.Sprintf("由 ⌘K 副驾对话生成的新增资产提案：%s", name),
			Name:             name,
			Kind:             kind,
			AmountMajor:      &amtMajor,
			Currency:         cur,
			BillingMode:      "recurring",
			CycleUnit:        &unit,
			CycleCount:       &cnt,
			NextRenewalAt:    &nextDate,
		}
		if provider != "" {
			item.ProviderName = &provider
		}
		if category != "" {
			item.Category = &category
		}
		if renewalURL != "" {
			item.RenewalURL = &renewalURL
		}
		if ipAddr != "" {
			item.VPS = &struct {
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
			}{IPAddress: &ipAddr}
		}
		if domName != "" {
			item.Domain = &struct {
				DomainName *string `json:"domainName,omitempty"`
				Registrar  *string `json:"registrar,omitempty"`
			}{DomainName: &domName, Registrar: item.ProviderName}
		}

		existing, _, _ := s.assets.ListAssets(ctx, userID, ledger.AssetFilter{})
		prop, err := s.buildAndSaveProposalFromExtracted(ctx, userID, "web_cmdk", item, existing, rawArgs, nil)
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		emitProposal(prop)
		return fmt.Sprintf(`{"status":"pending_proposal_created","proposalId":%q}`, prop.ID)

	case "propose_update_asset":
		assetID, _ := args["assetId"].(string)
		existing, err := s.assets.GetAsset(ctx, userID, assetID)
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		patch := map[string]any{}
		diffs := []ProposalDiffField{}
		cur := existing.Currency
		if c, ok := args["currency"].(string); ok && len(strings.TrimSpace(c)) == 3 {
			cur = strings.ToUpper(strings.TrimSpace(c))
			patch["currency"] = cur
		}
		if am, ok := args["amountMajor"].(string); ok && strings.TrimSpace(am) != "" {
			if minor, mErr := ledger.MajorToMinor(am, cur); mErr == nil {
				patch["amountMinor"] = minor
				diffs = append(diffs, ProposalDiffField{
					Field:  "amountMinor",
					Label:  "账单金额",
					Before: ledger.FormatMoney(existing.AmountMinor, existing.Currency),
					After:  ledger.FormatMoney(minor, cur),
				})
			}
		}
		if nd, ok := args["nextRenewalAt"].(string); ok && strings.TrimSpace(nd) != "" {
			patch["nextRenewalAt"] = strings.TrimSpace(nd)
			diffs = append(diffs, ProposalDiffField{
				Field:  "nextRenewalAt",
				Label:  "下次续费日",
				Before: existing.NextRenewalAt,
				After:  strings.TrimSpace(nd),
			})
		}
		if ar, ok := args["autoRenew"].(bool); ok {
			patch["autoRenew"] = ar
			diffs = append(diffs, ProposalDiffField{
				Field:  "autoRenew",
				Label:  "自动续费",
				Before: existing.AutoRenew,
				After:  ar,
			})
		}
		if notes, ok := args["notes"].(string); ok && strings.TrimSpace(notes) != "" {
			patch["notes"] = strings.TrimSpace(notes)
		}

		var cands []model.IconCandidate
		if kw, ok := args["iconKeyword"].(string); ok && strings.TrimSpace(kw) != "" && s.icons != nil {
			cands = s.icons.Search(ctx, kw, 6, !s.cfg.DemoMode)
			if len(cands) > 0 {
				patch["iconUrl"] = cands[0].IconURL
				if cands[0].BrandColor != nil && !cands[0].Monochrome {
					patch["brandColor"] = *cands[0].BrandColor
				}
				diffs = append(diffs, ProposalDiffField{
					Field:  "iconUrl",
					Label:  "品牌图标",
					Before: existing.IconURL,
					After:  cands[0].Label,
				})
			}
		}

		payload := updateAssetProposalPayload{
			ActionType:     "update_asset",
			TargetAssetID:  existing.ID,
			Patch:          patch,
			DiffFields:     diffs,
			IconCandidates: cands,
		}
		idCopy := existing.ID
		prop, err := s.CreateProposal(ctx, userID, CreateProposalInput{
			Source:           "web_cmdk",
			ActionType:       "update_asset",
			TargetAssetID:    &idCopy,
			BeforeSnapshot:   map[string]any{"name": existing.Name, "amountMinor": existing.AmountMinor, "nextRenewalAt": existing.NextRenewalAt},
			ProposedPayload:  payload,
			Confidence:       0.94,
			ReasoningSummary: fmt.Sprintf("修改资产「%s」属性提案", existing.Name),
		})
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		emitProposal(prop)
		return fmt.Sprintf(`{"status":"pending_proposal_created","proposalId":%q}`, prop.ID)

	case "propose_renew_asset":
		assetID, _ := args["assetId"].(string)
		existing, err := s.assets.GetAsset(ctx, userID, assetID)
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		cycles := 1
		if v, ok := args["cycles"].(float64); ok && v >= 1 {
			cycles = int(v)
		}
		var nextPtr *string
		if nd, ok := args["nextRenewalAt"].(string); ok && strings.TrimSpace(nd) != "" {
			s := strings.TrimSpace(nd)
			nextPtr = &s
		}
		idCopy := existing.ID
		payload := renewAssetProposalPayload{
			ActionType:    "renew_asset",
			TargetAssetID: existing.ID,
			Renewal:       ledger.RenewInput{Cycles: cycles, NextRenewalAt: nextPtr},
			DiffFields: []ProposalDiffField{
				{Field: "cycles", Label: "推进周期", Before: existing.NextRenewalAt, After: fmt.Sprintf("+%d 周期", cycles)},
			},
		}
		prop, err := s.CreateProposal(ctx, userID, CreateProposalInput{
			Source:           "web_cmdk",
			ActionType:       "renew_asset",
			TargetAssetID:    &idCopy,
			BeforeSnapshot:   map[string]any{"name": existing.Name, "nextRenewalAt": existing.NextRenewalAt},
			ProposedPayload:  payload,
			Confidence:       0.95,
			ReasoningSummary: fmt.Sprintf("推进资产「%s」续费周期 +%d", existing.Name, cycles),
		})
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		emitProposal(prop)
		return fmt.Sprintf(`{"status":"pending_proposal_created","proposalId":%q}`, prop.ID)

	case "propose_archive_asset":
		assetID, _ := args["assetId"].(string)
		existing, err := s.assets.GetAsset(ctx, userID, assetID)
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		st, _ := args["archiveStatus"].(string)
		if st == "" {
			st = "archived_sold"
		}
		var disp *ledger.DisposeInput
		if am, ok := args["disposedAmountMajor"].(string); ok && strings.TrimSpace(am) != "" {
			dc, _ := args["disposedCurrency"].(string)
			if len(strings.TrimSpace(dc)) != 3 {
				dc = existing.Currency
			}
			minor, _ := ledger.MajorToMinor(am, dc)
			disp = &ledger.DisposeInput{
				DisposedAt:          ledger.TodayInLocation(s.cfg.Location),
				DisposedAmountMinor: minor,
				DisposedCurrency:    strings.ToUpper(dc),
			}
		}
		idCopy := existing.ID
		payload := archiveAssetProposalPayload{
			ActionType:    "archive_asset",
			TargetAssetID: existing.ID,
			ArchiveStatus: st,
			Disposal:      disp,
			DiffFields: []ProposalDiffField{
				{Field: "status", Label: "资产状态", Before: existing.Status, After: st},
			},
		}
		prop, err := s.CreateProposal(ctx, userID, CreateProposalInput{
			Source:           "web_cmdk",
			ActionType:       "archive_asset",
			TargetAssetID:    &idCopy,
			BeforeSnapshot:   map[string]any{"name": existing.Name, "status": existing.Status},
			ProposedPayload:  payload,
			Confidence:       0.93,
			ReasoningSummary: fmt.Sprintf("归档资产「%s」状态为 %s", existing.Name, st),
		})
		if err != nil {
			return fmt.Sprintf(`{"error":%q}`, err.Error())
		}
		emitProposal(prop)
		return fmt.Sprintf(`{"status":"pending_proposal_created","proposalId":%q}`, prop.ID)
	}

	return `{"error":"unknown tool"}`
}

func (s *Service) buildUpcomingCard(ctx context.Context, userID string, withinDays int) (ChatCard, map[string]any) {
	items, primaryCur, _ := s.assets.ListAssets(ctx, userID, ledger.AssetFilter{})
	today := ledger.TodayInLocation(s.cfg.Location)
	cardItems := []ChatCardItem{}
	var totalMinor int64

	for _, a := range items {
		if a.Status != "active" && a.Status != "trialing" && a.Status != "pending_cancel" {
			continue
		}
		if a.NextRenewalAt == nil || *a.NextRenewalAt == "" {
			continue
		}
		days := ledger.DaysBetween(today, *a.NextRenewalAt)
		if days >= 0 && days <= withinDays {
			totalMinor += a.ConvertedAmountMinor
			cardItems = append(cardItems, ChatCardItem{
				Label:   fmt.Sprintf("%s (%d 天后)", a.Name, days),
				Value:   ledger.FormatMoney(a.AmountMinor, a.Currency),
				AssetID: a.ID,
			})
		}
	}

	card := ChatCard{
		Type:     "upcoming_renewals",
		Title:    fmt.Sprintf("未来 %d 天待续费资产", withinDays),
		Subtitle: fmt.Sprintf("共 %d 项，折合 %s", len(cardItems), ledger.FormatMoney(totalMinor, primaryCur)),
		Metrics: []ChatMetric{
			{Label: "待续费笔数", Value: fmt.Sprintf("%d 项", len(cardItems)), Tone: "accent"},
			{Label: "预计扣款总额", Value: ledger.FormatMoney(totalMinor, primaryCur), Tone: "warning"},
		},
		Items: cardItems,
	}
	return card, map[string]any{"withinDays": withinDays, "count": len(cardItems), "totalFormatted": ledger.FormatMoney(totalMinor, primaryCur), "items": cardItems}
}

func (s *Service) buildSpendingCard(ctx context.Context, userID string) (ChatCard, map[string]any) {
	dash, err := s.assets.GetDashboardSummary(ctx, userID)
	if err != nil {
		return ChatCard{Type: "spending_summary", Title: "支出概览"}, map[string]any{}
	}
	primaryCur, _ := dash["primaryCurrency"].(string)
	monthly, _ := dash["monthlyTotalMinor"].(int64)
	yearly, _ := dash["yearlyTotalMinor"].(int64)
	vpsRem, _ := dash["vpsTotalRemainingMinor"].(int64)
	activeCnt, _ := dash["activeCount"].(int)

	card := ChatCard{
		Type:     "spending_summary",
		Title:    "周期支出与资产净值汇总",
		Subtitle: fmt.Sprintf("主币种 %s（已扣除合租回血）", primaryCur),
		Metrics: []ChatMetric{
			{Label: "月均净支出", Value: ledger.FormatMoney(monthly, primaryCur), Tone: "accent"},
			{Label: "年化总预算", Value: ledger.FormatMoney(yearly, primaryCur), Tone: "default"},
			{Label: "活跃资产数", Value: fmt.Sprintf("%d 项", activeCnt), Tone: "success"},
			{Label: "VPS 剩余总价值", Value: ledger.FormatMoney(vpsRem, primaryCur), Tone: "success"},
		},
	}
	return card, map[string]any{
		"primaryCurrency": primaryCur,
		"monthly":         ledger.FormatMoney(monthly, primaryCur),
		"yearly":          ledger.FormatMoney(yearly, primaryCur),
		"vpsRemaining":    ledger.FormatMoney(vpsRem, primaryCur),
		"activeCount":     activeCnt,
	}
}

func (s *Service) buildVpsCard(ctx context.Context, userID, search string) (ChatCard, map[string]any) {
	items, primaryCur, _ := s.assets.ListAssets(ctx, userID, ledger.AssetFilter{Kind: "vps", Search: search})
	cardItems := []ChatCardItem{}
	var remTotal int64
	upCnt, downCnt := 0, 0

	for _, a := range items {
		if a.Status == "archived_sold" {
			continue
		}
		stateLabel := "未绑定监控"
		if a.MonitorSummary != nil {
			switch a.MonitorSummary.CurrentState {
			case "up":
				upCnt++
				stateLabel = "🟢 在线"
			case "down":
				downCnt++
				stateLabel = "🔴 离线"
			default:
				stateLabel = "⚪ 待检测"
			}
		}
		remStr := "-"
		if a.RemainingValue != nil && a.RemainingValue.IsCalculable {
			remTotal += a.RemainingValue.RemainingValuePrimaryMinor
			remStr = ledger.FormatMoney(a.RemainingValue.RemainingValuePrimaryMinor, primaryCur)
		}
		cardItems = append(cardItems, ChatCardItem{
			Label:   fmt.Sprintf("%s · %s", a.Name, stateLabel),
			Value:   fmt.Sprintf("残值 %s", remStr),
			AssetID: a.ID,
		})
	}

	card := ChatCard{
		Type:     "vps_status",
		Title:    fmt.Sprintf("VPS 主机状态与剩余价值 (%d 台)", len(cardItems)),
		Subtitle: fmt.Sprintf("在线 %d 台 · 离线 %d 台", upCnt, downCnt),
		Metrics: []ChatMetric{
			{Label: "VPS 总残值", Value: ledger.FormatMoney(remTotal, primaryCur), Tone: "success"},
			{Label: "在线 / 离线", Value: fmt.Sprintf("%d / %d", upCnt, downCnt), Tone: "accent"},
		},
		Items: cardItems,
	}
	return card, map[string]any{"count": len(cardItems), "totalRemaining": ledger.FormatMoney(remTotal, primaryCur), "items": cardItems}
}

var reIconQueryClean = regexp.MustCompile(`(?i)(搜索|查找|找一下|帮我找|看看|品牌|的)?\s*(图标|icon|logo)`)

func (s *Service) deterministicChatFallback(
	ctx context.Context,
	userID string,
	in ChatInput,
	cb *ChatStreamCallbacks,
) (ChatResponse, error) {
	lastText := ""
	var lastSingleB64, lastSingleMime string
	var lastMsgImages []ChatAttachment
	var lastPDFs []PDFAttachment
	if len(in.Messages) > 0 {
		last := in.Messages[len(in.Messages)-1]
		lastText = strings.TrimSpace(last.Content)
		lastSingleB64 = last.ImageBase64
		lastSingleMime = last.ImageMIMEType
		lastMsgImages = append(lastMsgImages, last.Images...)
		lastPDFs = append(lastPDFs, last.PDFs...)
	}
	lastMsgImages = append(lastMsgImages, in.Attachments...)
	lastPDFs = append(lastPDFs, in.PDFs...)
	lastImages, imgErr := collectNormalizedImages(lastSingleB64, lastSingleMime, lastMsgImages)
	if imgErr != nil {
		return ChatResponse{}, imgErr
	}

	lower := strings.ToLower(lastText)
	cards := []ChatCard{}
	proposals := []model.AgentProposal{}
	var reply string

	emitAll := func() {
		if cb == nil {
			return
		}
		for _, c := range cards {
			if cb.OnCard != nil {
				cb.OnCard(c)
			}
		}
		for _, p := range proposals {
			if cb.OnProposal != nil {
				cb.OnProposal(p)
			}
		}
		if cb.OnDelta != nil && reply != "" {
			cb.OnDelta(reply)
		}
	}

	// 1. Icon search intent
	if strings.Contains(lower, "图标") || strings.Contains(lower, "icon") || strings.Contains(lower, "logo") {
		q := strings.TrimSpace(reIconQueryClean.ReplaceAllString(lastText, " "))
		if q == "" {
			q = "netflix"
		}
		if s.icons != nil {
			cands := s.icons.Search(ctx, q, 6, !s.cfg.DemoMode)
			cards = append(cards, ChatCard{
				Type:     "icon_candidates",
				Title:    fmt.Sprintf("「%s」候选品牌图标 (%d)", q, len(cands)),
				Subtitle: "内置 3,477+ 品牌库与在线库匹配结果",
				Data:     map[string]any{"candidates": cands},
			})
			reply = fmt.Sprintf("已为你检索「%s」的 %d 个候选图标。在新增资产或审批提案时点击对应图标，确认后即会自动持久化保存到本地。", q, len(cands))
		}
		emitAll()
		return ChatResponse{Reply: reply, Cards: cards, Proposals: proposals}, nil
	}

	// 2. Write / ingestion intent (attached images/PDFs, explicit record keywords, or money amount present without query words)
	isQueryWord := strings.Contains(lower, "多少") || strings.Contains(lower, "哪些") || strings.Contains(lower, "查") || strings.Contains(lower, "汇总") || strings.Contains(lower, "统计")
	hasMoney := reMoneySym.MatchString(lastText) || reMoneyCode.MatchString(lastText) || reCodeMoney.MatchString(lastText)
	isWriteIntent := len(lastImages) > 0 ||
		len(lastPDFs) > 0 ||
		strings.Contains(lower, "记一笔") ||
		strings.Contains(lower, "录入") ||
		strings.Contains(lower, "新增") ||
		strings.Contains(lower, "添加") ||
		strings.Contains(lower, "买了") ||
		(hasMoney && !isQueryWord)

	if isWriteIntent {
		props, err := s.IngestMultimodal(ctx, userID, IngestInput{
			Source: "web_cmdk",
			Text:   lastText,
			Images: lastImages,
			PDFs:   lastPDFs,
		})
		if err != nil {
			return ChatResponse{}, err
		}
		proposals = append(proposals, props...)
		reply = fmt.Sprintf("已使用内置确定性引擎提取 %d 条待确认提案并自动匹配候选品牌图标，请在下方卡片点选图标并点击“确认入库”：", len(proposals))
		emitAll()
		return ChatResponse{Reply: reply, Cards: cards, Proposals: proposals}, nil
	}

	// 3. VPS status & remaining value query
	if strings.Contains(lower, "vps") || strings.Contains(lower, "小鸡") || strings.Contains(lower, "服务器") || strings.Contains(lower, "剩余价值") || strings.Contains(lower, "残值") || strings.Contains(lower, "在线") {
		card, data := s.buildVpsCard(ctx, userID, "")
		cards = append(cards, card)
		reply = fmt.Sprintf("当前共有 %v 台在用 VPS，实时二手剩余总价值为 %v。", data["count"], data["totalRemaining"])
		emitAll()
		return ChatResponse{Reply: reply, Cards: cards, Proposals: proposals}, nil
	}

	// 4. Upcoming renewals query
	if strings.Contains(lower, "到期") || strings.Contains(lower, "续费") || strings.Contains(lower, "这周") || strings.Contains(lower, "本月") || strings.Contains(lower, "upcoming") {
		within := 30
		if strings.Contains(lower, "这周") || strings.Contains(lower, "7天") || strings.Contains(lower, "一周") {
			within = 7
		}
		card, data := s.buildUpcomingCard(ctx, userID, within)
		cards = append(cards, card)
		reply = fmt.Sprintf("未来 %d 天内共有 %v 项资产即将续费，预计扣款总额 %v。", within, data["count"], data["totalFormatted"])
		emitAll()
		return ChatResponse{Reply: reply, Cards: cards, Proposals: proposals}, nil
	}

	// 5. Default: Spending overview
	card, data := s.buildSpendingCard(ctx, userID)
	cards = append(cards, card)
	reply = fmt.Sprintf("当前账本共有 %v 项活跃资产，月均净支出 %v（年化 %v），VPS 剩余总价值 %v。（提示：可在「设置 → AI BYOK」配置 OpenAI / Claude / Gemini 密钥解锁完整自由对话与视觉 OCR。）",
		data["activeCount"], data["monthly"], data["yearly"], data["vpsRemaining"])
	emitAll()
	return ChatResponse{Reply: reply, Cards: cards, Proposals: proposals}, nil
}
