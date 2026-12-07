import {
  Button,
  Card,
  Chip,
  EmptyState,
  Skeleton,
  Spinner,
  Switch,
  toast,
} from "@heroui/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Activity, Edit3, Play, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { PulseBarSvg } from "@/components/charts/PulseBarSvg";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { MonitorEditorDrawer } from "@/components/pulse/MonitorEditorDrawer";
import { api } from "@/lib/api";
import { formatDateTimeShort, MONITOR_STATE_META } from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";
import type { MonitorEnriched } from "@/lib/types";

export function PulsePage() {
  const queryClient = useQueryClient();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editingMonitor, setEditingMonitor] = useState<MonitorEnriched | null>(null);
  const [deletingMonitor, setDeletingMonitor] = useState<MonitorEnriched | null>(null);

  const monitorsQuery = useQuery({
    queryKey: queryKeys.monitors,
    queryFn: () => api.listMonitors(),
    refetchInterval: 30_000,
  });

  const checkMutation = useMutation({
    mutationFn: (id: string) => api.checkMonitorNow(id),
    onSuccess: () => {
      toast.success("已完成一次即时拨测");
      void queryClient.invalidateQueries({ queryKey: queryKeys.monitors });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "拨测失败"),
  });

  const toggleMutation = useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      api.updateMonitor(id, { enabled }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.monitors });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "更新状态失败"),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.deleteMonitor(id),
    onSuccess: () => {
      toast.info("拨测任务已删除");
      setDeletingMonitor(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.monitors });
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "删除失败"),
  });

  const items = monitorsQuery.data?.items ?? [];
  const upCount = items.filter((m) => m.currentState === "up").length;
  const downCount = items.filter((m) => m.currentState === "down").length;
  const latencySamples = items
    .map((m) => m.avgLatencyMs)
    .filter((v): v is number => typeof v === "number");
  const avgLatency =
    latencySamples.length > 0
      ? Math.round(latencySamples.reduce((a, b) => a + b, 0) / latencySamples.length)
      : null;

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">Pulse 在线拨测</h1>
          <p className="mt-0.5 text-xs text-muted">
            确定性 HTTP(S) / TCP 定时心跳监测，内置出站 SSRF 防护与离线告警联动
          </p>
        </div>
        <Button
          size="sm"
          variant="primary"
          onPress={() => {
            setEditingMonitor(null);
            setDrawerOpen(true);
          }}
        >
          <Plus className="size-3.5" />
          新建拨测任务
        </Button>
      </div>

      {/* Summary KPIs */}
      <div className="grid gap-3 sm:grid-cols-4">
        <Card className="border border-border">
          <Card.Content className="py-3.5">
            <div className="text-xs text-muted">总监控项</div>
            <div className="mt-1 text-2xl font-bold tabular-nums text-foreground">{items.length}</div>
          </Card.Content>
        </Card>
        <Card className="border border-border">
          <Card.Content className="py-3.5">
            <div className="text-xs text-muted">当前在线</div>
            <div className="mt-1 text-2xl font-bold tabular-nums text-success-soft-foreground">
              {upCount}
            </div>
          </Card.Content>
        </Card>
        <Card className="border border-border">
          <Card.Content className="py-3.5">
            <div className="text-xs text-muted">当前离线</div>
            <div className="mt-1 text-2xl font-bold tabular-nums text-danger-soft-foreground">
              {downCount}
            </div>
          </Card.Content>
        </Card>
        <Card className="border border-border">
          <Card.Content className="py-3.5">
            <div className="text-xs text-muted">全局平均延迟</div>
            <div className="mt-1 text-2xl font-bold tabular-nums text-foreground">
              {avgLatency !== null ? `${avgLatency} ms` : "--"}
            </div>
          </Card.Content>
        </Card>
      </div>

      {/* Monitors List */}
      {monitorsQuery.isLoading ? (
        <div className="grid gap-4">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-36 rounded-2xl" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <Card className="border border-border py-14">
          <EmptyState className="flex flex-col items-center justify-center gap-2 text-center">
            <Activity className="size-8 text-muted" />
            <div className="text-sm font-medium text-foreground">暂无在线拨测任务</div>
            <p className="text-xs text-muted">
              添加你的 VPS TCP 端口或站点 HTTPS 地址，实时记录心跳脉冲条与 24h 可用率。
            </p>
          </EmptyState>
        </Card>
      ) : (
        <div className="flex flex-col gap-4">
          {items.map((mon) => {
            const st = MONITOR_STATE_META[mon.currentState];
            const isChecking = checkMutation.isPending && checkMutation.variables === mon.id;
            return (
              <Card key={mon.id} className="border border-border">
                <Card.Header className="flex flex-row flex-wrap items-start justify-between gap-3 pb-2">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <Chip size="sm" variant="soft" color={st.color}>
                        {st.label}
                      </Chip>
                      <h2 className="text-base font-semibold text-foreground">{mon.name}</h2>
                      <Chip size="sm" variant="secondary" color="default">
                        {mon.type.toUpperCase()}
                      </Chip>
                      {mon.assetId ? (
                        <Link
                          to="/assets/$assetId"
                          params={{ assetId: mon.assetId }}
                          className="text-xs text-accent hover:underline"
                        >
                          关联：{mon.assetName || "查看资产"}
                        </Link>
                      ) : null}
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-3 text-xs text-muted">
                      <span className="font-mono">{mon.target}</span>
                      <span>间隔 {mon.intervalSeconds}s</span>
                      <span>上次检测：{formatDateTimeShort(mon.lastCheckedAt)}</span>
                      {mon.consecutiveFailures > 0 ? (
                        <span className="font-medium text-danger">
                          连续失败 {mon.consecutiveFailures} 次
                        </span>
                      ) : null}
                    </div>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <div className="mr-2 flex items-center gap-3 text-xs tabular-nums">
                      <span>
                        24h{" "}
                        <strong className="text-success-soft-foreground">
                          {mon.uptime24h !== null ? `${mon.uptime24h.toFixed(2)}%` : "--"}
                        </strong>
                      </span>
                      <span>
                        均延{" "}
                        <strong className="text-foreground">
                          {mon.avgLatencyMs !== null ? `${Math.round(mon.avgLatencyMs)} ms` : "--"}
                        </strong>
                      </span>
                    </div>

                    <Switch
                      size="sm"
                      aria-label={`启停 ${mon.name}`}
                      isSelected={mon.enabled}
                      onChange={(enabled) => toggleMutation.mutate({ id: mon.id, enabled })}
                    >
                      <Switch.Content>
                        <Switch.Control>
                          <Switch.Thumb />
                        </Switch.Control>
                      </Switch.Content>
                    </Switch>

                    <Button
                      size="sm"
                      variant="secondary"
                      isPending={isChecking}
                      onPress={() => checkMutation.mutate(mon.id)}
                    >
                      {({ isPending }) => (
                        <>
                          {isPending ? <Spinner color="current" size="sm" /> : <Play className="size-3.5" />}
                          立即拨测
                        </>
                      )}
                    </Button>

                    <Button
                      isIconOnly
                      size="sm"
                      variant="ghost"
                      aria-label="编辑监控"
                      onPress={() => {
                        setEditingMonitor(mon);
                        setDrawerOpen(true);
                      }}
                    >
                      <Edit3 className="size-3.5" />
                    </Button>

                    <Button
                      isIconOnly
                      size="sm"
                      variant="ghost"
                      aria-label="删除监控"
                      onPress={() => setDeletingMonitor(mon)}
                    >
                      <Trash2 className="size-3.5 text-danger" />
                    </Button>
                  </div>
                </Card.Header>

                <Card.Content className="pt-1">
                  <PulseBarSvg heartbeats={mon.heartbeats} slots={48} height={28} />
                </Card.Content>
              </Card>
            );
          })}
        </div>
      )}

      <MonitorEditorDrawer
        isOpen={drawerOpen}
        onOpenChange={setDrawerOpen}
        editingMonitor={editingMonitor}
      />

      <ConfirmDialog
        isOpen={Boolean(deletingMonitor)}
        onOpenChange={(o) => !o && setDeletingMonitor(null)}
        title="确认删除拨测监控？"
        description={`将删除「${deletingMonitor?.name ?? ""}」及其历史心跳记录。`}
        confirmLabel="确认删除"
        status="danger"
        isPending={deleteMutation.isPending}
        onConfirm={() => {
          if (deletingMonitor) deleteMutation.mutate(deletingMonitor.id);
        }}
      />
    </div>
  );
}
