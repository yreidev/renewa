import {
  Alert,
  Button,
  Card,
  Form,
  Input,
  Label,
  Spinner,
  TextField,
  toast,
} from "@heroui/react";
import { useMutation } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { LogIn, Sparkles, Wand2 } from "lucide-react";
import { useState, type SyntheticEvent } from "react";
import { useAuth } from "@/contexts/auth-context";
import { api } from "@/lib/api";

export function LoginPage() {
  const { systemStatus, setAuthenticatedUser } = useAuth();
  const navigate = useNavigate();

  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");

  const loginMutation = useMutation({
    mutationFn: (creds?: { identifier: string; password: string }) =>
      api.login(creds ?? { identifier: identifier.trim(), password }),
    onSuccess: (res) => {
      setAuthenticatedUser(res.user);
      toast.success(`欢迎回来，${res.user.username}`);
      void navigate({ to: "/" });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "登录失败，请检查账号密码"),
  });

  const handleDemoFill = () => {
    const demoId = systemStatus?.demoCredentials?.identifier ?? "demo@renewa.local";
    const demoPwd = systemStatus?.demoCredentials?.password ?? "renewa-demo";
    setIdentifier(demoId);
    setPassword(demoPwd);
    loginMutation.mutate({ identifier: demoId, password: demoPwd });
  };

  const onSubmit = (e: SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();
    loginMutation.mutate(undefined);
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4 py-10">
      <div className="w-full max-w-md">
        <div className="mb-6 flex flex-col items-center text-center">
          <div className="mb-3 flex size-12 items-center justify-center rounded-2xl bg-accent text-accent-foreground shadow-md">
            <Sparkles className="size-6" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">登录 Renewa</h1>
          <p className="mt-1 text-sm text-muted">智能订阅、VPS 与域名资产管理平台</p>
        </div>

        {systemStatus?.demoMode ? (
          <Alert status="accent" className="mb-4">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Title className="text-xs">在线演示实例已开启</Alert.Title>
              <Alert.Description className="text-xs">
                点击右侧一键填入内置演示账号并登录体验完整 Bento 看板、VPS 剩余价值与 Agent 提案。
              </Alert.Description>
            </Alert.Content>
            <Button size="sm" variant="primary" onPress={handleDemoFill}>
              <Wand2 className="size-3.5" />
              一键体验
            </Button>
          </Alert>
        ) : null}

        <Card className="border border-border shadow-surface">
          <Card.Content className="pt-5">
            <Form className="flex flex-col gap-4" onSubmit={onSubmit}>
              <TextField fullWidth isRequired value={identifier} onChange={setIdentifier}>
                <Label>邮箱或用户名</Label>
                <Input variant="secondary" placeholder="admin@example.com 或 admin" autoComplete="username" />
              </TextField>

              <TextField fullWidth isRequired value={password} onChange={setPassword}>
                <Label>密码</Label>
                <Input
                  type="password"
                  variant="secondary"
                  placeholder="输入登录密码"
                  autoComplete="current-password"
                />
              </TextField>

              <Button fullWidth type="submit" variant="primary" isPending={loginMutation.isPending}>
                {({ isPending }) => (
                  <>
                    {isPending ? <Spinner color="current" size="sm" /> : <LogIn className="size-4" />}
                    登录
                  </>
                )}
              </Button>
            </Form>
          </Card.Content>

          {systemStatus?.allowRegistration ? (
            <Card.Footer className="justify-center border-t border-border/60 pt-3 text-xs text-muted">
              还没有账号？
              <Link to="/register" className="ml-1 font-medium text-accent hover:underline">
                注册新账号
              </Link>
            </Card.Footer>
          ) : null}
        </Card>
      </div>
    </div>
  );
}
