import { Spinner, toast } from "@heroui/react";
import type { AgentProposal, AgentProposalPayload } from "@renewa/shared";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { Plus, Sparkles } from "lucide-react";
import { useEffect, useState } from "react";
import { MoneyText } from "@/components/common/PrivacyValue";
import { useCmdK } from "@/contexts/cmdk-context";
import { api } from "@/lib/api";
import {
  ASSET_KIND_LABELS,
  formatCycle,
  formatMoneySafe,
  PROPOSAL_ACTION_META,
  PROPOSAL_SOURCE_LABELS,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";
import type { DashboardBreakdownItem } from "@/lib/types";

interface TapeProposalTicketProps {
  proposals: AgentProposal[];
  pendingCount: number;
  breakdownItems: DashboardBreakdownItem[];
  primaryCurrency: string;
  onOpenCreateAsset: () => void;
}

export function TapeProposalTicket({
  proposals,
  pendingCount,
  breakdownItems,
  primaryCurrency,
  onOpenCreateAsset,
}: TapeProposalTicketProps) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { openAgent } = useCmdK();

  const activeProposal = proposals[0] ?? null;

  const createAsset =
    activeProposal?.proposedPayload.actionType === "create_asset"
      ? activeProposal.proposedPayload.asset
      : null;
  const updatePatch =
    activeProposal?.proposedPayload.actionType === "update_asset"
      ? activeProposal.proposedPayload.patch
      : null;
  const iconCandidates =
    activeProposal?.proposedPayload.actionType === "create_asset" ||
    activeProposal?.proposedPayload.actionType === "update_asset"
      ? (activeProposal.proposedPayload.iconCandidates ?? [])
      : [];

  const defaultIconUrl =
    createAsset?.iconUrl ?? updatePatch?.iconUrl ?? iconCandidates[0]?.iconUrl ?? null;
  const defaultBrandColor =
    createAsset?.brandColor ?? updatePatch?.brandColor ?? iconCandidates[0]?.brandColor ?? null;

  const [selectedIconUrl, setSelectedIconUrl] = useState<string | null>(defaultIconUrl);
  const [selectedBrandColor, setSelectedBrandColor] = useState<string | null>(defaultBrandColor);

  useEffect(() => {
    setSelectedIconUrl(defaultIconUrl);
    setSelectedBrandColor(defaultBrandColor);
  }, [activeProposal?.id, defaultIconUrl, defaultBrandColor]);

  const invalidateAll = () => {
    void queryClient.invalidateQueries({ queryKey: ["inbox"] });
    void queryClient.invalidateQueries({ queryKey: ["assets"] });
    void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
    void queryClient.invalidateQueries({ queryKey: ["calendar"] });
  };

  const approveMutation = useMutation({
    mutationFn: async (proposal: AgentProposal) => {
      let overridePayload: AgentProposalPayload | undefined;
      if (proposal.proposedPayload.actionType === "create_asset") {
        overridePayload = {
          ...proposal.proposedPayload,
          actionType: "create_asset",
          asset: {
            ...proposal.proposedPayload.asset,
            iconUrl: selectedIconUrl,
            brandColor: selectedBrandColor ?? proposal.proposedPayload.asset.brandColor ?? null,
          },
        };
      } else if (proposal.proposedPayload.actionType === "update_asset") {
        overridePayload = {
          ...proposal.proposedPayload,
          patch: {
            ...proposal.proposedPayload.patch,
            iconUrl: selectedIconUrl,
            ...(selectedBrandColor ? { brandColor: selectedBrandColor } : {}),
          },
        };
      }
      return api.approveProposal(proposal.id, overridePayload);
    },
    onSuccess: () => {
      toast.success("已盖章确认并持久化图标写入账本");
      invalidateAll();
    },
    onError: (err) => {
      toast.danger(err instanceof Error ? err.message : "盖章入库失败");
    },
  });

  const rejectMutation = useMutation({
    mutationFn: (id: string) => api.rejectProposal(id),
    onSuccess: () => {
      toast.info("已作废该待审提案");
      invalidateAll();
    },
    onError: (err) => {
      toast.danger(err instanceof Error ? err.message : "忽略提案失败");
    },
  });

  if (activeProposal) {
    const actionMeta = PROPOSAL_ACTION_META[activeProposal.actionType];
    const sourceLabel = PROPOSAL_SOURCE_LABELS[activeProposal.source] ?? activeProposal.source;
    const confidencePct = Math.round((activeProposal.confidence ?? 0.85) * 100);

    const headline = createAsset
      ? createAsset.name
      : activeProposal.reasoningSummary || actionMeta.label;

    const specParts: string[] = [];
    if (createAsset) {
      specParts.push(
        `${formatMoneySafe(createAsset.amountMinor, createAsset.currency)}/${formatCycle(
          createAsset.billingMode,
          createAsset.cycleUnit,
          createAsset.cycleCount,
        ).replace(/^每/, "")}`,
      );
      specParts.push(ASSET_KIND_LABELS[createAsset.kind]);
      if (createAsset.vpsProfile) {
        const vp = createAsset.vpsProfile;
        const hw = [
          vp.cpuCores ? `${vp.cpuCores}C` : null,
          vp.memoryMb ? `${Math.round(vp.memoryMb / 1024)}G` : null,
          vp.diskGb ? `${vp.diskGb}G` : null,
        ]
          .filter(Boolean)
          .join(" ");
        if (hw) specParts.push(hw);
        if (vp.ipAddress) specParts.push(vp.ipAddress);
      } else if (createAsset.nextRenewalAt) {
        specParts.push(`下次扣费 ${createAsset.nextRenewalAt}`);
      }
    } else {
      specParts.push(actionMeta.label);
      specParts.push(`置信度 ${confidencePct}%`);
    }

    return (
      <aside className="relative grid overflow-hidden rounded-2xl bg-surface-secondary sm:grid-cols-[minmax(0,1fr)_168px]">
        <div className="flex min-w-0 flex-col justify-between gap-3 p-4.5 sm:p-5">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-xs text-accent">
              <span>
                TAPE_IN #01 // {sourceLabel}待盖章副券
              </span>
              <span className="text-muted">
                {pendingCount > 1 ? `队列共 ${pendingCount} 条` : `CONF ${confidencePct}%`}
              </span>
            </div>
            <div className="mt-1 line-clamp-2 text-base font-medium leading-snug text-foreground sm:text-[17px]">
              {headline}
            </div>
            <div className="mt-1 truncate font-mono text-xs text-muted">
              {specParts.join(" · ")}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-1.5 font-mono text-xs text-muted">
            <span>图标键帽：</span>
            {iconCandidates.slice(0, 4).map((cand) => {
              const picked = selectedIconUrl === cand.iconUrl;
              return (
                <button
                  key={cand.id}
                  type="button"
                  title={`${cand.label}（入库时自动持久化至本地）`}
                  onClick={() => {
                    setSelectedIconUrl(cand.iconUrl);
                    if (cand.brandColor) setSelectedBrandColor(cand.brandColor);
                  }}
                  className={`inline-flex size-7 cursor-pointer items-center justify-center rounded-[6px] bg-surface p-1 transition-all ${
                    picked ? "ring-2 ring-foreground" : "opacity-80 hover:opacity-100"
                  }`}
                >
                  <img
                    src={cand.iconUrl}
                    alt={cand.label}
                    className="size-full object-contain"
                    loading="lazy"
                  />
                </button>
              );
            })}
            <button
              type="button"
              onClick={() => void navigate({ to: "/inbox" })}
              className="inline-flex h-7 cursor-pointer items-center rounded-[6px] bg-surface px-2 font-mono text-[11px] text-foreground transition-colors hover:bg-default"
            >
              {iconCandidates.length > 0 ? "+搜图/官网" : "选图标/审Diff"}
            </button>
          </div>
        </div>

        <div className="pass-stub-divider flex flex-row items-center justify-between gap-3 p-4 sm:flex-col sm:justify-center">
          <button
            type="button"
            disabled={approveMutation.isPending || rejectMutation.isPending}
            onClick={() => approveMutation.mutate(activeProposal)}
            className="inline-flex cursor-pointer items-center justify-center gap-1.5 rounded-[7px] bg-foreground px-4 py-2 font-mono text-xs font-semibold whitespace-nowrap text-background transition-opacity hover:opacity-90 disabled:opacity-50 sm:w-full"
          >
            {approveMutation.isPending ? <Spinner color="current" size="sm" /> : null}
            盖章装入 →
          </button>

          <div className="flex items-center gap-2 text-xs whitespace-nowrap text-muted">
            <Link to="/inbox" className="hover:text-foreground hover:underline">
              改字段{pendingCount > 1 ? `(${pendingCount})` : ""}
            </Link>
            <span>/</span>
            <button
              type="button"
              disabled={approveMutation.isPending || rejectMutation.isPending}
              onClick={() => rejectMutation.mutate(activeProposal.id)}
              className="cursor-pointer hover:text-danger"
            >
              作废
            </button>
          </div>
        </div>
      </aside>
    );
  }

  // Empty Inbox State: Balanced Tape Deck Ready Slot + Spend Distribution Proportion Bar
  const totalMonthly = breakdownItems.reduce((sum, item) => sum + item.monthlyMinor, 0);
  const topSegments = breakdownItems.slice(0, 3);
  const segColors = ["bg-success", "bg-[var(--signal-orange)]", "bg-foreground/65"];

  return (
    <aside className="relative grid overflow-hidden rounded-2xl bg-surface-secondary sm:grid-cols-[1fr_168px]">
      <div className="flex flex-col justify-between gap-3 p-4.5 sm:p-5">
        <div>
          <div className="flex items-center justify-between font-mono text-xs text-muted">
            <span>TAPE_DECK // 待审收件舱已清空</span>
            <span>HUMAN-IN-THE-LOOP</span>
          </div>
          <div className="mt-1 text-base font-medium text-foreground">
            拖入账单截图或按 ⌘K 唤起多模态解析
          </div>
          <p className="mt-0.5 text-xs text-muted">
            所有 AI / Telegram / 邮件提取均先生成带本地图标键帽的待盖章副券，零静默改库。
          </p>
        </div>

        {topSegments.length > 0 && totalMonthly > 0 ? (
          <div>
            <div className="flex h-2 w-full overflow-hidden rounded-full bg-background/80 p-0.5">
              {topSegments.map((seg, idx) => {
                const pct = Math.max(6, Math.round((seg.monthlyMinor / totalMonthly) * 100));
                return (
                  <div
                    key={seg.key}
                    style={{ width: `${pct}%` }}
                    className={`h-full first:rounded-l-full last:rounded-r-full ${segColors[idx % segColors.length]}`}
                  />
                );
              })}
            </div>
            <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 font-mono text-[11px] text-muted">
              {topSegments.map((seg) => {
                const pct = Math.round((seg.monthlyMinor / totalMonthly) * 100);
                return (
                  <span key={seg.key}>
                    {seg.label} {pct}% (
                    <MoneyText amountMinor={seg.monthlyMinor} currency={primaryCurrency} />)
                  </span>
                );
              })}
            </div>
          </div>
        ) : null}
      </div>

      <div className="pass-stub-divider flex flex-row items-center justify-between gap-2 p-4 sm:flex-col sm:justify-center">
        <button
          type="button"
          onClick={() => openAgent()}
          className="braun-keycap inline-flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-[7px] px-3 py-2 font-mono text-xs font-semibold whitespace-nowrap"
        >
          <Sparkles className="size-3.5" />
          ⌘K 投递票据
        </button>
        <button
          type="button"
          onClick={onOpenCreateAsset}
          className="inline-flex w-full cursor-pointer items-center justify-center gap-1 rounded-[7px] bg-surface px-3 py-1.5 text-xs font-medium whitespace-nowrap text-foreground transition-colors hover:bg-default"
        >
          <Plus className="size-3.5" />
          手动建卡
        </button>
      </div>
    </aside>
  );
}
