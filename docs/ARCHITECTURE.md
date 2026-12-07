# Renewa 系统架构设计（ARCHITECTURE.md）

## 1. 产品定位

**Renewa** 是面向个人极客、VPS 玩家与家庭自托管场景的开源订阅与数字资产管理平台：
- **零 CGO 单静态二进制 & 极简 Docker 部署**：后端采用纯 Go（`CGO_ENABLED=0`）内嵌纯 Go SQLite（WAL 模式）与 React 19 前端静态产物，无需 Node 运行时或外部数据库，挂载一个 `./data` 目录即可完整备份与迁移。
- **统一账本 + 多态资产档案**：同时管理流媒体/软件会员、VPS 服务器（含硬件配置、流量重置日、实时二手剩余价值与一键脱敏出机名片）、域名与 SSL 证书（自动查 RDAP / WHOIS / TLS 证书链刷新到期日），并内置轻量 TCP / HTTP(S) 在线拨测。
- **内置多模态智能 Agent（BYOK）与本地化图标引擎**：支持 Web 端 `⌘K` 全局副驾与拖拽录入、Telegram Bot 双向对话与转发录入、IMAP / Webhook 账单邮箱自动抓取入“待确认收件箱”、自动推荐品牌图标（内置 3,477+ 品牌库 + Iconify 在线库 + 官网 Favicon 抓取消毒落盘），以及支出与吃灰 VPS 主动巡检。

---

## 2. 总体分层架构

```mermaid
flowchart TB
    subgraph Entry["多端交互与采集入口"]
        Web["内嵌 Web SPA (React 19 + HeroUI v3)<br/>Bento 看板 / 卡片墙 / 表格 / 日历 / ⌘K 副驾"]
        TGBot["Telegram Bot 双向入口 (telebot.v4)<br/>转发截图或买鸡消息 / 内联按钮确认 / 查账"]
        MailIn["账单邮件入口 (go-imap/v2 + enmime)<br/>IMAP 增量 UID 拉取 / 入站邮件 Webhook"]
        PublicPage["免登录公开分享面<br/>脱敏资产状态墙 / VPS 出机残值名片 / golang-ical 订阅"]
    end

    subgraph Server["单静态二进制 (Go 1.27 + chi/v5 + //go:embed)"]
        API["REST & SSE 流式接口层 + embed.FS 静态托管<br/>HttpOnly Session / user_id 隔离"]
        NetGuard["套接字级防 SSRF 网关 (code.dny.dev/ssrf)<br/>统一守护 HTTP / TCP / TLS / IMAP / Favicon"]

        subgraph AgentLayer["智能层 (cloudwego/eino BYOK)"]
            Parser["多模态解析与已有资产去重<br/>OpenAI / Claude / Gemini / OpenAI-Compatible"]
            Copilot["Tool-Calling 副驾 & Watchdog 巡检<br/>查账卡片 / 搜品牌图标 / 吃灰离线 VPS 诊断"]
            ProposalBox["待确认提案中心 (agent_proposals)<br/>Diff 卡片 + 候选图标点选，人工确认后事务落库"]
        end

        subgraph CoreLayer["确定性核心底座 (零 LLM 依赖)"]
            Ledger["账本与价值引擎 (shopspring/decimal)<br/>多币种汇率 / 月末锚点递推 / 合租分摊 / VPS 剩余价值"]
            DomainSync["域名 & SSL 同步器<br/>openrdap + likexian/whois-parser + crypto/tls"]
            Pulse["轻量在线拨测器 (Pulse)<br/>定时 TCP / HTTP(S) 连通性与 48 格心跳记录"]
            Notifier["多渠道通知投递 (shoutrrr + 签名 Webhook)<br/>TG / Bark / SMTP / 企微 / 飞书 / ntfy / Webhook"]
            Icons["图标检索与本地化服务 (bluemonday)<br/>3,477+ 内嵌品牌索引 / Iconify / Favicon 抓取落盘"]
        end
    end

    subgraph Storage["单目录持久化 (/app/data)"]
        DB[("纯 Go SQLite WAL (uptrace/bun + modernc)<br/>renewa.db")]
        Files[("本地持久化图标与密钥<br/>uploads/icons/ & .encryption_key")]
    end

    Web --> API
    PublicPage --> API
    TGBot --> AgentLayer
    MailIn --> Parser
    API --> CoreLayer
    API --> AgentLayer
    Parser --> Icons
    Parser --> ProposalBox
    Copilot --> ProposalBox
    Copilot --> Ledger
    Copilot --> Icons
    ProposalBox -->|"确认入库：先落盘图标，再单事务写库"| Ledger
    CoreLayer --> NetGuard
    AgentLayer --> NetGuard
    CoreLayer --> DB
    AgentLayer --> DB
    Icons --> Files
```

---

## 3. 代码仓库布局

