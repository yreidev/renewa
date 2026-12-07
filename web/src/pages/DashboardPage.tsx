import { Alert, Button, Card, Chip, Skeleton } from "@heroui/react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import {
  Activity,
  ArrowUpRight,
  CalendarClock,
  Inbox,
  Layers,
  LayoutGrid,
  Plus,
  Server,
  Sparkles,
  Wallet,
} from "lucide-react";
import { useState } from "react";
import { AssetEditorDrawer } from "@/components/assets/AssetEditorDrawer";
import { PulseBarSvg } from "@/components/charts/PulseBarSvg";
import { RenewalTimelineChart } from "@/components/charts/RenewalTimelineChart";
import { SpendDonutChart } from "@/components/charts/SpendDonutChart";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { MoneyText } from "@/components/common/PrivacyValue";
import { useAuth } from "@/contexts/auth-context";
import { useCmdK } from "@/contexts/cmdk-context";
import { api } from "@/lib/api";
import {
  ASSET_KIND_LABELS,
  formatCycle,
  formatDaysRemaining,
  formatVpsSpecSummary,
  getDaysUntil,
  MONITOR_STATE_META,
  pickBrandColor,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

export function DashboardPage() {
  const { user } = useAuth();
  const { openAgent } = useCmdK();
  const navigate = useNavigate();
  const [createOpen, setCreateOpen] = useState(false);

  const summaryQuery = useQuery({
    queryKey: queryKeys.dashboard,
    queryFn: () => api.getDashboardSummary(),
    staleTime: 20_000,
  });

  const featuredAssetsQuery = useQuery({
    queryKey: queryKeys.assets({ status: "active" }),
    queryFn: () => api.listAssets({ status: "active" }),
    staleTime: 20_000,
  });

  if (summaryQuery.isLoading) {
    return (
      <div className="flex flex-col gap-6">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-28 rounded-2xl" />
          ))}
        </div>
        <div className="grid gap-4 lg:grid-cols-12">
          <Skeleton className="h-72 rounded-2xl lg:col-span-7" />
          <Skeleton className="h-72 rounded-2xl lg:col-span-5" />
        </div>
      </div>
    );
  }

  if (summaryQuery.isError || !summaryQuery.data) {
    return (
      <Alert status="danger">
        <Alert.Indicator />
        <Alert.Content>
          <Alert.Title>仪表盘数据加载失败</Alert.Title>
          <Alert.Description>
            {summaryQuery.error instanceof Error
              ? summaryQuery.error.message
              : "请检查服务端是否正常运行。"}
          </Alert.Description>
        </Alert.Content>
        <Button size="sm" variant="secondary" onPress={() => void summaryQuery.refetch()}>
          重试
        </Button>
      </Alert>
    );
  }

  const data = summaryQuery.data;
  const currency = data.primaryCurrency || user?.primaryCurrency || "CNY";
  const featuredAssets = (featuredAssetsQuery.data?.items ?? []).slice(0, 6);
  const pulseGridClass =
    data.pulseSummary.monitors.length === 2 || data.pulseSummary.monitors.length === 4
      ? "grid gap-3 md:grid-cols-2"
      : "grid gap-3 md:grid-cols-2 xl:grid-cols-3";
  const breakdownItems =
    data.categoryBreakdown.length > 0
      ? data.categoryBreakdown
      : data.kindBreakdown.map((k) => ({
          ...k,
          label: ASSET_KIND_LABELS[k.key as keyof typeof ASSET_KIND_LABELS] ?? k.label,
        }));

  return (
    <div className="flex flex-col gap-6">
      {/* Header Row */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">Bento 资产总览</h1>
          <p className="mt-0.5 text-xs text-muted">
            统一折算至 {currency} · 确定性账本引擎实时聚合（零浮点累加误差）
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onPress={() => openAgent()}>
            <Sparkles className="size-3.5" />
            AI 截图/自然语言录入
          </Button>
          <Button size="sm" variant="primary" onPress={() => setCreateOpen(true)}>
            <Plus className="size-3.5" />
            新增资产
          </Button>
        </div>
      </div>

      {/* Trial Cancel-By Anti-Trap High-Priority Banner */}
      {data.trialWarnings.length > 0 ? (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title className="text-sm">
              试用防反薅提醒：{data.trialWarnings.length} 项订阅临近最晚退订截止日
            </Alert.Title>
            <Alert.Description className="mt-1 flex flex-wrap gap-2 text-xs">
              {data.trialWarnings.slice(0, 4).map((w) => (
                <Link
                  key={w.assetId}
                  to="/assets/$assetId"
                  params={{ assetId: w.assetId }}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-warning/40 bg-background/70 px-2.5 py-1 font-medium text-foreground hover:border-warning"
                >
                  <span>{w.name}</span>
                  <span className="text-warning-soft-foreground">
                    截止 {w.cancelByAt}（{w.daysUntil <= 0 ? "今日/已过" : `剩 ${w.daysUntil} 天`}）
                  </span>
                </Link>
              ))}
            </Alert.Description>
          </Alert.Content>
        </Alert>
      ) : null}

      {/* Top 4 KPI Bento Cards */}
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Card className="border border-border bg-gradient-to-br from-accent/10 via-surface to-surface transition-shadow hover:shadow-md">
          <Card.Content className="flex h-full flex-col justify-between gap-2.5 py-4">
            <div className="flex items-center justify-between text-xs text-muted">
              <span className="font-medium">月均主币种支出</span>
              <span className="flex size-8 items-center justify-center rounded-xl bg-accent/12 text-accent">
                <Wallet className="size-4" />
              </span>
            </div>
            <MoneyText
              amountMinor={data.monthlyTotalMinor}
              currency={currency}
              className="text-2xl font-bold tracking-tight text-foreground"
            />
            <div className="text-xs text-muted">
              年化折算{" "}
              <MoneyText
                amountMinor={data.yearlyTotalMinor}
                currency={currency}
                className="font-medium text-foreground"
              />
            </div>
          </Card.Content>
        </Card>

        <Card className="border border-border bg-gradient-to-br from-success/8 via-surface to-surface transition-shadow hover:shadow-md">
          <Card.Content className="flex h-full flex-col justify-between gap-2.5 py-4">
            <div className="flex items-center justify-between text-xs text-muted">
              <span className="font-medium">生效中数字资产</span>
              <span className="flex size-8 items-center justify-center rounded-xl bg-success/12 text-success">
                <Layers className="size-4" />
              </span>
            </div>
            <div className="text-2xl font-bold tracking-tight text-foreground tabular-nums">
              {data.activeCount}
              <span className="ml-1.5 text-sm font-normal text-muted">项</span>
            </div>
            <div className="flex flex-wrap gap-1.5 text-xs">
              {data.trialingCount > 0 ? (
                <Chip size="sm" color="accent" variant="soft">
                  试用 {data.trialingCount}
                </Chip>
              ) : null}
              {data.pendingCancelCount > 0 ? (
                <Chip size="sm" color="warning" variant="soft">
                  待取消 {data.pendingCancelCount}
                </Chip>
              ) : null}
              {data.trialingCount === 0 && data.pendingCancelCount === 0 ? (
                <span className="text-muted">状态均正常</span>
              ) : null}
            </div>
          </Card.Content>
        </Card>

        <Card className="border border-border bg-gradient-to-br from-sky-500/8 via-surface to-surface transition-shadow hover:shadow-md">
          <Card.Content className="flex h-full flex-col justify-between gap-2.5 py-4">
            <div className="flex items-center justify-between text-xs text-muted">
              <span className="font-medium">VPS 实时二手剩余价值</span>
              <span className="flex size-8 items-center justify-center rounded-xl bg-sky-500/12 text-sky-600 dark:text-sky-400">
                <Server className="size-4" />
              </span>
            </div>
            <MoneyText
              amountMinor={data.vpsTotalRemainingMinor}
              currency={currency}
              className="text-2xl font-bold tracking-tight text-accent"
            />
            <div className="flex items-center justify-between text-xs text-muted">
              <span>按当日实时汇率核算</span>
              <Link to="/assets" className="font-medium text-accent hover:underline">
                查看机房 →
              </Link>
            </div>
          </Card.Content>
        </Card>

        <Card
          className={`border transition-shadow hover:shadow-md ${
            data.pendingProposalsCount > 0
              ? "border-accent/45 bg-gradient-to-br from-accent/12 via-surface to-surface"
              : "border-border"
          }`}
        >
          <Card.Content className="flex h-full flex-col justify-between gap-2.5 py-4">
            <div className="flex items-center justify-between text-xs text-muted">
              <span className="font-medium">Agent 待确认收件箱</span>
              <span className="flex size-8 items-center justify-center rounded-xl bg-accent/12 text-accent">
                <Inbox className="size-4" />
              </span>
            </div>
            <div className="flex items-center justify-between gap-2">
              <div className="text-2xl font-bold tracking-tight text-foreground tabular-nums">
                {data.pendingProposalsCount}
                <span className="ml-1.5 text-sm font-normal text-muted">条待审</span>
              </div>
              <Button
                size="sm"
                variant={data.pendingProposalsCount > 0 ? "primary" : "secondary"}
                onPress={() => void navigate({ to: "/inbox" })}
              >
                去审核
              </Button>
            </div>
            <div className="text-xs text-muted">所有写操作经 Diff 确认后才落库</div>
          </Card.Content>
        </Card>
      </div>

      {/* Bento Main Row: 30d Renewal Timeline + Spend Distribution Donut */}
      <div className="grid gap-4 lg:grid-cols-12">
        <Card className="border border-border lg:col-span-7">
          <Card.Header className="flex flex-row items-center justify-between pb-2">
            <div>
              <Card.Title className="flex items-center gap-2 text-sm">
                <CalendarClock className="size-4 text-accent" />
                未来 30 天扣费时间轴
              </Card.Title>
              <Card.Description className="text-xs">
                悬停柱条查看当日扣费项，红色表示 3 天内临期
              </Card.Description>
            </div>
            <Link
              to="/calendar"
              className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
            >
              完整日历
              <ArrowUpRight className="size-3.5" />
            </Link>
          </Card.Header>
          <Card.Content className="flex flex-col gap-4">
            <RenewalTimelineChart renewals={data.upcomingRenewals} currency={currency} />

            {data.upcomingRenewals.length > 0 ? (
              <div className="grid gap-2.5 sm:grid-cols-2">
                {data.upcomingRenewals.slice(0, 4).map((item) => {
                  const due = formatDaysRemaining(item.daysUntil);
                  const brand = pickBrandColor(item.brandColor, item.kind);
                  return (
                    <Link
                      key={item.assetId}
                      to="/assets/$assetId"
                      params={{ assetId: item.assetId }}
                      className="group relative flex flex-col justify-between gap-2.5 overflow-hidden rounded-xl border border-border/80 bg-surface-secondary/25 p-3 text-xs transition-all hover:-translate-y-0.5 hover:shadow-sm"
                      style={{
                        borderColor: `${brand}38`,
                        backgroundImage: `radial-gradient(circle at top right, ${brand}14, transparent 58%)`,
                      }}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex min-w-0 items-center gap-2.5">
                          <BrandAvatar
                            name={item.name}
                            kind={item.kind}
                            brandColor={item.brandColor}
                            size="sm"
                          />
                          <div className="min-w-0">
                            <div className="truncate font-semibold text-foreground group-hover:text-accent">
                              {item.name}
                            </div>
                            <div className="text-[11px] text-muted">
                              {item.nextRenewalAt} · {item.autoRenew ? "自动续费" : "手动"}
                            </div>
                          </div>
                        </div>
                      </div>
                      <div className="flex items-center justify-between gap-2 border-t border-border/50 pt-2">
                        <Chip size="sm" variant="soft" color={due.color}>
                          {due.text}
                        </Chip>
                        <MoneyText
                          amountMinor={item.amountMinor}
                          currency={item.currency}
                          className="text-sm font-bold text-foreground"
                        />
                      </div>
                    </Link>
                  );
                })}
              </div>
            ) : (
              <div className="rounded-xl border border-dashed border-border py-5 text-center text-xs text-muted">
                未来 30 天内暂无计划续费项目
              </div>
            )}
          </Card.Content>
        </Card>

        <Card className="border border-border lg:col-span-5">
          <Card.Header className="pb-2">
            <Card.Title className="text-sm">周期支出分布</Card.Title>
            <Card.Description className="text-xs">
              按分类/资产类型月均折算占比
            </Card.Description>
          </Card.Header>
          <Card.Content className="flex flex-col gap-5">
            <SpendDonutChart items={breakdownItems} currency={currency} />

            {data.currencyBreakdown.length > 0 ? (
              <div className="border-t border-border/60 pt-3">
                <div className="mb-2 text-[11px] font-medium text-muted">原币种构成（月均折算）</div>
                <div className="flex flex-wrap gap-1.5">
                  {data.currencyBreakdown.map((c) => (
                    <Chip key={c.key} size="sm" variant="secondary" color="default">
                      {c.key} · <MoneyText amountMinor={c.monthlyMinor} currency={currency} className="ml-1" />
                    </Chip>
                  ))}
                </div>
              </div>
            ) : null}
          </Card.Content>
        </Card>
      </div>

      {/* Featured Brand Asset Cards Preview */}
      {featuredAssets.length > 0 ? (
        <Card className="border border-border">
          <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2 pb-2">
            <div>
              <Card.Title className="flex items-center gap-2 text-sm">
                <LayoutGrid className="size-4 text-accent" />
                生效资产卡片墙
              </Card.Title>
              <Card.Description className="text-xs">
                快速预览核心订阅、VPS 剩余价值与域名状态，点击直达详情
              </Card.Description>
            </div>
            <Link
              to="/assets"
              className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
            >
              全部资产卡片
              <ArrowUpRight className="size-3.5" />
            </Link>
          </Card.Header>
          <Card.Content>
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {featuredAssets.map((asset) => {
                const brand = pickBrandColor(asset.brandColor, asset.kind);
                const daysLeft = getDaysUntil(asset.nextRenewalAt);
                const due = formatDaysRemaining(daysLeft);
                return (
                  <Link
                    key={asset.id}
                    to="/assets/$assetId"
                    params={{ assetId: asset.id }}
                    className="group relative flex flex-col justify-between gap-3 overflow-hidden rounded-2xl border border-border bg-surface p-3.5 transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md"
                    style={{
                      borderColor: `${brand}40`,
                      backgroundImage: `radial-gradient(circle at top right, ${brand}16, transparent 54%)`,
                    }}
                  >
                    <div
                      className="pointer-events-none absolute inset-x-0 top-0 h-[2px]"
                      style={{ background: `linear-gradient(90deg, ${brand}, transparent)` }}
                    />
                    <div className="flex items-start justify-between gap-2.5">
                      <div className="flex min-w-0 items-center gap-2.5">
                        <BrandAvatar
                          name={asset.name}
                          kind={asset.kind}
                          providerName={asset.providerName}
                          renewalUrl={asset.renewalUrl}
                          brandColor={asset.brandColor}
                          iconUrl={asset.iconUrl}
                          size="sm"
                        />
                        <div className="min-w-0">
                          <div className="truncate text-sm font-semibold text-foreground group-hover:text-accent">
                            {asset.name}
                          </div>
                          <div className="truncate text-[11px] text-muted">
                            {asset.providerName || ASSET_KIND_LABELS[asset.kind]}
                            {asset.category ? ` · ${asset.category}` : ""}
                          </div>
                        </div>
                      </div>
                      <Chip size="sm" variant="soft" color={due.color}>
                        {due.text}
                      </Chip>
                    </div>

                    {asset.kind === "vps" && asset.vpsProfile ? (
                      <div className="flex items-center justify-between gap-2 rounded-xl bg-surface-secondary/65 px-2.5 py-1.5 text-[11px]">
                        <span className="truncate text-muted">
                          {formatVpsSpecSummary(asset.vpsProfile)}
                        </span>
                        {asset.remainingValue?.isCalculable ? (
                          <MoneyText
                            amountMinor={asset.remainingValue.remainingValuePrimaryMinor}
                            currency={asset.remainingValue.primaryCurrency}
                            className="shrink-0 font-semibold text-accent"
                          />
                        ) : null}
                      </div>
                    ) : null}

                    <div className="flex items-baseline justify-between gap-2 border-t border-border/50 pt-2">
                      <div>
                        <MoneyText
                          amountMinor={asset.amountMinor}
                          currency={asset.currency}
                          className="text-base font-bold text-foreground"
                        />
                        <span className="ml-1 text-[11px] text-muted">
                          / {formatCycle(asset.billingMode, asset.cycleUnit, asset.cycleCount).replace(/^每/, "")}
                        </span>
                      </div>
                      <span className="text-[11px] text-muted">
                        月均{" "}
                        <MoneyText
                          amountMinor={asset.monthlyEquivalentMinor}
                          currency={currency}
                          className="font-medium text-foreground"
                        />
                      </span>
                    </div>
                  </Link>
                );
              })}
            </div>
          </Card.Content>
        </Card>
      ) : null}

      {/* Bento Bottom Row: Pulse Online Monitor Overview */}
      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2 pb-2">
          <div>
            <Card.Title className="flex items-center gap-2 text-sm">
              <Activity className="size-4 text-accent" />
              Pulse 在线脉冲概览
            </Card.Title>
            <Card.Description className="text-xs">
              共 {data.pulseSummary.total} 个拨测节点 · 在线 {data.pulseSummary.up} · 离线{" "}
              {data.pulseSummary.down}
              {data.pulseSummary.avgLatencyMs !== null
                ? ` · 平均延迟 ${Math.round(data.pulseSummary.avgLatencyMs)} ms`
                : ""}
            </Card.Description>
          </div>
          <Link
            to="/pulse"
            className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
          >
            打开完整监控面板
            <ArrowUpRight className="size-3.5" />
          </Link>
        </Card.Header>

        <Card.Content>
          {data.pulseSummary.monitors.length === 0 ? (
            <div className="flex flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border py-8 text-center">
              <span className="text-xs text-muted">尚未添加在线拨测任务</span>
              <Button size="sm" variant="secondary" onPress={() => void navigate({ to: "/pulse" })}>
                前往 Pulse 创建监控
              </Button>
            </div>
          ) : (
            <div className={pulseGridClass}>
              {data.pulseSummary.monitors.slice(0, 6).map((mon) => {
                const st = MONITOR_STATE_META[mon.currentState];
                return (
                  <div
                    key={mon.id}
                    className="flex flex-col gap-2.5 rounded-2xl border border-border bg-surface-secondary/35 p-3.5 transition-colors hover:border-accent/40 hover:bg-surface-secondary/55"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-sm font-semibold text-foreground">
                          {mon.name}
                        </div>
                        <div className="truncate font-mono text-[11px] text-muted">
                          {mon.type.toUpperCase()} · {mon.target}
                        </div>
                      </div>
                      <Chip size="sm" variant="soft" color={st.color}>
                        {st.label}
                      </Chip>
                    </div>
                    <PulseBarSvg heartbeats={mon.heartbeats} slots={32} height={20} compact />
                    <div className="flex items-center justify-between text-[11px] text-muted tabular-nums">
                      <span>
                        24h 可用率{" "}
                        <strong className="text-foreground">
                          {mon.uptime24h !== null ? `${mon.uptime24h.toFixed(1)}%` : "--"}
                        </strong>
                      </span>
                      <span>
                        延迟{" "}
                        <strong className="text-foreground">
                          {mon.avgLatencyMs !== null ? `${Math.round(mon.avgLatencyMs)} ms` : "--"}
                        </strong>
                      </span>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </Card.Content>
      </Card>

      <AssetEditorDrawer
        isOpen={createOpen}
        onOpenChange={setCreateOpen}
        editingAsset={null}
        defaultCurrency={currency}
      />
    </div>
  );
}
