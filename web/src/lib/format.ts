import {
  daysBetweenCalendarDates,
  formatMoney,
  maskAmount,
  maskIpAddress,
  toCalendarDateString,
  type AssetKind,
  type AssetStatus,
  type BillingMode,
  type CycleUnit,
  type MonitorState,
  type NotificationChannelType,
  type ProposalActionType,
  type ProposalSource,
  type PublicVpsCardPayload,
} from "@renewa/shared";

export const ASSET_KIND_LABELS: Record<AssetKind, string> = {
  subscription: "会员订阅",
  vps: "VPS 服务器",
  domain: "域名",
  ssl: "SSL 证书",
  other: "其他资产",
};

export const ASSET_KIND_COLORS: Record<AssetKind, string> = {
  subscription: "#6366f1",
  vps: "#0ea5e9",
  domain: "#10b981",
  ssl: "#f59e0b",
  other: "#8b5cf6",
};

export const ASSET_STATUS_META: Record<
  AssetStatus,
  { label: string; color: "success" | "accent" | "warning" | "default" | "danger" }
> = {
  active: { label: "生效中", color: "success" },
  trialing: { label: "试用中", color: "accent" },
  pending_cancel: { label: "待取消", color: "warning" },
  paused: { label: "已暂停", color: "default" },
  archived_sold: { label: "已出机归档", color: "default" },
  expired: { label: "已过期", color: "danger" },
};

export const BILLING_MODE_LABELS: Record<BillingMode, string> = {
  recurring: "周期续费",
  one_time: "一次性买断",
  trial: "限时试用",
  free: "免费",
};

export const CYCLE_UNIT_LABELS: Record<CycleUnit, string> = {
  day: "天",
  week: "周",
  month: "月",
  quarter: "季",
  year: "年",
};

export const MONITOR_STATE_META: Record<
  MonitorState,
  { label: string; color: "success" | "danger" | "default" }
> = {
  up: { label: "在线", color: "success" },
  down: { label: "离线", color: "danger" },
  unknown: { label: "待检测", color: "default" },
};

export const NOTIFICATION_CHANNEL_LABELS: Record<NotificationChannelType, string> = {
  telegram: "Telegram Bot",
  bark: "Bark (iOS)",
  smtp: "SMTP 邮件",
  wecom: "企业微信机器人",
  feishu: "飞书机器人",
  ntfy: "ntfy 推送",
  webhook: "自定义 Webhook",
};

export const PROPOSAL_SOURCE_LABELS: Record<ProposalSource, string> = {
  web_cmdk: "Web ⌘K 副驾",
  web_drop: "Web 多模态拖拽",
  telegram: "Telegram 转发",
  email_imap: "IMAP 账单邮箱",
  email_webhook: "邮件 Webhook",
  watchdog: "主动巡检 Watchdog",
};

export const PROPOSAL_ACTION_META: Record<
  ProposalActionType,
  { label: string; color: "accent" | "success" | "warning" | "danger" | "default" }
> = {
  create_asset: { label: "新增资产", color: "success" },
  update_asset: { label: "更新资产", color: "accent" },
  renew_asset: { label: "顺延续期", color: "accent" },
  archive_asset: { label: "归档/出机", color: "warning" },
  batch_update_rules: { label: "批量提醒规则", color: "default" },
};

export const BRAND_COLOR_PRESETS = [
  "#6366f1",
  "#0ea5e9",
  "#10b981",
  "#f59e0b",
  "#ef4444",
  "#ec4899",
  "#8b5cf6",
  "#14b8a6",
  "#f97316",
  "#64748b",
] as const;

export const VPS_ROUTE_TAG_PRESETS = [
  "CN2 GIA",
  "CMIN2",
  "AS9929",
  "4837",
  "BGP",
  "IIJ",
  "SoftBank",
  "NTT",
  "原生IP",
  "双ISP",
] as const;

