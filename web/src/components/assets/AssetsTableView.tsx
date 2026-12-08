import {
  Button,
  Chip,
  Dropdown,
  EmptyState,
  Label,
  Pagination,
  Separator,
  Table,
  Tooltip,
  type SortDescriptor,
} from "@heroui/react";
import {
  createColumnHelper,
  createPaginatedRowModel,
  createSortedRowModel,
  flexRender,
  rowPaginationFeature,
  rowSortingFeature,
  sortFn_alphanumeric,
  sortFn_basic,
  tableFeatures,
  useTable,
  type SortingState,
} from "@tanstack/react-table";
import { Link } from "@tanstack/react-router";
import {
  Archive,
  CreditCard,
  Edit3,
  ExternalLink,
  MoreHorizontal,
  RefreshCw,
  Server,
  Trash2,
} from "lucide-react";
import { useMemo, useState } from "react";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { CopyButton } from "@/components/common/CopyButton";
import { IpText, MoneyText } from "@/components/common/PrivacyValue";
import { usePrivacy } from "@/contexts/privacy-context";
import {
  ASSET_KIND_LABELS,
  ASSET_STATUS_META,
  formatCycle,
  formatDaysRemaining,
  getDaysUntil,
} from "@/lib/format";
import type { AssetEnriched } from "@/lib/types";

const features = tableFeatures({
  paginatedRowModel: createPaginatedRowModel(),
  rowPaginationFeature,
  rowSortingFeature,
  sortFns: {
    alphanumeric: sortFn_alphanumeric,
    basic: sortFn_basic,
  },
  sortedRowModel: createSortedRowModel(),
});

const columnHelper = createColumnHelper<typeof features, AssetEnriched>();

function toSortDescriptor(sorting: SortingState): SortDescriptor | undefined {
  const first = sorting[0];
  if (!first) return undefined;
  return {
    column: first.id,
    direction: first.desc ? "descending" : "ascending",
  };
}

function toSortingState(descriptor: SortDescriptor): SortingState {
  return [{ id: String(descriptor.column), desc: descriptor.direction === "descending" }];
}

interface AssetsTableViewProps {
  items: AssetEnriched[];
  primaryCurrency: string;
  onEdit: (asset: AssetEnriched) => void;
  onRenew: (asset: AssetEnriched) => void;
  onDispose: (asset: AssetEnriched) => void;
  onDelete: (asset: AssetEnriched) => void;
  onCreateTradeCard: (asset: AssetEnriched) => void;
  renewingId?: string | null;
}

const PAGE_SIZE = 15;

