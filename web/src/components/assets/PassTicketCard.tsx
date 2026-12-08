import { Spinner } from "@heroui/react";
import { Link } from "@tanstack/react-router";
import { CreditCard, Edit3, ExternalLink, RefreshCw } from "lucide-react";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { IpText, MoneyText } from "@/components/common/PrivacyValue";
import {
  ASSET_KIND_LABELS,
  ASSET_STATUS_META,
  formatCycle,
  formatDaysRemaining,
  formatVpsSpecSummary,
  getDaysUntil,
} from "@/lib/format";
import type { AssetEnriched } from "@/lib/types";

type PassStockTone = "anodized" | "coral" | "mint" | "ivory";

function resolvePassStock(asset: AssetEnriched, index: number, daysLeft: number | null): PassStockTone {
  const cancelDays = getDaysUntil(asset.cancelByAt);
  if (
    asset.status === "trialing" ||
    asset.status === "pending_cancel" ||
    (cancelDays !== null && cancelDays <= 5) ||
    (daysLeft !== null && daysLeft <= 3)
  ) {
    return "coral";
  }
  if (asset.kind === "vps") {
    // Alternate flagship / longer-cycle VPS onto dark anodized metal, secondary VPS onto celadon mint
    if (
      asset.cycleUnit === "quarter" ||
      asset.cycleUnit === "year" ||
      (asset.remainingValue?.remainingValuePrimaryMinor ?? 0) >= 15000 ||
      index === 0
    ) {
      return "anodized";
    }
    return "mint";
  }
  if (asset.kind === "domain" || asset.kind === "ssl") {
    return "mint";
  }
  return "ivory";
}

interface PassTicketCardProps {
  asset: AssetEnriched;
  index: number;
  primaryCurrency: string;
  onEdit?: (asset: AssetEnriched) => void;
  onRenew?: (asset: AssetEnriched) => void;
  onCreateTradeCard?: (asset: AssetEnriched) => void;
  renewingId?: string | null;
}

