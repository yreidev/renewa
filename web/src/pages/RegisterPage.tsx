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
import { Sparkles, UserPlus } from "lucide-react";
import { useState, type SyntheticEvent } from "react";
import { useAuth } from "@/contexts/auth-context";
import { api } from "@/lib/api";

export function RegisterPage() {
  const { systemStatus, setAuthenticatedUser } = useAuth();
  const navigate = useNavigate();

  const [email, setEmail] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");

  const registerMutation = useMutation({
    mutationFn: () =>
      api.register({
        email: email.trim(),
        username: username.trim(),
        password,
        primaryCurrency: "CNY",
        timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Shanghai",
        locale: "zh-CN",
      }),
    onSuccess: (res) => {
      setAuthenticatedUser(res.user);
      toast.success("注册成功，已自动登录");
      void navigate({ to: "/" });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "注册失败"),
  });

  const onSubmit = (e: SyntheticEvent<HTMLFormElement>) => {
    e.preventDefault();
    registerMutation.mutate();
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4 py-10">
      <div className="w-full max-w-md">
        <div className="mb-6 flex flex-col items-center text-center">
          <div className="mb-3 flex size-12 items-center justify-center rounded-2xl bg-accent text-accent-foreground shadow-md">
            <Sparkles className="size-6" />
          </div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">注册 Renewa 账号</h1>
          <p className="mt-1 text-sm text-muted">独立多租户隔离账本与监控空间</p>
        </div>

        {systemStatus && !systemStatus.allowRegistration ? (
          <Alert status="warning">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Title>当前实例未开放注册</Alert.Title>
              <Alert.Description>
                请联系管理员在系统设置中开启注册开关，或直接返回登录。
              </Alert.Description>
            </Alert.Content>
          </Alert>
        ) : (
          <Card className="border border-border shadow-surface">
            <Card.Content className="pt-5">
              <Form className="flex flex-col gap-4" onSubmit={onSubmit}>
                <TextField fullWidth isRequired value={email} onChange={setEmail}>
                  <Label>邮箱</Label>
                  <Input type="email" variant="secondary" placeholder="you@example.com" />
                </TextField>

                <TextField fullWidth isRequired value={username} onChange={setUsername}>
                  <Label>用户名</Label>
                  <Input variant="secondary" placeholder="alice" />
                </TextField>

                <TextField fullWidth isRequired value={password} onChange={setPassword}>
                  <Label>密码（至少 8 位）</Label>
                  <Input type="password" variant="secondary" placeholder="请输入安全密码" />
                </TextField>

                <Button
                  fullWidth
                  type="submit"
                  variant="primary"
                  isPending={registerMutation.isPending}
                >
                  {({ isPending }) => (
                    <>
                      {isPending ? <Spinner color="current" size="sm" /> : <UserPlus className="size-4" />}
                      创建账号
                    </>
                  )}
                </Button>
              </Form>
            </Card.Content>
            <Card.Footer className="justify-center border-t border-border/60 pt-3 text-xs text-muted">
              已有账号？
              <Link to="/login" className="ml-1 font-medium text-accent hover:underline">
                返回登录
              </Link>
            </Card.Footer>
          </Card>
        )}
      </div>
    </div>
  );
}
