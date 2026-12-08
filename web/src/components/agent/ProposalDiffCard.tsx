import {
  Button,
  Card,
  Chip,
  Input,
  Label,
  Spinner,
  TextField,
  toast,
} from "@heroui/react";
import {
  majorToMinor,
  minorToMajorString,
  type AgentProposal,
  type AgentProposalPayload,
} from "@renewa/shared";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  Check,
  ChevronDown,
  ChevronUp,
  Edit3,
  Sparkles,
  X,
} from "lucide-react";
import { useMemo, useState } from "react";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { IconPickerStrip } from "@/components/common/IconPickerStrip";
import { api } from "@/lib/api";
import {
  ASSET_KIND_LABELS,
  formatCycle,
  formatDateTimeShort,
  formatMoneySafe,
  PROPOSAL_ACTION_META,
  PROPOSAL_SOURCE_LABELS,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

interface DiffRow {
  field: string;
  label: string;
  before: string;
  after: string;
}

function stringifyVal(val: unknown): string {
  if (val === null || val === undefined || val === "") return "—";
  if (typeof val === "boolean") return val ? "是" : "否";
  if (Array.isArray(val)) return val.join(", ") || "—";
  if (typeof val === "object") return JSON.stringify(val);
  return String(val);
}

function buildDiffRows(proposal: AgentProposal): DiffRow[] {
  const payload = proposal.proposedPayload;
  if (payload.actionType === "create_asset") {
    const a = payload.asset;
    const rows: DiffRow[] = [
      { field: "name", label: "资产名称", before: "—", after: a.name },
      { field: "kind", label: "类型", before: "—", after: ASSET_KIND_LABELS[a.kind] },
      {
        field: "amount",
        label: "计费金额",
        before: "—",
        after: `${formatMoneySafe(a.amountMinor, a.currency, { showCode: true })} / ${formatCycle(a.billingMode, a.cycleUnit, a.cycleCount)}`,
      },
    ];
    if (a.providerName) {
      rows.push({ field: "providerName", label: "商家", before: "—", after: a.providerName });
    }
    if (a.nextRenewalAt) {
      rows.push({ field: "nextRenewalAt", label: "下次续费日", before: "—", after: a.nextRenewalAt });
    }
    if (a.cancelByAt) {
      rows.push({ field: "cancelByAt", label: "最晚退订日", before: "—", after: a.cancelByAt });
    }
    if (a.vpsProfile) {
      const vp = a.vpsProfile;
      const spec = [
        vp.cpuCores ? `${vp.cpuCores}C` : null,
        vp.memoryMb ? `${vp.memoryMb}MB` : null,
        vp.diskGb ? `${vp.diskGb}GB` : null,
        vp.datacenter ?? vp.regionCode ?? null,
        vp.ipAddress ? `IP ${vp.ipAddress}` : null,
      ]
        .filter(Boolean)
        .join(" · ");
      if (spec) {
        rows.push({ field: "vpsProfile", label: "VPS 档案", before: "—", after: spec });
      }
    }
    if (a.domainProfile?.domainName) {
      rows.push({
        field: "domainProfile",
        label: "域名/SSL",
        before: "—",
        after: `${a.domainProfile.domainName}${a.domainProfile.registrar ? ` (${a.domainProfile.registrar})` : ""}`,
      });
    }
    return rows;
  }

  if ("diffFields" in payload && payload.diffFields && payload.diffFields.length > 0) {
    return payload.diffFields.map((d) => ({
      field: d.field,
      label: d.label,
      before: stringifyVal(d.before),
      after: stringifyVal(d.after),
    }));
  }

  const before = proposal.beforeSnapshot ?? {};
  if (payload.actionType === "renew_asset") {
    return [
      {
        field: "nextRenewalAt",
        label: "下次续费日",
        before: stringifyVal(before.nextRenewalAt),
        after: payload.renewal.nextRenewalAt ?? `顺延 ${payload.renewal.cycles} 个周期`,
      },
      ...(payload.renewal.amountMinor !== undefined
        ? [
            {
              field: "amountMinor",
              label: "续费金额",
              before: stringifyVal(before.amountMinor),
              after: formatMoneySafe(
                payload.renewal.amountMinor,
                payload.renewal.currency ?? String(before.currency ?? "USD"),
                { showCode: true },
              ),
            },
          ]
        : []),
    ];
  }

  if (payload.actionType === "archive_asset") {
    return [
      {
        field: "status",
        label: "资产状态",
        before: stringifyVal(before.status),
        after: payload.archiveStatus,
      },
      ...(payload.disposal
        ? [
            {
              field: "disposal",
              label: "出机回血",
              before: "—",
              after: `${formatMoneySafe(payload.disposal.disposedAmountMinor, payload.disposal.disposedCurrency, { showCode: true })} (${payload.disposal.disposedAt})`,
            },
          ]
        : []),
    ];
  }

  if (payload.actionType === "update_asset") {
    return Object.entries(payload.patch)
      .filter(([, v]) => v !== undefined)
      .map(([k, v]) => ({
        field: k,
        label: k,
        before: stringifyVal(before[k]),
        after: stringifyVal(v),
      }));
  }

  return [
    {
      field: "assetIds",
      label: "目标资产数",
      before: "—",
      after: `${payload.assetIds.length} 项`,
    },
  ];
}

interface ProposalDiffCardProps {
  proposal: AgentProposal;
  compact?: boolean;
  onResolved?: (proposal: AgentProposal) => void;
}

export function ProposalDiffCard({
  proposal,
  compact = false,
  onResolved,
}: ProposalDiffCardProps) {
  const queryClient = useQueryClient();
  const [showRaw, setShowRaw] = useState(false);
  const [editing, setEditing] = useState(false);

  // Quick inline edit state for create_asset / renew_asset
  const createAssetData =
    proposal.proposedPayload.actionType === "create_asset"
      ? proposal.proposedPayload.asset
      : null;
  const updateAssetData =
    proposal.proposedPayload.actionType === "update_asset"
      ? proposal.proposedPayload.patch
      : null;
  const initialIconCandidates =
    proposal.proposedPayload.actionType === "create_asset" ||
    proposal.proposedPayload.actionType === "update_asset"
      ? proposal.proposedPayload.iconCandidates
      : undefined;

  const [editName, setEditName] = useState(createAssetData?.name ?? "");
  const [editAmountMajor, setEditAmountMajor] = useState(
    createAssetData ? minorToMajorString(createAssetData.amountMinor, createAssetData.currency) : "",
  );
  const [editNextRenewal, setEditNextRenewal] = useState(
    createAssetData?.nextRenewalAt ??
      (proposal.proposedPayload.actionType === "renew_asset"
        ? (proposal.proposedPayload.renewal.nextRenewalAt ?? "")
        : ""),
  );
  const initialIconUrl =
    createAssetData?.iconUrl ??
    updateAssetData?.iconUrl ??
    initialIconCandidates?.[0]?.iconUrl ??
    null;
  const initialBrandColor =
    createAssetData?.brandColor ??
    updateAssetData?.brandColor ??
    initialIconCandidates?.[0]?.brandColor ??
    null;
  const [selectedIconUrl, setSelectedIconUrl] = useState<string | null>(initialIconUrl);
  const [selectedBrandColor, setSelectedBrandColor] = useState<string | null>(initialBrandColor);
  const iconSelectionChanged =
    selectedIconUrl !== (createAssetData?.iconUrl ?? updateAssetData?.iconUrl ?? null) ||
    selectedBrandColor !== (createAssetData?.brandColor ?? updateAssetData?.brandColor ?? null);

  const diffRows = useMemo(() => buildDiffRows(proposal), [proposal]);
  const actionMeta = PROPOSAL_ACTION_META[proposal.actionType];
  const confidencePct = Math.round((proposal.confidence ?? 0.8) * 100);
  const isPendingStatus = proposal.status === "pending";

  const invalidateAfterResolve = () => {
    void queryClient.invalidateQueries({ queryKey: ["inbox"] });
    void queryClient.invalidateQueries({ queryKey: ["assets"] });
    void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
    void queryClient.invalidateQueries({ queryKey: ["calendar"] });
  };

  const approveMutation = useMutation({
    mutationFn: async () => {
      let overridePayload: AgentProposalPayload | undefined;
      if (
        proposal.proposedPayload.actionType === "create_asset" &&
        (editing || iconSelectionChanged)
      ) {
        const asset = proposal.proposedPayload.asset;
        const parsedMinor =
          editing && editAmountMajor.trim()
            ? majorToMinor(editAmountMajor.trim(), asset.currency)
            : asset.amountMinor;
        overridePayload = {
          ...proposal.proposedPayload,
          actionType: "create_asset",
          asset: {
            ...asset,
            name: editing ? editName.trim() || asset.name : asset.name,
            amountMinor: parsedMinor,
            nextRenewalAt: editing ? editNextRenewal.trim() || asset.nextRenewalAt : asset.nextRenewalAt,
            iconUrl: selectedIconUrl,
            brandColor: selectedBrandColor ?? asset.brandColor ?? null,
          },
        };
      } else if (
        proposal.proposedPayload.actionType === "update_asset" &&
        iconSelectionChanged
      ) {
        overridePayload = {
          ...proposal.proposedPayload,
          patch: {
            ...proposal.proposedPayload.patch,
            iconUrl: selectedIconUrl,
            ...(selectedBrandColor ? { brandColor: selectedBrandColor } : {}),
          },
        };
      } else if (editing && proposal.proposedPayload.actionType === "renew_asset") {
        overridePayload = {
          ...proposal.proposedPayload,
          renewal: {
            ...proposal.proposedPayload.renewal,
            nextRenewalAt: editNextRenewal.trim() || proposal.proposedPayload.renewal.nextRenewalAt,
          },
        };
      }
      return api.approveProposal(proposal.id, overridePayload);
    },
    onSuccess: (res) => {
      toast.success("提案已确认并安全写入账本");
      invalidateAfterResolve();
      setEditing(false);
      onResolved?.(res.proposal);
    },
    onError: (err) => {
      toast.danger(err instanceof Error ? err.message : "确认入库失败");
    },
  });

  const rejectMutation = useMutation({
    mutationFn: () => api.rejectProposal(proposal.id),
    onSuccess: (res) => {
      toast.info("已忽略该提案");
      invalidateAfterResolve();
      onResolved?.(res.proposal);
    },
    onError: (err) => {
      toast.danger(err instanceof Error ? err.message : "忽略提案失败");
    },
  });

  const statusChip =
    proposal.status === "approved"
      ? { label: "已确认入库", color: "success" as const }
      : proposal.status === "rejected"
        ? { label: "已忽略", color: "default" as const }
        : proposal.status === "expired"
          ? { label: "已过期", color: "warning" as const }
          : { label: "待人工确认", color: "accent" as const };

  return (
    <Card
      variant={compact ? "secondary" : "default"}
      className="border border-border bg-surface-secondary/75 transition-colors"
    >
      <Card.Header className="flex flex-col gap-2 pb-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <Chip color={actionMeta.color} variant="soft" size="sm">
              <Sparkles className="size-3" />
              <Chip.Label>{actionMeta.label}</Chip.Label>
            </Chip>
            <Chip color="default" variant="secondary" size="sm">
              {PROPOSAL_SOURCE_LABELS[proposal.source] ?? proposal.source}
            </Chip>
            <Chip
              color={confidencePct >= 80 ? "success" : confidencePct >= 55 ? "warning" : "danger"}
              variant="soft"
              size="sm"
            >
              置信度 {confidencePct}%
            </Chip>
          </div>
          <div className="flex items-center gap-2">
            <Chip color={statusChip.color} variant="soft" size="sm">
              {statusChip.label}
            </Chip>
            <span className="text-[11px] text-muted tabular-nums">
              {formatDateTimeShort(proposal.createdAt)}
            </span>
          </div>
        </div>
        <div className="flex items-start gap-2.5">
          {createAssetData ? (
            <BrandAvatar
              name={editName || createAssetData.name}
              kind={createAssetData.kind}
              providerName={createAssetData.providerName}
              renewalUrl={createAssetData.renewalUrl}
              brandColor={selectedBrandColor ?? createAssetData.brandColor}
              iconUrl={selectedIconUrl}
              size="sm"
            />
          ) : null}
          <p className="text-sm font-medium text-foreground">{proposal.reasoningSummary}</p>
        </div>
      </Card.Header>

      <Card.Content className="flex flex-col gap-3 pt-1">
        {proposal.proposedPayload.actionType === "create_asset" ||
        (proposal.proposedPayload.actionType === "update_asset" &&
          (initialIconCandidates?.length || selectedIconUrl)) ? (
          <IconPickerStrip
            compact
            readOnly={!isPendingStatus}
            selectedIconUrl={selectedIconUrl}
            initialCandidates={initialIconCandidates}
            defaultQuery={
              createAssetData?.providerName || createAssetData?.name || updateAssetData?.name || ""
            }
            defaultWebsiteUrl={createAssetData?.renewalUrl ?? updateAssetData?.renewalUrl ?? null}
            onSelect={(picked) => {
              setSelectedIconUrl(picked.iconUrl);
              if (picked.brandColor) {
                setSelectedBrandColor(picked.brandColor);
              }
            }}
          />
        ) : null}
        <div className="overflow-hidden rounded-xl border border-border bg-background/60">
          <div className="grid grid-cols-[110px_1fr] border-b border-border bg-surface-secondary/60 px-3 py-1.5 text-[11px] font-medium text-muted sm:grid-cols-[130px_1fr_20px_1fr]">
            <span>字段</span>
            <span className="hidden sm:block">变更前</span>
            <span className="hidden sm:block" />
            <span>拟写入值</span>
          </div>
          <div className="divide-y divide-border/60">
            {diffRows.map((row) => (
              <div
                key={row.field}
                className="grid grid-cols-[110px_1fr] items-center gap-2 px-3 py-2 text-xs sm:grid-cols-[130px_1fr_20px_1fr]"
              >
                <span className="font-medium text-muted">{row.label}</span>
                <span className="hidden truncate font-mono text-muted line-through decoration-muted/60 sm:block">
                  {row.before}
                </span>
                <ArrowRight className="hidden size-3.5 text-muted sm:block" />
                <span className="break-all font-medium text-success-soft-foreground">
                  {row.after}
                </span>
              </div>
            ))}
          </div>
        </div>

        {editing && isPendingStatus ? (
          <div className="grid gap-3 rounded-xl border border-accent/30 bg-accent-soft/20 p-3 sm:grid-cols-3">
            {createAssetData ? (
              <>
                <TextField fullWidth value={editName} onChange={setEditName}>
                  <Label>名称微调</Label>
                  <Input variant="secondary" />
                </TextField>
                <TextField fullWidth value={editAmountMajor} onChange={setEditAmountMajor}>
                  <Label>金额 ({createAssetData.currency})</Label>
                  <Input variant="secondary" />
                </TextField>
              </>
            ) : null}
            <TextField fullWidth value={editNextRenewal} onChange={setEditNextRenewal}>
              <Label>下次续费日 (YYYY-MM-DD)</Label>
              <Input variant="secondary" placeholder="2027-01-15" />
            </TextField>
          </div>
        ) : null}

        {proposal.rawExcerpt ? (
          <div>
            <button
              type="button"
              onClick={() => setShowRaw((v) => !v)}
              className="inline-flex items-center gap-1 text-xs text-muted hover:text-foreground"
            >
              {showRaw ? <ChevronUp className="size-3.5" /> : <ChevronDown className="size-3.5" />}
              {showRaw ? "收起原始输入摘录" : "查看原始输入摘录"}
            </button>
            {showRaw ? (
              <pre className="mt-2 max-h-40 overflow-auto rounded-lg border border-border bg-background p-2.5 font-mono text-[11px] whitespace-pre-wrap text-muted">
                {proposal.rawExcerpt}
              </pre>
            ) : null}
          </div>
        ) : null}
      </Card.Content>

      {isPendingStatus ? (
        <Card.Footer className="flex flex-wrap items-center justify-between gap-2 border-t border-border/60 pt-3">
          <div className="flex items-center gap-2">
            {(proposal.proposedPayload.actionType === "create_asset" ||
              proposal.proposedPayload.actionType === "renew_asset") && (
              <Button
                size="sm"
                variant="ghost"
                onPress={() => setEditing((v) => !v)}
                isDisabled={approveMutation.isPending || rejectMutation.isPending}
              >
                <Edit3 className="size-3.5" />
                {editing ? "收起微调" : "微调字段"}
              </Button>
            )}
          </div>
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              isPending={rejectMutation.isPending}
              isDisabled={approveMutation.isPending}
              onPress={() => rejectMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <X className="size-3.5" />}
                  忽略
                </>
              )}
            </Button>
            <Button
              size="sm"
              variant="primary"
              isPending={approveMutation.isPending}
              isDisabled={rejectMutation.isPending}
              onPress={() => approveMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                   {isPending ? (
                     <Spinner color="current" size="sm" />
                   ) : (
                     <Check className="size-3.5" />
                   )}
                   盖章入库
                 </>
              )}
            </Button>
          </div>
        </Card.Footer>
      ) : null}
    </Card>
  );
}
