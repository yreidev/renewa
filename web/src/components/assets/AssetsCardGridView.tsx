import { Button, Card, Chip, EmptyState, ProgressBar, Tooltip } from "@heroui/react";
import { Link } from "@tanstack/react-router";
import { CreditCard, Edit3, RefreshCw, Server, Sparkles } from "lucide-react";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { IpText, MoneyText } from "@/components/common/PrivacyValue";
import {
  ASSET_KIND_LABELS,
  ASSET_STATUS_META,
  formatCycle,
  formatDaysRemaining,
  formatVpsSpecSummary,
  getDaysUntil,
  pickBrandColor,
} from "@/lib/format";
import type { AssetEnriched } from "@/lib/types";

interface AssetsCardGridViewProps {
  items: AssetEnriched[];
  primaryCurrency: string;
  onEdit: (asset: AssetEnriched) => void;
  onRenew: (asset: AssetEnriched) => void;
  onCreateTradeCard: (asset: AssetEnriched) => void;
  renewingId?: string | null;
}

export function AssetsCardGridView({
  items,
  primaryCurrency,
  onEdit,
  onRenew,
  onCreateTradeCard,
  renewingId,
}: AssetsCardGridViewProps) {
  if (items.length === 0) {
    return (
      <Card className="border border-border py-14">
        <EmptyState className="flex flex-col items-center justify-center gap-2 text-center">
          <Sparkles className="size-8 text-muted" />
          <div className="text-sm font-medium text-foreground">暂无匹配资产</div>
          <p className="text-xs text-muted">尝试调整筛选条件，或新增你的第一个订阅 / VPS / 域名资产</p>
        </EmptyState>
      </Card>
    );
  }

  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {items.map((asset) => {
        const color = pickBrandColor(asset.brandColor, asset.kind);
        const statusMeta = ASSET_STATUS_META[asset.status];
        const daysLeft = getDaysUntil(asset.nextRenewalAt);
        const dueMeta = formatDaysRemaining(daysLeft);
        const progressValue = asset.remainingValue?.isCalculable
          ? Math.round((1 - asset.remainingValue.remainingRatio) * 100)
          : daysLeft !== null
            ? Math.max(0, Math.min(100, Math.round(((30 - Math.min(Math.max(daysLeft, 0), 30)) / 30) * 100)))
            : 0;

        return (
          <Card
            key={asset.id}
            className="group relative overflow-hidden border border-border transition-all duration-200 hover:-translate-y-0.5 hover:shadow-md"
            style={{
              borderColor: `${color}40`,
              backgroundImage: `radial-gradient(circle at top right, ${color}16, transparent 52%)`,
            }}
          >
            <div
              className="pointer-events-none absolute inset-x-0 top-0 h-[2px]"
              style={{ background: `linear-gradient(90deg, ${color}, transparent)` }}
            />

            <Card.Header className="flex flex-row items-start justify-between gap-3 pb-2">
              <div className="flex min-w-0 items-center gap-3">
                <BrandAvatar
                  name={asset.name}
                  kind={asset.kind}
                  providerName={asset.providerName}
                  renewalUrl={asset.renewalUrl}
                  brandColor={asset.brandColor}
                  iconUrl={asset.iconUrl}
                  size="md"
                />
                <div className="min-w-0">
                  <Link
                    to="/assets/$assetId"
                    params={{ assetId: asset.id }}
                    className="block truncate text-sm font-semibold text-foreground hover:text-accent"
                  >
                    {asset.name}
                  </Link>
                  <div className="truncate text-xs text-muted">
                    {asset.providerName || ASSET_KIND_LABELS[asset.kind]}
                    {asset.category ? ` · ${asset.category}` : ""}
                  </div>
                </div>
              </div>
              <Chip size="sm" variant="soft" color={statusMeta.color}>
                {statusMeta.label}
              </Chip>
            </Card.Header>

            <Card.Content className="flex flex-1 flex-col gap-3 pt-1">
              <div className="flex items-baseline justify-between gap-2">
                <div>
                  <MoneyText
                    amountMinor={asset.amountMinor}
                    currency={asset.currency}
                    className="text-xl font-bold text-foreground"
                  />
                  <span className="ml-1 text-xs text-muted">
                    / {formatCycle(asset.billingMode, asset.cycleUnit, asset.cycleCount).replace(/^每/, "")}
                  </span>
                </div>
                <Chip size="sm" variant="soft" color={dueMeta.color}>
                  {dueMeta.text}
                </Chip>
              </div>

              {asset.nextRenewalAt ? (
                <div className="flex flex-col gap-1">
                  <div className="flex items-center justify-between text-[11px] text-muted">
                    <span>下次续费：{asset.nextRenewalAt}</span>
                    <span>{asset.autoRenew ? "自动续费" : "手动续费"}</span>
                  </div>
                  <ProgressBar
                    value={progressValue}
                    size="sm"
                    color={
                      dueMeta.color === "danger"
                        ? "danger"
                        : dueMeta.color === "warning"
                          ? "warning"
                          : "accent"
                    }
                    aria-label="周期进度"
                  >
                    <ProgressBar.Track>
                      <ProgressBar.Fill />
                    </ProgressBar.Track>
                  </ProgressBar>
                </div>
              ) : null}

              {/* Polymorphic Preview Info */}
              {asset.kind === "vps" && asset.vpsProfile ? (
                <div className="flex flex-col gap-1.5 rounded-xl bg-surface-secondary/70 p-2.5 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1.5 font-medium text-foreground">
                      <Server className="size-3.5 text-accent" />
                      {formatVpsSpecSummary(asset.vpsProfile)}
                    </span>
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted">
                    <span>
                      {[asset.vpsProfile.regionCode, asset.vpsProfile.datacenter]
                        .filter(Boolean)
                        .join(" · ") || "未标注机房"}
                    </span>
                    {asset.vpsProfile.ipAddress ? (
                      <IpText ip={asset.vpsProfile.ipAddress} />
                    ) : null}
                  </div>
                  {asset.remainingValue?.isCalculable ? (
                    <div className="flex items-center justify-between border-t border-border/60 pt-1.5 text-[11px]">
                      <span className="text-muted">实时剩余价值</span>
                      <MoneyText
                        amountMinor={asset.remainingValue.remainingValuePrimaryMinor}
                        currency={asset.remainingValue.primaryCurrency}
                        className="font-semibold text-accent"
                      />
                    </div>
                  ) : null}
                </div>
              ) : null}

              {(asset.kind === "domain" || asset.kind === "ssl") && asset.domainProfile ? (
                <div className="flex items-center justify-between rounded-xl bg-surface-secondary/70 px-3 py-2 text-xs">
                  <span className="truncate font-mono text-foreground">
                    {asset.domainProfile.domainName}
                  </span>
                  <span className="shrink-0 text-[11px] text-muted">
                    {asset.domainProfile.registrar || "RDAP/TLS"}
                  </span>
                </div>
              ) : null}

              {asset.tags.length > 0 ? (
                <div className="flex flex-wrap gap-1">
                  {asset.tags.slice(0, 4).map((t) => (
                    <span
                      key={t}
                      className="rounded-md bg-surface-secondary px-2 py-0.5 text-[11px] text-muted"
                    >
                      #{t}
                    </span>
                  ))}
                </div>
              ) : null}
            </Card.Content>

            <Card.Footer className="flex items-center justify-between border-t border-border/60 pt-3">
              <span className="text-[11px] text-muted">
                月均 <MoneyText amountMinor={asset.monthlyEquivalentMinor} currency={primaryCurrency} className="font-medium text-foreground" />
              </span>
              <div className="flex items-center gap-1">
                {asset.kind === "vps" ? (
                  <Tooltip>
                    <Button
                      isIconOnly
                      size="sm"
                      variant="ghost"
                      aria-label="出机名片"
                      onPress={() => onCreateTradeCard(asset)}
                    >
                      <CreditCard className="size-3.5" />
                    </Button>
                    <Tooltip.Content>
                      <p>生成出机剩余价值名片</p>
                    </Tooltip.Content>
                  </Tooltip>
                ) : null}
                {asset.billingMode === "recurring" && asset.status !== "archived_sold" ? (
                  <Tooltip>
                    <Button
                      isIconOnly
                      size="sm"
                      variant="ghost"
                      aria-label="顺延续期"
                      isPending={renewingId === asset.id}
                      onPress={() => onRenew(asset)}
                    >
                      <RefreshCw className="size-3.5" />
                    </Button>
                    <Tooltip.Content>
                      <p>顺延一周期</p>
                    </Tooltip.Content>
                  </Tooltip>
                ) : null}
                <Button size="sm" variant="secondary" onPress={() => onEdit(asset)}>
                  <Edit3 className="size-3.5" />
                  编辑
                </Button>
              </div>
            </Card.Footer>
          </Card>
        );
      })}
    </div>
  );
}
