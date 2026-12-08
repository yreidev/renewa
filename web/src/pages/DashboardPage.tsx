import { Alert, Button, Skeleton } from "@heroui/react";
import type { AssetKind } from "@renewa/shared";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Activity, ArrowUpRight, Plus } from "lucide-react";
import { useMemo, useState } from "react";
import { TapeProposalTicket } from "@/components/agent/TapeProposalTicket";
import { AssetEditorDrawer } from "@/components/assets/AssetEditorDrawer";
import { PassTicketCard } from "@/components/assets/PassTicketCard";
import { VpsTradeCardModal } from "@/components/assets/VpsTradeCardModal";
import { MoneyText } from "@/components/common/PrivacyValue";
import { useAuth } from "@/contexts/auth-context";
import { api } from "@/lib/api";
import {
  ASSET_KIND_LABELS,
  formatCycle,
  formatDaysRemaining,
  getDaysUntil,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";
import type { AssetEnriched } from "@/lib/types";

type QuickTab = "all" | "vps" | "subscription" | "domain_ssl";

interface MonthTick {
  day: number;
  isoDate: string;
  state: "past" | "today" | "empty" | "due" | "urgent";
  labels: string[];
}

export function DashboardPage() {
  const { user } = useAuth();
  const [createOpen, setCreateOpen] = useState(false);
  const [quickTab, setQuickTab] = useState<QuickTab>("all");
  const [tradeCardAsset, setTradeCardAsset] = useState<AssetEnriched | null>(null);

  const summaryQuery = useQuery({
    queryKey: queryKeys.dashboard,
    queryFn: () => api.getDashboardSummary(),
    staleTime: 20_000,
  });

  const activeAssetsQuery = useQuery({
    queryKey: queryKeys.assets({}),
    queryFn: () => api.listAssets({}),
    staleTime: 20_000,
  });

  const inboxQuery = useQuery({
    queryKey: queryKeys.proposals("pending"),
    queryFn: () => api.listProposals("pending"),
    staleTime: 20_000,
    retry: false,
  });

  const data = summaryQuery.data;
  const currency = data?.primaryCurrency || user?.primaryCurrency || "CNY";

  const liveAssets = useMemo(() => {
    const all = activeAssetsQuery.data?.items ?? [];
    const active = all.filter(
      (a) => a.status === "active" || a.status === "trialing" || a.status === "pending_cancel",
    );
    // Curate featured order: Flagship quarterly/high-residual VPS, Urgent Trial, Monthly/Secondary VPS, Cost-Share Family Car, then remaining by monthly burn
    const score = (a: AssetEnriched): number => {
      if (a.kind === "vps" && a.cycleUnit === "quarter") return 500;
      if (a.status === "trialing") return 450;
      if (a.kind === "vps" && a.monitorSummary?.currentState !== "down") return 400;
      if (a.costShares.length > 0) return 350;
      return Math.min(300, Math.round(a.monthlyEquivalentMinor / 100));
    };
    return [...active].sort((a, b) => score(b) - score(a));
  }, [activeAssetsQuery.data?.items]);

  const filteredAssets = useMemo(() => {
    if (quickTab === "all") return liveAssets;
    if (quickTab === "vps") return liveAssets.filter((a) => a.kind === "vps");
    if (quickTab === "subscription") {
      return liveAssets.filter((a) => a.kind === "subscription" || a.kind === "other");
    }
    return liveAssets.filter((a) => a.kind === "domain" || a.kind === "ssl");
  }, [liveAssets, quickTab]);

  // Build 30-day / current-month mechanical tick meter from deterministic renewal & trial dates
  const monthTicks = useMemo<MonthTick[]>(() => {
    const now = new Date();
    const year = now.getFullYear();
    const monthIdx = now.getMonth();
    const todayDay = now.getDate();
    const daysInMonth = new Date(year, monthIdx + 1, 0).getDate();
    const ymPrefix = `${year}-${String(monthIdx + 1).padStart(2, "0")}-`;

    const dueMap = new Map<string, { urgent: boolean; labels: string[] }>();

    for (const r of data?.upcomingRenewals ?? []) {
      if (!r.nextRenewalAt) continue;
      const entry = dueMap.get(r.nextRenewalAt) ?? { urgent: false, labels: [] };
      if (r.daysUntil <= 3 || r.status === "trialing") entry.urgent = true;
      entry.labels.push(`${r.name}（续费）`);
      dueMap.set(r.nextRenewalAt, entry);
    }

    for (const w of data?.trialWarnings ?? []) {
      if (!w.cancelByAt) continue;
      const entry = dueMap.get(w.cancelByAt) ?? { urgent: true, labels: [] };
      entry.urgent = true;
      entry.labels.push(`${w.name}（最晚退订死线）`);
      dueMap.set(w.cancelByAt, entry);
    }

    const ticks: MonthTick[] = [];
    for (let d = 1; d <= daysInMonth; d += 1) {
      const isoDate = `${ymPrefix}${String(d).padStart(2, "0")}`;
      const hit = dueMap.get(isoDate);
      let state: MonthTick["state"] = d < todayDay ? "past" : d === todayDay ? "today" : "empty";
      if (hit) {
        state = hit.urgent ? "urgent" : "due";
      }
      ticks.push({
        day: d,
        isoDate,
        state,
        labels: hit?.labels ?? [],
      });
    }
    return ticks;
  }, [data?.upcomingRenewals, data?.trialWarnings]);

  if (summaryQuery.isLoading) {
    return (
      <div className="flex flex-col gap-5">
        <div className="grid gap-4 lg:grid-cols-[1.2fr_1fr]">
          <Skeleton className="h-44 rounded-2xl" />
          <Skeleton className="h-44 rounded-2xl" />
        </div>
        <div className="grid gap-3.5 lg:grid-cols-2">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-44 rounded-2xl" />
          ))}
        </div>
      </div>
    );
  }

  if (summaryQuery.isError || !data) {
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

  const sevenDayItems = data.upcomingRenewals.filter((r) => r.daysUntil >= 0 && r.daysUntil <= 7);
  const sevenDayTotalMinor = sevenDayItems.reduce((sum, r) => sum + r.convertedAmountMinor, 0);

  const totalCostShareOffsetMinor = liveAssets.reduce(
    (sum, a) => sum + (a.costShareSummary?.totalSharedPrimaryMinor ?? 0),
    0,
  );

  const breakdownItems =
    data.categoryBreakdown.length > 0
      ? data.categoryBreakdown
      : data.kindBreakdown.map((k) => ({
          ...k,
          label: ASSET_KIND_LABELS[k.key as AssetKind] ?? k.label,
        }));

  const primaryPasses = filteredAssets.slice(0, 4);
  const shelfAssets = filteredAssets.slice(4, 8);

  const vpsCount = liveAssets.filter((a) => a.kind === "vps").length;
  const subCount = liveAssets.filter((a) => a.kind === "subscription" || a.kind === "other").length;
  const domCount = liveAssets.filter((a) => a.kind === "domain" || a.kind === "ssl").length;

  const todayDay = new Date().getDate();
  const firstTrialWarning = data.trialWarnings[0] ?? null;
  const offlineMonitors = data.pulseSummary.monitors.filter((m) => m.currentState === "down");

  return (
    <div className="flex flex-col gap-4">
      {/* 1. Upper Fusion Console Deck: Left 07 30-Day Mechanical Tick Meter + Right 04×07 Perforated Tape Cartridge */}
      <section className="grid gap-4 lg:grid-cols-[1.18fr_1fr]">
        <div className="flex flex-col justify-between gap-3.5 rounded-2xl bg-surface p-5">
          <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-xs text-muted">
            <span>MONTHLY_NET_BURN // 本月实付净额表盘 ({currency})</span>
            <span>
              年化折算{" "}
              <MoneyText
                amountMinor={data.yearlyTotalMinor}
                currency={currency}
                className="font-medium text-foreground"
              />
            </span>
          </div>

          <div className="flex flex-wrap items-baseline justify-between gap-4">
            <MoneyText
              amountMinor={data.monthlyTotalMinor}
              currency={currency}
              className="font-mono text-4xl font-normal tracking-tight text-foreground sm:text-[44px]"
            />

            <div className="flex items-baseline gap-5 text-right whitespace-nowrap">
              <div>
                <div className="text-xs text-muted">VPS 可回血残值</div>
                <MoneyText
                  amountMinor={data.vpsTotalRemainingMinor}
                  currency={currency}
                  className="mt-0.5 block font-mono text-xl text-success"
                />
              </div>
              <div>
                <div className="text-xs text-muted">7天内待扣 ({sevenDayItems.length}项)</div>
                <MoneyText
                  amountMinor={sevenDayTotalMinor}
                  currency={currency}
                  className="mt-0.5 block font-mono text-xl text-accent"
                />
              </div>
            </div>
          </div>

          {/* 30-Day Mechanical Tick Meter */}
          <div>
            <Link
              to="/calendar"
              aria-label="查看完整月度续费日历"
              className="grid h-3.5 gap-1"
              style={{
                gridTemplateColumns: `repeat(${monthTicks.length}, minmax(0, 1fr))`,
              }}
            >
              {monthTicks.map((tick) => {
                const bgClass =
                  tick.state === "urgent"
                    ? "bg-[var(--signal-orange)]"
                    : tick.state === "due"
                      ? "bg-success"
                      : tick.state === "today"
                        ? "bg-foreground"
                        : tick.state === "past"
                          ? "bg-[var(--tick-past)]"
                          : "bg-[var(--tick-empty)]";
                const tip =
                  tick.labels.length > 0
                    ? `${tick.isoDate}：${tick.labels.join("、")}`
                    : tick.state === "today"
                      ? `${tick.isoDate}（今日）`
                      : tick.isoDate;
                return (
                  <span
                    key={tick.isoDate}
                    title={tip}
                    className={`rounded-[2px] transition-opacity hover:opacity-80 ${bgClass}`}
                  />
                );
              })}
            </Link>

            <div className="mt-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-1 font-mono text-[11px] text-muted">
              <span>DAY {String(todayDay).padStart(2, "0")} 今日</span>
              {firstTrialWarning ? (
                <Link
                  to="/assets/$assetId"
                  params={{ assetId: firstTrialWarning.assetId }}
                  className="font-medium text-accent hover:underline"
                >
                  ■ {firstTrialWarning.cancelByAt.slice(5)} {firstTrialWarning.name} 退订死线
                </Link>
              ) : (
                <span>■ 橙格：3天临期 / 防反薅死线</span>
              )}
              <span>
                ■ 绿格：本月续期日
                {totalCostShareOffsetMinor > 0 ? (
                  <>
                    {" "}
                    · 合租回血 -
                    <MoneyText
                      amountMinor={totalCostShareOffsetMinor}
                      currency={currency}
                    />
                  </>
                ) : null}
              </span>
            </div>
          </div>
        </div>

        {/* Right: Perforated Tape Cartridge Proposal / Tape Deck */}
        <TapeProposalTicket
          proposals={inboxQuery.data?.items ?? []}
          pendingCount={inboxQuery.data?.pendingCount ?? data.pendingProposalsCount}
          breakdownItems={breakdownItems}
          primaryCurrency={currency}
          onOpenCreateAsset={() => setCreateOpen(true)}
        />
      </section>

      {/* 2. Passbook Filter & Action Toolbar */}
      <div className="mt-1 flex flex-wrap items-center justify-between gap-2 px-0.5 text-[13px] text-muted">
        <div className="flex flex-wrap items-center gap-4 sm:gap-5">
          {(
            [
              { id: "all", label: `全部通行模块 (${liveAssets.length})` },
              { id: "vps", label: `黑铝 VPS 卡 (${vpsCount})` },
              { id: "subscription", label: `会员与试用票 (${subCount})` },
              { id: "domain_ssl", label: `域名与证书 (${domCount})` },
            ] as const
          ).map((tab) => {
            const active = quickTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => setQuickTab(tab.id)}
                className={`cursor-pointer transition-colors ${
                  active
                    ? "border-b-2 border-[var(--signal-orange)] pb-0.5 font-medium text-foreground"
                    : "hover:text-foreground"
                }`}
              >
                {tab.label}
              </button>
            );
          })}
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setCreateOpen(true)}
            className="inline-flex cursor-pointer items-center gap-1 rounded-md bg-surface-secondary px-2.5 py-1 font-mono text-xs text-foreground transition-colors hover:bg-default"
          >
            <Plus className="size-3.5" />
            新建资产
          </button>
          <Link
            to="/assets"
            className="inline-flex items-center gap-1 rounded-md bg-surface-secondary px-2.5 py-1 font-mono text-xs text-foreground transition-colors hover:bg-default"
          >
            全部账册 / 表格
            <ArrowUpRight className="size-3.5" />
          </Link>
        </div>
      </div>

      {/* 3. Main 2×2 Perforated Tear-Off Hardware Passes */}
      {primaryPasses.length > 0 ? (
        <section className="grid gap-3.5 lg:grid-cols-2">
          {primaryPasses.map((asset, idx) => (
            <PassTicketCard
              key={asset.id}
              asset={asset}
              index={idx}
              primaryCurrency={currency}
              onCreateTradeCard={(target) => setTradeCardAsset(target)}
            />
          ))}
        </section>
      ) : (
        <div className="rounded-2xl border border-dashed border-border py-12 text-center text-xs text-muted">
          当前分类暂无生效资产，点击右上角「⌘K 投递票据」或「新建资产」开始记账。
        </div>
      )}

      {/* 4. Bottom Open-Page Stitched Passbook Shelf + Pulse Telemetry Strip */}
      <footer className="mt-1 border-t-[1.5px] border-dashed border-foreground/22 pt-3.5">
        {shelfAssets.length > 0 ? (
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {shelfAssets.map((asset) => {
              const daysLeft = getDaysUntil(asset.nextRenewalAt);
              const due = formatDaysRemaining(daysLeft);
              const isDown = asset.monitorSummary?.currentState === "down";
              const cycleShort = formatCycle(
                asset.billingMode,
                asset.cycleUnit,
                asset.cycleCount,
              ).replace(/^每/, "");

              return (
                <Link
                  key={asset.id}
                  to="/assets/$assetId"
                  params={{ assetId: asset.id }}
                  className="flex items-center justify-between gap-2 rounded-lg px-1.5 py-1 transition-colors hover:bg-surface-secondary/70"
                >
                  <div className="min-w-0">
                    <div
                      className={`truncate text-[13px] font-medium ${
                        isDown ? "text-accent" : "text-foreground"
                      }`}
                    >
                      {asset.name}
                    </div>
                    <div className="truncate font-mono text-[11px] text-muted">
                      {isDown
                        ? "离线预警 · 建议停续或转出"
                        : `${asset.nextRenewalAt?.slice(5) ?? "长期"} · ${due.text}`}
                    </div>
                  </div>
                  <div className="shrink-0 font-mono text-sm whitespace-nowrap text-foreground">
                    <MoneyText amountMinor={asset.amountMinor} currency={asset.currency} />
                    <span className="text-[11px] text-muted">/{cycleShort}</span>
                  </div>
                </Link>
              );
            })}
          </div>
        ) : null}

        {/* Compact Pulse Hardware Telemetry Status Line */}
        <div
          className={`${
            shelfAssets.length > 0 ? "mt-3 border-t border-border/70 pt-2.5" : ""
          } flex flex-wrap items-center justify-between gap-2 font-mono text-xs text-muted`}
        >
          <div className="flex flex-wrap items-center gap-3">
            <span className="inline-flex items-center gap-1.5 text-foreground">
              <Activity className="size-3.5 text-success" />
              PULSE_PROBE // 在线 {data.pulseSummary.up}/{data.pulseSummary.total}
            </span>
            {data.pulseSummary.avgLatencyMs !== null ? (
              <span>全局均延 {Math.round(data.pulseSummary.avgLatencyMs)} ms</span>
            ) : null}
            {offlineMonitors.length > 0 ? (
              <span className="font-medium text-accent">
                告警：{offlineMonitors.map((m) => m.name).join("、")} 离线
              </span>
            ) : null}
          </div>

          <Link to="/pulse" className="text-foreground hover:underline">
            打开拨测探针台 →
          </Link>
        </div>
      </footer>

      <AssetEditorDrawer
        isOpen={createOpen}
        onOpenChange={setCreateOpen}
        editingAsset={null}
        defaultCurrency={currency}
      />

      <VpsTradeCardModal
        asset={tradeCardAsset}
        primaryCurrency={currency}
        onClose={() => setTradeCardAsset(null)}
      />
    </div>
  );
}
