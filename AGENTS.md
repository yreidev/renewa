# Renewa 项目规范（AGENTS.md）

**Renewa** 是一款开源、可单容器 Docker 一键部署（也可直接运行零依赖单静态二进制）的智能订阅与数字资产（会员 / VPS / 域名 & SSL）管理平台，采用“确定性账本与监控底座 + 内置多模态智能 Agent”双层架构。

## 1. 技术栈与目录结构

- **后端（零 CGO 单静态二进制）**：`Go 1.27`（`CGO_ENABLED=0`），顶层 `go.mod`（`module github.com/renewa/renewa`）：
  - `cmd/renewa/main.go`：单二进制启动入口，初始化 SQLite WAL、加密密钥、定时调度器与 HTTP/SSE 服务。
  - `internal/db` & `internal/model`：`uptrace/bun` + 纯 Go `modernc.org/sqlite`（WAL 模式、`foreign_keys=ON`），18 张表幂等迁移、AES-256-GCM（`user_id` 作为 AAD）敏感凭据加密与 `scrypt` 密码哈希。
  - `internal/netguard`：基于 `code.dny.dev/ssrf` 的全局 `net.Dialer.Control` 套接字级防 SSRF 底座。
  - `internal/ledger` & `internal/share`：基于 `shopspring/decimal` 的多币种汇率换算、月末锚点周期推进、VPS 实时二手剩余价值、合租分摊、Wallos/Renewlet 导入导出，以及 `golang-ical` iCal 订阅、脱敏状态墙与 VPS 出机名片。
  - `internal/monitor` & `internal/notify` & `internal/icons`：`openrdap/rdap` + `likexian/whois-parser` + `crypto/tls` 域名证书同步、TCP/HTTP Pulse 拨测、`shoutrrr` 多渠道通知 + 企微/飞书签名 Webhook，以及内嵌 3,477+ `simple-icons` 离线索引 + Iconify 在线检索 + 官网 Favicon 抓取 + `bluemonday` SVG 消毒落盘。
  - `internal/agent` & `internal/integrations`：基于 `cloudwego/eino` 的多提供商 BYOK（OpenAI / Claude / Gemini / OpenAI-Compatible）多模态提取、Copilot 流式对话、`agent_proposals` 事务审批、Watchdog 巡检，以及 `telebot.v4` 双向 TG Bot 与 `go-imap/v2` + `enmime` 账单邮件采集。
  - `internal/server` & `internal/demo`：`chi/v5` REST/SSE 路由、`robfig/cron/v3` 定时任务、内嵌前端 SPA 静态回退托管与 `DEMO_MODE` 种子重置。
- **前端（内嵌至二进制 `web/embed.go`）**：
  - `web/`：`pnpm` + `React 19` + `Vite` + `Tailwind CSS v4` + `HeroUI v3`（`@heroui/react` + `@heroui/styles`），构建产物 `web/dist` 通过 `//go:embed` 直接打包进 Go 可执行文件。
  - `docs/`：架构与路线图文档（`docs/ARCHITECTURE.md`、`docs/PLAN.md`、`docs/HEROUI_V3_NOTES.md`）。

## 2. 必须守住的架构与安全边界

1. **确定性底座与智能层解耦**：
   - 续费周期推算、汇率折算、VPS 二手剩余价值计算、到期提醒发送、RDAP/WHOIS 与 TLS 证书同步、TCP/HTTP 在线拨测必须由 **100% 确定性的 Go 后端代码**执行，不依赖 LLM 可用性，空闲零 Token 消耗。
   - Agent 仅负责：非结构化多模态输入解析（截图 / 邮件 / 网页 / 自然语言）、自然语言查询与操控、定期支出与吃灰资产巡检简报。
2. **写操作一律走 Human-in-the-loop（待确认提案）**：
   - 无论是 Web `⌘K` 对话、Telegram Bot 转发，还是 IMAP / Webhook 自动抓取的账单邮件，Agent **绝不直接静默修改正式资产表**。
   - 所有新增/修改/归档操作必须先生成结构化提案（`agent_proposals` / 待确认收件箱卡片，含变更前后 Diff 与 `iconCandidates` 候选品牌图标），经用户在 Web 或 Telegram 点击确认后，先将选定图标持久化落盘至 `DATA_DIR/uploads/icons/`，再在单个 SQLite 事务内落库。
3. **金额与多租户隔离**：
   - 金额统一以最小货币单位整数（`int64 amount_minor`）配合原币种存储，折算与残值统一经 `shopspring/decimal` 精确十进制运算，禁止二进制浮点数累加落库。
   - 所有业务表必须携带 `user_id` 并在查询/写入层强制校验归属；敏感凭据（LLM API Key、通知 Token、IMAP 密码、Webhook 密钥）在 SQLite 中使用主密钥 AES-256-GCM 加密存储（`APP_ENCRYPTION_KEY`），接口返回一律脱敏。
   - `DEMO_MODE=true` 时限制出站 SSRF 风险（禁止拨测内网地址、禁止任意外部网页/Favicon 抓取、禁止真实外部滥发通知）并按周期重置演示数据。
4. **出站网络防护（套接字级防 SSRF）**：
   - TCP/HTTP 在线拨测、URL 抓取、Favicon 获取、Webhook 推送、IMAP 与 SSL 检测统一经 `internal/netguard` 连接，默认在套接字层拦截回环地址、链路本地地址、CGNAT、IPv6 ULA 与私网网段（除非管理员显式通过环境变量放行局域网监控）。

## 3. HeroUI v3 前端开发约定

- 写任何前端组件前，**必须先查阅本机 `~/.local/share/heroui-agents/AGENTS.md` 索引**，并按索引读取 `~/.local/share/heroui-agents/.heroui-docs/react/` 下对应的组件文档与示例，禁止凭旧版 HeroUI v2 / NextUI 记忆编写。
- 样式入口固定顺序：`@import "tailwindcss";` 在前，紧接着 `@import "@heroui/styles";`；HeroUI v3 无需顶层 `<HeroUIProvider>` 包装。

## 4. 验证与资源约束

- 本机运行测试与构建时遵守并发限制：Go 编译与测试加 `GOFLAGS=-p=4`，前端构建串行执行，临时文件走 `$TMPDIR`（`~/.cache/agent-tmp`）。
- 报错不吞异常、不静默兜底，日志与错误响应需携带明确的操作上下文。
