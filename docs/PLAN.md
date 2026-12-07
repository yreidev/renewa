# Renewa 产品决策与分阶段实施计划（PLAN.md）

## 1. 已确认架构与立项决策

| 决策项 | 确认结论 |
| :--- | :--- |
| **项目名与交付形态** | `renewa`，零 CGO 单静态 Go 二进制内嵌 React 前端 + 极简 Alpine Docker 一键部署 |
| **前后端技术栈** | **后端**：`Go 1.27` + `chi/v5` + `uptrace/bun` + `modernc.org/sqlite (WAL)` + `cloudwego/eino`；**前端**：`React 19` + `Vite` + `Tailwind CSS v4` + `HeroUI v3`（`@heroui/react` + `@heroui/styles`） |
| **账号与演示边界** | 轻量多用户（首次启动 `/setup` 创建管理员，后台可开关注册，全表 `user_id` 隔离）+ 内置定时重置示例数据的 `DEMO_MODE` |
| **确定性核心范围** | 多币种自动汇率账本（含试用防反薅连催、合租分摊）+ VPS 深度档案（配置/线路/流量重置日/实时二手剩余价值/一键脱敏出机名片）+ 域名 RDAP/WHOIS & SSL 证书到期自动同步 + 轻量定时 TCP/HTTP 在线拨测 + 7 渠道推送（`shoutrrr` + 企微/飞书签名）+ `golang-ical` 日历订阅与脱敏公开状态墙 |
| **内置智能 Agent 与图标库** | **BYOK 多模型旗舰版**：Web `⌘K` 智能副驾与多模态拖拽录入（所有写操作走 `agent_proposals` Diff 待确认卡片，自动从 3,477+ 内嵌品牌库 / Iconify 在线库 / 官网 Favicon 推荐图标并在确认时持久化落盘本地）+ Telegram Bot 双向转发录入/内联按钮确认/对话查账 + IMAP 轮询与入站 Webhook 账单邮箱自动抓取 + 吃灰 VPS 与支出巡检简报 |

---

## 2. 实施里程碑（Milestones）

- [x] **Milestone 1–4（全功能前端与核心交互打磨）**：完成 React 19 + HeroUI v3 全套界面（深浅色主题、Bento 仪表盘、默认记忆的品牌微光卡片墙 / 高密度表格 / 续费日历三视图、隐私打码、合租席位、VPS 出机残值名片、`⌘K` 副驾、待确认收件箱及 `IconPickerStrip` 候选图标点选与官网 Favicon 抓取）。
- [x] **Milestone 5（Go 零 CGO 单二进制后端重构升级）**：
  - [x] 平迁前端至 `web/`，收敛前端共享纯函数至 `web/src/shared/`，彻底清理旧 Node 服务端与冗余 Workspace 配置。
  - [x] 构建 `internal/db`（`uptrace/bun` + `modernc.org/sqlite` WAL 18 张表迁移、AES-256-GCM AAD 加密、`scrypt`）与 `internal/netguard`（`code.dny.dev/ssrf` 套接字级防 SSRF）。
  - [x] 实现确定性账本（`shopspring/decimal`）、RDAP/WHOIS/TLS 同步（`openrdap` + `likexian/whois-parser`）、Pulse 拨测、`shoutrrr` 多渠道通知、`golang-ical` 分享与 `bluemonday` SVG 消毒本地化图标服务。
  - [x] 基于 `cloudwego/eino` 实现 OpenAI / Claude / Gemini / OpenAI-Compatible BYOK 多模态提取、Copilot SSE 流式对话、`agent_proposals` 单事务落库审批、Watchdog 巡检，以及 `telebot.v4` TG Bot 与 `go-imap/v2` + `enmime` 邮件接入。
  - [x] 通过 `//go:embed` 将 `web/dist` 与 3,477+ 品牌图标索引打包为单个零依赖可执行文件 `renewa`，并升级三阶段极简 Alpine `Dockerfile`。
