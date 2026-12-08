import {
  Button,
  Chip,
  Input,
  Label,
  ListBox,
  Modal,
  Select,
  Spinner,
  TextArea,
  TextField,
  toast,
} from "@heroui/react";
import {
  CURRENCY_CATALOG,
  majorToMinor,
  minorToMajorString,
  toCalendarDateString,
} from "@renewa/shared";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Archive } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { MoneyText } from "@/components/common/PrivacyValue";
import { RenewaDatePicker } from "@/components/common/RenewaDatePicker";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";
import type { AssetEnriched } from "@/lib/types";

interface DisposeAssetModalProps {
  asset: AssetEnriched | null;
  primaryCurrency: string;
  onClose: () => void;
}

export function DisposeAssetModal({ asset, primaryCurrency, onClose }: DisposeAssetModalProps) {
  const queryClient = useQueryClient();
  const [disposedAt, setDisposedAt] = useState<string | null>(toCalendarDateString(new Date()));
  const [currency, setCurrency] = useState(primaryCurrency);
  const [amountMajor, setAmountMajor] = useState("");
  const [notes, setNotes] = useState("");

  useEffect(() => {
    if (asset) {
      setDisposedAt(toCalendarDateString(new Date()));
      const defCurrency = asset.remainingValue?.primaryCurrency ?? primaryCurrency;
      setCurrency(defCurrency);
      setAmountMajor(
        asset.remainingValue?.isCalculable
          ? minorToMajorString(asset.remainingValue.remainingValuePrimaryMinor, defCurrency)
          : "0",
      );
      setNotes("");
    }
  }, [asset, primaryCurrency]);

  const parsedMinor = useMemo(() => {
    if (!amountMajor.trim()) return 0;
    try {
      return Math.max(0, majorToMinor(amountMajor.trim(), currency));
    } catch {
      return 0;
    }
  }, [amountMajor, currency]);

  const residualMinor =
    asset?.remainingValue?.isCalculable &&
    asset.remainingValue.primaryCurrency === currency
      ? asset.remainingValue.remainingValuePrimaryMinor
      : null;

  const deltaMinor = residualMinor !== null ? parsedMinor - residualMinor : null;

  const disposeMutation = useMutation({
    mutationFn: () => {
      if (!asset) throw new Error("未选中资产");
      return api.disposeAsset(asset.id, {
        disposedAt: disposedAt ?? toCalendarDateString(new Date()),
        disposedAmountMinor: parsedMinor,
        disposedCurrency: currency,
        notes: notes.trim() || undefined,
      });
    },
    onSuccess: () => {
      toast.success("已归档为二手出机并记录回血金额");
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["calendar"] });
      onClose();
    },
    onError: (err) => {
      toast.danger(err instanceof Error ? err.message : "归档失败");
    },
  });

  return (
    <Modal.Backdrop isOpen={Boolean(asset)} onOpenChange={(open) => !open && onClose()} variant="blur">
      <Modal.Container size="md">
        <Modal.Dialog>
          <Modal.CloseTrigger />
          <Modal.Header>
            <Modal.Icon className="bg-warning-soft text-warning-soft-foreground">
              <Archive className="size-5" />
            </Modal.Icon>
            <Modal.Heading>转让 / 停用归档</Modal.Heading>
          </Modal.Header>

          <Modal.Body className="flex flex-col gap-4">
            {asset ? (
              <>
                <div className="rounded-xl border border-border bg-surface-secondary/60 p-3 text-xs">
                  <div className="font-semibold text-foreground">{asset.name}</div>
                  {asset.remainingValue?.isCalculable ? (
                    <div className="mt-1.5 flex flex-wrap items-center justify-between gap-2 text-muted">
                      <span>
                        当前实时剩余价值（剩余 {asset.remainingValue.remainingDays} 天）
                      </span>
                      <MoneyText
                        amountMinor={asset.remainingValue.remainingValuePrimaryMinor}
                        currency={asset.remainingValue.primaryCurrency}
                        showCode
                        className="font-semibold text-accent"
                      />
                    </div>
                  ) : null}
                </div>

                <RenewaDatePicker
                  label="转让 / 归档日期"
                  value={disposedAt}
                  onChange={setDisposedAt}
                  isRequired
                />

                <div className="grid gap-3 sm:grid-cols-2">
                  <TextField fullWidth value={amountMajor} onChange={setAmountMajor} isRequired>
                    <Label>转让回收金额（没有可填 0）</Label>
                    <Input variant="secondary" placeholder="0.00" />
                  </TextField>

                  <Select
                    fullWidth
                    variant="secondary"
                    value={currency}
                    onChange={(v) => setCurrency(String(v ?? primaryCurrency))}
                  >
                    <Label>成交币种</Label>
                    <Select.Trigger>
                      <Select.Value />
                      <Select.Indicator />
                    </Select.Trigger>
                    <Select.Popover>
                      <ListBox>
                        {CURRENCY_CATALOG.slice(0, 14).map((c) => (
                          <ListBox.Item key={c.code} id={c.code} textValue={`${c.code} ${c.name}`}>
                            {c.code} · {c.symbol}
                            <ListBox.ItemIndicator />
                          </ListBox.Item>
                        ))}
                      </ListBox>
                    </Select.Popover>
                  </Select>
                </div>

                {deltaMinor !== null ? (
                  <div className="flex items-center justify-between rounded-xl border border-border bg-background px-3 py-2 text-xs">
                    <span className="text-muted">相较实时剩余价值溢价/折价</span>
                    <Chip
                      size="sm"
                      variant="soft"
                      color={deltaMinor >= 0 ? "success" : "warning"}
                    >
                      {deltaMinor >= 0 ? "+" : ""}
                      <MoneyText amountMinor={deltaMinor} currency={currency} />
                    </Chip>
                  </div>
                ) : null}

                <TextField fullWidth value={notes} onChange={setNotes}>
                  <Label>出机备注（可选）</Label>
                  <TextArea variant="secondary" rows={2} placeholder="如：NodeSeek 论坛明盘出，已 PUSH" />
                </TextField>
              </>
            ) : null}
          </Modal.Body>

          <Modal.Footer>
            <Button slot="close" variant="secondary">
              取消
            </Button>
            <Button
              variant="primary"
              isPending={disposeMutation.isPending}
              onPress={() => disposeMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending && <Spinner color="current" size="sm" />}
                  确认归档
                </>
              )}
            </Button>
          </Modal.Footer>
        </Modal.Dialog>
      </Modal.Container>
    </Modal.Backdrop>
  );
}