export function formatCycle(
  billingMode: BillingMode,
  cycleUnit?: CycleUnit | null,
  cycleCount?: number | null,
): string {
  if (billingMode === "free") return "免费";
  if (billingMode === "one_time") return "一次性";
  if (!cycleUnit) return billingMode === "trial" ? "试用" : "周期";
  const count = cycleCount ?? 1;
  if (count === 1) {
    return `每${CYCLE_UNIT_LABELS[cycleUnit]}`;
  }
  return `每 ${count} ${CYCLE_UNIT_LABELS[cycleUnit]}`;
}

export function formatMoneySafe(
  amountMinor: number | null | undefined,
  currency: string,
  options?: { masked?: boolean; showCode?: boolean },
): string {
  if (amountMinor === null || amountMinor === undefined || !Number.isFinite(amountMinor)) {
    return options?.masked ? maskAmount(currency) : "--";
  }
  if (options?.masked) {
    return maskAmount(currency);
  }
  try {
    return formatMoney(Math.round(amountMinor), currency, {
      locale: "zh-CN",
      showSymbol: true,
      showCode: options?.showCode ?? false,
    });
  } catch {
    return `${currency} ${(amountMinor / 100).toFixed(2)}`;
  }
}

export function formatIpSafe(ip: string | null | undefined, masked: boolean): string {
  if (!ip) return "--";
  return masked ? maskIpAddress(ip) : ip;
}

export function getDaysUntil(dateStr: string | null | undefined): number | null {
  if (!dateStr) return null;
  try {
    const todayStr = toCalendarDateString(new Date());
    return daysBetweenCalendarDates(todayStr, dateStr);
  } catch {
    return null;
  }
}

export function formatDaysRemaining(days: number | null): {
  text: string;
  color: "danger" | "warning" | "accent" | "success" | "default";
} {
  if (days === null) return { text: "长期有效", color: "default" };
  if (days < 0) return { text: `已逾期 ${Math.abs(days)} 天`, color: "danger" };
  if (days === 0) return { text: "今日到期", color: "danger" };
  if (days <= 3) return { text: `${days} 天后到期`, color: "danger" };
  if (days <= 14) return { text: `${days} 天后到期`, color: "warning" };
  if (days <= 30) return { text: `${days} 天后到期`, color: "accent" };
  return { text: `剩余 ${days} 天`, color: "success" };
}

export function formatMemoryMb(memoryMb: number | null | undefined): string {
  if (!memoryMb) return "--";
  if (memoryMb >= 1024 && memoryMb % 1024 === 0) {
    return `${memoryMb / 1024} GB`;
  }
  if (memoryMb >= 1024) {
    return `${(memoryMb / 1024).toFixed(1)} GB`;
  }
  return `${memoryMb} MB`;
}

export function formatVpsSpecSummary(specs: {
  cpuCores?: number | null;
  memoryMb?: number | null;
  diskGb?: number | null;
  diskType?: string | null;
  bandwidthMbps?: number | null;
  trafficLimitGb?: number | null;
}): string {
  const parts: string[] = [];
  if (specs.cpuCores) parts.push(`${specs.cpuCores}C`);
  if (specs.memoryMb) parts.push(formatMemoryMb(specs.memoryMb));
  if (specs.diskGb) parts.push(`${specs.diskGb}G${specs.diskType ? ` ${specs.diskType}` : ""}`);
  if (specs.bandwidthMbps) parts.push(`${specs.bandwidthMbps}Mbps`);
  if (specs.trafficLimitGb !== null && specs.trafficLimitGb !== undefined) {
    parts.push(specs.trafficLimitGb === 0 ? "无限流量" : `${specs.trafficLimitGb}G/月`);
  }
  return parts.join(" · ") || "未填写规格";
}

export function formatDateTimeShort(iso: string | null | undefined): string {
  if (!iso) return "--";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}

export function pickBrandColor(brandColor: string | null | undefined, kind: AssetKind): string {
  if (brandColor && /^#[0-9a-fA-F]{6}$/.test(brandColor)) {
    return brandColor;
  }
  return ASSET_KIND_COLORS[kind] ?? "#6366f1";
}

