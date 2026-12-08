# Renewa

**Renewa** 是一款开源、零外部依赖、可**单静态二进制直接运行**或 **Docker 单容器一键部署**的智能订阅与数字资产管理平台，面向个人极客、VPS 玩家与家庭自托管场景。

平台采用 **Go 单二进制后端（内嵌纯 Go SQLite WAL 与 React 19 前端静态资源）** 及 **“确定性账本监控底座 + 内置多模态智能 Agent（BYOK）”** 双层架构：所有金额折算、周期推进、剩余价值计算、在线拨测、域名/证书到期校准与多渠道提醒均由 100% 确定性的 Go 代码完成，空闲零 LLM Token 消耗、常驻内存极低；智能 Agent 仅在多模态录入、自然语言查账与吃灰巡检时按需介入，且一切写入均走 **Human-in-the-loop 待确认提案**。

---

## 核心特性

- **零 CGO 单文件交付与超低资源占用**：基于纯 Go `modernc.org/sqlite`（WAL 模式）与 `//go:embed`，`CGO_ENABLED=0` 编译产出单个静态可执行文件；挂载一个 `./data` 目录即可完整备份与迁移，在 512MB 内存的入门 VPS 上也能轻松常驻。
- **统一多币种账本与金融级十进制计算**：同时管理会员订阅、VPS、域名、SSL 证书与软件授权；金额以 ISO 4217 最小货币单位整数落库，汇率换算与聚合采用 `shopspring/decimal` 精确十进制运算，支持试用/待取消截止日（`cancel_by_at`）防反薅连催与家庭合租席位净成本分摊。
- **VPS 深度档案与一键脱敏出机名片**：记录 CPU / 内存 / 硬盘 / 带宽 / 流量与重置日、机房区域与线路标签（如 `CN2 GIA`、`9929`、`CMIN2`）；内置实时汇率二手剩余价值与溢价差额计算器，一键生成自动隐藏真实 IP 的公开出机名片页与公开资产状态墙。
- **智能品牌图标检索、官网 Favicon 抓取与本地持久化**：内嵌 **3,477+ Simple Icons 离线矢量索引**（支持中文俗称映射），联动 **Iconify 在线图标库** 与 **SSRF 防护官网 Favicon 自动抓取**；经 `bluemonday` 严格清洗 SVG XSS 后自动落盘至 `DATA_DIR/uploads/icons/`，资产入库后彻底脱离外部图床依赖。
- **域名 RDAP / WHOIS 与 TLS 证书自动校准**：基于 `openrdap` + `likexian/whois-parser` 自动同步域名注册商到期时间，并通过 TLS 握手读取证书链 `NotAfter` 自动刷新证书有效期。
- **轻量在线拨测（Pulse Monitor）**：内置定时 TCP 与 HTTP(S) 连通性拨测、48 格延迟脉冲条、24h 可用率汇总、连续失败离线告警与恢复通知，并每日自动裁剪过期心跳防止数据库膨胀。
- **多渠道通知与 iCal 日历订阅**：基于 `shoutrrr` 与签名适配器支持 Telegram、Bark、SMTP 邮件、企业微信、飞书、ntfy 与自定义 Webhook，支持静默时间窗、`(user_id, dedupe_key)` 幂等防重发，以及标准 RFC 5545 `.ics` 日历订阅源。
- **内置多模态智能 Agent（`cloudwego/eino` BYOK）与双向入口**：
  - 支持 OpenAI / Anthropic Claude / Google Gemini / OpenAI-Compatible（DeepSeek、OpenRouter、Ollama 等）自由配置；
  - 全局 `⌘K` 智能副驾与拖拽录入：支持**多张图片批量上传 / 连续粘贴**与 **PDF 账单解析**（文字层 PDF 纯 Go 直接提取，扫描件 PDF 自动转图像交由视觉模型识别），自动识别商家/金额/周期/VPS 规格、匹配已有资产去重并附带多个候选品牌图标供点选确认；
  - Watchdog 主动巡检长期离线但仍开启自动续费的“吃灰 VPS”与临近退订截止日的试用项；
  - 支持 Telegram Bot（`telebot.v4`）双向转发截图、原图或 PDF 账单文件录入、内联按钮确认入库与对话查账；
  - 支持 IMAP（`go-imap/v2` + `enmime`）增量轮询与入站 Webhook 自动抓取账单邮件（含邮件正文与 `.pdf` 账单附件）入“待确认收件箱”。
