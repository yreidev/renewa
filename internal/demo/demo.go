package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/renewa/renewa/internal/agent"
	"github.com/renewa/renewa/internal/config"
	"github.com/renewa/renewa/internal/db"
	"github.com/renewa/renewa/internal/icons"
	"github.com/renewa/renewa/internal/ledger"
	"github.com/renewa/renewa/internal/model"
	"github.com/uptrace/bun"
)

const (
	DemoUserID          = "usr_demo_renewa"
	DemoEmail           = "demo@renewa.local"
	DemoUsername        = "demo"
	DemoPassword        = "renewa-demo"
	DemoStatusWallToken = "demo-status-wall-renewa"
	DemoVpsCardToken    = "demo-vps-card-bwh-dc6"
	DemoICalToken       = "demo-ical-feed-renewa"
)

// EnsureSeeded populates demo data when DEMO_MODE=true and no users exist yet.
func EnsureSeeded(
	ctx context.Context,
	bundb *bun.DB,
	encKey []byte,
	cfg config.Config,
	rates *ledger.RateService,
	iconSvc *icons.Service,
	agentSvc *agent.Service,
) error {
	if !cfg.DemoMode {
		return nil
	}
	cnt, err := bundb.NewSelect().Model((*model.User)(nil)).Count(ctx)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	return ResetDemoData(ctx, bundb, encKey, cfg, rates, iconSvc, agentSvc)
}

