import {
  Button,
  Card,
  Chip,
  Input,
  Label,
  ListBox,
  Select,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import type { ImportPreviewResult, ImportSourceFormat, ShareLink } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarDays, Download, ExternalLink, Globe, Plus, Trash2, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { CopyButton } from "@/components/common/CopyButton";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";

function getShareUrl(link: ShareLink): string {
  const origin = window.location.origin;
  if (link.type === "status_wall") return `${origin}/s/${link.token}`;
  if (link.type === "vps_card") return `${origin}/card/${link.token}`;
  return `${origin}/api/public/ical/${link.token}/renewals.ics`;
}

export function SharesAndDataPanel() {
  const queryClient = useQueryClient();
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const sharesQuery = useQuery({
    queryKey: queryKeys.shares,
    queryFn: () => api.listShares(),
  });

  // Quick create wall / ical
  const [wallTitle, setWallTitle] = useState("我的数字资产状态墙");
  const [hideAmounts, setHideAmounts] = useState(true);
  const [hideIp, setHideIp] = useState(true);
  const [showPulse, setShowPulse] = useState(true);

  // Import state
  const [importFormat, setImportFormat] = useState<ImportSourceFormat>("renewa");
  const [rawImportPayload, setRawImportPayload] = useState<unknown>(null);
  const [importFileName, setImportFileName] = useState("");
  const [preview, setPreview] = useState<ImportPreviewResult | null>(null);

  const createShareMutation = useMutation({
    mutationFn: (type: "status_wall" | "ical") =>
      api.createShare({
        type,
        enabled: true,
        config: {
          title: type === "status_wall" ? wallTitle.trim() || "公开状态墙" : "Renewa 续费日历订阅",
          hideAmounts,
          hideIpAddresses: hideIp,
          showPulseBars: showPulse,
        },
      }),
    onSuccess: (_, type) => {
      toast.success(type === "ical" ? "已生成 iCal 订阅令牌" : "已创建公开脱敏状态墙");
      void queryClient.invalidateQueries({ queryKey: queryKeys.shares });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "创建分享链接失败"),
  });

  const deleteShareMutation = useMutation({
    mutationFn: (id: string) => api.deleteShare(id),
    onSuccess: () => {
      toast.info("分享链接已撤销");
      void queryClient.invalidateQueries({ queryKey: queryKeys.shares });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "撤销失败"),
  });

  const exportMutation = useMutation({
    mutationFn: () => api.exportData(),
    onSuccess: (bundle) => {
      const blob = new Blob([JSON.stringify(bundle, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `renewa-export-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(url);
      toast.success(`已导出 ${bundle.assets.length} 条资产记录`);
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "导出失败"),
  });

  const previewImportMutation = useMutation({
    mutationFn: ({ format, payload }: { format: ImportSourceFormat; payload: unknown }) =>
      api.importData({ format, payload, dryRun: true, skipDuplicates: true }),
    onSuccess: (res) => {
      setPreview(res);
      toast.info(`解析完成：可导入 ${res.readyToImport} 项（重复跳过 ${res.duplicateCount} 项）`);
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "解析导入文件失败"),
  });

  const commitImportMutation = useMutation({
    mutationFn: () =>
      api.importData({
        format: importFormat,
        payload: rawImportPayload,
        dryRun: false,
        skipDuplicates: true,
      }),
    onSuccess: (res) => {
      toast.success(`成功导入 ${res.importedCount ?? res.readyToImport} 项资产`);
      setPreview(null);
      setRawImportPayload(null);
      setImportFileName("");
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["calendar"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "导入失败"),
  });

  const handleSelectFile = async (file: File) => {
    try {
      const text = await file.text();
      const parsed = JSON.parse(text) as unknown;
      setRawImportPayload(parsed);
      setImportFileName(file.name);
      previewImportMutation.mutate({ format: importFormat, payload: parsed });
    } catch {
      toast.danger("文件不是有效的 JSON 格式");
    }
  };

  const shares = sharesQuery.data?.items ?? [];

  return (
    <div className="flex flex-col gap-5">
      {/* Public Status Wall & iCal & VPS Cards */}
      <Card className="border border-border">
        <Card.Header>
          <Card.Title className="flex items-center gap-2 text-sm">
            <Globe className="size-4 text-accent" />
            公开分享页与 iCal 日历订阅
          </Card.Title>
          <Card.Description className="text-xs">
            管理脱敏公开状态墙（/s/:slug）、单台 VPS 出机名片（/card/:slug）与只读 .ics 续费日历订阅
          </Card.Description>
        </Card.Header>

        <Card.Content className="flex flex-col gap-4">
          <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface-secondary/40 p-3.5">
            <TextField fullWidth value={wallTitle} onChange={setWallTitle}>
              <Label>新状态墙标题</Label>
              <Input variant="secondary" />
            </TextField>

            <div className="flex flex-wrap gap-5">
              <Switch isSelected={hideAmounts} onChange={setHideAmounts} size="sm">
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                  隐藏金额
                </Switch.Content>
              </Switch>
              <Switch isSelected={hideIp} onChange={setHideIp} size="sm">
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                  脱敏隐藏 IP
                </Switch.Content>
              </Switch>
              <Switch isSelected={showPulse} onChange={setShowPulse} size="sm">
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                  展示 Pulse 心跳脉冲条
                </Switch.Content>
              </Switch>
            </div>

            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="primary"
                isPending={createShareMutation.isPending && createShareMutation.variables === "status_wall"}
                onPress={() => createShareMutation.mutate("status_wall")}
              >
                <Plus className="size-3.5" />
                生成公开状态墙
              </Button>
              <Button
                size="sm"
                variant="secondary"
                isPending={createShareMutation.isPending && createShareMutation.variables === "ical"}
                onPress={() => createShareMutation.mutate("ical")}
              >
                <CalendarDays className="size-3.5" />
                生成 iCal (.ics) 订阅源
              </Button>
            </div>
          </div>

          {shares.length === 0 ? (
            <div className="rounded-xl border border-dashed border-border py-6 text-center text-xs text-muted">
              暂无已创建的公开链接。VPS 出机名片可在资产列表或 VPS 详情页一键生成。
            </div>
          ) : (
            <div className="flex flex-col gap-2.5">
              {shares.map((link) => {
                const url = getShareUrl(link);
                const typeLabel =
                  link.type === "status_wall"
                    ? "公开状态墙"
                    : link.type === "vps_card"
                      ? "VPS 出机名片"
                      : "iCal 日历订阅";
                return (
                  <div
                    key={link.id}
                    className="flex flex-col gap-2 rounded-xl border border-border bg-surface-secondary/30 p-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <Chip size="sm" variant="soft" color="accent">
                          {typeLabel}
                        </Chip>
                        <span className="text-sm font-medium text-foreground">
                          {link.config.title || typeLabel}
                        </span>
                      </div>
                      <div className="flex items-center gap-1">
                        {link.type !== "ical" ? (
                          <Button
                            isIconOnly
                            size="sm"
                            variant="ghost"
                            aria-label="新标签打开"
                            onPress={() => window.open(url, "_blank", "noopener,noreferrer")}
                          >
                            <ExternalLink className="size-3.5" />
                          </Button>
                        ) : null}
                        <CopyButton value={url} label="复制链接" successMessage="已复制公开链接" />
                        <Button
                          isIconOnly
                          size="sm"
                          variant="ghost"
                          aria-label="撤销链接"
                          onPress={() => deleteShareMutation.mutate(link.id)}
                        >
                          <Trash2 className="size-3.5 text-danger" />
                        </Button>
                      </div>
                    </div>
                    <div className="truncate font-mono text-[11px] text-muted">{url}</div>
                  </div>
                );
              })}
            </div>
          )}
        </Card.Content>
      </Card>

      {/* JSON Export & Wallos / Renewlet Import */}
      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2">
          <div>
            <Card.Title className="text-sm">数据迁移：JSON 导出与导入（兼容 Wallos / Renewlet）</Card.Title>
            <Card.Description className="text-xs">
              支持导出标准 Renewa 备份包，或从 Wallos / Renewlet 导出的 JSON 文件一键迁移
            </Card.Description>
          </div>
          <Button
            size="sm"
            variant="secondary"
            isPending={exportMutation.isPending}
            onPress={() => exportMutation.mutate()}
          >
            {({ isPending }) => (
              <>
                {isPending ? <Spinner color="current" size="sm" /> : <Download className="size-3.5" />}
                导出 Renewa JSON
              </>
            )}
          </Button>
        </Card.Header>

        <Card.Content className="flex flex-col gap-4">
          <div className="flex flex-wrap items-end gap-3">
            <Select
              variant="secondary"
              className="w-56"
              value={importFormat}
              onChange={(v) => setImportFormat(String(v ?? "renewa") as ImportSourceFormat)}
            >
              <Label>导入文件格式</Label>
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  <ListBox.Item id="renewa" textValue="Renewa 原生 JSON">
                    Renewa 原生 JSON
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                  <ListBox.Item id="wallos" textValue="Wallos 导出 JSON">
                    Wallos 导出 JSON
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                  <ListBox.Item id="renewlet" textValue="Renewlet 导出 JSON">
                    Renewlet 导出 JSON
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                </ListBox>
              </Select.Popover>
            </Select>

            <input
              ref={fileInputRef}
              type="file"
              accept="application/json,.json"
              className="hidden"
              onChange={(e) => {
                const file = e.target.files?.[0];
                if (file) void handleSelectFile(file);
                e.target.value = "";
              }}
            />

            <Button
              size="sm"
              variant="primary"
              className="h-9"
              isPending={previewImportMutation.isPending}
              onPress={() => fileInputRef.current?.click()}
            >
              <Upload className="size-3.5" />
              选择 JSON 并预览
            </Button>

            {importFileName ? (
              <span className="text-xs text-muted">已选文件：{importFileName}</span>
            ) : null}
          </div>

          {preview ? (
            <div className="flex flex-col gap-3 rounded-xl border border-accent/40 bg-accent-soft/15 p-4 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="font-semibold text-foreground">
                  解析完成：共 {preview.totalParsed} 项 · 准备导入 {preview.readyToImport} 项 · 跳过重复{" "}
                  {preview.duplicateCount} 项
                </div>
                <Button
                  size="sm"
                  variant="primary"
                  isDisabled={preview.readyToImport === 0}
                  isPending={commitImportMutation.isPending}
                  onPress={() => commitImportMutation.mutate()}
                >
                  确认写入 {preview.readyToImport} 项资产
                </Button>
              </div>
              {preview.errors.length > 0 ? (
                <div className="rounded-lg bg-danger-soft/30 p-2 text-danger-soft-foreground">
                  {preview.errors.slice(0, 5).map((e, i) => (
                    <div key={i}>
                      第 {e.index + 1} 项 {e.name ? `(${e.name})` : ""}：{e.message}
                    </div>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
        </Card.Content>
      </Card>
    </div>
  );
}
