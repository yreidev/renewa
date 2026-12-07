import {
  Button,
  ListBox,
  SearchField,
  Select,
  Skeleton,
  ToggleButton,
  ToggleButtonGroup,
  toast,
} from "@heroui/react";
import type { AssetKind, AssetStatus } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarDays, LayoutGrid, Plus, Sparkles, Table as TableIcon } from "lucide-react";
import { useState } from "react";
import { AssetEditorDrawer } from "@/components/assets/AssetEditorDrawer";
import { AssetsCardGridView } from "@/components/assets/AssetsCardGridView";
import { AssetsTableView } from "@/components/assets/AssetsTableView";
import { DisposeAssetModal } from "@/components/assets/DisposeAssetModal";
import { RenewalCalendarView } from "@/components/assets/RenewalCalendarView";
import { VpsTradeCardModal } from "@/components/assets/VpsTradeCardModal";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { MoneyText } from "@/components/common/PrivacyValue";
import { useAuth } from "@/contexts/auth-context";
import { useCmdK } from "@/contexts/cmdk-context";
import { api } from "@/lib/api";
import { ASSET_KIND_LABELS, ASSET_STATUS_META } from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";
import type { AssetEnriched } from "@/lib/types";

type AssetsViewMode = "table" | "cards" | "calendar";

const ASSETS_VIEW_STORAGE_KEY = "renewa.assets.viewMode";

function loadSavedViewMode(): AssetsViewMode {
  if (typeof window === "undefined") return "cards";
  try {
    const saved = window.localStorage.getItem(ASSETS_VIEW_STORAGE_KEY);
    if (saved === "cards" || saved === "table" || saved === "calendar") {
      return saved;
    }
  } catch {
    // ignore storage access restrictions
  }
  return "cards";
}

const KIND_OPTIONS: Array<{ id: "all" | AssetKind; label: string }> = [
  { id: "all", label: "全部类型" },
  { id: "subscription", label: ASSET_KIND_LABELS.subscription },
  { id: "vps", label: ASSET_KIND_LABELS.vps },
  { id: "domain", label: ASSET_KIND_LABELS.domain },
  { id: "ssl", label: ASSET_KIND_LABELS.ssl },
  { id: "other", label: ASSET_KIND_LABELS.other },
];

const STATUS_OPTIONS: Array<{ id: "all" | AssetStatus; label: string }> = [
  { id: "all", label: "全部状态" },
  { id: "active", label: ASSET_STATUS_META.active.label },
  { id: "trialing", label: ASSET_STATUS_META.trialing.label },
  { id: "pending_cancel", label: ASSET_STATUS_META.pending_cancel.label },
  { id: "paused", label: ASSET_STATUS_META.paused.label },
  { id: "archived_sold", label: ASSET_STATUS_META.archived_sold.label },
  { id: "expired", label: ASSET_STATUS_META.expired.label },
];

