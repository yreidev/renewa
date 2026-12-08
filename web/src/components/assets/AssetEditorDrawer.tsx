import {
  Button,
  Chip,
  Description,
  Drawer,
  Input,
  Label,
  ListBox,
  NumberField,
  Select,
  Separator,
  Spinner,
  Switch,
  TextArea,
  TextField,
  toast,
} from "@heroui/react";
import {
  CURRENCY_CATALOG,
  majorToMinor,
  minorToMajorString,
  toCalendarDateString,
  type AssetKind,
  type AssetStatus,
  type BillingMode,
  type CreateAssetInput,
  type CycleUnit,
} from "@renewa/shared";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Globe, Server, Sparkles } from "lucide-react";
import { useEffect, useState } from "react";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { IconPickerStrip } from "@/components/common/IconPickerStrip";
import { RenewaDatePicker } from "@/components/common/RenewaDatePicker";
import { api } from "@/lib/api";
import {
  ASSET_KIND_LABELS,
  ASSET_STATUS_META,
  BILLING_MODE_LABELS,
  BRAND_COLOR_PRESETS,
  CYCLE_UNIT_LABELS,
  VPS_ROUTE_TAG_PRESETS,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";
import type { AssetEnriched } from "@/lib/types";

interface AssetEditorDrawerProps {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  editingAsset: AssetEnriched | null;
  defaultCurrency?: string;
}

const ALL_KINDS: AssetKind[] = ["subscription", "vps", "domain", "ssl", "other"];
const ALL_STATUSES: AssetStatus[] = [
  "active",
  "trialing",
  "pending_cancel",
  "paused",
  "archived_sold",
  "expired",
];
const ALL_BILLING_MODES: BillingMode[] = ["recurring", "one_time", "trial", "free"];
const ALL_CYCLE_UNITS: CycleUnit[] = ["day", "week", "month", "quarter", "year"];

function parseOptInt(val: string): number | null {
  const trimmed = val.trim();
  if (!trimmed) return null;
  const n = Number.parseInt(trimmed, 10);
  return Number.isFinite(n) && n >= 0 ? n : null;
}

function parseOptFloat(val: string): number | null {
  const trimmed = val.trim();
  if (!trimmed) return null;
  const n = Number.parseFloat(trimmed);
  return Number.isFinite(n) && n > 0 ? n : null;
}

export function AssetEditorDrawer({
  isOpen,
  onOpenChange,
  editingAsset,
  defaultCurrency = "CNY",
}: AssetEditorDrawerProps) {
  const queryClient = useQueryClient();

  // Base fields
  const [name, setName] = useState("");
  const [kind, setKind] = useState<AssetKind>("subscription");
  const [providerName, setProviderName] = useState("");
  const [category, setCategory] = useState("");
  const [tagsRaw, setTagsRaw] = useState("");
  const [iconUrl, setIconUrl] = useState<string | null>(null);
  const [brandColor, setBrandColor] = useState<string>("#6366f1");
  const [renewalUrl, setRenewalUrl] = useState("");
  const [notes, setNotes] = useState("");

  // Billing fields
  const [amountMajor, setAmountMajor] = useState("0");
  const [currency, setCurrency] = useState(defaultCurrency);
  const [billingMode, setBillingMode] = useState<BillingMode>("recurring");
  const [cycleUnit, setCycleUnit] = useState<CycleUnit>("month");
  const [cycleCount, setCycleCount] = useState<number>(1);
  const [startedAt, setStartedAt] = useState<string | null>(toCalendarDateString(new Date()));
  const [nextRenewalAt, setNextRenewalAt] = useState<string | null>(null);
  const [cancelByAt, setCancelByAt] = useState<string | null>(null);
  const [autoRenew, setAutoRenew] = useState(true);
  const [status, setStatus] = useState<AssetStatus>("active");

  // VPS fields
  const [ipAddress, setIpAddress] = useState("");
  const [ipv6Address, setIpv6Address] = useState("");
  const [regionCode, setRegionCode] = useState("");
  const [datacenter, setDatacenter] = useState("");
  const [routeTags, setRouteTags] = useState<string[]>([]);
  const [cpuCores, setCpuCores] = useState("");
  const [memoryMb, setMemoryMb] = useState("");
  const [diskGb, setDiskGb] = useState("");
  const [diskType, setDiskType] = useState("NVMe");
  const [bandwidthMbps, setBandwidthMbps] = useState("");
  const [trafficLimitGb, setTrafficLimitGb] = useState("");
  const [trafficResetDay, setTrafficResetDay] = useState("");
  const [panelUrl, setPanelUrl] = useState("");

  // Domain / SSL fields
  const [domainName, setDomainName] = useState("");
  const [registrar, setRegistrar] = useState("");
  const [nameserversRaw, setNameserversRaw] = useState("");
  const [autoSyncRdap, setAutoSyncRdap] = useState(true);
  const [sslHost, setSslHost] = useState("");
  const [sslPort, setSslPort] = useState("443");
  const [autoSyncSsl, setAutoSyncSsl] = useState(true);

  useEffect(() => {
    if (!isOpen) return;
    if (editingAsset) {
      setName(editingAsset.name);
      setKind(editingAsset.kind);
      setProviderName(editingAsset.providerName ?? "");
      setCategory(editingAsset.category ?? "");
      setTagsRaw(editingAsset.tags.join(", "));
      setIconUrl(editingAsset.iconUrl ?? null);
      setBrandColor(editingAsset.brandColor ?? "#6366f1");
      setRenewalUrl(editingAsset.renewalUrl ?? "");
      setNotes(editingAsset.notes ?? "");

      setAmountMajor(minorToMajorString(editingAsset.amountMinor, editingAsset.currency));
      setCurrency(editingAsset.currency);
      setBillingMode(editingAsset.billingMode);
      setCycleUnit(editingAsset.cycleUnit ?? "month");
      setCycleCount(editingAsset.cycleCount ?? 1);
      setStartedAt(editingAsset.startedAt ?? null);
      setNextRenewalAt(editingAsset.nextRenewalAt ?? null);
      setCancelByAt(editingAsset.cancelByAt ?? null);
      setAutoRenew(editingAsset.autoRenew);
      setStatus(editingAsset.status);

      const vp = editingAsset.vpsProfile;
      setIpAddress(vp?.ipAddress ?? "");
      setIpv6Address(vp?.ipv6Address ?? "");
      setRegionCode(vp?.regionCode ?? "");
      setDatacenter(vp?.datacenter ?? "");
      setRouteTags(vp?.routeTags ?? []);
      setCpuCores(vp?.cpuCores ? String(vp.cpuCores) : "");
      setMemoryMb(vp?.memoryMb ? String(vp.memoryMb) : "");
      setDiskGb(vp?.diskGb ? String(vp.diskGb) : "");
      setDiskType(vp?.diskType ?? "NVMe");
      setBandwidthMbps(vp?.bandwidthMbps ? String(vp.bandwidthMbps) : "");
      setTrafficLimitGb(
        vp?.trafficLimitGb !== null && vp?.trafficLimitGb !== undefined
          ? String(vp.trafficLimitGb)
          : "",
      );
      setTrafficResetDay(vp?.trafficResetDay ? String(vp.trafficResetDay) : "");
      setPanelUrl(vp?.panelUrl ?? "");

      const dp = editingAsset.domainProfile;
      setDomainName(dp?.domainName ?? "");
      setRegistrar(dp?.registrar ?? "");
      setNameserversRaw(dp?.nameservers?.join(", ") ?? "");
      setAutoSyncRdap(dp?.autoSyncRdap ?? true);
      setSslHost(dp?.sslHost ?? "");
      setSslPort(dp?.sslPort ? String(dp.sslPort) : "443");
      setAutoSyncSsl(dp?.autoSyncSsl ?? true);
    } else {
      setName("");
      setKind("subscription");
      setProviderName("");
      setCategory("");
      setTagsRaw("");
      setIconUrl(null);
      setBrandColor("#6366f1");
      setRenewalUrl("");
      setNotes("");
      setAmountMajor("0");
      setCurrency(defaultCurrency);
      setBillingMode("recurring");
      setCycleUnit("month");
      setCycleCount(1);
      setStartedAt(toCalendarDateString(new Date()));
      setNextRenewalAt(null);
      setCancelByAt(null);
      setAutoRenew(true);
      setStatus("active");

      setIpAddress("");
      setIpv6Address("");
      setRegionCode("");
      setDatacenter("");
      setRouteTags([]);
      setCpuCores("");
      setMemoryMb("");
      setDiskGb("");
      setDiskType("NVMe");
      setBandwidthMbps("");
      setTrafficLimitGb("");
      setTrafficResetDay("");
      setPanelUrl("");

      setDomainName("");
      setRegistrar("");
      setNameserversRaw("");
      setAutoSyncRdap(true);
      setSslHost("");
      setSslPort("443");
      setAutoSyncSsl(true);
    }
  }, [isOpen, editingAsset, defaultCurrency]);

  const toggleRouteTag = (tag: string) => {
    setRouteTags((prev) =>
      prev.includes(tag) ? prev.filter((t) => t !== tag) : [...prev, tag],
    );
  };

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (!name.trim()) {
        throw new Error("请填写资产名称");
      }

      let amountMinor = 0;
      if (billingMode !== "free") {
        amountMinor = majorToMinor(amountMajor.trim() || "0", currency);
        if (amountMinor < 0) throw new Error("金额不能为负数");
      }

      const tags = tagsRaw
        .split(/[,，]/)
        .map((t) => t.trim())
        .filter(Boolean);

      const cleanUrl = renewalUrl.trim() || null;
      const payload: CreateAssetInput = {
        name: name.trim(),
        kind,
        providerName: providerName.trim() || null,
        category: category.trim() || null,
        tags,
        iconUrl: iconUrl?.trim() || null,
        brandColor: /^#[0-9a-fA-F]{6}$/.test(brandColor) ? brandColor : null,
        renewalUrl: cleanUrl,
        notes: notes.trim() || null,
        amountMinor,
        currency,
        billingMode,
        cycleUnit: billingMode === "recurring" || billingMode === "trial" ? cycleUnit : null,
        cycleCount: billingMode === "recurring" || billingMode === "trial" ? Math.max(1, cycleCount) : null,
        startedAt: startedAt || null,
        nextRenewalAt: nextRenewalAt || null,
        cancelByAt: cancelByAt || null,
        autoRenew,
        status,
        vpsProfile:
          kind === "vps"
            ? {
                ipAddress: ipAddress.trim() || null,
                ipv6Address: ipv6Address.trim() || null,
                regionCode: regionCode.trim() || null,
                datacenter: datacenter.trim() || null,
                routeTags,
                cpuCores: parseOptFloat(cpuCores),
                memoryMb: parseOptInt(memoryMb),
                diskGb: parseOptInt(diskGb),
                diskType: diskType.trim() || null,
                bandwidthMbps: parseOptInt(bandwidthMbps),
                trafficLimitGb: parseOptInt(trafficLimitGb),
                trafficResetDay: parseOptInt(trafficResetDay),
                panelUrl: panelUrl.trim() || null,
              }
            : null,
        domainProfile:
          kind === "domain" || kind === "ssl"
            ? {
                domainName: domainName.trim() || name.trim(),
                registrar: registrar.trim() || null,
                nameservers: nameserversRaw
                  .split(/[,，\n]/)
                  .map((s) => s.trim())
                  .filter(Boolean),
                autoSyncRdap,
                sslHost: sslHost.trim() || domainName.trim() || null,
                sslPort: parseOptInt(sslPort) ?? 443,
                autoSyncSsl,
              }
            : null,
      };

      if (editingAsset) {
        return api.updateAsset(editingAsset.id, payload);
      }
      return api.createAsset(payload);
    },
    onSuccess: () => {
      toast.success(editingAsset ? "资产档案已更新" : "新资产已入库");
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["calendar"] });
      onOpenChange(false);
    },
    onError: (err) => {
      toast.danger(err instanceof Error ? err.message : "保存资产失败");
    },
  });

  return (
    <Drawer.Backdrop isOpen={isOpen} onOpenChange={onOpenChange} variant="blur">
      <Drawer.Content placement="right">
        <Drawer.Dialog className="w-full sm:w-[40rem] sm:max-w-[92vw]">
          <Drawer.CloseTrigger />
          <Drawer.Header className="border-b border-border/60 pb-3">
            <Drawer.Heading className="flex items-center gap-2.5 text-base">
              <BrandAvatar
                name={name || editingAsset?.name || "Renewa"}
                kind={kind}
                providerName={providerName}
                renewalUrl={renewalUrl}
                brandColor={brandColor}
                iconUrl={iconUrl}
                size="sm"
              />
              {editingAsset ? `编辑资产 · ${editingAsset.name}` : "新增数字资产"}
            </Drawer.Heading>
          </Drawer.Header>

          <Drawer.Body className="flex flex-col gap-5 py-4">
            {/* Section 1: Identity & Type */}
            <div className="flex flex-col gap-3">
              <div className="text-xs font-semibold tracking-wider text-muted uppercase">
                基础信息与资产形态
              </div>

              <IconPickerStrip
                selectedIconUrl={iconUrl}
                defaultQuery={providerName || name}
                defaultWebsiteUrl={renewalUrl || null}
                onSelect={(picked) => {
                  setIconUrl(picked.iconUrl);
                  if (picked.brandColor) {
                    setBrandColor(picked.brandColor);
                  }
                }}
              />

              <div className="grid gap-3 sm:grid-cols-2">
                <TextField fullWidth isRequired value={name} onChange={setName}>
                  <Label>资产名称</Label>
                  <Input variant="secondary" placeholder="如：瓦工 DC6 CN2 GIA / ChatGPT Plus" />
                </TextField>

                <Select
                  fullWidth
                  variant="secondary"
                  value={kind}
                  onChange={(v) => setKind(String(v ?? "subscription") as AssetKind)}
                >
                  <Label>资产类型</Label>
                  <Select.Trigger>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {ALL_KINDS.map((k) => (
                        <ListBox.Item key={k} id={k} textValue={ASSET_KIND_LABELS[k]}>
                          {ASSET_KIND_LABELS[k]}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox>
                  </Select.Popover>
                </Select>
              </div>

              <div className="grid gap-3 sm:grid-cols-3">
                <TextField fullWidth value={providerName} onChange={setProviderName}>
                  <Label>商家 / 厂商</Label>
                  <Input variant="secondary" placeholder="BandwagonHost / OpenAI" />
                </TextField>

                <TextField fullWidth value={category} onChange={setCategory}>
                  <Label>分类</Label>
                  <Input variant="secondary" placeholder="AI 工具 / 生产节点 / 影音" />
                </TextField>

                <Select
                  fullWidth
                  variant="secondary"
                  value={status}
                  onChange={(v) => setStatus(String(v ?? "active") as AssetStatus)}
                >
                  <Label>生命周期状态</Label>
                  <Select.Trigger>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {ALL_STATUSES.map((s) => (
                        <ListBox.Item key={s} id={s} textValue={ASSET_STATUS_META[s].label}>
                          {ASSET_STATUS_META[s].label}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox>
                  </Select.Popover>
                </Select>
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <TextField fullWidth value={tagsRaw} onChange={setTagsRaw}>
                  <Label>标签（逗号分隔）</Label>
                  <Input variant="secondary" placeholder="主力, 家庭组, 传家宝" />
                </TextField>

                <div className="flex flex-col gap-1.5">
                  <Label>品牌微光色</Label>
                  <div className="flex flex-wrap items-center gap-1.5 pt-1">
                    {BRAND_COLOR_PRESETS.map((c) => (
                      <button
                        key={c}
                        type="button"
                        aria-label={`颜色 ${c}`}
                        onClick={() => setBrandColor(c)}
                        className={`size-6 rounded-full border-2 transition-transform ${
                          brandColor === c ? "scale-110 border-foreground" : "border-transparent"
                        }`}
                        style={{ backgroundColor: c }}
                      />
                    ))}
                  </div>
                </div>
              </div>
            </div>

            <Separator isDecorative />

            {/* Section 2: Billing & Lifecycle */}
            <div className="flex flex-col gap-3">
              <div className="text-xs font-semibold tracking-wider text-muted uppercase">
                计费周期与续费提醒
              </div>

              <div className="grid gap-3 sm:grid-cols-3">
                <Select
                  fullWidth
                  variant="secondary"
                  value={billingMode}
                  onChange={(v) => setBillingMode(String(v ?? "recurring") as BillingMode)}
                >
                  <Label>计费模式</Label>
                  <Select.Trigger>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {ALL_BILLING_MODES.map((m) => (
                        <ListBox.Item key={m} id={m} textValue={BILLING_MODE_LABELS[m]}>
                          {BILLING_MODE_LABELS[m]}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox>
                  </Select.Popover>
                </Select>

                <TextField
                  fullWidth
                  value={amountMajor}
                  onChange={setAmountMajor}
                  isDisabled={billingMode === "free"}
                >
                  <Label>原币种金额</Label>
                  <Input variant="secondary" placeholder="19.99" />
                </TextField>

                <Select
                  fullWidth
                  variant="secondary"
                  value={currency}
                  onChange={(v) => setCurrency(String(v ?? defaultCurrency))}
                >
                  <Label>币种</Label>
                  <Select.Trigger>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {CURRENCY_CATALOG.slice(0, 16).map((c) => (
                        <ListBox.Item key={c.code} id={c.code} textValue={`${c.code} ${c.name}`}>
                          {c.code} ({c.symbol})
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox>
                  </Select.Popover>
                </Select>
              </div>

              {billingMode === "recurring" || billingMode === "trial" ? (
                <div className="grid gap-3 sm:grid-cols-2">
                  <NumberField
                    fullWidth
                    variant="secondary"
                    minValue={1}
                    maxValue={1000}
                    value={cycleCount}
                    onChange={(v) => setCycleCount(Number.isFinite(v) && v ? v : 1)}
                  >
                    <Label>每 N 单位</Label>
                    <NumberField.Group>
                      <NumberField.DecrementButton />
                      <NumberField.Input />
                      <NumberField.IncrementButton />
                    </NumberField.Group>
                  </NumberField>

                  <Select
                    fullWidth
                    variant="secondary"
                    value={cycleUnit}
                    onChange={(v) => setCycleUnit(String(v ?? "month") as CycleUnit)}
                  >
                    <Label>周期单位</Label>
                    <Select.Trigger>
                      <Select.Value />
                      <Select.Indicator />
                    </Select.Trigger>
                    <Select.Popover>
                      <ListBox>
                        {ALL_CYCLE_UNITS.map((u) => (
                          <ListBox.Item key={u} id={u} textValue={CYCLE_UNIT_LABELS[u]}>
                            {CYCLE_UNIT_LABELS[u]}
                            <ListBox.ItemIndicator />
                          </ListBox.Item>
                        ))}
                      </ListBox>
                    </Select.Popover>
                  </Select>
                </div>
              ) : null}

              <div className="grid gap-3 sm:grid-cols-3">
                <RenewaDatePicker label="起算日" value={startedAt} onChange={setStartedAt} />
                <RenewaDatePicker label="下次续费日" value={nextRenewalAt} onChange={setNextRenewalAt} />
                <RenewaDatePicker
                  label="防反薅退订截止日"
                  description="试用/待取消连催提醒"
                  value={cancelByAt}
                  onChange={setCancelByAt}
                />
              </div>

              <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-surface-secondary/40 px-3.5 py-2.5">
                <Switch isSelected={autoRenew} onChange={setAutoRenew} size="sm">
                  <Switch.Content>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                    开启自动续费（扣费前提醒并纳入 Watchdog 吃灰检测）
                  </Switch.Content>
                </Switch>
              </div>
            </div>

            {/* Section 3: Polymorphic VPS Profile */}
            {kind === "vps" ? (
              <>
                <Separator isDecorative />
                <div className="flex flex-col gap-3">
                  <div className="flex items-center gap-1.5 text-xs font-semibold tracking-wider text-accent uppercase">
                    <Server className="size-3.5" />
                    VPS 深度档案（实时剩余价值与出机名片数据源）
                  </div>

                  <div className="grid gap-3 sm:grid-cols-2">
                    <TextField fullWidth value={ipAddress} onChange={setIpAddress}>
                      <Label>IPv4 地址</Label>
                      <Input variant="secondary" placeholder="198.51.100.42" />
                      <Description>隐私模式下默认打码显示</Description>
                    </TextField>
                    <TextField fullWidth value={ipv6Address} onChange={setIpv6Address}>
                      <Label>IPv6 地址（可选）</Label>
                      <Input variant="secondary" placeholder="2001:db8::1" />
                    </TextField>
                  </div>

                  <div className="grid gap-3 sm:grid-cols-2">
                    <TextField fullWidth value={regionCode} onChange={setRegionCode}>
                      <Label>地区代码</Label>
                      <Input variant="secondary" placeholder="US-LAX / JP-TYO / HK" />
                    </TextField>
                    <TextField fullWidth value={datacenter} onChange={setDatacenter}>
                      <Label>机房 / 数据中心</Label>
                      <Input variant="secondary" placeholder="Los Angeles DC6 / Tokyo Equinix" />
                    </TextField>
                  </div>

                  <div className="flex flex-col gap-1.5">
                    <Label>线路特色标签（点击快捷切换）</Label>
                    <div className="flex flex-wrap gap-1.5">
                      {VPS_ROUTE_TAG_PRESETS.map((tag) => {
                        const selected = routeTags.includes(tag);
                        return (
                          <button
                            key={tag}
                            type="button"
                            onClick={() => toggleRouteTag(tag)}
                            className="cursor-pointer"
                          >
                            <Chip
                              size="sm"
                              color={selected ? "accent" : "default"}
                              variant={selected ? "primary" : "secondary"}
                            >
                              {tag}
                            </Chip>
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  <div className="grid gap-3 sm:grid-cols-4">
                    <TextField fullWidth value={cpuCores} onChange={setCpuCores}>
                      <Label>CPU 核数</Label>
                      <Input variant="secondary" placeholder="2" />
                    </TextField>
                    <TextField fullWidth value={memoryMb} onChange={setMemoryMb}>
                      <Label>内存 (MB)</Label>
                      <Input variant="secondary" placeholder="2048" />
                    </TextField>
                    <TextField fullWidth value={diskGb} onChange={setDiskGb}>
                      <Label>硬盘 (GB)</Label>
                      <Input variant="secondary" placeholder="40" />
                    </TextField>
                    <TextField fullWidth value={diskType} onChange={setDiskType}>
                      <Label>磁盘类型</Label>
                      <Input variant="secondary" placeholder="NVMe / SSD" />
                    </TextField>
                  </div>

                  <div className="grid gap-3 sm:grid-cols-3">
                    <TextField fullWidth value={bandwidthMbps} onChange={setBandwidthMbps}>
                      <Label>端口带宽 (Mbps)</Label>
                      <Input variant="secondary" placeholder="2500" />
                    </TextField>
                    <TextField fullWidth value={trafficLimitGb} onChange={setTrafficLimitGb}>
                      <Label>月流量 (GB，0=无限)</Label>
                      <Input variant="secondary" placeholder="1000" />
                    </TextField>
                    <TextField fullWidth value={trafficResetDay} onChange={setTrafficResetDay}>
                      <Label>流量重置日 (1-31)</Label>
                      <Input variant="secondary" placeholder="15" />
                    </TextField>
                  </div>

                  <TextField fullWidth value={panelUrl} onChange={setPanelUrl}>
                    <Label>控制面板 URL（可选）</Label>
                    <Input variant="secondary" placeholder="https://kiwivm.64clouds.com/" />
                  </TextField>
                </div>
              </>
            ) : null}

            {/* Section 4: Polymorphic Domain / SSL Profile */}
            {kind === "domain" || kind === "ssl" ? (
              <>
                <Separator isDecorative />
                <div className="flex flex-col gap-3">
                  <div className="flex items-center gap-1.5 text-xs font-semibold tracking-wider text-success uppercase">
                    <Globe className="size-3.5" />
                    域名 RDAP 与 TLS 证书自动同步配置
                  </div>

                  <div className="grid gap-3 sm:grid-cols-2">
                    <TextField fullWidth isRequired value={domainName} onChange={setDomainName}>
                      <Label>域名</Label>
                      <Input variant="secondary" placeholder="example.com" />
                    </TextField>
                    <TextField fullWidth value={registrar} onChange={setRegistrar}>
                      <Label>注册商</Label>
                      <Input variant="secondary" placeholder="Cloudflare / Porkbun / Namecheap" />
                    </TextField>
                  </div>

                  <div className="grid gap-3 sm:grid-cols-3">
                    <TextField fullWidth value={sslHost} onChange={setSslHost} className="sm:col-span-2">
                      <Label>SSL 检测主机（留空默认同域名）</Label>
                      <Input variant="secondary" placeholder="example.com" />
                    </TextField>
                    <TextField fullWidth value={sslPort} onChange={setSslPort}>
                      <Label>SSL 端口</Label>
                      <Input variant="secondary" placeholder="443" />
                    </TextField>
                  </div>

                  <TextField fullWidth value={nameserversRaw} onChange={setNameserversRaw}>
                    <Label>Nameservers（逗号分隔，可选）</Label>
                    <Input variant="secondary" placeholder="ns1.cloudflare.com, ns2.cloudflare.com" />
                  </TextField>

                  <div className="flex flex-wrap gap-6 rounded-xl border border-border bg-surface-secondary/40 px-3.5 py-2.5">
                    <Switch isSelected={autoSyncRdap} onChange={setAutoSyncRdap} size="sm">
                      <Switch.Content>
                        <Switch.Control>
                          <Switch.Thumb />
                        </Switch.Control>
                        自动同步 RDAP / WHOIS 到期日
                      </Switch.Content>
                    </Switch>
                    <Switch isSelected={autoSyncSsl} onChange={setAutoSyncSsl} size="sm">
                      <Switch.Content>
                        <Switch.Control>
                          <Switch.Thumb />
                        </Switch.Control>
                        自动检测 TLS 证书到期日
                      </Switch.Content>
                    </Switch>
                  </div>
                </div>
              </>
            ) : null}

            <Separator isDecorative />

            {/* Section 5: Links & Notes */}
            <div className="flex flex-col gap-3">
              <TextField fullWidth value={renewalUrl} onChange={setRenewalUrl}>
                <Label>续费管理链接（可选）</Label>
                <Input variant="secondary" placeholder="https://billing.example.com" />
              </TextField>
              <TextField fullWidth value={notes} onChange={setNotes}>
                <Label>备注</Label>
                <TextArea variant="secondary" rows={3} placeholder="记录账单邮箱、优惠码、合租说明等" />
              </TextField>
            </div>
          </Drawer.Body>

          <Drawer.Footer className="border-t border-border/60 pt-3">
            <Button slot="close" variant="secondary">
              取消
            </Button>
            <Button
              variant="primary"
              isPending={saveMutation.isPending}
              onPress={() => saveMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending && <Spinner color="current" size="sm" />}
                  {editingAsset ? "保存修改" : "创建资产"}
                </>
              )}
            </Button>
          </Drawer.Footer>
        </Drawer.Dialog>
      </Drawer.Content>
    </Drawer.Backdrop>
  );
}
