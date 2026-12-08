import {
  Button,
  Card,
  Chip,
  Drawer,
  Input,
  Label,
  ListBox,
  Select,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import type { MailSourceType, TelegramBindTokenResponse } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Mail, Plus, RefreshCw, Trash2, Unlink } from "lucide-react";
import { useEffect, useState } from "react";
import { CopyButton } from "@/components/common/CopyButton";
import { api } from "@/lib/api";
import { formatDateTimeShort } from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

export function IntegrationsSettingsPanel() {
  const queryClient = useQueryClient();

  const mailQuery = useQuery({
    queryKey: queryKeys.mailSources,
    queryFn: () => api.listMailSources(),
  });
  const tgQuery = useQuery({
    queryKey: queryKeys.telegram,
    queryFn: () => api.getTelegramIntegration(),
  });

  // Telegram Bot config state
  const [tgToken, setTgToken] = useState("");
  const [tgMode, setTgMode] = useState<"polling" | "webhook">("polling");
  const [tgWebhookBaseUrl, setTgWebhookBaseUrl] = useState("");
  const [tgEnabled, setTgEnabled] = useState(true);
  const [bindToken, setBindToken] = useState<TelegramBindTokenResponse | null>(null);

  useEffect(() => {
    if (tgQuery.data) {
      setTgMode(tgQuery.data.mode ?? "polling");
      setTgEnabled(tgQuery.data.enabled ?? false);
    }
  }, [tgQuery.data]);

  // Mail source creation drawer
  const [mailDrawerOpen, setMailDrawerOpen] = useState(false);
  const [mailType, setMailType] = useState<MailSourceType>("imap");
  const [mailName, setMailName] = useState("");
  const [imapHost, setImapHost] = useState("");
  const [imapPort, setImapPort] = useState("993");
  const [imapUser, setImapUser] = useState("");
  const [imapPass, setImapPass] = useState("");
  const [imapMailbox, setImapMailbox] = useState("INBOX");
  const [webhookSecret, setWebhookSecret] = useState(() =>
    `rnw_${Math.random().toString(36).slice(2)}${Math.random().toString(36).slice(2)}`.slice(0, 28),
  );

  const saveTgMutation = useMutation({
    mutationFn: () =>
      api.saveTelegramConfig({
        botToken: tgToken.trim() || undefined,
        mode: tgMode,
        webhookBaseUrl: tgWebhookBaseUrl.trim() || undefined,
        enabled: tgEnabled,
      }),
    onSuccess: () => {
      toast.success("Telegram Bot 双向配置已更新");
      setTgToken("");
      void queryClient.invalidateQueries({ queryKey: queryKeys.telegram });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "保存 Telegram 配置失败"),
  });

  const bindCodeMutation = useMutation({
    mutationFn: () => api.createTelegramBindCode(),
    onSuccess: (res) => {
      setBindToken(res);
      toast.success("已生成一次性绑定码，请发送至 Bot");
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "生成绑定码失败"),
  });

  const unbindTgMutation = useMutation({
    mutationFn: () => api.unbindTelegram(),
    onSuccess: () => {
      toast.info("已解除 Telegram 账号绑定");
      setBindToken(null);
      void queryClient.invalidateQueries({ queryKey: queryKeys.telegram });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "解绑失败"),
  });

  const createMailMutation = useMutation({
    mutationFn: () => {
      if (!mailName.trim()) throw new Error("请填写邮箱源名称");
      if (mailType === "imap") {
        return api.createMailSource({
          name: mailName.trim(),
          enabled: true,
          config: {
            type: "imap",
            host: imapHost.trim(),
            port: Number.parseInt(imapPort, 10) || 993,
            secure: true,
            username: imapUser.trim(),
            password: imapPass,
            mailbox: imapMailbox.trim() || "INBOX",
            senderFilter: [],
            subjectKeywords: ["invoice", "receipt", "renewal", "billing", "账单", "续费"],
            pollIntervalMinutes: 30,
          },
        });
      }
      return api.createMailSource({
        name: mailName.trim(),
        enabled: true,
        config: {
          type: "webhook",
          webhookSecret: webhookSecret.trim(),
          allowedSenders: [],
        },
      });
    },
    onSuccess: () => {
      toast.success("账单邮件源已添加");
      void queryClient.invalidateQueries({ queryKey: queryKeys.mailSources });
      setMailDrawerOpen(false);
      setMailName("");
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "添加邮箱源失败"),
  });

  const pollMailMutation = useMutation({
    mutationFn: (id: string) => api.pollMailSource(id),
    onSuccess: (res) => {
      toast.success(
        res.message ||
          `拉取完成，新增 ${res.createdProposals ?? 0} 条待确认账单提案`,
      );
      void queryClient.invalidateQueries({ queryKey: queryKeys.mailSources });
      void queryClient.invalidateQueries({ queryKey: ["inbox"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "IMAP 立即拉取失败"),
  });

  const deleteMailMutation = useMutation({
    mutationFn: (id: string) => api.deleteMailSource(id),
    onSuccess: () => {
      toast.info("邮件源已删除");
      void queryClient.invalidateQueries({ queryKey: queryKeys.mailSources });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "删除失败"),
  });

  const tgState = tgQuery.data;
  const mailSources = mailQuery.data?.items ?? [];

  return (
    <div className="flex flex-col gap-5">
      {/* Telegram Bidirectional Bot */}
      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2">
          <div>
            <Card.Title className="flex items-center gap-2 text-sm">
              <Bot className="size-4 text-accent" />
              Telegram Bot 双向交互与转发录入
            </Card.Title>
            <Card.Description className="text-xs">
              转发买鸡消息/付款截图至 Bot 自动解析并推送带 ✅ 确认入库 / ❌ 忽略 内联按钮的卡片，支持 /upcoming 与 /vps 查账
            </Card.Description>
          </div>
          <Chip size="sm" variant="soft" color={tgState?.binding ? "success" : "default"}>
            {tgState?.binding
              ? `已绑定 ${tgState.binding.telegramUsername ? `@${tgState.binding.telegramUsername}` : tgState.binding.chatId}`
              : "未绑定 Chat"}
          </Chip>
        </Card.Header>

        <Card.Content className="flex flex-col gap-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <TextField fullWidth value={tgToken} onChange={setTgToken}>
              <Label>Telegram Bot Token（留空保持已有密钥）</Label>
              <Input
                type="password"
                variant="secondary"
                placeholder={tgState?.maskedBotToken || "123456:ABC..."}
              />
            </TextField>

            <Select
              fullWidth
              variant="secondary"
              value={tgMode}
              onChange={(v) => setTgMode(String(v ?? "polling") as "polling" | "webhook")}
            >
              <Label>运行模式</Label>
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  <ListBox.Item id="polling" textValue="Long Polling">
                    Long Polling（家庭内网推荐，免公网域名）
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                  <ListBox.Item id="webhook" textValue="Webhook">
                    Webhook（需要 HTTPS 公网入口）
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                </ListBox>
              </Select.Popover>
            </Select>
          </div>

          {tgMode === "webhook" ? (
            <TextField fullWidth value={tgWebhookBaseUrl} onChange={setTgWebhookBaseUrl}>
              <Label>公网基础地址（用于注册 Telegram Webhook）</Label>
              <Input variant="secondary" placeholder="https://renewa.example.com" />
            </TextField>
          ) : null}

          <div className="flex flex-wrap items-center justify-between gap-3">
            <Switch isSelected={tgEnabled} onChange={setTgEnabled} size="sm">
              <Switch.Content>
                <Switch.Control>
                  <Switch.Thumb />
                </Switch.Control>
                启用 Telegram 双向机器人
              </Switch.Content>
            </Switch>

            <Button
              size="sm"
              variant="primary"
              isPending={saveTgMutation.isPending}
              onPress={() => saveTgMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending && <Spinner color="current" size="sm" />}
                  保存 Bot 配置
                </>
              )}
            </Button>
          </div>

          {/* Account Binding Section */}
          <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface-secondary/40 p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs">
                <div className="font-semibold text-foreground">账号双向绑定</div>
                <div className="text-muted">
                  {tgState?.binding
                    ? `Chat ID: ${tgState.binding.chatId}（更新时间 ${formatDateTimeShort(tgState.binding.updatedAt)}）`
                    : "生成一次性绑定码后，向你的 Bot 发送 /bind <绑定码> 完成归属验证"}
                </div>
              </div>
              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  variant="secondary"
                  isPending={bindCodeMutation.isPending}
                  onPress={() => bindCodeMutation.mutate()}
                >
                  生成 /bind 绑定码
                </Button>
                {tgState?.binding ? (
                  <Button
                    size="sm"
                    variant="danger-soft"
                    isPending={unbindTgMutation.isPending}
                    onPress={() => unbindTgMutation.mutate()}
                  >
                    <Unlink className="size-3.5" />
                    解绑
                  </Button>
                ) : null}
              </div>
            </div>

            {bindToken ? (
              <div className="flex items-center justify-between gap-2 rounded-lg border border-accent/40 bg-background px-3 py-2 font-mono text-xs">
                <span>/bind {bindToken.bindCode}</span>
                <CopyButton
                  value={`/bind ${bindToken.bindCode}`}
                  label="复制绑定指令"
                  successMessage="已复制 /bind 绑定指令"
                />
              </div>
            ) : null}
          </div>
        </Card.Content>
      </Card>

      {/* Mail Sources (IMAP / Inbound Webhook) */}
      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-2">
          <div>
            <Card.Title className="flex items-center gap-2 text-sm">
              <Mail className="size-4 text-accent" />
              账单邮件自动采集（IMAP 轮询 / 入站 Webhook）
            </Card.Title>
            <Card.Description className="text-xs">
              自动过滤发票、续费与 VPS 开通邮件并写入“待确认收件箱”，支持 Cloudflare Email Worker 转发
            </Card.Description>
          </div>
          <Button size="sm" variant="primary" onPress={() => setMailDrawerOpen(true)}>
            <Plus className="size-3.5" />
            新增邮件源
          </Button>
        </Card.Header>

        <Card.Content className="flex flex-col gap-2.5">
          {mailSources.length === 0 ? (
            <div className="rounded-xl border border-dashed border-border py-8 text-center text-xs text-muted">
              暂未配置账单邮箱源，可添加 IMAP 定时拉取或入站 Webhook 端点。
            </div>
          ) : (
            mailSources.map((src) => {
              const webhookEndpoint = `${window.location.origin}/api/public/mail-webhook/${src.id}`;
              return (
                <div
                  key={src.id}
                  className="flex flex-col gap-2 rounded-xl border border-border bg-surface-secondary/40 p-3.5"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-semibold text-foreground">{src.name}</span>
                      <Chip size="sm" variant="soft" color="accent">
                        {src.type.toUpperCase()}
                      </Chip>
                      <Chip size="sm" variant="soft" color={src.enabled ? "success" : "default"}>
                        {src.enabled ? "运行中" : "已停用"}
                      </Chip>
                    </div>
                    <div className="flex items-center gap-1.5">
                      {src.type === "imap" ? (
                        <Button
                          size="sm"
                          variant="secondary"
                          isPending={pollMailMutation.isPending && pollMailMutation.variables === src.id}
                          onPress={() => pollMailMutation.mutate(src.id)}
                        >
                          <RefreshCw className="size-3.5" />
                          立即拉取
                        </Button>
                      ) : null}
                      <Button
                        isIconOnly
                        size="sm"
                        variant="ghost"
                        aria-label="删除邮件源"
                        onPress={() => deleteMailMutation.mutate(src.id)}
                      >
                        <Trash2 className="size-3.5 text-danger" />
                      </Button>
                    </div>
                  </div>

                  {src.type === "webhook" ? (
                    <div className="flex items-center justify-between gap-2 rounded-lg border border-border bg-background px-3 py-1.5 font-mono text-[11px]">
                      <span className="truncate">POST {webhookEndpoint}</span>
                      <CopyButton
                        value={webhookEndpoint}
                        label="复制 Webhook 地址"
                        successMessage="已复制入站邮件 Webhook 地址"
                      />
                    </div>
                  ) : (
                    <div className="flex flex-wrap items-center gap-3 text-[11px] text-muted">
                      <span>最近拉取：{formatDateTimeShort(src.lastPolledAt)}</span>
                      {src.lastUid !== null ? <span>Last UID: {src.lastUid}</span> : null}
                      {src.lastError ? (
                        <span className="text-danger">错误：{src.lastError}</span>
                      ) : null}
                    </div>
                  )}
                </div>
              );
            })
          )}
        </Card.Content>
      </Card>

      {/* Add Mail Source Drawer */}
      <Drawer.Backdrop isOpen={mailDrawerOpen} onOpenChange={setMailDrawerOpen} variant="blur">
        <Drawer.Content placement="right">
          <Drawer.Dialog className="w-full max-w-full sm:w-[32rem] sm:max-w-[92vw]">
            <Drawer.CloseTrigger />
            <Drawer.Header>
              <Drawer.Heading>新增账单邮件源</Drawer.Heading>
            </Drawer.Header>
            <Drawer.Body className="flex flex-col gap-4 py-3">
              <TextField fullWidth isRequired value={mailName} onChange={setMailName}>
                <Label>源名称</Label>
                <Input variant="secondary" placeholder="如：主力 Gmail 账单箱 / Cloudflare 转发" />
              </TextField>

              <Select
                fullWidth
                variant="secondary"
                value={mailType}
                onChange={(v) => setMailType(String(v ?? "imap") as MailSourceType)}
              >
                <Label>接入方式</Label>
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item id="imap" textValue="IMAP 增量轮询">
                      IMAP 增量轮询
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                    <ListBox.Item id="webhook" textValue="入站 Webhook">
                      入站邮件 Webhook（Header: X-Renewa-Secret）
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  </ListBox>
                </Select.Popover>
              </Select>

              {mailType === "imap" ? (
                <>
                  <div className="grid grid-cols-3 gap-2">
                    <TextField fullWidth isRequired value={imapHost} onChange={setImapHost} className="col-span-2">
                      <Label>IMAP 服务器</Label>
                      <Input variant="secondary" placeholder="imap.gmail.com" />
                    </TextField>
                    <TextField fullWidth value={imapPort} onChange={setImapPort}>
                      <Label>端口</Label>
                      <Input variant="secondary" placeholder="993" />
                    </TextField>
                  </div>
                  <TextField fullWidth isRequired value={imapUser} onChange={setImapUser}>
                    <Label>邮箱账号</Label>
                    <Input variant="secondary" />
                  </TextField>
                  <TextField fullWidth isRequired value={imapPass} onChange={setImapPass}>
                    <Label>应用专用密码</Label>
                    <Input type="password" variant="secondary" />
                  </TextField>
                  <TextField fullWidth value={imapMailbox} onChange={setImapMailbox}>
                    <Label>文件夹</Label>
                    <Input variant="secondary" placeholder="INBOX" />
                  </TextField>
                </>
              ) : (
                <TextField fullWidth isRequired value={webhookSecret} onChange={setWebhookSecret}>
                  <Label>入站校验密钥（至少 16 位，请妥善保存用于 Header X-Renewa-Secret）</Label>
                  <Input variant="secondary" />
                </TextField>
              )}
            </Drawer.Body>
            <Drawer.Footer>
              <Button slot="close" variant="secondary">
                取消
              </Button>
              <Button
                variant="primary"
                isPending={createMailMutation.isPending}
                onPress={() => createMailMutation.mutate()}
              >
                {({ isPending }) => (
                  <>
                    {isPending && <Spinner color="current" size="sm" />}
                    创建邮件源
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