```text
renewa/
├── cmd/
│   └── renewa/
│       └── main.go             # 单二进制启动入口（配置、SQLite WAL、cron 调度与优雅停机）
├── internal/
│   ├── config/                 # 环境变量解析（兼容全部运行与安全配置）
│   ├── db/                     # modernc.org/sqlite WAL、18 张表幂等迁移、AES-256-GCM & scrypt
│   ├── model/                  # Bun 表结构体与前端对齐的 camelCase JSON DTO
│   ├── netguard/               # code.dny.dev/ssrf 全局安全 Dialer 与 SafeHTTPClient
│   ├── ledger/                 # decimal 汇率与残值计算、周期推进、资产 CRUD、看板聚合、导入导出
│   ├── monitor/                # openrdap/whois-parser/TLS 同步与 TCP/HTTP Pulse 拨测
│   ├── notify/                 # shoutrrr 多渠道投递 + 企微/飞书签名 Webhook + 幂等提醒扫描
│   ├── share/                  # 脱敏公开状态墙、VPS 出机残值名片与 golang-ical 订阅源
│   ├── icons/                  # //go:embed 3,477+ 品牌库、Iconify 检索、Favicon 抓取、bluemonday 消毒落盘
│   ├── agent/                  # cloudwego/eino 多模型 BYOK、多模态提取、Copilot SSE、Proposals 审批、Watchdog
│   ├── integrations/           # telebot.v4 双向 TG Bot + go-imap/v2 & enmime 邮件采集 + 入站 Webhook
│   ├── demo/                   # DEMO_MODE 丰富演示种子与周期重置
│   └── server/                 # chi/v5 路由装配、Cookie 会话鉴权、embed.FS SPA 静态回退托管
├── web/                        # React 19 + Vite + Tailwind CSS v4 + HeroUI v3 前端工程
│   ├── embed.go                # //go:embed all:dist 将前端构建产物打进 Go 二进制
│   └── src/
│       ├── components/         # Bento 看板、品牌微光卡片墙、IconPickerStrip、⌘K 副驾、Diff 卡片
│       ├── pages/              # Dashboard、Assets、Pulse、Inbox、Settings、PublicWall、PublicVpsCard
│       └── shared/             # 前端共享 Schema 与金额/残值/脱敏纯函数
├── scripts/
│   └── gen-icons-index.mjs     # 从 simple-icons 生成紧凑 gzip 索引供 internal/icons 内嵌
├── Dockerfile                  # 三阶段构建：Node 构建前端 -> Go 编译零 CGO 静态二进制 -> Alpine 极简镜像
├── docker-compose.yml
├── Makefile
└── go.mod
```

---

## 4. 核心数据模型（18 张 SQLite 表）

所有用户态表均包含 `user_id` 外键并建立复合索引，支持多用户强隔离与 `DEMO_MODE` 重置。

- **账号与汇率**：`users`、`sessions`（仅存 SHA-256 `token_hash`）、`system_settings`、`exchange_rates`（全局自动同步 + 用户手动覆盖）。
- **多态资产与合租**：`assets`（`amount_minor` 最小货币单位整数、`cancel_by_at` 防反薅截止日）、`asset_vps_profiles`（硬件规格、线路标签、流量重置日）、`asset_domain_profiles`（RDAP 与 SSL 端口配置）、`asset_cost_shares`（拼车席位与回血净成本）。
- **在线拨测（Pulse）**：`monitors`、`monitor_heartbeats`（保留近期心跳与 24h 可用率，每日自动裁剪 7 天前历史防止单文件膨胀）。
- **通知与公开分享**：`notification_channels`（AES-256-GCM 加密配置）、`notification_rules`、`notification_logs`（`(user_id, dedupe_key)` 唯一索引防重发）、`share_links`（公开状态墙、单台 VPS 出机名片、`.ics` 日历流）。
- **智能 Agent 与外部集成**：`ai_configs`、`mail_sources`、`telegram_bindings`、`agent_proposals`（承载变更前后快照、结构化 Diff 与 `iconCandidates` 候选品牌图标）。

---

## 5. 技术栈与成熟依赖选型

| 能力域 | 选型 / 依赖库 | 用途与工程价值 |
| :--- | :--- | :--- |
| **HTTP 路由与静态内嵌** | `github.com/go-chi/chi/v5` + 标准库 `embed` | 轻量 REST API、SSE 流式 Agent 输出与单二进制前端 SPA 托管 |
| **数据库与零 CGO 驱动** | `github.com/uptrace/bun` + `modernc.org/sqlite` | 纯 Go SQLite WAL 引擎，无需 C/C++ 编译链即可交叉编译静态二进制 |
| **套接字级防 SSRF** | `code.dny.dev/ssrf` | 挂载于 `net.Dialer.Control`，从底层套接字阻断私网/回环/链路本地/DNS Rebinding |
| **十进制金融与残值计算** | `github.com/shopspring/decimal` | 精确多币种汇率换算、月均/年化折算与 VPS 实时剩余价值比例计算 |
| **域名 RDAP / WHOIS / SSL** | `github.com/openrdap/rdap` + `github.com/likexian/whois-parser` + `crypto/tls` | RDAP 优先、全球注册局 WHOIS 解析兜底与叶子证书到期时间提取 |
| **多渠道通知投递** | `github.com/nicholas-fedor/shoutrrr` + 签名 Webhook | 统一覆盖 Telegram、Bark、SMTP、ntfy、企业微信、飞书与自定义 HMAC Webhook |
| **iCal 日历订阅** | `github.com/arran4/golang-ical` | 标准 RFC 5545 `.ics` 日历流序列化 |
| **图标清洗与 HTML 解析** | `github.com/microcosm-cc/bluemonday` + `golang.org/x/net/html` | 严格白名单清洗在线 Iconify 与官网 SVG Favicon，持久化至 `uploads/icons/` |
| **多模型 BYOK Agent** | `github.com/cloudwego/eino` + `eino-ext`（OpenAI / Claude / Gemini） | 统一多模态图文输入、Tool-Calling 编排与 SSE 流式响应 |
| **双向 TG 与 IMAP 采集** | `gopkg.in/telebot.v4` + `github.com/emersion/go-imap/v2` + `github.com/jhillyerd/enmime` | Telegram 转发录入/内联按钮审批，以及复杂 MIME 账单邮件增量解析 |
| **前端 UI 与状态管理** | `React 19` + `Vite` + `Tailwind CSS v4` + `HeroUI v3` + `TanStack Router/Query/Table` | 深浅色 Bento 看板、品牌微光卡片墙（默认视图并记忆切换）、三视图账本与 `⌘K` 副驾 |
