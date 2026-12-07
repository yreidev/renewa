import {
  Alert,
  Button,
  Card,
  Chip,
  Input,
  Label,
  ProgressBar,
  Skeleton,
  Spinner,
  TextField,
  toast,
} from "@heroui/react";
import { majorToMinor } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import {
  Activity,
  Archive,
  ArrowLeft,
  CreditCard,
  Edit3,
  ExternalLink,
  Globe,
  RefreshCw,
  Server,
  Trash2,
} from "lucide-react";
import { useMemo, useState } from "react";
import { AssetEditorDrawer } from "@/components/assets/AssetEditorDrawer";
import { CostSharesSection } from "@/components/assets/CostSharesSection";
import { DisposeAssetModal } from "@/components/assets/DisposeAssetModal";
import { VpsTradeCardModal } from "@/components/assets/VpsTradeCardModal";
import { PulseBarSvg } from "@/components/charts/PulseBarSvg";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { CopyButton } from "@/components/common/CopyButton";
import { IpText, MoneyText } from "@/components/common/PrivacyValue";
import { useAuth } from "@/contexts/auth-context";
import { usePrivacy } from "@/contexts/privacy-context";
import { api } from "@/lib/api";
import {
  ASSET_KIND_LABELS,
  ASSET_STATUS_META,
  formatCycle,
  formatDateTimeShort,
  formatDaysRemaining,
  formatMemoryMb,
  getDaysUntil,
  MONITOR_STATE_META,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

export function AssetDetailPage({ assetId }: { assetId: string }) {
  const { user } = useAuth();
  const { privacyMode } = usePrivacy();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [editOpen, setEditOpen] = useState(false);
  const [disposeOpen, setDisposeOpen] = useState(false);
  const [tradeCardOpen, setTradeCardOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [askingMajor, setAskingMajor] = useState("");

  const detailQuery = useQuery({
    queryKey: queryKeys.assetDetail(assetId),
    queryFn: () => api.getAsset(assetId),
  });

  const renewMutation = useMutation({
    mutationFn: () => api.renewAsset(assetId, { cycles: 1 }),
    onSuccess: () => {
      toast.success("已顺延一个续费周期");
      void queryClient.invalidateQueries({ queryKey: queryKeys.assetDetail(assetId) });
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "续期失败"),
  });

  const syncDomainMutation = useMutation({
    mutationFn: () => api.syncAssetDomain(assetId),
    onSuccess: () => {
      toast.success("已完成 RDAP / TLS 证书同步校准");
      void queryClient.invalidateQueries({ queryKey: queryKeys.assetDetail(assetId) });
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "同步域名/SSL 失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: () => api.deleteAsset(assetId),
    onSuccess: () => {
      toast.info("资产已删除");
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void navigate({ to: "/assets" });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "删除失败"),
  });

  const asset = detailQuery.data;
  const primaryCurrency = asset?.remainingValue?.primaryCurrency ?? user?.primaryCurrency ?? "CNY";

  const simulatedDelta = useMemo(() => {
    if (!asset?.remainingValue?.isCalculable || !askingMajor.trim()) return null;
    try {
      const askingMinor = majorToMinor(askingMajor.trim(), primaryCurrency);
      const residual = asset.remainingValue.remainingValuePrimaryMinor;
      const delta = askingMinor - residual;
      const pct = residual > 0 ? (delta / residual) * 100 : null;
      return { delta, pct };
    } catch {
      return null;
    }
  }, [asset, askingMajor, primaryCurrency]);

  if (detailQuery.isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-24 rounded-2xl" />
        <Skeleton className="h-64 rounded-2xl" />
      </div>
    );
  }

  if (detailQuery.isError || !asset) {
    return (
      <Alert status="danger">
        <Alert.Indicator />
        <Alert.Content>
          <Alert.Title>无法加载资产详情</Alert.Title>
          <Alert.Description>
            {detailQuery.error instanceof Error ? detailQuery.error.message : "该资产不存在或无权访问。"}
          </Alert.Description>
        </Alert.Content>
        <Button size="sm" variant="secondary" onPress={() => void navigate({ to: "/assets" })}>
          返回账本
        </Button>
      </Alert>
    );
  }

  const statusMeta = ASSET_STATUS_META[asset.status];
  const dueMeta = formatDaysRemaining(getDaysUntil(asset.nextRenewalAt));

  return (
    <div className="flex flex-col gap-5">
      {/* Top Breadcrumb & Actions */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Link
          to="/assets"
          className="inline-flex items-center gap-1.5 text-sm text-muted hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          返回资产账本
        </Link>

        <div className="flex flex-wrap items-center gap-2">
          {asset.renewalUrl ? (
            <Button
              size="sm"
              variant="secondary"
              onPress={() => window.open(asset.renewalUrl!, "_blank", "noopener,noreferrer")}
            >
              <ExternalLink className="size-3.5" />
              官网续费
            </Button>
          ) : null}
          {asset.kind === "vps" ? (
            <Button size="sm" variant="secondary" onPress={() => setTradeCardOpen(true)}>
              <CreditCard className="size-3.5" />
              生成出机名片
            </Button>
          ) : null}
          {asset.billingMode === "recurring" && asset.status !== "archived_sold" ? (
            <Button
              size="sm"
              variant="secondary"
              isPending={renewMutation.isPending}
              onPress={() => renewMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <RefreshCw className="size-3.5" />}
                  顺延一周期
                </>
              )}
            </Button>
          ) : null}
          {asset.status !== "archived_sold" ? (
            <Button size="sm" variant="secondary" onPress={() => setDisposeOpen(true)}>
              <Archive className="size-3.5" />
              二手出机归档
            </Button>
          ) : null}
          <Button size="sm" variant="primary" onPress={() => setEditOpen(true)}>
            <Edit3 className="size-3.5" />
            编辑档案
          </Button>
          <Button
            isIconOnly
            size="sm"
            variant="danger-soft"
            aria-label="删除资产"
            onPress={() => setDeleteOpen(true)}
          >
            <Trash2 className="size-3.5" />
          </Button>
        </div>
      </div>

      {/* Hero Summary Card */}
      <Card className="border border-border">
        <Card.Content className="flex flex-col gap-5 py-5">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div className="flex items-center gap-3.5">
              <BrandAvatar
                name={asset.name}
                kind={asset.kind}
                providerName={asset.providerName}
                renewalUrl={asset.renewalUrl}
                brandColor={asset.brandColor}
                iconUrl={asset.iconUrl}
                size="lg"
              />
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h1 className="text-xl font-bold text-foreground">{asset.name}</h1>
                  <Chip size="sm" variant="secondary" color="default">
                    {ASSET_KIND_LABELS[asset.kind]}
                  </Chip>
                  <Chip size="sm" variant="soft" color={statusMeta.color}>
                    {statusMeta.label}
                  </Chip>
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted">
                  {asset.providerName ? <span>商家：{asset.providerName}</span> : null}
                  {asset.category ? <span>· 分类：{asset.category}</span> : null}
                  {asset.tags.map((t) => (
                    <span key={t} className="rounded bg-surface-secondary px-1.5 py-0.5">
                      #{t}
                    </span>
                  ))}
                </div>
              </div>
            </div>

            <div className="text-right">
              <div className="flex items-baseline justify-end gap-1.5">
                <MoneyText
                  amountMinor={asset.amountMinor}
                  currency={asset.currency}
                  showCode
                  className="text-2xl font-bold text-foreground"
                />
                <span className="text-xs text-muted">
                  / {formatCycle(asset.billingMode, asset.cycleUnit, asset.cycleCount).replace(/^每/, "")}
                </span>
              </div>
              <div className="mt-1 flex items-center justify-end gap-2 text-xs text-muted">
                <span>
                  月均折合 <MoneyText amountMinor={asset.monthlyEquivalentMinor} currency={primaryCurrency} className="font-semibold text-foreground" />
                </span>
                <Chip size="sm" variant="soft" color={dueMeta.color}>
                  {dueMeta.text}
                </Chip>
              </div>
            </div>
          </div>

          <div className="grid gap-3 border-t border-border/60 pt-4 text-xs sm:grid-cols-4">
            <div>
              <span className="text-muted">起算日期</span>
              <div className="mt-0.5 font-mono font-medium text-foreground">
                {asset.startedAt ?? "—"}
              </div>
            </div>
            <div>
              <span className="text-muted">下次续费日</span>
              <div className="mt-0.5 font-mono font-medium text-foreground">
                {asset.nextRenewalAt ?? "—"}（{asset.autoRenew ? "自动续费" : "手动"}）
              </div>
            </div>
            <div>
              <span className="text-muted">试用/退订防反薅截止日</span>
              <div className="mt-0.5 font-mono font-medium text-warning-soft-foreground">
                {asset.cancelByAt ?? "未设置"}
              </div>
            </div>
            <div>
              <span className="text-muted">归档回血记录</span>
              <div className="mt-0.5 font-medium text-foreground">
                {asset.disposedAt && asset.disposedAmountMinor !== null && asset.disposedCurrency ? (
                  <>
                    <MoneyText
                      amountMinor={asset.disposedAmountMinor}
                      currency={asset.disposedCurrency}
                      showCode
                    />{" "}
                    ({asset.disposedAt})
                  </>
                ) : (
                  "—"
                )}
              </div>
            </div>
          </div>
        </Card.Content>
      </Card>

      {/* VPS Deep Profile & Real-Time Resale Residual Value Calculator */}
      {asset.kind === "vps" && asset.vpsProfile ? (
        <div className="grid gap-4 lg:grid-cols-12">
          <Card className="border border-border lg:col-span-7">
            <Card.Header>
              <Card.Title className="flex items-center gap-2 text-sm">
                <Server className="size-4 text-accent" />
                VPS 硬件配置与网络档案
              </Card.Title>
            </Card.Header>
            <Card.Content className="flex flex-col gap-4">
              <div className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-3">
                <div className="rounded-xl bg-surface-secondary/50 p-3">
                  <div className="text-muted">IPv4 地址</div>
                  <div className="mt-1 flex items-center gap-1 font-medium text-foreground">
                    <IpText ip={asset.vpsProfile.ipAddress} />
                    {asset.vpsProfile.ipAddress && !privacyMode ? (
                      <CopyButton value={asset.vpsProfile.ipAddress} label="复制 IPv4" />
                    ) : null}
                  </div>
                </div>
                <div className="rounded-xl bg-surface-secondary/50 p-3">
                  <div className="text-muted">地区 / 机房</div>
                  <div className="mt-1 font-medium text-foreground">
                    {[asset.vpsProfile.regionCode, asset.vpsProfile.datacenter]
                      .filter(Boolean)
                      .join(" · ") || "—"}
                  </div>
                </div>
                <div className="rounded-xl bg-surface-secondary/50 p-3">
                  <div className="text-muted">CPU / 内存</div>
                  <div className="mt-1 font-medium text-foreground tabular-nums">
                    {asset.vpsProfile.cpuCores ?? "--"} 核 / {formatMemoryMb(asset.vpsProfile.memoryMb)}
                  </div>
                </div>
                <div className="rounded-xl bg-surface-secondary/50 p-3">
                  <div className="text-muted">磁盘存储</div>
                  <div className="mt-1 font-medium text-foreground tabular-nums">
                    {asset.vpsProfile.diskGb ? `${asset.vpsProfile.diskGb} GB` : "--"}{" "}
                    {asset.vpsProfile.diskType ?? ""}
                  </div>
                </div>
                <div className="rounded-xl bg-surface-secondary/50 p-3">
                  <div className="text-muted">带宽 / 月流量</div>
                  <div className="mt-1 font-medium text-foreground tabular-nums">
                    {asset.vpsProfile.bandwidthMbps ? `${asset.vpsProfile.bandwidthMbps} Mbps` : "--"} /{" "}
                    {asset.vpsProfile.trafficLimitGb === 0
                      ? "无限"
                      : asset.vpsProfile.trafficLimitGb
                        ? `${asset.vpsProfile.trafficLimitGb} GB`
                        : "--"}
                  </div>
                </div>
                <div className="rounded-xl bg-surface-secondary/50 p-3">
                  <div className="text-muted">流量重置日</div>
                  <div className="mt-1 font-medium text-foreground">
                    {asset.vpsProfile.trafficResetDay
                      ? `每月 ${asset.vpsProfile.trafficResetDay} 日`
                      : "未设置"}
                  </div>
                </div>
              </div>

              {asset.vpsProfile.routeTags.length > 0 ? (
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-xs text-muted">线路标签：</span>
                  {asset.vpsProfile.routeTags.map((tag) => (
                    <Chip key={tag} size="sm" color="accent" variant="soft">
                      {tag}
                    </Chip>
                  ))}
                </div>
              ) : null}

              {asset.vpsProfile.panelUrl ? (
                <div className="flex items-center justify-between rounded-xl border border-border px-3 py-2 text-xs">
                  <span className="truncate font-mono text-muted">{asset.vpsProfile.panelUrl}</span>
                  <Button
                    size="sm"
                    variant="ghost"
                    onPress={() => window.open(asset.vpsProfile!.panelUrl!, "_blank", "noopener,noreferrer")}
                  >
                    <ExternalLink className="size-3.5" />
                    打开面板
                  </Button>
                </div>
              ) : null}
            </Card.Content>
          </Card>

          <Card className="border border-accent/35 bg-gradient-to-br from-accent/10 via-surface to-surface lg:col-span-5">
            <Card.Header>
              <Card.Title className="text-sm">实时二手剩余价值计算器</Card.Title>
              <Card.Description className="text-xs">
                确定性 BigInt 精确折算，输入期望出价即可试算溢价/折价差额
              </Card.Description>
            </Card.Header>
            <Card.Content className="flex flex-col gap-4">
              {asset.remainingValue?.isCalculable ? (
                <>
                  <div>
                    <div className="text-xs text-muted">
                      主币种实时残值（{asset.remainingValue.asOfDate}）
                    </div>
                    <MoneyText
                      amountMinor={asset.remainingValue.remainingValuePrimaryMinor}
                      currency={asset.remainingValue.primaryCurrency}
                      showCode
                      className="mt-0.5 block text-3xl font-bold text-accent"
                    />
                    <div className="mt-1 text-xs text-muted">
                      原币种残值：
                      <MoneyText
                        amountMinor={asset.remainingValue.remainingValueMinor}
                        currency={asset.remainingValue.originalCurrency}
                        showCode
                        className="font-medium text-foreground"
                      />{" "}
                      · 汇率 {asset.remainingValue.exchangeRate.toFixed(4)}
                    </div>
                  </div>

                  <div className="flex flex-col gap-1">
                    <div className="flex justify-between text-xs text-muted tabular-nums">
                      <span>
                        剩余 {asset.remainingValue.remainingDays} / {asset.remainingValue.totalCycleDays} 天
                      </span>
                      <span>{Math.round(asset.remainingValue.remainingRatio * 100)}%</span>
                    </div>
                    <ProgressBar
                      value={Math.round(asset.remainingValue.remainingRatio * 100)}
                      color="accent"
                      size="sm"
                      aria-label="剩余价值比例"
                    >
                      <ProgressBar.Track>
                        <ProgressBar.Fill />
                      </ProgressBar.Track>
                    </ProgressBar>
                  </div>

                  <TextField fullWidth value={askingMajor} onChange={setAskingMajor}>
                    <Label>试算明盘出价（{primaryCurrency}）</Label>
                    <Input variant="secondary" placeholder="输入出价，自动计算溢价差额" />
                  </TextField>

                  {simulatedDelta ? (
                    <div className="flex items-center justify-between rounded-xl border border-border bg-background px-3 py-2 text-xs">
                      <span className="text-muted">相较残值溢价/折价</span>
                      <Chip
                        size="sm"
                        variant="soft"
                        color={simulatedDelta.delta >= 0 ? "warning" : "success"}
                      >
                        {simulatedDelta.delta >= 0 ? "+" : ""}
                        <MoneyText amountMinor={simulatedDelta.delta} currency={primaryCurrency} />
                        {simulatedDelta.pct !== null
                          ? ` (${simulatedDelta.pct >= 0 ? "+" : ""}${simulatedDelta.pct.toFixed(1)}%)`
                          : ""}
                      </Chip>
                    </div>
                  ) : null}

                  <Button size="sm" variant="primary" fullWidth onPress={() => setTradeCardOpen(true)}>
                    <CreditCard className="size-3.5" />
                    一键生成脱敏出机名片分享页
                  </Button>
                </>
              ) : (
                <div className="py-6 text-center text-xs text-muted">
                  请先设置周期计费模式与下次续费日，即可实时计算二手剩余价值。
                </div>
              )}
            </Card.Content>
          </Card>
        </div>
      ) : null}

      {/* Domain & SSL Auto Sync Profile */}
      {(asset.kind === "domain" || asset.kind === "ssl") && asset.domainProfile ? (
        <Card className="border border-border">
          <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2">
            <div>
              <Card.Title className="flex items-center gap-2 text-sm">
                <Globe className="size-4 text-success" />
                域名 RDAP / WHOIS 与 TLS 证书校准
              </Card.Title>
              <Card.Description className="text-xs">
                上次同步：{formatDateTimeShort(asset.domainProfile.lastSyncedAt)}
              </Card.Description>
            </div>
            <Button
              size="sm"
              variant="secondary"
              isPending={syncDomainMutation.isPending}
              onPress={() => syncDomainMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <RefreshCw className="size-3.5" />}
                  立即同步 RDAP & SSL
                </>
              )}
            </Button>
          </Card.Header>
          <Card.Content className="grid gap-3 text-xs sm:grid-cols-3">
            <div className="rounded-xl bg-surface-secondary/50 p-3">
              <div className="text-muted">主域名</div>
              <div className="mt-1 font-mono font-semibold text-foreground">
                {asset.domainProfile.domainName}
              </div>
            </div>
            <div className="rounded-xl bg-surface-secondary/50 p-3">
              <div className="text-muted">注册商</div>
              <div className="mt-1 font-medium text-foreground">
                {asset.domainProfile.registrar || "未识别"}
              </div>
            </div>
            <div className="rounded-xl bg-surface-secondary/50 p-3">
              <div className="text-muted">TLS 检测端点</div>
              <div className="mt-1 font-mono font-medium text-foreground">
                {asset.domainProfile.sslHost || asset.domainProfile.domainName}:
                {asset.domainProfile.sslPort}
              </div>
            </div>
            {asset.domainProfile.lastSyncError ? (
              <div className="sm:col-span-3">
                <Alert status="warning">
                  <Alert.Indicator />
                  <Alert.Content>
                    <Alert.Title className="text-xs">最近一次同步异常</Alert.Title>
                    <Alert.Description className="text-xs">
                      {asset.domainProfile.lastSyncError}
                    </Alert.Description>
                  </Alert.Content>
                </Alert>
              </div>
            ) : null}
          </Card.Content>
        </Card>
      ) : null}

      {/* Linked Pulse Monitor */}
      {asset.monitorSummary ? (
        <Card className="border border-border">
          <Card.Header className="flex flex-row items-center justify-between pb-2">
            <Card.Title className="flex items-center gap-2 text-sm">
              <Activity className="size-4 text-accent" />
              关联 Pulse 在线监控 · {asset.monitorSummary.name}
            </Card.Title>
            <Chip
              size="sm"
              variant="soft"
              color={MONITOR_STATE_META[asset.monitorSummary.currentState].color}
            >
              {MONITOR_STATE_META[asset.monitorSummary.currentState].label}
            </Chip>
          </Card.Header>
          <Card.Content>
            <PulseBarSvg heartbeats={asset.monitorSummary.heartbeats} slots={48} height={26} />
          </Card.Content>
        </Card>
      ) : null}

      {/* Cost Shares Section */}
      <CostSharesSection asset={asset} primaryCurrency={primaryCurrency} />

      {/* Notes */}
      {asset.notes ? (
        <Card className="border border-border">
          <Card.Header>
            <Card.Title className="text-sm">资产备注</Card.Title>
          </Card.Header>
          <Card.Content>
            <p className="text-sm leading-relaxed whitespace-pre-wrap text-muted">{asset.notes}</p>
          </Card.Content>
        </Card>
      ) : null}

      <AssetEditorDrawer
        isOpen={editOpen}
        onOpenChange={setEditOpen}
        editingAsset={asset}
        defaultCurrency={primaryCurrency}
      />

      <DisposeAssetModal
        asset={disposeOpen ? asset : null}
        primaryCurrency={primaryCurrency}
        onClose={() => setDisposeOpen(false)}
      />

      <VpsTradeCardModal
        asset={tradeCardOpen ? asset : null}
        primaryCurrency={primaryCurrency}
        onClose={() => setTradeCardOpen(false)}
      />

      <ConfirmDialog
        isOpen={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="确认删除该资产？"
        description={`将永久删除「${asset.name}」及其关联配置。`}
        confirmLabel="删除"
        status="danger"
        isPending={deleteMutation.isPending}
        onConfirm={() => deleteMutation.mutate()}
      />
    </div>
  );
}