- **开放导入导出**：原生 JSON 备份恢复，并兼容导入 **Wallos** 与 **Renewlet** 导出文件。

---

## 系统架构

```mermaid
flowchart LR
    subgraph Web["前端静态产物 (web/dist)"]
        React["React 19 + HeroUI v3<br/>Bento 看板 / 品牌卡片墙 / ⌘K 副驾"]
    end

    subgraph GoBin["单静态二进制 renewa (CGO_ENABLED=0)"]
        Embed["embed.FS 静态托管 + 3,477 离线图标索引"]
        Router["chi/v5 REST & SSE 路由层"]
        Core["确定性核心<br/>decimal + rdap/whois-parser + shoutrrr + golang-ical"]
        Agent["智能层 (cloudwego/eino)<br/>OpenAI / Claude / Gemini + Proposals"]
        Integrations["双向渠道<br/>telebot.v4 + go-imap/v2 + enmime"]
        SafeNet["code.dny.dev/ssrf<br/>套接字级全局防 SSRF"]
        SQLite["uptrace/bun + modernc.org/sqlite<br/>纯 Go WAL 单文件数据库"]
    end

    React -->|"//go:embed"| Embed
    Embed --> Router
    Router --> Core
    Router --> Agent
    Integrations --> Agent
    Core --> SafeNet
    Agent --> SafeNet
    Core --> SQLite
    Agent --> SQLite
```

---

## 快速部署（Docker Compose 一键启动）

单容器内置纯 Go SQLite（WAL 模式）与前端静态资源，仅需挂载一个 `./data` 目录即可完成持久化与迁移。

### 1. 方式一：直接拉取 GHCR 官方多架构镜像（`linux/amd64` & `linux/arm64`）

```bash
mkdir -p ./data && chown 1000:1000 ./data 2>/dev/null || true

docker run -d \
  --name renewa \
  --restart unless-stopped \
  -p 3000:3000 \
  -e TZ=Asia/Taipei \
  -v "$(pwd)/data:/app/data" \
  ghcr.io/yreidev/renewa:latest
```

### 2. 方式二：使用 Docker Compose（或从源码本地构建）

```bash
git clone https://github.com/yreidev/renewa.git renewa
cd renewa

cp .env.example .env
mkdir -p ./data

# 直接拉取 GHCR 预构建镜像启动（如需本地编译镜像可加 --build）
docker compose up -d
```

建议在生产环境的 `.env` 中生成并填入固定主加密密钥：

```bash
openssl rand -hex 32
```

> 若未配置 `APP_ENCRYPTION_KEY`，Renewa 会在首次冷启动时自动生成高熵密钥并写入 `./data/.encryption_key`（权限 `0600`）。迁移数据目录时请一并保留该文件或原 `APP_ENCRYPTION_KEY`。

### 3. 方式三：免容器直接运行预编译单静态二进制