export function AssetsTableView({
  items,
  primaryCurrency,
  onEdit,
  onRenew,
  onDispose,
  onDelete,
  onCreateTradeCard,
  renewingId,
}: AssetsTableViewProps) {
  const { privacyMode } = usePrivacy();
  const [sorting, setSorting] = useState<SortingState>([{ id: "nextRenewalAt", desc: false }]);

  const columns = useMemo(
    () =>
      columnHelper.columns([
        columnHelper.accessor("name", {
          id: "name",
          header: "资产名称",
          cell: (info) => {
            const asset = info.row.original;
            return (
              <div className="flex min-w-[200px] items-center gap-3">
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
                  <Link
                    to="/assets/$assetId"
                    params={{ assetId: asset.id }}
                    className="block truncate font-medium text-foreground hover:text-accent"
                  >
                    {asset.name}
                  </Link>
                  <div className="flex items-center gap-1.5 text-xs text-muted">
                    <span className="truncate">{asset.providerName || ASSET_KIND_LABELS[asset.kind]}</span>
                    {asset.vpsProfile?.ipAddress ? (
                      <span className="inline-flex items-center gap-0.5 text-[11px]">
                        <span>·</span>
                        <IpText ip={asset.vpsProfile.ipAddress} />
                        {!privacyMode ? (
                          <CopyButton
                            value={asset.vpsProfile.ipAddress}
                            label="复制 IP"
                            successMessage="已复制服务器 IP"
                            className="size-5 min-w-5"
                          />
                        ) : null}
                      </span>
                    ) : null}
                    {asset.domainProfile?.domainName ? (
                      <span className="truncate font-mono text-[11px]">
                        · {asset.domainProfile.domainName}
                      </span>
                    ) : null}
                  </div>
                </div>
              </div>
            );
          },
        }),
        columnHelper.accessor("kind", {
          id: "kind",
          header: "类型 / 状态",
          cell: (info) => {
            const asset = info.row.original;
            const statusMeta = ASSET_STATUS_META[asset.status];
            return (
              <div className="flex flex-nowrap items-center gap-1.5 whitespace-nowrap">
                <Chip size="sm" variant="secondary" color="default" className="shrink-0 whitespace-nowrap">
                  {ASSET_KIND_LABELS[asset.kind]}
                </Chip>
                <Chip size="sm" variant="soft" color={statusMeta.color} className="shrink-0 whitespace-nowrap">
                  {statusMeta.label}
                </Chip>
              </div>
            );
          },
        }),
        columnHelper.accessor("convertedAmountMinor", {
          id: "amount",
          header: "周期费用",
          sortFn: "basic",
          cell: (info) => {
            const asset = info.row.original;
            return (
              <div className="flex flex-col whitespace-nowrap">
                <div className="flex items-center gap-1 text-sm font-semibold text-foreground">
                  <MoneyText amountMinor={asset.amountMinor} currency={asset.currency} />
                  <span className="text-[11px] font-normal text-muted">
                    /{formatCycle(asset.billingMode, asset.cycleUnit, asset.cycleCount).replace(/^每/, "")}
                  </span>
                </div>
                {asset.currency !== primaryCurrency ? (
                  <span className="text-[11px] text-muted">
                    折合 <MoneyText amountMinor={asset.convertedAmountMinor} currency={primaryCurrency} />
                  </span>
                ) : null}
              </div>
            );
          },
        }),
        columnHelper.accessor("monthlyEquivalentMinor", {
          id: "monthly",
          header: `月均 (${primaryCurrency})`,
          sortFn: "basic",
          cell: (info) => (
            <MoneyText
              amountMinor={info.getValue()}
              currency={primaryCurrency}
              className="whitespace-nowrap text-sm font-medium text-foreground"
            />
          ),
        }),
        columnHelper.accessor((row) => row.nextRenewalAt ?? "9999-12-31", {
          id: "nextRenewalAt",
          header: "下次续费 / 剩余",
          cell: (info) => {
            const asset = info.row.original;
            const days = getDaysUntil(asset.nextRenewalAt);
            const badge = formatDaysRemaining(days);
            const cancelDays = getDaysUntil(asset.cancelByAt);
            return (
              <div className="flex flex-col gap-1">
                <div className="flex flex-nowrap items-center gap-2">
                  <span className="whitespace-nowrap font-mono text-xs text-foreground">
                    {asset.nextRenewalAt ?? "—"}
                  </span>
                  <Chip size="sm" variant="soft" color={badge.color} className="shrink-0 whitespace-nowrap">
                    {badge.text}
                  </Chip>
                </div>
                {asset.cancelByAt && cancelDays !== null && cancelDays <= 14 ? (
                  <span className="whitespace-nowrap text-[11px] font-medium text-warning-soft-foreground">
                    退订截止 {asset.cancelByAt}
                  </span>
                ) : null}
              </div>
            );
          },
        }),
        columnHelper.accessor((row) => row.remainingValue?.remainingValuePrimaryMinor ?? -1, {
          id: "remainingValue",
          header: "剩余价值 / 线路",
          sortFn: "basic",
          cell: (info) => {
            const asset = info.row.original;
            if (asset.kind === "vps" && asset.remainingValue?.isCalculable) {
              return (
                <div className="flex flex-col gap-1">
                  <MoneyText
                    amountMinor={asset.remainingValue.remainingValuePrimaryMinor}
                    currency={asset.remainingValue.primaryCurrency}
                    className="text-xs font-semibold text-accent"
                  />
                  {asset.vpsProfile?.routeTags?.length ? (
                    <div className="flex flex-wrap gap-1">
                      {asset.vpsProfile.routeTags.slice(0, 2).map((tag) => (
                        <span
                          key={tag}
                          className="rounded bg-surface-secondary px-1.5 py-0.5 text-[10px] text-muted"
                        >
                          {tag}
                        </span>
                      ))}
                    </div>
                  ) : null}
                </div>
              );
            }
            if (asset.costShares.length > 0) {
              return (
                <Chip size="sm" variant="soft" color="accent" className="shrink-0 whitespace-nowrap">
                  合租 {asset.costShares.length} 席
                </Chip>
              );
            }
            return <span className="text-xs text-muted">—</span>;
          },
        }),
        columnHelper.display({
          id: "actions",
          header: "操作",
          cell: (info) => {
            const asset = info.row.original;
            const canRenew =
              asset.billingMode === "recurring" &&
              asset.status !== "archived_sold";

            return (
              <div className="flex items-center justify-end gap-1">
                {canRenew ? (
                  <Tooltip>
                    <Button
                      isIconOnly
                      size="sm"
                      variant="ghost"
                      aria-label="顺延续期一周期"
                      isPending={renewingId === asset.id}
                      onPress={() => onRenew(asset)}
                    >
                      <RefreshCw className="size-3.5" />
                    </Button>
                    <Tooltip.Content>
                      <p>快速顺延一周期</p>
                    </Tooltip.Content>
                  </Tooltip>
                ) : null}

                <Tooltip>
                  <Button
                    isIconOnly
                    size="sm"
                    variant="ghost"
                    aria-label="编辑资产"
                    onPress={() => onEdit(asset)}
                  >
                    <Edit3 className="size-3.5" />
                  </Button>
                  <Tooltip.Content>
                    <p>编辑资产</p>
                  </Tooltip.Content>
                </Tooltip>

                <Dropdown>
                  <Button isIconOnly size="sm" variant="ghost" aria-label="更多操作">
                    <MoreHorizontal className="size-4" />
                  </Button>
                  <Dropdown.Popover placement="bottom end">
                    <Dropdown.Menu
                      onAction={(key) => {
                        if (key === "edit") onEdit(asset);
                        if (key === "renew") onRenew(asset);
                        if (key === "card") onCreateTradeCard(asset);
                        if (key === "dispose") onDispose(asset);
                        if (key === "open" && asset.renewalUrl) {
                          window.open(asset.renewalUrl, "_blank", "noopener,noreferrer");
                        }
                        if (key === "delete") onDelete(asset);
                      }}
                    >
                      <Dropdown.Item id="edit" textValue="编辑档案">
                        <Edit3 className="size-4 text-muted" />
                        <Label>编辑档案</Label>
                      </Dropdown.Item>
                      {canRenew ? (
                        <Dropdown.Item id="renew" textValue="顺延续期">
                          <RefreshCw className="size-4 text-muted" />
                          <Label>顺延续期</Label>
                        </Dropdown.Item>
                      ) : null}
                      {asset.kind === "vps" ? (
                        <Dropdown.Item id="card" textValue="生成出机名片">
                          <CreditCard className="size-4 text-muted" />
                          <Label>生成出机名片</Label>
                        </Dropdown.Item>
                      ) : null}
                      {asset.renewalUrl ? (
                        <Dropdown.Item id="open" textValue="打开续费官网">
                          <ExternalLink className="size-4 text-muted" />
                          <Label>打开续费官网</Label>
                        </Dropdown.Item>
                      ) : null}
                      {asset.status !== "archived_sold" ? (
                        <Dropdown.Item id="dispose" textValue="二手出机归档">
                          <Archive className="size-4 text-muted" />
                          <Label>二手出机/回血归档</Label>
                        </Dropdown.Item>
                      ) : null}
                      <Separator />
                      <Dropdown.Item id="delete" textValue="删除资产" variant="danger">
                        <Trash2 className="size-4 text-danger" />
                        <Label>删除资产</Label>
                      </Dropdown.Item>
                    </Dropdown.Menu>
                  </Dropdown.Popover>
                </Dropdown>
              </div>
            );
          },
        }),
      ]),
    [primaryCurrency, privacyMode, renewingId, onEdit, onRenew, onDispose, onDelete, onCreateTradeCard],
  );

  const table = useTable({
    columns,
    data: items,
    features,
    initialState: { pagination: { pageIndex: 0, pageSize: PAGE_SIZE } },
    onSortingChange: setSorting,
    state: { sorting },
  });

  const sortDescriptor = useMemo(() => toSortDescriptor(sorting), [sorting]);
  const { pageIndex } = table.state.pagination;
  const pageCount = Math.max(table.getPageCount(), 1);
  const pages = Array.from({ length: pageCount }, (_, i) => i + 1);
  const start = items.length === 0 ? 0 : pageIndex * PAGE_SIZE + 1;
  const end = Math.min((pageIndex + 1) * PAGE_SIZE, items.length);

  return (
    <Table variant="primary">
      <Table.ScrollContainer>
        <Table.Content
          aria-label="资产账本高密度表格"
          className="min-w-[940px]"
          sortDescriptor={sortDescriptor}
          onSortChange={(d) => setSorting(toSortingState(d))}
        >
          <Table.Header>
            {table.getHeaderGroups()[0]?.headers.map((header) => (
              <Table.Column
                key={header.id}
                id={header.id}
                allowsSorting={header.column.getCanSort()}
                isRowHeader={header.id === "name"}
                className={header.id === "actions" ? "whitespace-nowrap text-right" : "whitespace-nowrap"}
              >
                {({ sortDirection }) =>
                  header.column.getCanSort() ? (
                    <Table.SortableColumnHeader sortDirection={sortDirection}>
                      {flexRender(header.column.columnDef.header, header.getContext())}
                    </Table.SortableColumnHeader>
                  ) : (
                    flexRender(header.column.columnDef.header, header.getContext())
                  )
                }
              </Table.Column>
            ))}
          </Table.Header>
          <Table.Body
            renderEmptyState={() => (
              <EmptyState className="flex flex-col items-center justify-center gap-2 py-12 text-center">
                <Server className="size-8 text-muted" />
                <div className="text-sm font-medium text-foreground">暂无符合条件的资产</div>
                <p className="text-xs text-muted">
                  点击右上角“新增资产”，或按 ⌘K 粘贴账单文本/拖入截图快速录入。
                </p>
              </EmptyState>
            )}
          >
            {table.getRowModel().rows.map((row) => (
              <Table.Row key={row.id} id={row.id}>
                {row.getAllCells().map((cell) => (
                  <Table.Cell key={cell.id}>
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </Table.Cell>
                ))}
              </Table.Row>
            ))}
          </Table.Body>
        </Table.Content>
      </Table.ScrollContainer>

      {items.length > PAGE_SIZE ? (
        <Table.Footer>
          <Pagination size="sm">
            <Pagination.Summary>
              显示 {start} - {end}，共 {items.length} 项资产
            </Pagination.Summary>
            <Pagination.Content>
              <Pagination.Item>
                <Pagination.Previous
                  isDisabled={!table.getCanPreviousPage()}
                  onPress={() => table.previousPage()}
                >
                  <Pagination.PreviousIcon />
                  上一页
                </Pagination.Previous>
              </Pagination.Item>
              {pages.map((p) => (
                <Pagination.Item key={p}>
                  <Pagination.Link
                    isActive={p === pageIndex + 1}
                    onPress={() => table.setPageIndex(p - 1)}
                  >
                    {p}
                  </Pagination.Link>
                </Pagination.Item>
              ))}
              <Pagination.Item>
                <Pagination.Next
                  isDisabled={!table.getCanNextPage()}
                  onPress={() => table.nextPage()}
                >
                  下一页
                  <Pagination.NextIcon />
                </Pagination.Next>
              </Pagination.Item>
            </Pagination.Content>
          </Pagination>
        </Table.Footer>
      ) : null}
    </Table>
  );
}