export function buildVpsForumMarkdown(card: PublicVpsCardPayload, shareUrl: string): string {
  const specLine = formatVpsSpecSummary(card.specs);
  const routes = card.routeTags.length > 0 ? card.routeTags.join(" / ") : "标准线路";
  const renewPrice = formatMoneySafe(card.billing.amountMinor, card.billing.currency, { showCode: true });
  const remainOrig = formatMoneySafe(
    card.valuation.remainingValueMinor,
    card.valuation.originalCurrency,
    { showCode: true },
  );
  const remainPrimary = formatMoneySafe(
    card.valuation.remainingValuePrimaryMinor,
    card.valuation.primaryCurrency,
    { showCode: true },
  );
  const askingLine =
    card.valuation.askingPricePrimaryMinor !== null
      ? `- **明盘出价**：${formatMoneySafe(card.valuation.askingPricePrimaryMinor, card.valuation.primaryCurrency, { showCode: true })}（溢价差额 ${card.valuation.premiumDeltaPrimaryMinor !== null && card.valuation.premiumDeltaPrimaryMinor >= 0 ? "+" : ""}${formatMoneySafe(card.valuation.premiumDeltaPrimaryMinor ?? 0, card.valuation.primaryCurrency)}）\n`
      : "";

  return [
    `### 【出机】${card.assetName}${card.providerName ? ` (${card.providerName})` : ""}`,
    `- **配置规格**：${specLine}`,
    `- **机房线路**：${[card.regionCode, card.datacenter].filter(Boolean).join(" · ") || "未标注"} | ${routes}`,
    card.maskedIpAddress ? `- **脱敏 IP**：\`${card.maskedIpAddress}\`` : null,
    `- **续费价格**：${renewPrice} / ${formatCycle("recurring", card.billing.cycleUnit, card.billing.cycleCount)}`,
    `- **到期时间**：${card.billing.nextRenewalAt ?? "--"}（剩余 ${card.valuation.remainingDays} 天）`,
    `- **实时剩余价值**（${card.valuation.asOfDate}）：${remainPrimary}（原币种 ${remainOrig}，汇率 ${card.valuation.exchangeRate.toFixed(4)}）`,
    askingLine ? askingLine.trimEnd() : null,
    card.contactNote ? `- **交易说明**：${card.contactNote}` : null,
    `- **在线名片**：${shareUrl}`,
  ]
    .filter(Boolean)
    .join("\n");
}

export function buildVpsForumBBCode(card: PublicVpsCardPayload, shareUrl: string): string {
  const specLine = formatVpsSpecSummary(card.specs);
  const routes = card.routeTags.length > 0 ? card.routeTags.join(" / ") : "标准线路";
  const renewPrice = formatMoneySafe(card.billing.amountMinor, card.billing.currency, { showCode: true });
  const remainPrimary = formatMoneySafe(
    card.valuation.remainingValuePrimaryMinor,
    card.valuation.primaryCurrency,
    { showCode: true },
  );
  return [
    `[b]【出机】${card.assetName}${card.providerName ? ` (${card.providerName})` : ""}[/b]`,
    `配置：${specLine}`,
    `地区/线路：${[card.regionCode, card.datacenter].filter(Boolean).join(" ") || "--"} | ${routes}`,
    `续费：${renewPrice} | 到期：${card.billing.nextRenewalAt ?? "--"}（剩余 ${card.valuation.remainingDays} 天）`,
    `当前剩余价值：${remainPrimary}（核算日 ${card.valuation.asOfDate}）`,
    card.valuation.askingPricePrimaryMinor !== null
      ? `明盘出价：${formatMoneySafe(card.valuation.askingPricePrimaryMinor, card.valuation.primaryCurrency, { showCode: true })}`
      : null,
    card.contactNote ? `备注：${card.contactNote}` : null,
    `名片详情：[url=${shareUrl}]${shareUrl}[/url]`,
  ]
    .filter(Boolean)
    .join("\n");
}
