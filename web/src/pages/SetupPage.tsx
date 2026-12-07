import {
  Button,
  Card,
  Description,
  Form,
  Input,
  Label,
  ListBox,
  Select,
  Spinner,
  TextField,
  toast,
} from "@heroui/react";
import { CURRENCY_CATALOG } from "@renewa/shared";
import { useMutation } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { ShieldCheck, Sparkles } from "lucide-react";
import { useState, type SyntheticEvent } from "react";
import { useAuth } from "@/contexts/auth-context";
import { api } from "@/lib/api";

export function SetupPage() {
  const { setAuthenticatedUser } = useAuth();
  const navigate = useNavigate();

  const [email, setEmail] = useState("");
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [primaryCurrency, setPrimaryCurrency] = useState("CNY");
  const [timezone, setTimezone] = useState(
    Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Shanghai",
  );

  const setupMutation = useMutation({
    mutationFn: () =>
      api.setupAdmin({
        email: email.trim(),
        username: username.trim(),
        password,
        primaryCurrency,
        timezone,
        locale: "zh-CN",
      }),
    onSuccess: (res) => {
      setAuthenticatedUser(res.user);
      toast.success("管理员初始化完成，欢迎使用 Renewa！");
      void navigate({ to: "/" });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "初始化失败"),
  });

  const onSubmit = (e: SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();
    setupMutation.mutate();
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4 py-10">
      <div className="w-full max-w-md">
        <div className="mb-6 flex flex-col items-center text-center">
          <div className="mb-3 flex size-12 items-center justify-center rounded-2xl bg-accent text-accent-foreground shadow-md">
            <Sparkles className="size-6" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">欢迎部署 Renewa</h1>
          <p className="mt-1 text-sm text-muted">
            首次启动请创建首位管理员账号，数据全部本地加密存储于 SQLite
          </p>
        </div>

        <Card className="border border-border shadow-surface">
          <Card.Header>
            <Card.Title className="flex items-center gap-2 text-base">
              <ShieldCheck className="size-4 text-accent" />
              初始化管理员账号
            </Card.Title>
          </Card.Header>
          <Card.Content>
            <Form className="flex flex-col gap-4" onSubmit={onSubmit}>
              <TextField fullWidth isRequired value={email} onChange={setEmail}>
                <Label>管理员邮箱</Label>
                <Input type="email" variant="secondary" placeholder="admin@example.com" />
              </TextField>

              <TextField fullWidth isRequired value={username} onChange={setUsername}>
                <Label>用户名</Label>
                <Input variant="secondary" placeholder="admin" />
              </TextField>

              <TextField fullWidth isRequired value={password} onChange={setPassword}>
                <Label>登录密码</Label>
                <Input type="password" variant="secondary" placeholder="至少 8 位字符" />
                <Description>密码使用 Node 原生 scrypt 加盐哈希存储</Description>
              </TextField>

              <div className="grid gap-3 sm:grid-cols-2">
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
                      {CURRENCY_CATALOG.slice(0, 12).map((c) => (
                        <ListBox.Item key={c.code} id={c.code} textValue={`${c.code} ${c.name}`}>
                          {c.code} ({c.symbol})
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox>
                  </Select.Popover>
                </Select>

                <TextField fullWidth value={timezone} onChange={setTimezone}>
                  <Label>默认时区</Label>
                  <Input variant="secondary" placeholder="Asia/Shanghai" />
                </TextField>
              </div>

              <Button fullWidth type="submit" variant="primary" isPending={setupMutation.isPending}>
                {({ isPending }) => (
                  <>
                    {isPending && <Spinner color="current" size="sm" />}
                    完成初始化并进入仪表盘
                  </>
                )}
              </Button>
            </Form>
          </Card.Content>
        </Card>
      </div>
    </div>
  );
}