// ResetDemoData wipes and deterministically re-seeds all demo assets, monitors, proposals, and share links.
func ResetDemoData(
	ctx context.Context,
	bundb *bun.DB,
	encKey []byte,
	cfg config.Config,
	rates *ledger.RateService,
	iconSvc *icons.Service,
	agentSvc *agent.Service,
) error {
	_ = rates.EnsureBaselineRates(ctx)

	now := time.Now().UTC()
	nowIso := now.Format(time.RFC3339)
	today := ledger.TodayInLocation(cfg.Location)
	addDays := func(d int) string {
		dt, err := ledger.ParseDate(today)
		if err != nil {
			dt = now
		}
		return ledger.FormatDate(dt.AddDate(0, 0, d))
	}

	pwHash, err := db.HashPassword(DemoPassword)
	if err != nil {
		return err
	}

	err = bundb.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		// Preserve active sessions for DemoUserID so logged-in demo visitors are not kicked out on reset.
		_, _ = tx.NewDelete().Model((*model.User)(nil)).Where("id != ?", DemoUserID).Exec(ctx)

		demoUser := model.User{
			ID:              DemoUserID,
			Email:           DemoEmail,
			Username:        DemoUsername,
			PasswordHash:    pwHash,
			Role:            "admin",
			PrimaryCurrency: "CNY",
			Timezone:        cfg.TZ,
			Locale:          "zh-CN",
			CreatedAt:       nowIso,
			UpdatedAt:       nowIso,
		}
		_, err := tx.NewInsert().
			Model(&demoUser).
			On("CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, username = EXCLUDED.username, password_hash = EXCLUDED.password_hash, primary_currency = EXCLUDED.primary_currency, updated_at = EXCLUDED.updated_at").
			Exec(ctx)
		if err != nil {
			return err
		}

		// Clean existing business records for DemoUserID
		for _, tbl := range []any{
			(*model.AgentProposalRow)(nil),
			(*model.ShareLinkRow)(nil),
			(*model.NotificationLog)(nil),
			(*model.NotificationRuleRow)(nil),
			(*model.NotificationChannelRow)(nil),
			(*model.MonitorHeartbeat)(nil),
			(*model.Monitor)(nil),
			(*model.AssetCostShare)(nil),
			(*model.AssetVpsProfileRow)(nil),
			(*model.AssetDomainProfileRow)(nil),
			(*model.AssetRow)(nil),
			(*model.MailSourceRow)(nil),
			(*model.TelegramBindingRow)(nil),
		} {
			if _, dErr := tx.NewDelete().Model(tbl).Where("user_id = ?", DemoUserID).Exec(ctx); dErr != nil {
				return dErr
			}
		}

		strPtr := func(s string) *string { return &s }
		intPtr := func(i int) *int { return &i }
		fltPtr := func(f float64) *float64 { return &f }
		boolPtr := func(b bool) *bool { return &b }

		// 1. Seed rich Subscriptions, VPS, Domains & SSL
		bwhID, err := ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "BandwagonHOST LA DC6 CN2 GIA-E",
			Kind:          "vps",
			ProviderName:  strPtr("BandwagonHOST"),
			Category:      strPtr("海外主力线路机"),
			Tags:          []string{"主力节点", "CN2 GIA", "美西"},
			IconURL:       strPtr("/api/icons/svg/bandwagonhost"),
			BrandColor:    strPtr("#4F46E5"),
			RenewalURL:    strPtr("https://bwh81.net"),
			Notes:         strPtr("电子商务限量版，三网回程 CN2 GIA，KiwiVM 面板支持免费换机房"),
			AmountMinor:   4999,
			Currency:      "USD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("month"),
			CycleCount:    intPtr(3),
			StartedAt:     strPtr(addDays(-38)),
			NextRenewalAt: strPtr(addDays(52)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
			VpsProfile: &ledger.VpsProfileInput{
				IPAddress:       strPtr("173.242.115.88"),
				IPv6Address:     strPtr("2607:8700:112::88"),
				RegionCode:      strPtr("US"),
				Datacenter:      strPtr("USCA_6 (Los Angeles DC6)"),
				RouteTags:       []string{"CN2 GIA", "9929", "CMIN2"},
				CPUCores:        fltPtr(2),
				MemoryMB:        intPtr(2048),
				DiskGB:          intPtr(40),
				DiskType:        strPtr("NVMe"),
				BandwidthMbps:   intPtr(2500),
				TrafficLimitGB:  intPtr(1000),
				TrafficResetDay: intPtr(12),
				PanelURL:        strPtr("https://kiwivm.64clouds.com"),
			},
		})
		if err != nil {
			return err
		}

		dmitID, err := ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "DMIT HKG Pro Tier-1",
			Kind:          "vps",
			ProviderName:  strPtr("DMIT"),
			Category:      strPtr("亚太低延迟主机"),
			Tags:          []string{"香港", "低延迟", "生产网关"},
			IconURL:       strPtr("/api/icons/svg/dmit"),
			BrandColor:    strPtr("#0284C7"),
			RenewalURL:    strPtr("https://www.dmit.io"),
			AmountMinor:   3990,
			Currency:      "USD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("month"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-19)),
			NextRenewalAt: strPtr(addDays(11)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
			VpsProfile: &ledger.VpsProfileInput{
				IPAddress:       strPtr("154.17.22.106"),
				RegionCode:      strPtr("HK"),
				Datacenter:      strPtr("HKG Equinix"),
				RouteTags:       []string{"CN2 GIA", "CTG", "BGP"},
				CPUCores:        fltPtr(2),
				MemoryMB:        intPtr(2048),
				DiskGB:          intPtr(40),
				DiskType:        strPtr("NVMe"),
				BandwidthMbps:   intPtr(500),
				TrafficLimitGB:  intPtr(500),
				TrafficResetDay: intPtr(1),
			},
		})
		if err != nil {
			return err
		}

		racknerdID, err := ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "RackNerd San Jose 黑五特价机",
			Kind:          "vps",
			ProviderName:  strPtr("RackNerd"),
			Category:      strPtr("备用测试机"),
			Tags:          []string{"黑五特价", "吃灰观察"},
			IconURL:       strPtr("/api/icons/svg/racknerd"),
			BrandColor:    strPtr("#2563EB"),
			RenewalURL:    strPtr("https://my.racknerd.com"),
			AmountMinor:   1098,
			Currency:      "USD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("year"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-210)),
			NextRenewalAt: strPtr(addDays(155)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
			VpsProfile: &ledger.VpsProfileInput{
				IPAddress:      strPtr("192.3.165.42"),
				RegionCode:     strPtr("US"),
				Datacenter:     strPtr("San Jose"),
				RouteTags:      []string{"BGP", "163"},
				CPUCores:       fltPtr(1),
				MemoryMB:       intPtr(1024),
				DiskGB:         intPtr(20),
				DiskType:       strPtr("SSD"),
				BandwidthMbps:  intPtr(1000),
				TrafficLimitGB: intPtr(2000),
			},
		})
		if err != nil {
			return err
		}

		// Subscriptions (including Netflix cost-share & Adobe trial warning)
		_, err = ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "ChatGPT Plus",
			Kind:          "subscription",
			ProviderName:  strPtr("OpenAI"),
			Category:      strPtr("AI 生产力"),
			Tags:          []string{"LLM", "日常刚需"},
			IconURL:       strPtr("/api/icons/svg/openai"),
			BrandColor:    strPtr("#10A37F"),
			RenewalURL:    strPtr("https://chatgpt.com"),
			AmountMinor:   2000,
			Currency:      "USD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("month"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-24)),
			NextRenewalAt: strPtr(addDays(6)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
		})
		if err != nil {
			return err
		}

		_, err = ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "Netflix 4K 港区家庭车",
			Kind:          "subscription",
			ProviderName:  strPtr("Netflix"),
			Category:      strPtr("流媒体娱乐"),
			Tags:          []string{"合租发车", "4K Dolby"},
			IconURL:       strPtr("/api/icons/svg/netflix"),
			BrandColor:    strPtr("#E50914"),
			RenewalURL:    strPtr("https://www.netflix.com"),
			AmountMinor:   9300,
			Currency:      "HKD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("month"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-16)),
			NextRenewalAt: strPtr(addDays(14)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
			CostShares: []ledger.CostShareInput{
				{MemberName: "阿杰", Contact: strPtr("@ajie_tg"), ShareAmountMinor: 2200, Currency: "CNY", PaidStatus: "paid", NextCollectAt: strPtr(addDays(14))},
				{MemberName: "小林", Contact: strPtr("WeChat: lin_dev"), ShareAmountMinor: 2200, Currency: "CNY", PaidStatus: "paid", NextCollectAt: strPtr(addDays(14))},
				{MemberName: "老周", Contact: strPtr("@zhou_ops"), ShareAmountMinor: 2200, Currency: "CNY", PaidStatus: "pending", NextCollectAt: strPtr(addDays(2))},
			},
		})
		if err != nil {
			return err
		}

		_, err = ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "GitHub Copilot Pro",
			Kind:          "subscription",
			ProviderName:  strPtr("GitHub"),
			Category:      strPtr("AI 生产力"),
			Tags:          []string{"IDE", "编程"},
			IconURL:       strPtr("/api/icons/svg/github"),
			BrandColor:    strPtr("#24292F"),
			RenewalURL:    strPtr("https://github.com/settings/copilot"),
			AmountMinor:   1000,
			Currency:      "USD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("month"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-11)),
			NextRenewalAt: strPtr(addDays(19)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
		})
		if err != nil {
			return err
		}

		_, err = ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "YouTube Premium",
			Kind:          "subscription",
			ProviderName:  strPtr("Google"),
			Category:      strPtr("流媒体娱乐"),
			Tags:          []string{"免广告", "YouTube Music"},
			IconURL:       strPtr("/api/icons/svg/youtube"),
			BrandColor:    strPtr("#FF0000"),
			RenewalURL:    strPtr("https://www.youtube.com/paid_memberships"),
			AmountMinor:   19900,
			Currency:      "TWD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("month"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-26)),
			NextRenewalAt: strPtr(addDays(4)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
		})
		if err != nil {
			return err
		}

		_, err = ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "Adobe Creative Cloud 全家桶试用",
			Kind:          "subscription",
			ProviderName:  strPtr("Adobe"),
			Category:      strPtr("设计创意"),
			Tags:          []string{"试用防反薅", "需退订"},
			IconURL:       strPtr("/api/icons/svg/adobe"),
			BrandColor:    strPtr("#FF0000"),
			RenewalURL:    strPtr("https://account.adobe.com/plans"),
			AmountMinor:   5999,
			Currency:      "USD",
			BillingMode:   "trial",
			CycleUnit:     strPtr("month"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-10)),
			NextRenewalAt: strPtr(addDays(4)),
			CancelByAt:    strPtr(addDays(3)),
			AutoRenew:     boolPtr(true),
			Status:        "trialing",
		})
		if err != nil {
			return err
		}

		domainID, err := ledger.InsertAssetTx(ctx, tx, DemoUserID, ledger.CreateAssetInput{
			Name:          "renewa.dev",
			Kind:          "domain",
			ProviderName:  strPtr("Cloudflare"),
			Category:      strPtr("域名与证书"),
			Tags:          []string{"主域名", "RDAP自动同步"},
			IconURL:       strPtr("/api/icons/svg/cloudflare"),
			BrandColor:    strPtr("#F38020"),
			RenewalURL:    strPtr("https://dash.cloudflare.com"),
			AmountMinor:   1200,
			Currency:      "USD",
			BillingMode:   "recurring",
			CycleUnit:     strPtr("year"),
			CycleCount:    intPtr(1),
			StartedAt:     strPtr(addDays(-340)),
			NextRenewalAt: strPtr(addDays(25)),
			AutoRenew:     boolPtr(true),
			Status:        "active",
			DomainProfile: &ledger.DomainProfileInput{
				DomainName:   "renewa.dev",
				Registrar:    strPtr("Cloudflare, Inc."),
				Nameservers:  []string{"ada.ns.cloudflare.com", "bob.ns.cloudflare.com"},
				AutoSyncRdap: boolPtr(true),
				AutoSyncSSL:  boolPtr(true),
			},
		})
		if err != nil {
			return err
		}

		// 2. Seed 4 Pulse Monitors + 48 Heartbeats each
		type monSeed struct {
			id      string
			assetID string
			name    string
			mType   string
			target  string
			state   string
			baseLat int
			failCnt int
		}
		monSeeds := []monSeed{
			{"mon_demo_bwh", bwhID, "BWH LA DC6 节点 TCP 探针", "tcp", "173.242.115.88:443", "up", 138, 0},
			{"mon_demo_dmit", dmitID, "DMIT HKG 网关 HTTPS", "http", "https://154.17.22.106", "up", 34, 0},
			{"mon_demo_dom", domainID, "renewa.dev 官网在线检测", "http", "https://renewa.dev", "up", 52, 0},
			{"mon_demo_rn", racknerdID, "RackNerd San Jose SSH 拨测", "tcp", "192.3.165.42:22", "down", 0, 6},
		}

		twoHundred := 200
		for _, ms := range monSeeds {
			aid := ms.assetID
			var expPtr *int
			if ms.mType == "http" {
				expPtr = &twoHundred
			}
			monRow := model.Monitor{
				ID:                  ms.id,
				UserID:              DemoUserID,
				AssetID:             &aid,
				Name:                ms.name,
				Type:                ms.mType,
				Target:              ms.target,
				IntervalSeconds:     300,
				TimeoutMs:           5000,
				ExpectedStatus:      expPtr,
				Enabled:             true,
				CurrentState:        ms.state,
				ConsecutiveFailures: ms.failCnt,
				LastCheckedAt:       &nowIso,
				LastStateChangedAt:  &nowIso,
				CreatedAt:           nowIso,
				UpdatedAt:           nowIso,
			}
			if _, err := tx.NewInsert().Model(&monRow).Exec(ctx); err != nil {
				return err
			}

			hbs := make([]model.MonitorHeartbeat, 0, 48)
			for i := 47; i >= 0; i-- {
				ts := now.Add(-time.Duration(i*30) * time.Minute).Format(time.RFC3339)
				st := "up"
				var latPtr *int
				var errPtr *string
				if ms.state == "down" && i < 18 {
					st = "down"
					eMsg := "dial tcp 192.3.165.42:22: i/o timeout"
					errPtr = &eMsg
				} else {
					base := ms.baseLat
					if base == 0 {
						base = 175
					}
					jitter := ((i * 7) % 19) - 9
					lat := base + jitter
					latPtr = &lat
				}
				hbs = append(hbs, model.MonitorHeartbeat{
					ID:           fmt.Sprintf("hb_%s_%02d", ms.id, i),
					UserID:       DemoUserID,
					MonitorID:    ms.id,
					Status:       st,
					LatencyMs:    latPtr,
					ErrorMessage: errPtr,
					CheckedAt:    ts,
				})
			}
			if _, err := tx.NewInsert().Model(&hbs).Exec(ctx); err != nil {
				return err
			}
		}

		// 3. Seed Notification Channel & Rule
		encTgCfg, _ := db.EncryptJSON(encKey, map[string]any{
			"type":     "telegram",
			"botToken": "7100293847:AAHdemoTokenMaskedForShowcaseOnly99",
			"chatId":   "102938475",
		}, DemoUserID)
		chID := "nch_demo_tg"
		chRow := model.NotificationChannelRow{
			ID:              chID,
			UserID:          DemoUserID,
			Type:            "telegram",
			Name:            "Telegram 随身运维通知",
			EncryptedConfig: encTgCfg,
			Enabled:         true,
			CreatedAt:       nowIso,
			UpdatedAt:       nowIso,
		}
		if _, err := tx.NewInsert().Model(&chRow).Exec(ctx); err != nil {
			return err
		}

		winStart, winEnd := "08:00", "22:30"
		ruleRow := model.NotificationRuleRow{
			ID:                      "nrul_demo_global",
			UserID:                  DemoUserID,
			Name:                    "全局默认到期与离线策略",
			RenewalDaysBeforeJSON:   "[7,3,1,0]",
			CancelByDaysBeforeJSON:  "[3,2,1,0]",
			MonitorFailureThreshold: 3,
			NotifyOnMonitorRecover:  true,
			AllowedWindowStart:      &winStart,
			AllowedWindowEnd:        &winEnd,
			ChannelIDsJSON:          fmt.Sprintf("[%q]", chID),
			Enabled:                 true,
			CreatedAt:               nowIso,
			UpdatedAt:               nowIso,
		}
		if _, err := tx.NewInsert().Model(&ruleRow).Exec(ctx); err != nil {
			return err
		}

		logSummary := "[DEMO_MODE] Simulated renewal reminder for ChatGPT Plus (6 days left)"
		logRow := model.NotificationLog{
			ID:              "nlog_demo_1",
			UserID:          DemoUserID,
			ChannelID:       &chID,
			EventType:       "renewal_reminder",
			DedupeKey:       "demo:seed:1",
			Status:          "sent",
			ResponseSummary: &logSummary,
			SentAt:          nowIso,
		}
		_, _ = tx.NewInsert().Model(&logRow).Exec(ctx)

		// 4. Seed 3 Public Share Links (Status Wall, VPS Trade Card, iCal Feed)
		wallCfg, _ := json.Marshal(model.ShareLinkConfig{
			Title:           "Renewa 全球自托管服务与节点状态墙",
			Subtitle:        "由 Renewa 驱动 · 敏感金额与真实 IP 已自动脱敏",
			HideAmounts:     true,
			HideIPAddresses: true,
			ShowPulseBars:   true,
		})
		askingMinor := int64(23500) // ¥235.00 CNY asking price
		askingCur := "CNY"
		vpsCardCfg, _ := json.Marshal(model.ShareLinkConfig{
			Title:            "出 BandwagonHOST LA DC6 CN2 GIA-E 限量版",
			HideAmounts:      false,
			HideIPAddresses:  true,
			ShowPulseBars:    true,
			AskingPriceMinor: &askingMinor,
			AskingCurrency:   &askingCur,
			ContactNote:      "带原邮改邮箱出，剩余价值自动折算，联系 TG @renewa_demo",
		})
		icalCfg, _ := json.Marshal(model.ShareLinkConfig{HideAmounts: false})

		shares := []model.ShareLinkRow{
			{
				ID:         "shr_demo_wall",
				UserID:     DemoUserID,
				Type:       "status_wall",
				Token:      DemoStatusWallToken,
				ConfigJSON: string(wallCfg),
				Enabled:    true,
				CreatedAt:  nowIso,
				UpdatedAt:  nowIso,
			},
			{
				ID:         "shr_demo_vpscard",
				UserID:     DemoUserID,
				Type:       "vps_card",
				Token:      DemoVpsCardToken,
				AssetID:    &bwhID,
				ConfigJSON: string(vpsCardCfg),
				Enabled:    true,
				CreatedAt:  nowIso,
				UpdatedAt:  nowIso,
			},
			{
				ID:         "shr_demo_ical",
				UserID:     DemoUserID,
				Type:       "ical",
				Token:      DemoICalToken,
				ConfigJSON: string(icalCfg),
				Enabled:    true,
				CreatedAt:  nowIso,
				UpdatedAt:  nowIso,
			},
		}
		if _, err := tx.NewInsert().Model(&shares).Exec(ctx); err != nil {
			return err
		}

		// Store domainID & racknerdID onto closure vars via proposals outside tx
		_ = domainID
		_ = racknerdID
		return nil
	})
	if err != nil {
		return err
	}

	// 5. Seed 3 Human-in-the-loop Pending Proposals in Agent Inbox (including IconCandidates!)
	if agentSvc != nil {
		var hetznerCandidates []model.IconCandidate
		if iconSvc != nil {
			hetznerCandidates = iconSvc.Recommend(ctx, "Hetzner Cloud CX22", "Hetzner", []string{"hetzner", "linux", "docker"}, "", 6, false, false)
		}
		defaultIcon := "/api/icons/svg/hetzner"
		defaultColor := "#D50C2D"
		if len(hetznerCandidates) > 0 {
			defaultIcon = hetznerCandidates[0].IconURL
			if hetznerCandidates[0].BrandColor != nil {
				defaultColor = *hetznerCandidates[0].BrandColor
			}
		}

		unitMonth := "month"
		cntOne := 1
		autoTrue := true
		nextHetzner := addDays(30)
		providerHetzner := "Hetzner"
		catVps := "欧洲云主机"
		ipHetzner := "88.198.41.120"
		regDE := "DE"
		dcFSN := "Falkenstein FSN1"
		cores := float64(2)
		mem := 4096
		disk := 40
		nvme := "NVMe"
		excerptTG := "[Telegram 转发] Hetzner Invoice #INV-2026-88412: Cloud Server CX22 (2 vCPU, 4GB RAM, 40GB NVMe, Falkenstein DE, IP 88.198.41.120) — €4.51 / month"

		_, _ = agentSvc.CreateProposal(ctx, DemoUserID, agent.CreateProposalInput{
			Source:     "telegram",
			ActionType: "create_asset",
			ProposedPayload: map[string]any{
				"actionType": "create_asset",
				"asset": ledger.CreateAssetInput{
					Name:          "Hetzner Cloud CX22 纽伦堡",
					Kind:          "vps",
					ProviderName:  &providerHetzner,
					Category:      &catVps,
					Tags:          []string{"欧洲建站", "高性价比"},
					IconURL:       &defaultIcon,
					BrandColor:    &defaultColor,
					AmountMinor:   451,
					Currency:      "EUR",
					BillingMode:   "recurring",
					CycleUnit:     &unitMonth,
					CycleCount:    &cntOne,
					StartedAt:     &today,
					NextRenewalAt: &nextHetzner,
					AutoRenew:     &autoTrue,
					VpsProfile: &ledger.VpsProfileInput{
						IPAddress:  &ipHetzner,
						RegionCode: &regDE,
						Datacenter: &dcFSN,
						RouteTags:  []string{"BGP"},
						CPUCores:   &cores,
						MemoryMB:   &mem,
						DiskGB:     &disk,
						DiskType:   &nvme,
					},
				},
				"iconCandidates": hetznerCandidates,
			},
			Confidence:       0.95,
			ReasoningSummary: "从 Telegram 转发账单识别到新购 Hetzner Cloud CX22（€4.51/月），已自动匹配候选品牌图标，确认入库时将自动落盘保存",
			RawExcerpt:       &excerptTG,
		})

		// Lookup seeded RackNerd & Domain IDs for realistic update/renew diff proposals
		items, _, _ := agentSvc.ListProposals(ctx, DemoUserID, "pending")
		_ = items

		var rnRow model.AssetRow
		if bundb.NewSelect().Model(&rnRow).Where("user_id = ? AND name LIKE 'RackNerd%'", DemoUserID).Limit(1).Scan(ctx) == nil {
			rnID := rnRow.ID
			_, _ = agentSvc.CreateProposal(ctx, DemoUserID, agent.CreateProposalInput{
				Source:         "watchdog",
				ActionType:     "update_asset",
				TargetAssetID:  &rnID,
				BeforeSnapshot: map[string]any{"name": rnRow.Name, "autoRenew": true, "status": "active"},
				ProposedPayload: map[string]any{
					"actionType":    "update_asset",
					"targetAssetId": rnID,
					"patch": map[string]any{
						"autoRenew": false,
						"status":    "pending_cancel",
					},
					"diffFields": []agent.ProposalDiffField{
						{Field: "autoRenew", Label: "自动续费", Before: true, After: false},
						{Field: "status", Label: "资产状态", Before: "active", After: "pending_cancel"},
					},
				},
				Confidence:       0.91,
				ReasoningSummary: "Watchdog 巡检发现 RackNerd San Jose 连续 6 次拨测离线且仍开启自动续费，建议标记为待取消防止吃灰扣款",
			})
		}
	}

	return nil
}
