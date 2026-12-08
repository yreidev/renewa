import {
  Button,
  Card,
  Chip,
  Drawer,
  Input,
  Label,
  ListBox,
  NumberField,
  Select,
  Skeleton,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import type { NotificationChannelConfig, NotificationChannelType } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell, Plus, Send, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { formatDateTimeShort, NOTIFICATION_CHANNEL_LABELS } from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

const CHANNEL_TYPES: NotificationChannelType[] = [
  "telegram",
  "bark",
  "smtp",
  "wecom",
  "feishu",
  "ntfy",
  "webhook",
];

export function NotificationsSettingsPanel() {
  const queryClient = useQueryClient();

  const channelsQuery = useQuery({
    queryKey: queryKeys.notificationChannels,
    queryFn: () => api.listNotificationChannels(),
  });
  const rulesQuery = useQuery({
    queryKey: queryKeys.notificationRules,
    queryFn: () => api.getNotificationRules(),
  });
  const logsQuery = useQuery({
    queryKey: queryKeys.notificationLogs,
    queryFn: () => api.listNotificationLogs(),
  });

  // Channel creation drawer state
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [channelName, setChannelName] = useState("");
  const [channelType, setChannelType] = useState<NotificationChannelType>("telegram");
  const [enabled, setEnabled] = useState(true);

  // Per-channel fields
  const [tgToken, setTgToken] = useState("");
  const [tgChatId, setTgChatId] = useState("");
  const [barkUrl, setBarkUrl] = useState("https://api.day.app");
  const [barkKey, setBarkKey] = useState("");
  const [smtpHost, setSmtpHost] = useState("");
  const [smtpPort, setSmtpPort] = useState("465");
  const [smtpUser, setSmtpUser] = useState("");
  const [smtpPass, setSmtpPass] = useState("");
  const [smtpFrom, setSmtpFrom] = useState("");
  const [smtpTo, setSmtpTo] = useState("");
  const [webhookUrl, setWebhookUrl] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  const [ntfyUrl, setNtfyUrl] = useState("https://ntfy.sh");
  const [ntfyTopic, setNtfyTopic] = useState("");
  const [ntfyToken, setNtfyToken] = useState("");

  // Global rule state
  const globalRule =
    rulesQuery.data?.items.find((r) => !r.assetId) ?? rulesQuery.data?.items[0] ?? null;
  const [renewalDaysRaw, setRenewalDaysRaw] = useState("7, 3, 1, 0");
  const [cancelDaysRaw, setCancelDaysRaw] = useState("3, 2, 1, 0");
  const [failureThreshold, setFailureThreshold] = useState(3);
  const [windowStart, setWindowStart] = useState("08:00");
  const [windowEnd, setWindowEnd] = useState("22:00");
  const [notifyRecover, setNotifyRecover] = useState(true);
  const [ruleEnabled, setRuleEnabled] = useState(true);

  useEffect(() => {
    if (globalRule) {
      setRenewalDaysRaw(globalRule.renewalDaysBefore.join(", "));
      setCancelDaysRaw(globalRule.cancelByDaysBefore.join(", "));
      setFailureThreshold(globalRule.monitorFailureThreshold);
      setWindowStart(globalRule.allowedWindowStart ?? "08:00");
      setWindowEnd(globalRule.allowedWindowEnd ?? "22:00");
      setNotifyRecover(globalRule.notifyOnMonitorRecover);
      setRuleEnabled(globalRule.enabled);
    }
  }, [globalRule]);

  const createChannelMutation = useMutation({
    mutationFn: () => {
      if (!channelName.trim()) throw new Error("请填写渠道名称");
      let config: NotificationChannelConfig;
      switch (channelType) {
        case "telegram":
          config = {
            type: "telegram",
            botToken: tgToken.trim(),
            chatId: tgChatId.trim(),
            parseMode: "HTML",
          };
          break;
        case "bark":
          config = {
            type: "bark",
            serverUrl: barkUrl.trim() || "https://api.day.app",
            deviceKey: barkKey.trim(),
          };
          break;
        case "smtp":
          config = {
            type: "smtp",
            host: smtpHost.trim(),
            port: Number.parseInt(smtpPort, 10) || 465,
            secure: (Number.parseInt(smtpPort, 10) || 465) === 465,
            username: smtpUser.trim(),
            password: smtpPass,
            from: smtpFrom.trim() || smtpUser.trim(),
            to: smtpTo
              .split(/[,，]/)
              .map((s) => s.trim())
              .filter(Boolean),
          };
          break;
        case "wecom":
          config = { type: "wecom", webhookUrl: webhookUrl.trim() };
          break;
        case "feishu":
          config = {
            type: "feishu",
            webhookUrl: webhookUrl.trim(),
            secret: webhookSecret.trim() || undefined,
          };
          break;
        case "ntfy":
          config = {
            type: "ntfy",
            serverUrl: ntfyUrl.trim() || "https://ntfy.sh",
            topic: ntfyTopic.trim(),
            token: ntfyToken.trim() || undefined,
            priority: 3,
          };
          break;
        case "webhook":
          config = {
            type: "webhook",
            url: webhookUrl.trim(),
            method: "POST",
            secret: webhookSecret.trim() || undefined,
          };
          break;
      }
      return api.createNotificationChannel({ name: channelName.trim(), config, enabled });
    },
    onSuccess: () => {
      toast.success("通知渠道已加密保存");
      void queryClient.invalidateQueries({ queryKey: queryKeys.notificationChannels });
      setDrawerOpen(false);
      setChannelName("");
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "创建渠道失败"),
  });

  const testChannelMutation = useMutation({
    mutationFn: (id: string) => api.testNotificationChannel(id),
    onSuccess: (res) => {
      toast.success(res.message || res.responseSummary || "测试消息已发送");
      void queryClient.invalidateQueries({ queryKey: queryKeys.notificationLogs });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "测试发送失败"),
  });

  const deleteChannelMutation = useMutation({
    mutationFn: (id: string) => api.deleteNotificationChannel(id),
    onSuccess: () => {
      toast.info("渠道已删除");
      void queryClient.invalidateQueries({ queryKey: queryKeys.notificationChannels });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "删除失败"),
  });

  const saveRuleMutation = useMutation({
    mutationFn: () => {
      const parseDays = (raw: string) =>
        raw
          .split(/[,，\s]+/)
          .map((s) => Number.parseInt(s.trim(), 10))
          .filter((n) => Number.isInteger(n) && n >= 0);

      const channelIds = (channelsQuery.data?.items ?? [])
        .filter((c) => c.enabled)
        .map((c) => c.id);

      return api.saveNotificationRule({
        ...(globalRule?.id ? { id: globalRule.id } : {}),
        name: globalRule?.name ?? "全局默认提醒规则",
        assetId: null,
        renewalDaysBefore: parseDays(renewalDaysRaw),
        cancelByDaysBefore: parseDays(cancelDaysRaw),
        monitorFailureThreshold: Math.max(1, failureThreshold),
        notifyOnMonitorRecover: notifyRecover,
        allowedWindowStart: windowStart.trim() || null,
        allowedWindowEnd: windowEnd.trim() || null,
        channelIds,
        enabled: ruleEnabled,
      });
    },
    onSuccess: () => {
      toast.success("全局通知规则已保存");
      void queryClient.invalidateQueries({ queryKey: queryKeys.notificationRules });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "保存规则失败"),
  });

  const channels = channelsQuery.data?.items ?? [];
  const logs = logsQuery.data?.items ?? [];

  return (
    <div className="flex flex-col gap-5">
      {/* Channels */}
      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2">
          <div>
            <Card.Title className="flex items-center gap-2 text-sm">
              <Bell className="size-4 text-accent" />
              全渠道通知适配器（7 类渠道）
            </Card.Title>
            <Card.Description className="text-xs">
              所有 Token / 密钥均经 AES-256-GCM 加密存储，接口仅返回脱敏摘要
            </Card.Description>
          </div>
          <Button size="sm" variant="primary" onPress={() => setDrawerOpen(true)}>
            <Plus className="size-3.5" />
            添加通知渠道
          </Button>
        </Card.Header>
        <Card.Content className="flex flex-col gap-2.5">
          {channelsQuery.isLoading ? (
            <Skeleton className="h-20 rounded-xl" />
          ) : channels.length === 0 ? (
            <div className="rounded-xl border border-dashed border-border py-8 text-center text-xs text-muted">
              尚未配置通知渠道，支持 Telegram、Bark、SMTP、企微、飞书、ntfy 与自定义 Webhook。
            </div>
          ) : (
            channels.map((ch) => (
              <div
                key={ch.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-surface-secondary/40 px-4 py-3"
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-foreground">{ch.name}</span>
                    <Chip size="sm" variant="soft" color="accent">
                      {NOTIFICATION_CHANNEL_LABELS[ch.type]}
                    </Chip>
                    <Chip size="sm" variant="soft" color={ch.enabled ? "success" : "default"}>
                      {ch.enabled ? "已启用" : "已停用"}
                    </Chip>
                  </div>
                  <div className="mt-1 truncate font-mono text-[11px] text-muted">
                    {JSON.stringify(ch.maskedConfig)}
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  <Button
                    size="sm"
                    variant="secondary"
                    isPending={testChannelMutation.isPending && testChannelMutation.variables === ch.id}
                    onPress={() => testChannelMutation.mutate(ch.id)}
                  >
                    <Send className="size-3.5" />
                    测试发送
                  </Button>
                  <Button
                    isIconOnly
                    size="sm"
                    variant="ghost"
                    aria-label="删除渠道"
                    onPress={() => deleteChannelMutation.mutate(ch.id)}
                  >
                    <Trash2 className="size-3.5 text-danger" />
                  </Button>
                </div>
              </div>
            ))
          )}
        </Card.Content>
      </Card>

      {/* Global Rules */}
      <Card className="border border-border">
        <Card.Header>
          <Card.Title className="text-sm">全局提醒规则与免打扰窗口</Card.Title>
          <Card.Description className="text-xs">
            按设定天数自动发送续费提醒、试用到期退订提醒与离线告警（同一事件不会重复打扰）
          </Card.Description>
        </Card.Header>
        <Card.Content className="flex flex-col gap-4">
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <TextField fullWidth value={renewalDaysRaw} onChange={setRenewalDaysRaw}>
              <Label>到期提前提醒（天，逗号分隔）</Label>
              <Input variant="secondary" placeholder="7, 3, 1, 0" />
            </TextField>

            <TextField fullWidth value={cancelDaysRaw} onChange={setCancelDaysRaw}>
              <Label>试用到期提前提醒（天）</Label>
              <Input variant="secondary" placeholder="3, 2, 1, 0" />
            </TextField>

            <NumberField
              fullWidth
              variant="secondary"
              minValue={1}
              maxValue={20}
              value={failureThreshold}
              onChange={(v) => setFailureThreshold(Number.isFinite(v) && v ? v : 3)}
            >
              <Label>连续离线几次发送告警</Label>
              <NumberField.Group>
                <NumberField.DecrementButton />
                <NumberField.Input />
                <NumberField.IncrementButton />
              </NumberField.Group>
            </NumberField>

            <div className="grid grid-cols-2 gap-2">
              <TextField fullWidth value={windowStart} onChange={setWindowStart}>
                <Label>允许推送起</Label>
                <Input variant="secondary" placeholder="08:00" />
              </TextField>
              <TextField fullWidth value={windowEnd} onChange={setWindowEnd}>
                <Label>允许推送止</Label>
                <Input variant="secondary" placeholder="22:00" />
              </TextField>
            </div>
          </div>

          <div className="flex flex-wrap gap-6">
            <Switch isSelected={ruleEnabled} onChange={setRuleEnabled} size="sm">
              <Switch.Content>
                <Switch.Control>
                  <Switch.Thumb />
                </Switch.Control>
                启用全局自动提醒调度
              </Switch.Content>
            </Switch>
            <Switch isSelected={notifyRecover} onChange={setNotifyRecover} size="sm">
              <Switch.Content>
                <Switch.Control>
                  <Switch.Thumb />
                </Switch.Control>
                节点恢复在线时推送恢复通知
              </Switch.Content>
            </Switch>
          </div>
        </Card.Content>
        <Card.Footer className="justify-end border-t border-border/60 pt-3">
          <Button
            size="sm"
            variant="primary"
            isPending={saveRuleMutation.isPending}
            onPress={() => saveRuleMutation.mutate()}
          >
            {({ isPending }) => (
              <>
                {isPending && <Spinner color="current" size="sm" />}
                保存提醒规则
              </>
            )}
          </Button>
        </Card.Footer>
      </Card>

      {/* Logs */}
      <Card className="border border-border">
        <Card.Header>
          <Card.Title className="text-sm">最近投递日志（{logs.length}）</Card.Title>
        </Card.Header>
        <Card.Content>
          {logs.length === 0 ? (
            <div className="py-4 text-center text-xs text-muted">暂无通知投递记录</div>
          ) : (
            <div className="divide-y divide-border/60 rounded-xl border border-border">
              {logs.slice(0, 12).map((log) => (
                <div
                  key={log.id}
                  className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2 text-xs"
                >
                  <div className="flex items-center gap-2">
                    <Chip
                      size="sm"
                      variant="soft"
                      color={
                        log.status === "sent"
                          ? "success"
                          : log.status === "failed"
                            ? "danger"
                            : "default"
                      }
                    >
                      {log.status}
                    </Chip>
                    <span className="font-mono text-foreground">{log.eventType}</span>
                    {log.responseSummary ? (
                      <span className="max-w-md truncate text-muted">{log.responseSummary}</span>
                    ) : null}
                  </div>
                  <span className="text-muted tabular-nums">{formatDateTimeShort(log.sentAt)}</span>
                </div>
              ))}
            </div>
          )}
        </Card.Content>
      </Card>

      {/* Add Channel Drawer */}
      <Drawer.Backdrop isOpen={drawerOpen} onOpenChange={setDrawerOpen} variant="blur">
        <Drawer.Content placement="right">
          <Drawer.Dialog className="w-full max-w-full sm:w-[32rem] sm:max-w-[92vw]">
            <Drawer.CloseTrigger />
            <Drawer.Header>
              <Drawer.Heading>新增通知渠道</Drawer.Heading>
            </Drawer.Header>
            <Drawer.Body className="flex flex-col gap-4 py-3">
              <TextField fullWidth isRequired value={channelName} onChange={setChannelName}>
                <Label>渠道名称</Label>
                <Input variant="secondary" placeholder="如：我的 Telegram / 手机 Bark" />
              </TextField>

              <Select
                fullWidth
                variant="secondary"
                value={channelType}
                onChange={(v) => setChannelType(String(v ?? "telegram") as NotificationChannelType)}
              >
                <Label>渠道类型</Label>
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {CHANNEL_TYPES.map((t) => (
                      <ListBox.Item key={t} id={t} textValue={NOTIFICATION_CHANNEL_LABELS[t]}>
                        {NOTIFICATION_CHANNEL_LABELS[t]}
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>

              {channelType === "telegram" ? (
                <>
                  <TextField fullWidth isRequired value={tgToken} onChange={setTgToken}>
                    <Label>Bot Token</Label>
                    <Input type="password" variant="secondary" placeholder="123456:ABC-DEF..." />
                  </TextField>
                  <TextField fullWidth isRequired value={tgChatId} onChange={setTgChatId}>
                    <Label>Chat ID</Label>
                    <Input variant="secondary" placeholder="如：123456789" />
                  </TextField>
                </>
              ) : null}

              {channelType === "bark" ? (
                <>
                  <TextField fullWidth value={barkUrl} onChange={setBarkUrl}>
                    <Label>Bark 服务器 URL</Label>
                    <Input variant="secondary" placeholder="https://api.day.app" />
                  </TextField>
                  <TextField fullWidth isRequired value={barkKey} onChange={setBarkKey}>
                    <Label>Device Key</Label>
                    <Input type="password" variant="secondary" />
                  </TextField>
                </>
              ) : null}

              {channelType === "smtp" ? (
                <>
                  <div className="grid grid-cols-3 gap-2">
                    <TextField fullWidth isRequired value={smtpHost} onChange={setSmtpHost} className="col-span-2">
                      <Label>SMTP Host</Label>
                      <Input variant="secondary" placeholder="smtp.qq.com" />
                    </TextField>
                    <TextField fullWidth value={smtpPort} onChange={setSmtpPort}>
                      <Label>端口</Label>
                      <Input variant="secondary" placeholder="465" />
                    </TextField>
                  </div>
                  <TextField fullWidth isRequired value={smtpUser} onChange={setSmtpUser}>
                    <Label>账号</Label>
                    <Input variant="secondary" />
                  </TextField>
                  <TextField fullWidth isRequired value={smtpPass} onChange={setSmtpPass}>
                    <Label>密码 / 授权码</Label>
                    <Input type="password" variant="secondary" />
                  </TextField>
                  <TextField fullWidth value={smtpFrom} onChange={setSmtpFrom}>
                    <Label>发件人 From</Label>
                    <Input variant="secondary" placeholder="renewa@example.com" />
                  </TextField>
                  <TextField fullWidth isRequired value={smtpTo} onChange={setSmtpTo}>
                    <Label>收件人邮箱（逗号分隔）</Label>
                    <Input variant="secondary" placeholder="me@example.com" />
                  </TextField>
                </>
              ) : null}

              {channelType === "wecom" || channelType === "feishu" || channelType === "webhook" ? (
                <>
                  <TextField fullWidth isRequired value={webhookUrl} onChange={setWebhookUrl}>
                    <Label>Webhook URL</Label>
                    <Input variant="secondary" placeholder="https://..." />
                  </TextField>
                  {channelType !== "wecom" ? (
                    <TextField fullWidth value={webhookSecret} onChange={setWebhookSecret}>
                      <Label>签名密钥（可选）</Label>
                      <Input type="password" variant="secondary" />
                    </TextField>
                  ) : null}
                </>
              ) : null}

              {channelType === "ntfy" ? (
                <>
                  <TextField fullWidth value={ntfyUrl} onChange={setNtfyUrl}>
                    <Label>ntfy 服务器 URL</Label>
                    <Input variant="secondary" placeholder="https://ntfy.sh" />
                  </TextField>
                  <TextField fullWidth isRequired value={ntfyTopic} onChange={setNtfyTopic}>
                    <Label>Topic</Label>
                    <Input variant="secondary" placeholder="renewa-alerts" />
                  </TextField>
                  <TextField fullWidth value={ntfyToken} onChange={setNtfyToken}>
                    <Label>访问 Token（可选）</Label>
                    <Input type="password" variant="secondary" />
                  </TextField>
                </>
              ) : null}

              <Switch isSelected={enabled} onChange={setEnabled} size="sm">
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                  创建后立即启用
                </Switch.Content>
              </Switch>
            </Drawer.Body>
            <Drawer.Footer>
              <Button slot="close" variant="secondary">
                取消
              </Button>
              <Button
                variant="primary"
                isPending={createChannelMutation.isPending}
                onPress={() => createChannelMutation.mutate()}
              >
                {({ isPending }) => (
                  <>
                    {isPending && <Spinner color="current" size="sm" />}
                    保存渠道
                  </>
                )}
              </Button>
            </Drawer.Footer>
          </Drawer.Dialog>
        </Drawer.Content>
      </Drawer.Backdrop>
    </div>
  );
}
