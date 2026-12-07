import {
  Button,
  Card,
  Chip,
  Input,
  Label,
  ListBox,
  Select,
  Spinner,
  TextField,
  toast,
} from "@heroui/react";
import {
  CURRENCY_CATALOG,
  majorToMinor,
  type CostSharePaidStatus,
} from "@renewa/shared";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2, Users } from "lucide-react";
import { useState } from "react";
import { MoneyText } from "@/components/common/PrivacyValue";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";
import type { AssetEnriched } from "@/lib/types";

const PAID_STATUS_META: Record<
  CostSharePaidStatus,
  { label: string; color: "success" | "warning" | "danger" }
> = {
  paid: { label: "已收款", color: "success" },
  pending: { label: "待收款", color: "warning" },
  overdue: { label: "已逾期", color: "danger" },
};

interface CostSharesSectionProps {
  asset: AssetEnriched;
  primaryCurrency: string;
}

export function CostSharesSection({ asset, primaryCurrency }: CostSharesSectionProps) {
  const queryClient = useQueryClient();
  const [memberName, setMemberName] = useState("");
  const [contact, setContact] = useState("");
  const [amountMajor, setAmountMajor] = useState("");
  const [currency, setCurrency] = useState(asset.currency);

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: queryKeys.assetDetail(asset.id) });
    void queryClient.invalidateQueries({ queryKey: ["assets"] });
    void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
  };

  const addMutation = useMutation({
    mutationFn: () => {
      if (!memberName.trim()) throw new Error("请填写成员昵称");
      const shareAmountMinor = majorToMinor(amountMajor.trim() || "0", currency);
      return api.createCostShare(asset.id, {
        memberName: memberName.trim(),
        contact: contact.trim() || null,
        shareAmountMinor,
        currency,
        paidStatus: "pending",
      });
    },
    onSuccess: () => {
      toast.success("已添加合租席位");
      setMemberName("");
      setContact("");
      setAmountMajor("");
      invalidate();
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "添加席位失败"),
  });

  const togglePaidMutation = useMutation({
    mutationFn: ({ shareId, nextStatus }: { shareId: string; nextStatus: CostSharePaidStatus }) =>
      api.updateCostShare(asset.id, shareId, { paidStatus: nextStatus }),
    onSuccess: () => {
      toast.success("收款状态已更新");
      invalidate();
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "更新失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: (shareId: string) => api.deleteCostShare(asset.id, shareId),
    onSuccess: () => {
      toast.info("已移除合租成员");
      invalidate();
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "删除失败"),
  });

  const summary = asset.costShareSummary;

  return (
    <Card className="border border-border">
      <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2">
        <div>
          <Card.Title className="flex items-center gap-2 text-sm">
            <Users className="size-4 text-accent" />
            合租 / 拼车席位分摊（{asset.costShares.length} 人）
          </Card.Title>
          <Card.Description className="text-xs">
            记录家庭组/车友分摊金额与收款状态，实时核算车主净支出
          </Card.Description>
        </div>
        {summary ? (
          <div className="flex items-center gap-3 text-xs">
            <span className="text-muted">
              已摊销{" "}
              <MoneyText
                amountMinor={summary.totalSharedPrimaryMinor}
                currency={primaryCurrency}
                className="font-semibold text-success-soft-foreground"
              />
            </span>
            <Chip color="accent" variant="soft" size="sm">
              车主净付{" "}
              <MoneyText
                amountMinor={summary.netOwnerPrimaryMinor}
                currency={primaryCurrency}
                className="ml-1 font-semibold"
              />
            </Chip>
          </div>
        ) : null}
      </Card.Header>

      <Card.Content className="flex flex-col gap-4">
        {asset.costShares.length > 0 ? (
          <div className="divide-y divide-border/70 rounded-xl border border-border">
            {asset.costShares.map((seat) => {
              const meta = PAID_STATUS_META[seat.paidStatus];
              const nextStatus: CostSharePaidStatus =
                seat.paidStatus === "paid" ? "pending" : "paid";
              return (
                <div
                  key={seat.id}
                  className="flex flex-wrap items-center justify-between gap-3 px-3.5 py-2.5 text-sm"
                >
                  <div className="min-w-0">
                    <div className="font-medium text-foreground">{seat.memberName}</div>
                    {seat.contact ? (
                      <div className="text-xs text-muted">{seat.contact}</div>
                    ) : null}
                  </div>
                  <div className="flex items-center gap-2.5">
                    <MoneyText
                      amountMinor={seat.shareAmountMinor}
                      currency={seat.currency}
                      className="text-sm font-semibold text-foreground"
                    />
                    <button
                      type="button"
                      onClick={() =>
                        togglePaidMutation.mutate({ shareId: seat.id, nextStatus })
                      }
                      className="cursor-pointer"
                    >
                      <Chip size="sm" variant="soft" color={meta.color}>
                        {meta.label}
                      </Chip>
                    </button>
                    <Button
                      isIconOnly
                      size="sm"
                      variant="ghost"
                      aria-label="删除席位"
                      onPress={() => deleteMutation.mutate(seat.id)}
                    >
                      <Trash2 className="size-3.5 text-danger" />
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        ) : (
          <div className="rounded-xl border border-dashed border-border py-5 text-center text-xs text-muted">
            暂无合租席位，可在下方快速添加车友分摊
          </div>
        )}

        <div className="grid gap-2.5 rounded-xl border border-border bg-surface-secondary/40 p-3 sm:grid-cols-[1fr_1fr_110px_100px_auto] sm:items-end">
          <TextField fullWidth value={memberName} onChange={setMemberName}>
            <Label>成员昵称</Label>
            <Input variant="secondary" placeholder="如：小明" />
          </TextField>
          <TextField fullWidth value={contact} onChange={setContact}>
            <Label>联系方式（可选）</Label>
            <Input variant="secondary" placeholder="TG / 微信" />
          </TextField>
          <TextField fullWidth value={amountMajor} onChange={setAmountMajor}>
            <Label>分摊金额</Label>
            <Input variant="secondary" placeholder="35" />
          </TextField>
          <Select
            fullWidth
            variant="secondary"
            value={currency}
            onChange={(v) => setCurrency(String(v ?? asset.currency))}
          >
            <Label>币种</Label>
            <Select.Trigger>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {CURRENCY_CATALOG.slice(0, 10).map((c) => (
                  <ListBox.Item key={c.code} id={c.code} textValue={c.code}>
                    {c.code}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </Select.Popover>
          </Select>
          <Button
            size="sm"
            variant="primary"
            className="h-9"
            isPending={addMutation.isPending}
            onPress={() => addMutation.mutate()}
          >
            {({ isPending }) => (
              <>
                {isPending ? <Spinner color="current" size="sm" /> : <Plus className="size-3.5" />}
                添加
              </>
            )}
          </Button>
        </div>
      </Card.Content>
    </Card>
  );
}
