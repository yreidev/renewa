import {
  Button,
  Description,
  Drawer,
  Input,
  Label,
  ListBox,
  NumberField,
  Select,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import type { MonitorType } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity } from "lucide-react";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";
import type { MonitorEnriched } from "@/lib/types";

interface MonitorEditorDrawerProps {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  editingMonitor: MonitorEnriched | null;
  presetAssetId?: string | null;
}

export function MonitorEditorDrawer({
  isOpen,
  onOpenChange,
  editingMonitor,
  presetAssetId,
}: MonitorEditorDrawerProps) {
  const queryClient = useQueryClient();

  const [name, setName] = useState("");
  const [type, setType] = useState<MonitorType>("http");
  const [target, setTarget] = useState("");
  const [assetId, setAssetId] = useState<string>("__none__");
  const [intervalSeconds, setIntervalSeconds] = useState(300);
  const [timeoutMs, setTimeoutMs] = useState(5000);
  const [expectedStatus, setExpectedStatus] = useState(200);
  const [enabled, setEnabled] = useState(true);

  const assetsQuery = useQuery({
    queryKey: queryKeys.assets(),
    queryFn: () => api.listAssets(),
    enabled: isOpen,
    staleTime: 30_000,
  });

  useEffect(() => {
    if (!isOpen) return;
    if (editingMonitor) {
      setName(editingMonitor.name);
      setType(editingMonitor.type);
      setTarget(editingMonitor.target);
      setAssetId(editingMonitor.assetId ?? "__none__");
      setIntervalSeconds(editingMonitor.intervalSeconds);
      setTimeoutMs(editingMonitor.timeoutMs);
      setExpectedStatus(editingMonitor.expectedStatus ?? 200);
      setEnabled(editingMonitor.enabled);
    } else {
      setName("");
      setType("http");
      setTarget("");
      setAssetId(presetAssetId ?? "__none__");
      setIntervalSeconds(300);
      setTimeoutMs(5000);
      setExpectedStatus(200);
      setEnabled(true);
    }
  }, [isOpen, editingMonitor, presetAssetId]);

  const saveMutation = useMutation({
    mutationFn: () => {
      if (!name.trim()) throw new Error("请填写监控名称");
      if (!target.trim()) throw new Error("请填写监控目标");
      const payload = {
        name: name.trim(),
        type,
        target: target.trim(),
        assetId: assetId === "__none__" ? null : assetId,
        intervalSeconds: Math.max(30, intervalSeconds),
        timeoutMs: Math.max(500, timeoutMs),
        expectedStatus: type === "http" ? expectedStatus : null,
        enabled,
      };
      if (editingMonitor) {
        return api.updateMonitor(editingMonitor.id, payload);
      }
      return api.createMonitor(payload);
    },
    onSuccess: () => {
      toast.success(editingMonitor ? "拨测监控已更新" : "拨测监控已创建");
      void queryClient.invalidateQueries({ queryKey: queryKeys.monitors });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      onOpenChange(false);
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "保存监控失败"),
  });

  return (
    <Drawer.Backdrop isOpen={isOpen} onOpenChange={onOpenChange} variant="blur">
      <Drawer.Content placement="right">
        <Drawer.Dialog className="w-full sm:w-[32rem] sm:max-w-[92vw]">
          <Drawer.CloseTrigger />
          <Drawer.Header className="border-b border-border/60 pb-3">
            <Drawer.Heading className="flex items-center gap-2 text-base">
              <Activity className="size-4 text-accent" />
              {editingMonitor ? `编辑拨测 · ${editingMonitor.name}` : "新建 Pulse 在线拨测"}
            </Drawer.Heading>
          </Drawer.Header>

          <Drawer.Body className="flex flex-col gap-4 py-4">
            <TextField fullWidth isRequired value={name} onChange={setName}>
              <Label>监控名称</Label>
              <Input variant="secondary" placeholder="如：东京 CN2 SSH 端口 / 博客 HTTPS" />
            </TextField>

            <div className="grid gap-3 sm:grid-cols-2">
              <Select
                fullWidth
                variant="secondary"
                value={type}
                onChange={(v) => setType(String(v ?? "http") as MonitorType)}
              >
                <Label>拨测协议</Label>
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item id="http" textValue="HTTP / HTTPS">
                      HTTP / HTTPS 状态检测
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                    <ListBox.Item id="tcp" textValue="TCP 端口">
                      TCP 端口连通性
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  </ListBox>
                </Select.Popover>
              </Select>

              <Select
                fullWidth
                variant="secondary"
                value={assetId}
                onChange={(v) => setAssetId(String(v ?? "__none__"))}
              >
                <Label>关联资产（可选）</Label>
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item id="__none__" textValue="独立监控">
                      不关联（独立监控）
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                    {(assetsQuery.data?.items ?? []).map((a) => (
                      <ListBox.Item key={a.id} id={a.id} textValue={a.name}>
                        {a.name}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
            </div>

            <TextField fullWidth isRequired value={target} onChange={setTarget}>
              <Label>{type === "http" ? "目标 URL" : "目标主机与端口 (host:port)"}</Label>
              <Input
                variant="secondary"
                placeholder={type === "http" ? "https://example.com/health" : "198.51.100.42:22"}
              />
              <Description>
                默认启用出站 SSRF 防护，拦截回环及私网网段地址
              </Description>
            </TextField>

            <div className="grid gap-3 sm:grid-cols-2">
              <NumberField
                fullWidth
                variant="secondary"
                minValue={30}
                maxValue={86400}
                step={30}
                value={intervalSeconds}
                onChange={(v) => setIntervalSeconds(Number.isFinite(v) && v ? v : 300)}
              >
                <Label>拨测间隔（秒）</Label>
                <NumberField.Group>
                  <NumberField.DecrementButton />
                  <NumberField.Input />
                  <NumberField.IncrementButton />
                </NumberField.Group>
              </NumberField>

              <NumberField
                fullWidth
                variant="secondary"
                minValue={500}
                maxValue={60000}
                step={500}
                value={timeoutMs}
                onChange={(v) => setTimeoutMs(Number.isFinite(v) && v ? v : 5000)}
              >
                <Label>超时时间（ms）</Label>
                <NumberField.Group>
                  <NumberField.DecrementButton />
                  <NumberField.Input />
                  <NumberField.IncrementButton />
                </NumberField.Group>
              </NumberField>
            </div>

            {type === "http" ? (
              <NumberField
                fullWidth
                variant="secondary"
                minValue={100}
                maxValue={599}
                value={expectedStatus}
                onChange={(v) => setExpectedStatus(Number.isFinite(v) && v ? v : 200)}
              >
                <Label>期望 HTTP 状态码</Label>
                <NumberField.Group>
                  <NumberField.DecrementButton />
                  <NumberField.Input />
                  <NumberField.IncrementButton />
                </NumberField.Group>
              </NumberField>
            ) : null}

            <div className="rounded-xl border border-border bg-surface-secondary/40 px-3.5 py-2.5">
              <Switch isSelected={enabled} onChange={setEnabled} size="sm">
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                  启用该拨测任务（连续失败自动触发离线告警与吃灰检测）
                </Switch.Content>
              </Switch>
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
                  {editingMonitor ? "保存更改" : "立即创建"}
                </>
              )}
            </Button>
          </Drawer.Footer>
        </Drawer.Dialog>
      </Drawer.Content>
    </Drawer.Backdrop>
  );
}