前往 [GitHub Releases](https://github.com/yreidev/renewa/releases)（或 Actions 构建产物）下载对应系统的零依赖单二进制包（原生支持 **`linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64`、`windows/amd64`、`windows/arm64`**，已内置前端界面与纯 Go SQLite）：

```bash
tar -xzf renewa_*_linux_amd64.tar.gz
cd renewa_*_linux_amd64
./renewa
```

服务默认监听 `http://localhost:3000`，健康检查端点为 `GET /api/health`。

### 4. 首次初始化（`/setup`）与演示模式（`DEMO_MODE`）

- **正式使用**：首次打开 Web 界面会自动进入 `/setup` 创建管理员账号；登录后可在「设置」配置汇率、通知渠道、AI BYOK 模型及 TG / 邮箱接入。
- **体验演示模式**：设置 `DEMO_MODE=true` 后自动注入演示账号 `demo@renewa.local` / `renewa-demo`（登录页支持一键填入体验），预置订阅、线路机 VPS、域名/SSL、合租席位、48 格拨测心跳、带候选图标的待确认提案及公开状态墙/出机名片，并按 `DEMO_RESET_CRON` 周期自动重置。

---

## 本地编译单二进制与源码开发

环境要求：**Go >= 1.25**、**Node.js 24 LTS**、`pnpm >= 10`。

```bash
# 一键安装前端依赖、生成离线图标索引、构建前端并编译零 CGO 单静态二进制 ./bin/renewa
make web-install
make build

# 直接启动单二进制（无需 Node 运行时）
./bin/renewa
```

前后端分离热重载开发：

```bash
# 终端 1：启动 Go 后端 API (:3000)
make dev-api

# 终端 2：启动 Vite 前端热更新 (:5173，自动代理 /api 至 :3000)
make dev-web

# 运行前端类型检查与 Go 后端测试套件
make web-typecheck
make test
```

---

## 环境变量说明

完整模板见 [`.env.example`](./.env.example)：

| 变量名 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `PORT` | `3000` | HTTP 监听端口 |
| `HOST` | `0.0.0.0` | HTTP 监听地址 |
| `DATA_DIR` | `./data` | 持久化根目录（Docker 内为 `/app/data`），存放 `renewa.db`、`uploads/icons/` 与 `.encryption_key` |
| `DATABASE_PATH` | `${DATA_DIR}/renewa.db` | 可选，显式指定 SQLite 文件路径 |
| `APP_ENCRYPTION_KEY` | 自动生成至 `${DATA_DIR}/.encryption_key` | AES-256-GCM 主密钥（支持 64 位 hex、32 字节 base64 或 ≥16 位口令） |
| `TZ` | `Asia/Taipei` | 实例默认时区，用于定时调度器与账单日期计算 |
| `WEB_DIST_DIR` | 空（默认使用二进制内嵌 `embed.FS`） | 可选外部静态目录覆盖路径 |
| `PUBLIC_BASE_URL` | 空 | 公网访问根地址（无末尾斜杠），用于分享链接与 Telegram Webhook 注册 |
| `COOKIE_SECURE` | `false` | 会话 Cookie 的 `Secure` 标记，HTTPS 反向代理后建议设为 `true` |
| `SESSION_TTL_DAYS` | `30` | 登录会话有效期（天） |
| `ALLOW_PRIVATE_NETWORK_MONITORING` | `false` | 是否允许对私网/回环地址发起拨测与请求；默认关闭以在套接字层防范 SSRF |
| `DEMO_MODE` | `false` | 开启演示模式（自动注入演示数据、阻断真实外部通知与任意外网抓取并周期重置） |
| `DEMO_RESET_CRON` | `0 */6 * * *` | `DEMO_MODE=true` 时的数据重置 Cron 表达式 |
| `LOG_LEVEL` | `info` | 日志级别（`debug` / `info` / `warn` / `error`） |
| `APP_NAME` | `Renewa` | 实例展示名称 |
| `APP_VERSION` | `0.2.0` | 实例版本号 |

---

## 安全与架构边界

1. **Human-in-the-loop 写操作门禁**：无论是 `⌘K` 副驾、截图拖拽、Telegram 转发还是邮箱自动抓取，Agent 绝不直接修改正式资产表；所有变更均先生成带前后 Diff 与候选图标的 `agent_proposals`，经人工确认后先持久化图标至本地磁盘，再于单 SQLite 事务内校验 `user_id` 落库。
2. **凭据静态加密与接口脱敏**：所有敏感密钥（LLM API Key、通知 Token、SMTP/IMAP 密码、Webhook Secret）均通过标准库 AES-256-GCM（绑定 `user_id` 作为 AAD）加密落库，API 响应一律脱敏；登录密码采用随机盐 `scrypt` 哈希 + 常量时间比对。
3. **套接字级出站 SSRF 防护**：在线拨测、RDAP/WHOIS/TLS 同步、IMAP、Favicon 与 URL 抓取统一挂载 `code.dny.dev/ssrf` 的 `net.Dialer.Control` 钩子，默认阻断回环（`127.0.0.0/8`、`::1`）、RFC1918 私网、链路本地（`169.254.0.0/16`、`fe80::/10`）、CGNAT 与 IPv6 ULA，从传输层免疫 DNS Rebinding 与 302 重定向绕过。
4. **多租户隔离与极简非 root 容器**：全业务表强制校验 `user_id` 归属；Docker 运行镜像基于纯净 `alpine:3.21`，仅含单静态二进制、`ca-certificates` 与 `tzdata`，以非 root `renewa`（UID `1000`）用户运行。

---

## 开源协议

本项目基于 **MIT License** 开源。
