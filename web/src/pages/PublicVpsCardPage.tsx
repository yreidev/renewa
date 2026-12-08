import { Alert, Button, Skeleton, toast } from "@heroui/react";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  Check,
  Copy,
  Cpu,
  Globe,
  HardDrive,
  Moon,
  Server,
  Sun,
} from "lucide-react";
import { useState } from "react";
import { PulseBarSvg } from "@/components/charts/PulseBarSvg";
import { useAppTheme } from "@/contexts/theme-context";
import { api } from "@/lib/api";
import {
  buildVpsForumBBCode,
  buildVpsForumMarkdown,
  formatCycle,
  formatDateTimeShort,
  formatMemoryMb,
  formatMoneySafe,
  MONITOR_STATE_META,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

export function PublicVpsCardPage({ slug }: { slug: string }) {
  const { resolvedTheme, setTheme } = useAppTheme();
  const [copiedMode, setCopiedMode] = useState<"md" | "bbcode" | null>(null);

  const cardQuery = useQuery({
    queryKey: queryKeys.publicVpsCard(slug),
    queryFn: () => api.getPublicVpsCard(slug),
    retry: 1,
  });

  const handleCopyPost = async (mode: "md" | "bbcode") => {
    if (!cardQuery.data) return;
    const shareUrl = window.location.href;
    const text =
      mode === "md"
        ? buildVpsForumMarkdown(cardQuery.data, shareUrl)
        : buildVpsForumBBCode(cardQuery.data, shareUrl);
    try {
      await navigator.clipboard.writeText(text);
      setCopiedMode(mode);
      toast.success(mode === "md" ? "已复制 Markdown 出机贴文案" : "已复制论坛 BBCode 出机贴文案");
      window.setTimeout(() => setCopiedMode(null), 1800);
    } catch {
      toast.danger("复制失败");
    }
  };

  if (cardQuery.isLoading) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-12">
        <Skeleton className="h-[420px] rounded-2xl" />
      </div>
    );
  }

  if (cardQuery.isError || !cardQuery.data) {
    return (
      <div className="mx-auto flex min-h-screen max-w-lg items-center px-4">
        <Alert status="danger" className="w-full">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>VPS 出机名片不存在或已失效</Alert.Title>
            <Alert.Description>
              {cardQuery.error instanceof Error
                ? cardQuery.error.message
                : "请联系机主获取最新出机剩余价值名片链接。"}
            </Alert.Description>
          </Alert.Content>
        </Alert>
      </div>
    );
  }

  const card = cardQuery.data;
  const val = card.valuation;
  const remainPct = Math.max(4, Math.min(96, Math.round(val.remainingRatio * 100)));

  return (
    <div className="min-h-screen bg-background px-4 py-8 text-foreground sm:py-12">
      <div className="mx-auto max-w-3xl">
        {/* Top Hardware Bezel Header */}
        <div className="mb-4 flex items-center justify-between border-b border-dashed border-foreground/22 pb-3">
          <div className="flex items-center gap-2.5 font-mono text-xs text-muted">
            <span className="size-2.5 rounded-full bg-[var(--signal-orange)]" />
            <span className="font-semibold text-foreground">RENEWA // RESALE PASS STUB</span>
            <span className="hidden sm:inline">· 实时汇率折算二手出机名片</span>
          </div>
          <Button
            isIconOnly
            size="sm"
            variant="secondary"
            aria-label="切换深浅色"
            onPress={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}
          >
            {resolvedTheme === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </Button>
        </div>

        {/* Perforated Anodized Flagship VPS Tear-Off Ticket */}
        <article className="pass-stock-anodized overflow-hidden rounded-2xl shadow-overlay sm:grid sm:grid-cols-[1fr_240px]">
          {/* Left Hardware Body */}
          <div className="flex flex-col justify-between gap-5 p-6">
            <div>
              <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-xs text-[var(--pass-anodized-muted)]">
                <span>
                  {[card.providerName, card.regionCode, card.datacenter]
                    .filter(Boolean)
                    .join(" · ") || "VPS INSTANCE"}
                </span>
                {card.maskedIpAddress ? <span>IP {card.maskedIpAddress}</span> : null}
              </div>

              <div className="mt-2.5 flex items-center gap-3">
                <div className="braun-keycap flex size-10 shrink-0 items-center justify-center rounded-xl">
                  <Server className="size-5" />
                </div>
                <div>
                  <h1 className="text-xl font-semibold tracking-tight text-[var(--pass-anodized-ink)]">
                    {card.assetName}
                  </h1>
                  {card.routeTags.length > 0 ? (
                    <div className="mt-1 flex flex-wrap gap-1.5 font-mono text-[11px] text-[#F59E0B]">
                      {card.routeTags.map((tag) => (
                        <span key={tag} className="rounded bg-white/8 px-2 py-0.5">
                          {tag}
                        </span>
                      ))}
                    </div>
                  ) : null}
                </div>
              </div>

              {/* Recessed Hardware Specs LCD Grid */}
              <div className="pass-lcd-window mt-4 grid grid-cols-2 gap-3 p-3.5 font-mono text-xs sm:grid-cols-4">
                <div>
                  <div className="flex items-center gap-1 text-[11px] text-[var(--pass-anodized-muted)]">
                    <Cpu className="size-3" />
                    核心/内存
                  </div>
                  <div className="mt-1 font-medium">
                    {card.specs.cpuCores ?? "--"}C / {formatMemoryMb(card.specs.memoryMb)}
                  </div>
                </div>
                <div>
                  <div className="flex items-center gap-1 text-[11px] text-[var(--pass-anodized-muted)]">
                    <HardDrive className="size-3" />
                    磁盘存储
                  </div>
                  <div className="mt-1 font-medium">
                    {card.specs.diskGb ? `${card.specs.diskGb}G` : "--"} {card.specs.diskType ?? ""}
                  </div>
                </div>
                <div>
                  <div className="flex items-center gap-1 text-[11px] text-[var(--pass-anodized-muted)]">
                    <Globe className="size-3" />
                    带宽/流量
                  </div>
                  <div className="mt-1 font-medium">
                    {card.specs.bandwidthMbps ? `${card.specs.bandwidthMbps}M` : "--"} /{" "}
                    {card.specs.trafficLimitGb === 0
                      ? "无限"
                      : card.specs.trafficLimitGb
                        ? `${card.specs.trafficLimitGb}G`
                        : "--"}
                  </div>
                </div>
                <div>
                  <div className="text-[11px] text-[var(--pass-anodized-muted)]">原续费账单</div>
                  <div className="mt-1 font-medium">
                    {formatMoneySafe(card.billing.amountMinor, card.billing.currency)}/
                    {formatCycle("recurring", card.billing.cycleUnit, card.billing.cycleCount).replace(
                      /^每/,
                      "",
                    )}
                  </div>
                </div>
              </div>

              {/* Pulse Heartbeat Bar */}
              {card.pulse && card.pulse.bars.length > 0 ? (
                <div className="mt-3.5 rounded-xl bg-white/5 p-3">
                  <div className="mb-1.5 flex items-center justify-between font-mono text-[11px] text-[var(--pass-anodized-muted)]">
                    <span className="inline-flex items-center gap-1.5 text-[var(--pass-anodized-ink)]">
                      <Activity className="size-3.5 text-[#4ADE80]" />
                      PULSE 24H · {MONITOR_STATE_META[card.pulse.state].label}
                    </span>
                    <span>
                      {card.pulse.uptime24hPercent !== null
                        ? `${card.pulse.uptime24hPercent.toFixed(1)}%`
                        : "--"}
                      {card.pulse.avgLatencyMs !== null
                        ? ` · ${Math.round(card.pulse.avgLatencyMs)}ms`
                        : ""}
                    </span>
                  </div>
                  <PulseBarSvg heartbeats={card.pulse.bars} slots={40} height={20} />
                </div>
              ) : null}

              {card.contactNote ? (
                <div className="mt-3 rounded-lg bg-white/6 px-3 py-2 text-xs text-[var(--pass-anodized-muted)]">
                  <strong className="text-[var(--pass-anodized-ink)]">机主交易说明：</strong>
                  {card.contactNote}
                </div>
              ) : null}
            </div>

            {/* Physical Fader Remaining Cycle Slider */}
            <div>
              <div className="mb-1.5 flex items-center justify-between font-mono text-xs text-[var(--pass-anodized-muted)]">
                <span>
                  剩余周期：{val.remainingDays} / {val.totalCycleDays} 天（到期{" "}
                  {card.billing.nextRenewalAt ?? "--"}）
                </span>
                <span className="text-[var(--pass-anodized-ink)]">
                  {Math.round(val.remainingRatio * 100)}%
                </span>
              </div>
              <div className="relative h-[6px] w-full rounded-full bg-[#323741]">
                <div
                  style={{ width: `${remainPct}%` }}
                  className="h-full rounded-full bg-[#4ADE80]"
                />
                <span
                  style={{ left: `calc(${remainPct}% - 4px)` }}
                  className="absolute -top-1 h-[14px] w-[8px] rounded-[2px] bg-[var(--signal-orange)]"
                />
              </div>
            </div>
          </div>

          {/* Right Perforated Tear-Off Valuation Stub */}
          <div className="pass-stub-divider flex flex-col justify-between gap-4 p-6">
            <div>
              <div className="font-mono text-[11px] text-[var(--pass-anodized-muted)]">
                REALTIME EQUITY // 核算日 {val.asOfDate}
              </div>
              <div className="mt-1.5 font-mono text-3xl font-normal tracking-tight text-[#F59E0B] tabular-nums">
                {formatMoneySafe(val.remainingValuePrimaryMinor, val.primaryCurrency)}
              </div>
              <div className="mt-1 font-mono text-xs text-[var(--pass-anodized-muted)] tabular-nums">
                原币残值 {formatMoneySafe(val.remainingValueMinor, val.originalCurrency)}
                {val.originalCurrency !== val.primaryCurrency
                  ? ` · FX ${val.exchangeRate.toFixed(4)}`
                  : ""}
              </div>

              {val.askingPricePrimaryMinor !== null ? (
                <div className="mt-4 border-t border-white/15 pt-3">
                  <div className="font-mono text-[11px] text-[var(--pass-anodized-muted)]">
                    机主明盘报价
                  </div>
                  <div className="mt-0.5 font-mono text-xl text-[var(--pass-anodized-ink)] tabular-nums">
                    {formatMoneySafe(val.askingPricePrimaryMinor, val.primaryCurrency)}
                  </div>
                  {val.premiumDeltaPrimaryMinor !== null ? (
                    <div className="mt-1.5">
                      <span
                        className={`inline-flex rounded-md px-2 py-0.5 font-mono text-xs font-medium ${
                          val.premiumDeltaPrimaryMinor <= 0
                            ? "bg-[#4ADE80]/16 text-[#4ADE80]"
                            : "bg-[#FBBF24]/16 text-[#FBBF24]"
                        }`}
                      >
                        {val.premiumDeltaPrimaryMinor >= 0 ? "溢价 +" : "折价 "}
                        {formatMoneySafe(val.premiumDeltaPrimaryMinor, val.primaryCurrency)}
                      </span>
                    </div>
                  ) : null}
                </div>
              ) : null}
            </div>

            <div className="flex flex-col gap-2">
              <button
                type="button"
                onClick={() => void handleCopyPost("md")}
                className="braun-keycap inline-flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-[8px] px-3 py-2 font-mono text-xs font-semibold"
              >
                {copiedMode === "md" ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
                复制 Markdown 出机贴
              </button>
              <button
                type="button"
                onClick={() => void handleCopyPost("bbcode")}
                className="inline-flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-[8px] bg-white/10 px-3 py-2 font-mono text-xs text-[var(--pass-anodized-ink)] transition-colors hover:bg-white/16"
              >
                {copiedMode === "bbcode" ? (
                  <Check className="size-3.5 text-[#4ADE80]" />
                ) : (
                  <Copy className="size-3.5" />
                )}
                复制论坛 BBCode 贴
              </button>
              <div className="mt-1 text-center font-mono text-[10px] text-[var(--pass-anodized-muted)]">
                生成于 {formatDateTimeShort(card.generatedAt)}
              </div>
            </div>
          </div>
        </article>
      </div>
    </div>
  );
}