export function AssetsPage() {
  const { user } = useAuth();
  const { openAgent } = useCmdK();
  const queryClient = useQueryClient();

  const [viewMode, setViewMode] = useState<AssetsViewMode>(loadSavedViewMode);

  const handleViewModeChange = (next: AssetsViewMode) => {
    setViewMode(next);
    try {
      window.localStorage.setItem(ASSETS_VIEW_STORAGE_KEY, next);
    } catch {
      // ignore storage access restrictions
    }
  };
  const [kindFilter, setKindFilter] = useState<string>("all");
  const [statusFilter, setStatusFilter] = useState<string>("all");
  const [search, setSearch] = useState("");

  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editingAsset, setEditingAsset] = useState<AssetEnriched | null>(null);
  const [disposingAsset, setDisposingAsset] = useState<AssetEnriched | null>(null);
  const [tradeCardAsset, setTradeCardAsset] = useState<AssetEnriched | null>(null);
  const [deletingAsset, setDeletingAsset] = useState<AssetEnriched | null>(null);

  const assetsQuery = useQuery({
    queryKey: queryKeys.assets({
      kind: kindFilter !== "all" ? kindFilter : undefined,
      status: statusFilter !== "all" ? statusFilter : undefined,
      search: search.trim() || undefined,
    }),
    queryFn: () =>
      api.listAssets({
        kind: kindFilter !== "all" ? kindFilter : undefined,
        status: statusFilter !== "all" ? statusFilter : undefined,
        search: search.trim() || undefined,
      }),
    staleTime: 15_000,
  });

  const renewMutation = useMutation({
    mutationFn: (asset: AssetEnriched) => api.renewAsset(asset.id, { cycles: 1 }),
    onSuccess: (_, asset) => {
      toast.success(`「${asset.name}」已顺延一周期`);
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["calendar"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "续期失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.deleteAsset(id),
    onSuccess: () => {
      toast.info("资产已删除");
      setDeletingAsset(null);
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["calendar"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "删除失败"),
  });

  const items = assetsQuery.data?.items ?? [];
  const primaryCurrency = assetsQuery.data?.primaryCurrency ?? user?.primaryCurrency ?? "CNY";
  const filteredMonthlyTotal = items.reduce((sum, a) => sum + a.monthlyEquivalentMinor, 0);

  const openCreate = () => {
    setEditingAsset(null);
    setDrawerOpen(true);
  };

  const openEdit = (asset: AssetEnriched) => {
    setEditingAsset(asset);
    setDrawerOpen(true);
  };

  return (
    <div className="flex flex-col gap-5">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">多态资产账本</h1>
          <p className="mt-0.5 text-xs text-muted">
            当前筛选 {items.length} 项 · 月均合计{" "}
            <MoneyText
              amountMinor={filteredMonthlyTotal}
              currency={primaryCurrency}
              className="font-semibold text-foreground"
            />
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onPress={() => openAgent()}>
            <Sparkles className="size-3.5" />
            AI 解析录入
          </Button>
          <Button size="sm" variant="primary" onPress={openCreate}>
            <Plus className="size-3.5" />
            新增资产
          </Button>
        </div>
      </div>

      {/* Filter & 3-View Switcher Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-border bg-surface p-3 shadow-surface">
        <div className="flex flex-1 flex-wrap items-center gap-2.5">
          <SearchField
            aria-label="搜索资产"
            variant="secondary"
            className="w-full sm:w-64"
            value={search}
            onChange={setSearch}
          >
            <SearchField.Group>
              <SearchField.SearchIcon />
              <SearchField.Input placeholder="按名称、商家、IP、域名搜索..." />
              <SearchField.ClearButton />
            </SearchField.Group>
          </SearchField>

          <Select
            aria-label="按类型筛选"
            variant="secondary"
            className="w-36"
            value={kindFilter}
            onChange={(v) => setKindFilter(String(v ?? "all"))}
          >
            <Select.Trigger>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {KIND_OPTIONS.map((o) => (
                  <ListBox.Item key={o.id} id={o.id} textValue={o.label}>
                    {o.label}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </Select.Popover>
          </Select>

          <Select
            aria-label="按状态筛选"
            variant="secondary"
            className="w-36"
            value={statusFilter}
            onChange={(v) => setStatusFilter(String(v ?? "all"))}
          >
            <Select.Trigger>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {STATUS_OPTIONS.map((o) => (
                  <ListBox.Item key={o.id} id={o.id} textValue={o.label}>
                    {o.label}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </Select.Popover>
          </Select>
        </div>

        <ToggleButtonGroup
          selectionMode="single"
          disallowEmptySelection
          size="sm"
          selectedKeys={new Set([viewMode])}
          onSelectionChange={(keys) => {
            const next = Array.from(keys)[0];
            if (next) handleViewModeChange(String(next) as AssetsViewMode);
          }}
        >
          <ToggleButton id="cards">
            <LayoutGrid className="size-3.5" />
            卡片
          </ToggleButton>
          <ToggleButton id="table">
            <ToggleButtonGroup.Separator />
            <TableIcon className="size-3.5" />
            表格
          </ToggleButton>
          <ToggleButton id="calendar">
            <ToggleButtonGroup.Separator />
            <CalendarDays className="size-3.5" />
            日历
          </ToggleButton>
        </ToggleButtonGroup>
      </div>

      {/* Main Content by View Mode */}
      {viewMode === "calendar" ? (
        <RenewalCalendarView />
      ) : assetsQuery.isLoading ? (
        <div className="grid gap-3">
          <Skeleton className="h-14 rounded-2xl" />
          <Skeleton className="h-64 rounded-2xl" />
        </div>
      ) : viewMode === "table" ? (
        <AssetsTableView
          items={items}
          primaryCurrency={primaryCurrency}
          onEdit={openEdit}
          onRenew={(asset) => renewMutation.mutate(asset)}
          onDispose={(asset) => setDisposingAsset(asset)}
          onDelete={(asset) => setDeletingAsset(asset)}
          onCreateTradeCard={(asset) => setTradeCardAsset(asset)}
          renewingId={renewMutation.isPending ? renewMutation.variables?.id : null}
        />
      ) : (
        <AssetsCardGridView
          items={items}
          primaryCurrency={primaryCurrency}
          onEdit={openEdit}
          onRenew={(asset) => renewMutation.mutate(asset)}
          onCreateTradeCard={(asset) => setTradeCardAsset(asset)}
          renewingId={renewMutation.isPending ? renewMutation.variables?.id : null}
        />
      )}

      {/* Polymorphic Editor Drawer */}
      <AssetEditorDrawer
        isOpen={drawerOpen}
        onOpenChange={setDrawerOpen}
        editingAsset={editingAsset}
        defaultCurrency={primaryCurrency}
      />

      {/* Second-hand Disposal Modal */}
      <DisposeAssetModal
        asset={disposingAsset}
        primaryCurrency={primaryCurrency}
        onClose={() => setDisposingAsset(null)}
      />

      {/* VPS Resale Card Generator Modal */}
      <VpsTradeCardModal
        asset={tradeCardAsset}
        primaryCurrency={primaryCurrency}
        onClose={() => setTradeCardAsset(null)}
      />

      {/* Delete Confirmation */}
      <ConfirmDialog
        isOpen={Boolean(deletingAsset)}
        onOpenChange={(open) => !open && setDeletingAsset(null)}
        title="确认删除该资产？"
        description={`删除「${deletingAsset?.name ?? ""}」后，关联的 VPS/域名扩展档案及合租分摊记录将被一并清除且不可恢复。`}
        confirmLabel="确认删除"
        status="danger"
        isPending={deleteMutation.isPending}
        onConfirm={() => {
          if (deletingAsset) deleteMutation.mutate(deletingAsset.id);
        }}
      />
    </div>
  );
}
