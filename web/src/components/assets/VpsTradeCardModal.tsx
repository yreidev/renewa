import {
  Button,
  Input,
  Label,
  ListBox,
  Modal,
  Select,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import { CURRENCY_CATALOG, majorToMinor, minorToMajorString } from "@renewa/shared";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { CreditCard, ExternalLink } from "lucide-react";
import { useEffect, useState } from "react";
import { CopyButton } from "@/components/common/CopyButton";
import { MoneyText } from "@/components/common/PrivacyValue";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";
import type { AssetEnriched } from "@/lib/types";

interface VpsTradeCardModalProps {
  asset: AssetEnriched | null;
  primaryCurrency: string;
  onClose: () => void;
}

export function VpsTradeCardModal({ asset, primaryCurrency, onClose }: VpsTradeCardModalProps) {
  const queryClient = useQueryClient();
  const [title, setTitle] = useState("");
  const [askingMajor, setAskingMajor] = useState("");
  const [askingCurrency, setAskingCurrency] = useState(primaryCurrency);
  const [contactNote, setContactNote] = useState("");
  const [hideIp, setHideIp] = useState(true);
  const [showPulse, setShowPulse] = useState(true);
  const [createdToken, setCreatedToken] = useState<string | null>(null);

  useEffect(() => {
    if (asset) {
      setTitle(`${asset.name} 出机名片`);
      const cur = asset.remainingValue?.primaryCurrency ?? primaryCurrency;
      setAskingCurrency(cur);
      setAskingMajor(
        asset.remainingValue?.isCalculable
          ? minorToMajorString(asset.remainingValue.remainingValuePrimaryMinor, cur)
          : "",
      );
      setContactNote("支持原邮/PUSH，站内私信或 TG 联系");
      setHideIp(true);
      setShowPulse(true);
      setCreatedToken(null);
    }
  }, [asset, primaryCurrency]);

  const createMutation = useMutation({
    mutationFn: async () => {
      if (!asset) throw new Error("未选择 VPS");
      const askingPriceMinor = askingMajor.trim()
        ? majorToMinor(askingMajor.trim(), askingCurrency)
        : null;
      return api.createShare({
        type: "vps_card",
        assetId: asset.id,
        enabled: true,
        config: {
          title: title.trim() || `${asset.name} 出机名片`,
          hideAmounts: false,
          hideIpAddresses: hideIp,
          showPulseBars: showPulse,
          askingPriceMinor,
          askingCurrency: askingPriceMinor !== null ? askingCurrency : null,
          contactNote: contactNote.trim() || undefined,
        },
      });
    },
    onSuccess: (res) => {
      const link = res.item ?? res.share;
      if (link?.token) {
        setCreatedToken(link.token);
      }
      toast.success("已生成 VPS 出机剩余价值名片链接");
      void queryClient.invalidateQueries({ queryKey: queryKeys.shares });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "生成名片失败"),
  });

  const shareUrl = createdToken ? `${window.location.origin}/card/${createdToken}` : null;

  return (
    <Modal.Backdrop isOpen={Boolean(asset)} onOpenChange={(o) => !o && onClose()} variant="blur">
      <Modal.Container size="md">
        <Modal.Dialog>
          <Modal.CloseTrigger />
          <Modal.Header>
            <Modal.Icon className="bg-accent-soft text-accent-soft-foreground">
              <CreditCard className="size-5" />
            </Modal.Icon>
            <Modal.Heading>生成 VPS 转让分享卡片</Modal.Heading>
          </Modal.Header>

          <Modal.Body className="flex flex-col gap-4">
            {asset ? (
              <>
                <div className="rounded-xl border border-border bg-surface-secondary/60 p-3 text-xs">
                  <div className="font-semibold text-foreground">{asset.name}</div>
                  {asset.remainingValue?.isCalculable ? (
                    <div className="mt-1 flex items-center justify-between text-muted">
                      <span>当前剩余 {asset.remainingValue.remainingDays} 天 · 实时残值</span>
                      <MoneyText
                        amountMinor={asset.remainingValue.remainingValuePrimaryMinor}
                        currency={asset.remainingValue.primaryCurrency}
                        showCode
                        className="font-semibold text-accent"
                      />
                    </div>
                  ) : null}
                </div>

                {shareUrl ? (
                  <div className="flex flex-col gap-3 rounded-2xl border border-success/40 bg-success-soft/20 p-4">
                    <div className="text-sm font-semibold text-success-soft-foreground">
                      转让卡片已生成，无需登录即可公开访问
                    </div>
                    <div className="flex items-center gap-2 rounded-xl border border-border bg-background px-3 py-2 font-mono text-xs">
                      <span className="min-w-0 flex-1 truncate">{shareUrl}</span>
                      <CopyButton value={shareUrl} label="复制名片链接" successMessage="已复制名片链接" />
                    </div>
                    <div className="flex items-center gap-2">
                      <Button
                        size="sm"
                        variant="primary"
                        onPress={() => window.open(shareUrl, "_blank", "noopener,noreferrer")}
                      >
                        <ExternalLink className="size-3.5" />
                        打开名片页并复制论坛文案
                      </Button>
                    </div>
                  </div>
                ) : (
                  <>
                    <TextField fullWidth value={title} onChange={setTitle}>
                      <Label>名片标题</Label>
                      <Input variant="secondary" />
                    </TextField>

                    <div className="grid gap-3 sm:grid-cols-2">
                      <TextField fullWidth value={askingMajor} onChange={setAskingMajor}>
                        <Label>期望明盘出价（留空仅显示剩余价值）</Label>
                        <Input variant="secondary" placeholder="如：280" />
                      </TextField>

                      <Select
                        fullWidth
                        variant="secondary"
                        value={askingCurrency}
                        onChange={(v) => setAskingCurrency(String(v ?? primaryCurrency))}
                      >
                        <Label>出价币种</Label>
                        <Select.Trigger>
                          <Select.Value />
                          <Select.Indicator />
                        </Select.Trigger>
                        <Select.Popover>
                          <ListBox>
                            {CURRENCY_CATALOG.slice(0, 10).map((c) => (
                              <ListBox.Item key={c.code} id={c.code} textValue={c.code}>
                                {c.code} ({c.symbol})
                                <ListBox.ItemIndicator />
                              </ListBox.Item>
                            ))}
                          </ListBox>
                        </Select.Popover>
                      </Select>
                    </div>

                    <TextField fullWidth value={contactNote} onChange={setContactNote}>
                      <Label>交易说明 / 联系方式</Label>
                      <Input variant="secondary" placeholder="如：原邮改密，TG @xxx" />
                    </TextField>

                    <div className="flex flex-wrap gap-6 rounded-xl border border-border bg-surface-secondary/40 px-3.5 py-2.5">
                      <Switch isSelected={hideIp} onChange={setHideIp} size="sm">
                        <Switch.Content>
                          <Switch.Control>
                            <Switch.Thumb />
                          </Switch.Control>
                          隐藏 IP 地址后两段
                        </Switch.Content>
                      </Switch>
                      <Switch isSelected={showPulse} onChange={setShowPulse} size="sm">
                        <Switch.Content>
                          <Switch.Control>
                            <Switch.Thumb />
                          </Switch.Control>
                          显示近 24 小时在线率
                        </Switch.Content>
                      </Switch>
                    </div>
                  </>
                )}
              </>
            ) : null}
          </Modal.Body>

          <Modal.Footer>
            <Button slot="close" variant="secondary">
              关闭
            </Button>
            {!shareUrl ? (
              <Button
                variant="primary"
                isPending={createMutation.isPending}
                onPress={() => createMutation.mutate()}
              >
                {({ isPending }) => (
                  <>
                    {isPending && <Spinner color="current" size="sm" />}
                    生成分享卡片
                  </>
                )}
              </Button>
            ) : null}
          </Modal.Footer>
        </Modal.Dialog>
      </Modal.Container>
    </Modal.Backdrop>
  );
}
