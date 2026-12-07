import {
  Button,
  Card,
  Chip,
  Input,
  Label,
  ListBox,
  Select,
  Separator,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import { CURRENCY_CATALOG, type ExchangeRateSource } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound, ShieldCheck, User as UserIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { useAuth } from "@/contexts/auth-context";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";

const TIMEZONES = [
  "Asia/Shanghai",
  "Asia/Taipei",
  "Asia/Hong_Kong",
  "Asia/Tokyo",
  "Asia/Singapore",
  "UTC",
  "America/Los_Angeles",
  "America/New_York",
  "Europe/London",
  "Europe/Berlin",
];

export function ProfileSettingsPanel() {
  const { user, refetchAll } = useAuth();
  const queryClient = useQueryClient();

  const [username, setUsername] = useState(user?.username ?? "");
  const [primaryCurrency, setPrimaryCurrency] = useState(user?.primaryCurrency ?? "CNY");
  const [timezone, setTimezone] = useState(user?.timezone ?? "Asia/Shanghai");

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");

  useEffect(() => {
    if (user) {
      setUsername(user.username);
      setPrimaryCurrency(user.primaryCurrency);
      setTimezone(user.timezone);
    }
  }, [user]);

  const isAdmin = user?.role === "admin";

  const sysSettingsQuery = useQuery({
    queryKey: queryKeys.systemSettings,
    queryFn: () => api.getSystemSettings(),
    enabled: isAdmin,
  });

  const [allowRegistration, setAllowRegistration] = useState(false);
  const [allowLanMonitoring, setAllowLanMonitoring] = useState(false);
  const [rateSource, setRateSource] = useState<ExchangeRateSource>("frankfurter");

  useEffect(() => {
    if (sysSettingsQuery.data) {
      setAllowRegistration(sysSettingsQuery.data.allowRegistration);
      setAllowLanMonitoring(sysSettingsQuery.data.allowLanMonitoring);
      setRateSource(sysSettingsQuery.data.exchangeRateSource);
    }
  }, [sysSettingsQuery.data]);

  const saveProfileMutation = useMutation({
    mutationFn: () =>
      api.updateMe({
        username: username.trim() || undefined,
        primaryCurrency,
        timezone,
      }),
    onSuccess: async () => {
      toast.success("个人偏好已保存");
      await refetchAll();
      void queryClient.invalidateQueries({ queryKey: queryKeys.dashboard });
      void queryClient.invalidateQueries({ queryKey: ["assets"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "保存失败"),
  });

  const changePwdMutation = useMutation({
    mutationFn: () => {
      if (!currentPassword || newPassword.length < 8) {
        throw new Error("请输入当前密码且新密码不少于 8 位");
      }
      return api.updateMe({ currentPassword, newPassword });
    },
    onSuccess: () => {
      toast.success("登录密码已更新");
      setCurrentPassword("");
      setNewPassword("");
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "修改密码失败"),
  });

  const saveSystemMutation = useMutation({
    mutationFn: () =>
      api.updateSystemSettings({
        allowRegistration,
        allowLanMonitoring,
        exchangeRateSource: rateSource,
      }),
    onSuccess: () => {
      toast.success("实例系统设置已更新");
      void queryClient.invalidateQueries({ queryKey: queryKeys.systemSettings });
      void queryClient.invalidateQueries({ queryKey: queryKeys.systemStatus });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "更新系统设置失败"),
  });

  return (
    <div className="flex flex-col gap-5">
      <Card className="border border-border">
        <Card.Header>
          <div className="flex items-center justify-between">
            <Card.Title className="flex items-center gap-2 text-sm">
              <UserIcon className="size-4 text-accent" />
              账号资料与默认偏好
            </Card.Title>
            <Chip size="sm" variant="soft" color={isAdmin ? "accent" : "default"}>
              {isAdmin ? "管理员" : "成员"}
            </Chip>
          </div>
          <Card.Description className="text-xs">
            邮箱：{user?.email} · 主币种用于仪表盘折算与 VPS 二手剩余价值核算
          </Card.Description>
        </Card.Header>
        <Card.Content className="grid gap-4 sm:grid-cols-3">
          <TextField fullWidth value={username} onChange={setUsername}>
            <Label>用户名</Label>
            <Input variant="secondary" />
          </TextField>

          <Select
            fullWidth
            variant="secondary"
            value={primaryCurrency}
            onChange={(v) => setPrimaryCurrency(String(v ?? "CNY"))}
          >
            <Label>主折算币种</Label>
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

          <Select
            fullWidth
            variant="secondary"
            value={timezone}
            onChange={(v) => setTimezone(String(v ?? "Asia/Shanghai"))}
          >
            <Label>时区</Label>
            <Select.Trigger>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {TIMEZONES.map((tz) => (
                  <ListBox.Item key={tz} id={tz} textValue={tz}>
                    {tz}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </Select.Popover>
          </Select>
        </Card.Content>
        <Card.Footer className="justify-end border-t border-border/60 pt-3">
          <Button
            size="sm"
            variant="primary"
            isPending={saveProfileMutation.isPending}
            onPress={() => saveProfileMutation.mutate()}
          >
            {({ isPending }) => (
              <>
                {isPending && <Spinner color="current" size="sm" />}
                保存偏好
              </>
            )}
          </Button>
        </Card.Footer>
      </Card>

      <Card className="border border-border">
        <Card.Header>
          <Card.Title className="flex items-center gap-2 text-sm">
            <KeyRound className="size-4 text-accent" />
            修改登录密码
          </Card.Title>
        </Card.Header>
        <Card.Content className="grid gap-4 sm:grid-cols-2">
          <TextField fullWidth value={currentPassword} onChange={setCurrentPassword}>
            <Label>当前密码</Label>
            <Input type="password" variant="secondary" placeholder="输入当前密码" />
          </TextField>
          <TextField fullWidth value={newPassword} onChange={setNewPassword}>
            <Label>新密码（至少 8 位）</Label>
            <Input type="password" variant="secondary" placeholder="输入新密码" />
          </TextField>
        </Card.Content>
        <Card.Footer className="justify-end border-t border-border/60 pt-3">
          <Button
            size="sm"
            variant="secondary"
            isPending={changePwdMutation.isPending}
            onPress={() => changePwdMutation.mutate()}
          >
            {({ isPending }) => (
              <>
                {isPending && <Spinner color="current" size="sm" />}
                更新密码
              </>
            )}
          </Button>
        </Card.Footer>
      </Card>

      {isAdmin ? (
        <Card className="border border-border">
          <Card.Header>
            <Card.Title className="flex items-center gap-2 text-sm">
              <ShieldCheck className="size-4 text-accent" />
              管理员实例策略
            </Card.Title>
            <Card.Description className="text-xs">
              控制开放注册、全局汇率源与出站安全边界
            </Card.Description>
          </Card.Header>
          <Card.Content className="flex flex-col gap-4">
            <Switch isSelected={allowRegistration} onChange={setAllowRegistration} size="sm">
              <Switch.Content>
                <Switch.Control>
                  <Switch.Thumb />
                </Switch.Control>
                允许新用户自主注册（/register）
              </Switch.Content>
            </Switch>

            <Switch isSelected={allowLanMonitoring} onChange={setAllowLanMonitoring} size="sm">
              <Switch.Content>
                <Switch.Control>
                  <Switch.Thumb />
                </Switch.Control>
                允许 Pulse 拨测局域网/私网地址（默认关闭防 SSRF）
              </Switch.Content>
            </Switch>

            <Separator isDecorative />

            <Select
              variant="secondary"
              className="max-w-xs"
              value={rateSource}
              onChange={(v) => setRateSource(String(v ?? "frankfurter") as ExchangeRateSource)}
            >
              <Label>默认汇率数据源</Label>
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  <ListBox.Item id="frankfurter" textValue="Frankfurter (ECB)">
                    Frankfurter (ECB 免费源)
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                  <ListBox.Item id="open_er_api" textValue="Open ER API">
                    open.er-api.com
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                  <ListBox.Item id="manual" textValue="仅手动维护">
                    仅手动覆盖维护
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                </ListBox>
              </Select.Popover>
            </Select>
          </Card.Content>
          <Card.Footer className="justify-end border-t border-border/60 pt-3">
            <Button
              size="sm"
              variant="primary"
              isPending={saveSystemMutation.isPending}
              onPress={() => saveSystemMutation.mutate()}
            >
              {({ isPending }) => (
                <>
                  {isPending && <Spinner color="current" size="sm" />}
                  保存实例策略
                </>
              )}
            </Button>
          </Card.Footer>
        </Card>
      ) : null}
    </div>
  );
}
