import { Alert, Button, Card, Chip, ProgressBar, Separator, Skeleton, toast } from "@heroui/react";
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
  Sparkles,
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
  pickBrandColor,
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
      <div className="mx-auto max-w-2xl px-4 py-12">
        <Skeleton className="h-[480px] rounded-3xl" />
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
  const color = pickBrandColor(card.brandColor, "vps");
  const val = card.valuation;
  const remainPct = Math.round(val.remainingRatio * 100);

  return (
    <div className="min-h-screen bg-background px-4 py-8 text-foreground sm:py-12">
      <div className="mx-auto max-w-2xl">
        <div className="mb-4 flex items-center justify-between">
          <div className="flex items-center gap-2 text-xs text-muted">
            <Sparkles className="size-4 text-accent" />
            <span>Renewa · VPS 实时剩余价值出机名片</span>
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

        <Card
          className="overflow-hidden rounded-3xl border shadow-overlay"
          style={{
            borderColor: `${color}55`,
            backgroundImage: `radial-gradient(circle at top right, ${color}22, transparent 52%)`,
          }}
        >
          <div
            className="h-1.5 w-full"
            style={{ background: `linear-gradient(90deg, ${color}, #0ea5e9, transparent)` }}
          />

          <Card.Header className="flex flex-col gap-3 p-6 pb-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div
                  className="flex size-12 items-center justify-center rounded-2xl border"
                  style={{ borderColor: `${color}50`, backgroundColor: `${color}18`, color }}
                >
                  <Server className="size-6" />
                </div>
                <div>
                  <h1 className="text-xl font-bold tracking-tight text-foreground">
                    {card.assetName}
                  </h1>
                  <div className="mt-0.5 flex flex-wrap items-center gap-2 text-xs text-muted">
                    {card.providerName ? <span>{card.providerName}</span> : null}
                    {card.regionCode || card.datacenter ? (
                      <span>
                        · {[card.regionCode, card.datacenter].filter(Boolean).join(" / ")}
                      </span>
                    ) : null}
                    {card.maskedIpAddress ? (
                      <span className="font-mono">· IP {card.maskedIpAddress}</span>
                    ) : null}
                  </div>
                </div>
              </div>

              <Chip color="accent" variant="soft" size="md">
                剩余 {val.remainingDays} 天
              </Chip>
            </div>

            {card.routeTags.length > 0 ? (
              <div className="flex flex-wrap gap-1.5">
                {card.routeTags.map((tag) => (
                  <Chip key={tag} size="sm" color="accent" variant="secondary">
                    {tag}
                  </Chip>
                ))}
              </div>
            ) : null}
          </Card.Header>

          <Card.Content className="flex flex-col gap-5 px-6 pb-6">
            {/* Hero Valuation Box */}
            <div className="grid gap-3 rounded-2xl border border-border bg-surface-secondary/70 p-4 sm:grid-cols-2">
              <div>
                <div className="text-xs text-muted">
                  实时剩余价值（{val.primaryCurrency}，核算日 {val.asOfDate}）
                </div>
                <div className="mt-1 text-3xl font-bold tracking-tight text-accent tabular-nums">
                  {formatMoneySafe(val.remainingValuePrimaryMinor, val.primaryCurrency, {
                    showCode: true,
                  })}
                </div>
                <div className="mt-1 text-xs text-muted tabular-nums">
                  原币种残值：
                  {formatMoneySafe(val.remainingValueMinor, val.originalCurrency, { showCode: true })}
                  {val.originalCurrency !== val.primaryCurrency
                    ? ` · 汇率 ${val.exchangeRate.toFixed(4)}`
                    : ""}
                </div>
              </div>

              <div className="flex flex-col justify-between gap-2 sm:border-l sm:border-border/60 sm:pl-4">
                {val.askingPricePrimaryMinor !== null ? (
                  <>
                    <div>
                      <div className="text-xs text-muted">机主明盘出价</div>
                      <div className="mt-0.5 text-xl font-bold text-foreground tabular-nums">
                        {formatMoneySafe(val.askingPricePrimaryMinor, val.primaryCurrency, {
                          showCode: true,
                        })}
                      </div>
                    </div>
                    {val.premiumDeltaPrimaryMinor !== null ? (
                      <Chip
                        size="sm"
                        variant="soft"
                        color={val.premiumDeltaPrimaryMinor <= 0 ? "success" : "warning"}
                      >
                        {val.premiumDeltaPrimaryMinor >= 0 ? "溢价 +" : "折价 "}
                        {formatMoneySafe(val.premiumDeltaPrimaryMinor, val.primaryCurrency)}
                        {val.premiumPercent !== null ? ` (${val.premiumPercent >= 0 ? "+" : ""}${val.premiumPercent}%)` : ""}
                      </Chip>
                    ) : null}
                  </>
                ) : (
                  <div className="text-xs text-muted">
                    <div>
                      续费价格：
                      <span className="font-semibold text-foreground">
                        {formatMoneySafe(card.billing.amountMinor, card.billing.currency, {
                          showCode: true,
                        })}{" "}
                        / {formatCycle("recurring", card.billing.cycleUnit, card.billing.cycleCount)}
                      </span>
                    </div>
                    <div className="mt-1">下次续费日：{card.billing.nextRenewalAt ?? "--"}</div>
                  </div>
                )}
              </div>
            </div>

            {/* Remaining Cycle Progress */}
            <div className="flex flex-col gap-1.5">
              <div className="flex items-center justify-between text-xs text-muted tabular-nums">
                <span>周期剩余比例（{val.remainingDays} / {val.totalCycleDays} 天）</span>
                <span className="font-semibold text-foreground">{remainPct}%</span>
              </div>
              <ProgressBar value={remainPct} color="accent" size="sm" aria-label="剩余周期比例">
                <ProgressBar.Track>
                  <ProgressBar.Fill />
                </ProgressBar.Track>
              </ProgressBar>
            </div>

            {/* Hardware Specs Grid */}
            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
              <div className="rounded-xl border border-border bg-background/70 p-3">
                <div className="flex items-center gap-1 text-[11px] text-muted">
                  <Cpu className="size-3.5" />
                  CPU / 内存
                </div>
                <div className="mt-1 text-sm font-semibold text-foreground tabular-nums">
                  {card.specs.cpuCores ?? "--"}C / {formatMemoryMb(card.specs.memoryMb)}
                </div>
              </div>
              <div className="rounded-xl border border-border bg-background/70 p-3">
                <div className="flex items-center gap-1 text-[11px] text-muted">
                  <HardDrive className="size-3.5" />
                  存储硬盘
                </div>
                <div className="mt-1 text-sm font-semibold text-foreground tabular-nums">
                  {card.specs.diskGb ? `${card.specs.diskGb} GB` : "--"} {card.specs.diskType ?? ""}
                </div>
              </div>
              <div className="rounded-xl border border-border bg-background/70 p-3">
                <div className="flex items-center gap-1 text-[11px] text-muted">
                  <Globe className="size-3.5" />
                  端口 / 流量
                </div>
                <div className="mt-1 text-sm font-semibold text-foreground tabular-nums">
                  {card.specs.bandwidthMbps ? `${card.specs.bandwidthMbps}M` : "--"} /{" "}
                  {card.specs.trafficLimitGb === 0
                    ? "无限"
                    : card.specs.trafficLimitGb
                      ? `${card.specs.trafficLimitGb}G`
                      : "--"}
                </div>
              </div>
              <div className="rounded-xl border border-border bg-background/70 p-3">
                <div className="text-[11px] text-muted">续费 / 到期</div>
                <div className="mt-1 text-sm font-semibold text-foreground tabular-nums">
                  {formatMoneySafe(card.billing.amountMinor, card.billing.currency)}
                </div>
                <div className="text-[10px] text-muted">{card.billing.nextRenewalAt ?? "--"}</div>
              </div>
            </div>

            {/* Optional Pulse Heartbeats */}
            {card.pulse && card.pulse.bars.length > 0 ? (
              <div className="rounded-2xl border border-border bg-surface-secondary/50 p-3.5">
                <div className="mb-2 flex items-center justify-between text-xs">
                  <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
                    <Activity className="size-3.5 text-accent" />
                    节点在线率监控 · {MONITOR_STATE_META[card.pulse.state].label}
                  </span>
                  <div className="flex items-center gap-3 font-mono text-muted">
                    {card.pulse.uptime24hPercent !== null ? (
                      <span className="font-semibold text-success-soft-foreground">
                        24h {card.pulse.uptime24hPercent.toFixed(2)}%
                      </span>
                    ) : null}
                    {card.pulse.avgLatencyMs !== null ? (
                      <span>均延 {Math.round(card.pulse.avgLatencyMs)} ms</span>
                    ) : null}
                  </div>
                </div>
                <PulseBarSvg heartbeats={card.pulse.bars} slots={40} height={22} />
              </div>
            ) : null}

            {card.contactNote ? (
              <div className="rounded-xl border border-border bg-background/60 px-3.5 py-2.5 text-xs text-muted">
                <span className="font-medium text-foreground">交易说明：</span>
                {card.contactNote}
              </div>
            ) : null}

            <Separator isDecorative />

            {/* Forum Copy Actions */}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <span className="text-[11px] text-muted">
                实时核算时间：{formatDateTimeShort(card.generatedAt)}
              </span>
              <div className="flex flex-wrap items-center gap-2">
                <Button size="sm" variant="secondary" onPress={() => void handleCopyPost("bbcode")}>
                  {copiedMode === "bbcode" ? (
                    <Check className="size-3.5 text-success" />
                  ) : (
                    <Copy className="size-3.5" />
                  )}
                  复制 BBCode 贴
                </Button>
                <Button size="sm" variant="primary" onPress={() => void handleCopyPost("md")}>
                  {copiedMode === "md" ? (
                    <Check className="size-3.5" />
                  ) : (
                    <Copy className="size-3.5" />
                  )}
                  复制 Markdown 出机贴
                </Button>
              </div>
            </div>
          </Card.Content>
        </Card>
      </div>
    </div>
  );
}