export function PassTicketCard({
  asset,
  index,
  primaryCurrency,
  onEdit,
  onRenew,
  onCreateTradeCard,
  renewingId,
}: PassTicketCardProps) {
  const daysLeft = getDaysUntil(asset.nextRenewalAt);
  const cancelDaysLeft = getDaysUntil(asset.cancelByAt);
  const dueMeta = formatDaysRemaining(daysLeft);
  const statusMeta = ASSET_STATUS_META[asset.status];
  const stock = resolvePassStock(asset, index, daysLeft);
  const isAnodized = stock === "anodized";
  const isCoral = stock === "coral";

  // Fader position (0..100): remaining ratio for VPS, or elapsed/urgency ratio for subscriptions
  const faderPct = asset.remainingValue?.isCalculable
    ? Math.max(4, Math.min(96, Math.round(asset.remainingValue.remainingRatio * 100)))
    : daysLeft !== null
      ? Math.max(4, Math.min(96, Math.round(((30 - Math.min(Math.max(daysLeft, 0), 30)) / 30) * 100)))
      : 50;

  const modCode = `MOD-${String(index + 1).padStart(2, "0")}`;
  const slotRole =
    asset.status === "trialing"
      ? "TRIAL GUARD · 防反薅"
      : asset.costShares.length > 0
        ? `${asset.costShares.length + 1}-CH SHARE · 合租车`
        : asset.kind === "vps"
          ? [asset.vpsProfile?.regionCode, asset.vpsProfile?.routeTags?.[0]]
              .filter(Boolean)
              .join(" · ") || "VPS NODE"
          : asset.providerName || ASSET_KIND_LABELS[asset.kind];

  const monitor = asset.monitorSummary;
  const topRightReadout = monitor
    ? monitor.currentState === "down"
      ? `${monitor.type.toUpperCase()} OFFLINE`
      : [
          monitor.type.toUpperCase(),
          monitor.avgLatencyMs !== null ? `${Math.round(monitor.avgLatencyMs)}ms` : null,
          monitor.uptime24h !== null ? `${monitor.uptime24h.toFixed(0)}%` : "UP",
        ]
          .filter(Boolean)
          .join(" · ")
    : asset.status !== "active"
      ? statusMeta.label
      : asset.autoRenew
        ? "AUTO-RENEW"
        : "MANUAL";

  const cycleShort = formatCycle(asset.billingMode, asset.cycleUnit, asset.cycleCount).replace(
    /^每/,
    "",
  );

  const stockClass =
    stock === "anodized"
      ? "pass-stock-anodized"
      : stock === "coral"
        ? "pass-stock-coral"
        : stock === "mint"
          ? "pass-stock-mint"
          : "pass-stock-ivory";

  const mutedTextClass = isAnodized ? "text-[var(--pass-anodized-muted)]" : "text-muted";

  const paidShares = asset.costShares.filter((s) => s.paidStatus === "paid").length;
  const unpaidShares = asset.costShares.length - paidShares;

  return (
    <article
      className={`${stockClass} group relative grid overflow-hidden rounded-2xl transition-transform duration-150 hover:-translate-y-0.5 sm:grid-cols-[1fr_192px]`}
    >
      {/* Left Body: Braun Hardware Module Header + Brand + Recessed LCD Window + Physical Fader */}
      <div className="flex min-w-0 flex-col justify-between gap-3 p-4.5 sm:p-5">
        <div>
          <div
            className={`flex items-center justify-between gap-2 font-mono text-[11px] ${mutedTextClass}`}
          >
            <span className="truncate">
              {modCode} // {slotRole}
            </span>
            <span
              className={`shrink-0 ${
                monitor?.currentState === "down" || isCoral
                  ? isAnodized
                    ? "text-[#FB923C]"
                    : "font-medium text-accent"
                  : ""
              }`}
            >
              {topRightReadout}
            </span>
          </div>

          <div className="mt-2 flex min-w-0 items-center gap-2.5">
            <BrandAvatar
              name={asset.name}
              kind={asset.kind}
              providerName={asset.providerName}
              renewalUrl={asset.renewalUrl}
              brandColor={asset.brandColor}
              iconUrl={asset.iconUrl}
              size="sm"
            />
            <Link
              to="/assets/$assetId"
              params={{ assetId: asset.id }}
              className={`truncate text-[17px] font-medium hover:underline ${
                isAnodized ? "text-[var(--pass-anodized-ink)]" : "text-foreground"
              }`}
            >
              {asset.name}
            </Link>
          </div>

          {/* Recessed Hardware Parameter LCD Window */}
          <div className="pass-lcd-window mt-2.5 flex items-center justify-between gap-2 px-2.5 py-1.5 font-mono text-xs">
            {asset.kind === "vps" && asset.vpsProfile ? (
              <>
                <span className="truncate">{formatVpsSpecSummary(asset.vpsProfile)}</span>
                <span className="shrink-0">
                  {asset.vpsProfile.ipAddress ? (
                    <IpText ip={asset.vpsProfile.ipAddress} />
                  ) : (
                    asset.vpsProfile.datacenter || "VPS"
                  )}
                </span>
              </>
            ) : (asset.kind === "domain" || asset.kind === "ssl") && asset.domainProfile ? (
              <>
                <span className="truncate">{asset.domainProfile.domainName}</span>
                <span className={`shrink-0 ${mutedTextClass}`}>
                  {asset.domainProfile.registrar || "RDAP/TLS"}
                </span>
              </>
            ) : asset.costShares.length > 0 && asset.costShareSummary ? (
              <>
                <span className="truncate">
                  分摊回血{" "}
                  <MoneyText
                    amountMinor={asset.costShareSummary.totalSharedPrimaryMinor}
                    currency={primaryCurrency}
                  />
                </span>
                <span className="shrink-0">
                  自付{" "}
                  <MoneyText
                    amountMinor={asset.costShareSummary.netOwnerPrimaryMinor}
                    currency={primaryCurrency}
                  />
                </span>
              </>
            ) : (
              <>
                <span className="truncate">
                  {asset.category || asset.providerName || ASSET_KIND_LABELS[asset.kind]}
                </span>
                <span className="shrink-0">
                  {asset.cancelByAt
                    ? `退订死线 ${asset.cancelByAt}`
                    : asset.nextRenewalAt
                      ? `续费 ${asset.nextRenewalAt}`
                      : "一次性买断"}
                </span>
              </>
            )}
          </div>
        </div>

        {/* Price Line + 07 Physical Fader Slider */}
        <div>
          <div className="mb-1.5 flex items-baseline justify-between gap-2 whitespace-nowrap">
            <div>
              <MoneyText
                amountMinor={asset.amountMinor}
                currency={asset.currency}
                className="font-mono text-[21px] font-normal tracking-tight"
              />
              <span className={`ml-1 font-mono text-xs ${mutedTextClass}`}>/{cycleShort}</span>
            </div>
            <span className={`font-mono text-xs ${mutedTextClass}`}>
              月均{" "}
              <MoneyText
                amountMinor={asset.monthlyEquivalentMinor}
                currency={primaryCurrency}
              />
            </span>
          </div>

          <div
            className={`relative h-[5px] w-full rounded-full ${
              isAnodized ? "bg-[#323741]" : "bg-foreground/14"
            }`}
          >
            <div
              style={{ width: `${faderPct}%` }}
              className={`h-full rounded-full ${
                isCoral
                  ? "bg-[var(--signal-orange)]"
                  : isAnodized
                    ? "bg-[#4ADE80]"
                    : "bg-success"
              }`}
            />
            <span
              style={{ left: `calc(${faderPct}% - 3.5px)` }}
              className={` absolute -top-1 h-[13px] w-[7px] rounded-[2px] ${
                isAnodized ? "bg-[var(--signal-orange)]" : "bg-foreground"
              }`}
            />
          </div>
        </div>
      </div>

      {/* Right Perforated Tear-Off Stub */}
      <div className="pass-stub-divider flex flex-col justify-between gap-2.5 p-4 sm:p-4.5">
        {asset.kind === "vps" && asset.remainingValue?.isCalculable ? (
          <>
            <div className={`font-mono text-[11px] whitespace-nowrap ${mutedTextClass}`}>
              二手残值副券 ({asset.remainingValue.remainingDays}天)
            </div>
            <MoneyText
              amountMinor={asset.remainingValue.remainingValuePrimaryMinor}
              currency={asset.remainingValue.primaryCurrency}
              className={`font-mono text-2xl tracking-tight ${
                isAnodized ? "text-[#F59E0B]" : "text-success"
              }`}
            />
            <div className="flex items-center justify-between gap-1 text-xs whitespace-nowrap">
              {onCreateTradeCard ? (
                <button
                  type="button"
                  onClick={() => onCreateTradeCard(asset)}
                  className={`inline-flex cursor-pointer items-center gap-1 font-medium hover:underline ${
                    isAnodized ? "text-[var(--pass-anodized-ink)]" : "text-foreground"
                  }`}
                >
                  <CreditCard className="size-3.5" />
                  撕出机名片 ↗
                </button>
              ) : (
                <Link
                  to="/assets/$assetId"
                  params={{ assetId: asset.id }}
                  className={`inline-flex items-center gap-1 font-medium hover:underline ${
                    isAnodized ? "text-[var(--pass-anodized-ink)]" : "text-foreground"
                  }`}
                >
                  撕出脱敏名片 ↗
                </Link>
              )}
              {onEdit ? (
                <div className="flex items-center gap-0.5">
                  {onRenew && asset.billingMode === "recurring" ? (
                    <button
                      type="button"
                      onClick={() => onRenew(asset)}
                      disabled={renewingId === asset.id}
                      title="顺延一周期"
                      aria-label="顺延续期"
                      className={`inline-flex size-6 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-foreground/10 ${mutedTextClass}`}
                    >
                      {renewingId === asset.id ? (
                        <Spinner color="current" size="sm" />
                      ) : (
                        <RefreshCw className="size-3" />
                      )}
                    </button>
                  ) : null}
                  <button
                    type="button"
                    onClick={() => onEdit(asset)}
                    aria-label="编辑资产"
                    className={`inline-flex size-6 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-foreground/10 ${mutedTextClass}`}
                  >
                    <Edit3 className="size-3" />
                  </button>
                </div>
              ) : null}
            </div>
          </>
        ) : asset.status === "trialing" || (cancelDaysLeft !== null && cancelDaysLeft <= 7) ? (
          <>
            <div className={`font-mono text-[11px] whitespace-nowrap ${mutedTextClass}`}>
              最晚退订死线
            </div>
            <div className="font-mono text-2xl tracking-tight text-accent">
              {cancelDaysLeft !== null
                ? cancelDaysLeft <= 0
                  ? "今日截止"
                  : `剩 ${cancelDaysLeft} 天`
                : dueMeta.text}
            </div>
            <div className="flex items-center justify-between gap-1 text-xs whitespace-nowrap">
              {asset.renewalUrl ? (
                <a
                  href={asset.renewalUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 font-medium text-accent hover:underline"
                >
                  拨杆去解约
                  <ExternalLink className="size-3" />
                </a>
              ) : (
                <Link
                  to="/assets/$assetId"
                  params={{ assetId: asset.id }}
                  className="font-medium text-accent hover:underline"
                >
                  查看退订死线 →
                </Link>
              )}
              {onEdit ? (
                <button
                  type="button"
                  onClick={() => onEdit(asset)}
                  aria-label="编辑资产"
                  className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted hover:bg-foreground/10"
                >
                  <Edit3 className="size-3" />
                </button>
              ) : null}
            </div>
          </>
        ) : asset.costShares.length > 0 ? (
          <>
            <div className={`font-mono text-[11px] whitespace-nowrap ${mutedTextClass}`}>
              席位打孔 · {paidShares}结/{unpaidShares}欠
            </div>
            <div className="grid grid-cols-2 gap-1 font-mono text-[11px]">
              <span className="truncate rounded bg-surface/75 px-1.5 py-0.5 text-center text-foreground">
                CH1 自用
              </span>
              {asset.costShares.slice(0, 3).map((s) => {
                const isPaid = s.paidStatus === "paid";
                return (
                  <span
                    key={s.id}
                    className={`truncate rounded px-1.5 py-0.5 text-center ${
                      isPaid
                        ? "bg-surface/75 text-foreground"
                        : "bg-danger/15 font-medium text-accent"
                    }`}
                    title={s.memberName}
                  >
                    {s.memberName.slice(0, 3)}
                    {isPaid ? "✓" : "欠"}
                  </span>
                );
              })}
            </div>
            <div className="flex items-center justify-between gap-1 text-xs whitespace-nowrap">
              <Link
                to="/assets/$assetId"
                params={{ assetId: asset.id }}
                className={`font-medium hover:underline ${
                  unpaidShares > 0 ? "text-accent" : "text-foreground"
                }`}
              >
                {unpaidShares > 0 ? "记收款或催缴 →" : "席位分摊账本 →"}
              </Link>
              {onEdit ? (
                <button
                  type="button"
                  onClick={() => onEdit(asset)}
                  aria-label="编辑资产"
                  className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted hover:bg-foreground/10"
                >
                  <Edit3 className="size-3" />
                </button>
              ) : null}
            </div>
          </>
        ) : (
          <>
            <div className={`font-mono text-[11px] whitespace-nowrap ${mutedTextClass}`}>
              {asset.nextRenewalAt ? `扣费日 ${asset.nextRenewalAt.slice(5)}` : "买断 / 长期"}
            </div>
            <div
              className={`font-mono text-2xl tracking-tight ${
                dueMeta.color === "danger" || dueMeta.color === "warning"
                  ? "text-accent"
                  : isAnodized
                    ? "text-[var(--pass-anodized-ink)]"
                    : "text-foreground"
              }`}
            >
              {dueMeta.text}
            </div>
            <div className="flex items-center justify-between gap-1 text-xs whitespace-nowrap">
              <Link
                to="/assets/$assetId"
                params={{ assetId: asset.id }}
                className={`font-medium hover:underline ${
                  isAnodized ? "text-[var(--pass-anodized-ink)]" : "text-foreground"
                }`}
              >
                票据档案 →
              </Link>
              {onEdit ? (
                <div className="flex items-center gap-0.5">
                  {onRenew && asset.billingMode === "recurring" && asset.status !== "archived_sold" ? (
                    <button
                      type="button"
                      onClick={() => onRenew(asset)}
                      disabled={renewingId === asset.id}
                      aria-label="顺延续期"
                      className={`inline-flex size-6 cursor-pointer items-center justify-center rounded-md hover:bg-foreground/10 ${mutedTextClass}`}
                    >
                      {renewingId === asset.id ? (
                        <Spinner color="current" size="sm" />
                      ) : (
                        <RefreshCw className="size-3" />
                      )}
                    </button>
                  ) : null}
                  <button
                    type="button"
                    onClick={() => onEdit(asset)}
                    aria-label="编辑资产"
                    className={`inline-flex size-6 cursor-pointer items-center justify-center rounded-md hover:bg-foreground/10 ${mutedTextClass}`}
                  >
                    <Edit3 className="size-3" />
                  </button>
                </div>
              ) : null}
            </div>
          </>
        )}
      </div>
    </article>
  );
}
