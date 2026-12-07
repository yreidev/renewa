import {
  Button,
  Card,
  Chip,
  Input,
  Label,
  ListBox,
  Select,
  Skeleton,
  Spinner,
  TextField,
  toast,
} from "@heroui/react";
import { CURRENCY_CATALOG } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRightLeft, Plus, RefreshCw, Trash2 } from "lucide-react";
import { useState } from "react";
import { api } from "@/lib/api";
import { formatDateTimeShort } from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

export function RatesSettingsPanel() {
  const queryClient = useQueryClient();
  const [baseCurrency, setBaseCurrency] = useState("USD");
  const [quoteCurrency, setQuoteCurrency] = useState("CNY");
  const [rateValue, setRateValue] = useState("7.25");

  const ratesQuery = useQuery({
    queryKey: queryKeys.rates,
    queryFn: () => api.getRates(),
  });

  const syncMutation = useMutation({
    mutationFn: () => api.syncRates(),
    onSuccess: () => {
      toast.success("已同步最新多币种汇率");
      void queryClient.invalidateQueries({ queryKey: queryKeys.rates });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "汇率同步失败"),
  });

  const upsertMutation = useMutation({
    mutationFn: () => {
      const rate = Number.parseFloat(rateValue);
      if (!Number.isFinite(rate) || rate <= 0) {
        throw new Error("请输入大于 0 的有效汇率");
      }
      if (baseCurrency === quoteCurrency) {
        throw new Error("原币种与目标币种不能相同");
      }
      return api.upsertRateOverride({
        baseCurrency,
        quoteCurrency,
        rate,
        isManualOverride: true,
      });
    },
    onSuccess: () => {
      toast.success("已保存自定义覆盖汇率");
      void queryClient.invalidateQueries({ queryKey: queryKeys.rates });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "保存覆盖汇率失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.deleteRateOverride(id),
    onSuccess: () => {
      toast.info("已移除自定义覆盖汇率");
      void queryClient.invalidateQueries({ queryKey: queryKeys.rates });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "移除失败"),
  });

  const overrides = ratesQuery.data?.overrides ?? [];
  const syncedRates = ratesQuery.data?.rates ?? [];

  return (
    <div className="flex flex-col gap-5">
      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3">
          <div>
            <Card.Title className="flex items-center gap-2 text-sm">
              <ArrowRightLeft className="size-4 text-accent" />
              自定义覆盖汇率（优先于自动同步汇率）
            </Card.Title>
            <Card.Description className="text-xs">
              适用于银行账单折算汇率或 VPS 圈常用固定汇率（如 1 USD = 7.25 CNY）
            </Card.Description>
          </div>
          <Button
            size="sm"
            variant="secondary"
            isPending={syncMutation.isPending}
            onPress={() => syncMutation.mutate()}
          >
            {({ isPending }) => (
              <>
                {isPending ? <Spinner color="current" size="sm" /> : <RefreshCw className="size-3.5" />}
                立即同步公开汇率
              </>
            )}
          </Button>
        </Card.Header>

        <Card.Content className="flex flex-col gap-4">
          <div className="grid gap-3 rounded-xl border border-border bg-surface-secondary/40 p-3 sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end">
            <Select
              fullWidth
              variant="secondary"
              value={baseCurrency}
              onChange={(v) => setBaseCurrency(String(v ?? "USD"))}
            >
              <Label>基准币种 (1 单位)</Label>
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {CURRENCY_CATALOG.slice(0, 14).map((c) => (
                    <ListBox.Item key={c.code} id={c.code} textValue={c.code}>
                      {c.code} ({c.symbol})
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>

            <Select
              fullWidth
              variant="secondary"
              value={quoteCurrency}
              onChange={(v) => setQuoteCurrency(String(v ?? "CNY"))}
            >
              <Label>目标币种</Label>
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {CURRENCY_CATALOG.slice(0, 14).map((c) => (
                    <ListBox.Item key={c.code} id={c.code} textValue={c.code}>
                      {c.code} ({c.symbol})
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>

            <TextField fullWidth value={rateValue} onChange={setRateValue}>
              <Label>汇率值</Label>
              <Input variant="secondary" placeholder="7.25" />
            </TextField>

            <Button
              size="sm"
              variant="primary"
              className="h-9"
              isPending={upsertMutation.isPending}
              onPress={() => upsertMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Plus className="size-3.5" />}
                  保存覆盖
                </>
              )}
            </Button>
          </div>

          {overrides.length > 0 ? (
            <div className="divide-y divide-border/70 rounded-xl border border-border">
              {overrides.map((item) => (
                <div key={item.id} className="flex items-center justify-between px-3.5 py-2.5 text-sm">
                  <div className="flex items-center gap-2">
                    <Chip size="sm" color="accent" variant="soft">
                      自定义
                    </Chip>
                    <span className="font-mono font-medium">
                      1 {item.baseCurrency} = {item.rate} {item.quoteCurrency}
                    </span>
                  </div>
                  <Button
                    isIconOnly
                    size="sm"
                    variant="ghost"
                    aria-label="删除覆盖汇率"
                    onPress={() => deleteMutation.mutate(item.id)}
                  >
                    <Trash2 className="size-3.5 text-danger" />
                  </Button>
                </div>
              ))}
            </div>
          ) : (
            <div className="text-xs text-muted">尚未设置个人覆盖汇率，当前全部使用系统同步基准汇率。</div>
          )}
        </Card.Content>
      </Card>

      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2">
          <Card.Title className="text-sm">已缓存基准汇率（{syncedRates.length} 组）</Card.Title>
          <span className="text-xs text-muted">
            最近同步：{formatDateTimeShort(ratesQuery.data?.lastSyncedAt)}
          </span>
        </Card.Header>
        <Card.Content>
          {ratesQuery.isLoading ? (
            <div className="grid gap-2 sm:grid-cols-3">
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} className="h-12 rounded-xl" />
              ))}
            </div>
          ) : (
            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {syncedRates.map((r) => (
                <div
                  key={r.id}
                  className="flex items-center justify-between rounded-xl border border-border bg-surface-secondary/40 px-3 py-2 text-xs"
                >
                  <span className="font-medium text-foreground">
                    {r.baseCurrency} → {r.quoteCurrency}
                  </span>
                  <span className="font-mono font-semibold text-accent tabular-nums">
                    {Number(r.rate).toFixed(4)}
                  </span>
                </div>
              ))}
            </div>
          )}
        </Card.Content>
      </Card>
    </div>
  );
}
