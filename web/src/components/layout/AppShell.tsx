import {
  Alert,
  Avatar,
  Badge,
  Button,
  Drawer,
  Dropdown,
  Kbd,
  Label,
  Separator,
  Spinner,
  Switch,
  Tooltip,
  toast,
} from "@heroui/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import {
  Activity,
  CalendarDays,
  Eye,
  EyeOff,
  ImagePlus,
  Inbox,
  LayoutDashboard,
  LogOut,
  Menu,
  Monitor,
  Moon,
  RotateCcw,
  Search,
  Server,
  Settings,
  Sparkles,
  Sun,
} from "lucide-react";
import { useState, type ReactNode } from "react";
import { CmdKPaletteModal } from "@/components/agent/CmdKPaletteModal";
import { useAuth } from "@/contexts/auth-context";
import { fileToCmdKAttachment, useCmdK } from "@/contexts/cmdk-context";
import { usePrivacy } from "@/contexts/privacy-context";
import { useAppTheme, type AppThemeMode } from "@/contexts/theme-context";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";

const NAV_ITEMS = [
  { to: "/", label: "总览仪表盘", icon: LayoutDashboard, exact: true },
  { to: "/assets", label: "资产账本", icon: Server, exact: false },
  { to: "/calendar", label: "续费日历", icon: CalendarDays, exact: false },
  { to: "/pulse", label: "Pulse 拨测", icon: Activity, exact: false },
  { to: "/inbox", label: "Agent 收件箱", icon: Inbox, exact: false },
  { to: "/settings", label: "系统设置", icon: Settings, exact: false },
] as const;

export function AppShell({ children }: { children: ReactNode }) {
  const { user, systemStatus, logout } = useAuth();
  const { privacyMode, setPrivacyMode } = usePrivacy();
  const { theme, resolvedTheme, setTheme } = useAppTheme();
  const { openSearch, openAgent } = useCmdK();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [dropActive, setDropActive] = useState(false);

  const inboxQuery = useQuery({
    queryKey: queryKeys.proposals("pending"),
    queryFn: () => api.listProposals("pending"),
    staleTime: 20_000,
    retry: false,
  });

  const pendingCount = inboxQuery.data?.pendingCount ?? 0;

  const resetDemoMutation = useMutation({
    mutationFn: () => api.resetDemo(),
    onSuccess: () => {
      toast.success("演示数据已重置为初始状态");
      void queryClient.invalidateQueries();
    },
    onError: (err) => {
      toast.danger(err instanceof Error ? err.message : "重置演示数据失败");
    },
  });

  const handleLogout = async () => {
    await logout();
    toast.info("已退出登录");
    void navigate({ to: "/login" });
  };

  const renderNavLinks = (onClick?: () => void) => (
    <nav className="flex flex-col gap-1" aria-label="主导航">
      {NAV_ITEMS.map((item) => {
        const Icon = item.icon;
        const active = item.exact
          ? pathname === item.to
          : pathname === item.to || pathname.startsWith(`${item.to}/`);
        const isInbox = item.to === "/inbox";

        return (
          <Link
            key={item.to}
            to={item.to}
            onClick={onClick}
            className={`group flex items-center justify-between rounded-xl px-3 py-2.5 text-sm font-medium transition-all ${
              active
                ? "bg-accent text-accent-foreground shadow-sm"
                : "text-muted hover:bg-surface-secondary hover:text-foreground"
            }`}
          >
            <span className="flex items-center gap-2.5">
              <Icon className="size-4 shrink-0" />
              <span>{item.label}</span>
            </span>
            {isInbox && pendingCount > 0 ? (
              <span
                className={`inline-flex min-w-5 items-center justify-center rounded-full px-1.5 text-[11px] font-semibold tabular-nums ${
                  active
                    ? "bg-white/20 text-accent-foreground"
                    : "bg-danger text-danger-foreground"
                }`}
              >
                {pendingCount}
              </span>
            ) : null}
          </Link>
        );
      })}
    </nav>
  );

  return (
    <div
      className="relative flex min-h-screen bg-background text-foreground"
      onDragOver={(e) => {
        if (Array.from(e.dataTransfer.types).includes("Files")) {
          e.preventDefault();
          setDropActive(true);
        }
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setDropActive(false);
      }}
      onDrop={(e) => {
        e.preventDefault();
        setDropActive(false);
        const file = e.dataTransfer.files?.[0];
        if (file && file.type.startsWith("image/")) {
          void fileToCmdKAttachment(file).then((attachment) => {
            openAgent({ attachment });
          });
        }
      }}
    >
      {/* Global Drag-and-Drop Overlay for Multimodal Screenshot Ingestion */}
      {dropActive ? (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-backdrop backdrop-blur-sm"
          onDragLeave={() => setDropActive(false)}
        >
          <div className="flex flex-col items-center gap-3 rounded-3xl border-2 border-dashed border-accent bg-overlay px-10 py-8 text-center shadow-overlay">
            <div className="flex size-14 items-center justify-center rounded-2xl bg-accent-soft text-accent-soft-foreground">
              <ImagePlus className="size-7" />
            </div>
            <div className="text-base font-semibold text-foreground">松开图片以唤醒 Renewa Agent</div>
            <p className="text-xs text-muted">
              自动识别订阅账单、VPS 开通邮件或续费截图，生成待确认 Diff 卡片
            </p>
          </div>
        </div>
      ) : null}

      {/* Desktop Sidebar */}
      <aside className="sticky top-0 hidden h-screen w-64 shrink-0 flex-col border-r border-border bg-surface/90 px-4 py-5 backdrop-blur md:flex">
        <Link to="/" className="mb-6 flex items-center gap-2.5 px-2">
          <div className="flex size-9 items-center justify-center rounded-xl bg-accent text-accent-foreground shadow-sm">
            <Sparkles className="size-5" />
          </div>
          <div>
            <div className="text-base font-bold tracking-tight text-foreground">Renewa</div>
            <div className="text-[11px] text-muted">智能订阅与数字资产账本</div>
          </div>
        </Link>

        <div className="flex-1 overflow-y-auto">{renderNavLinks()}</div>

        <div className="mt-4 flex flex-col gap-3">
          <div className="rounded-2xl border border-border bg-surface-secondary/70 p-3">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold text-foreground">AI 多模态录入</span>
              <Kbd variant="light">
                <Kbd.Abbr keyValue="command" />
                <Kbd.Content>K</Kbd.Content>
              </Kbd>
            </div>
            <p className="mt-1 text-[11px] leading-relaxed text-muted">
              拖入账单截图或直接发话，零表单生成待确认提案。
            </p>
            <Button
              fullWidth
              size="sm"
              variant="secondary"
              className="mt-2.5"
              onPress={() => openAgent()}
            >
              <Sparkles className="size-3.5" />
              打开智能副驾
            </Button>
          </div>

          <Separator isDecorative />

          <div className="flex items-center justify-between px-1 text-xs text-muted">
            <span>主币种 · {user?.primaryCurrency ?? "CNY"}</span>
            <span className="font-mono">v{systemStatus?.version ?? "0.1.0"}</span>
          </div>
        </div>
      </aside>

      {/* Mobile Navigation Drawer */}
      <Drawer.Backdrop isOpen={mobileNavOpen} onOpenChange={setMobileNavOpen} variant="blur">
        <Drawer.Content placement="left" className="w-72 max-w-[85vw]">
          <Drawer.Dialog>
            <Drawer.CloseTrigger />
            <Drawer.Header>
              <Drawer.Heading className="flex items-center gap-2">
                <Sparkles className="size-4 text-accent" />
                Renewa
              </Drawer.Heading>
            </Drawer.Header>
            <Drawer.Body>{renderNavLinks(() => setMobileNavOpen(false))}</Drawer.Body>
          </Drawer.Dialog>
        </Drawer.Content>
      </Drawer.Backdrop>

      {/* Main Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        {systemStatus?.demoMode ? (
          <div className="border-b border-border bg-surface px-4 py-2 sm:px-6">
            <Alert status="accent" className="py-2">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Title className="text-xs sm:text-sm">
                  当前运行于演示模式（DEMO_MODE）
                </Alert.Title>
                <Alert.Description className="text-xs">
                  已禁用真实外部推送与内网拨测，演示数据会定期自动重建。
                </Alert.Description>
              </Alert.Content>
              <Button
                size="sm"
                variant="secondary"
                isPending={resetDemoMutation.isPending}
                onPress={() => resetDemoMutation.mutate()}
              >
                {({ isPending }) => (
                  <>
                    {isPending ? (
                      <Spinner color="current" size="sm" />
                    ) : (
                      <RotateCcw className="size-3.5" />
                    )}
                    一键重置演示数据
                  </>
                )}
              </Button>
            </Alert>
          </div>
        ) : null}

        {/* Sticky TopBar */}
        <header className="sticky top-0 z-30 flex h-15 items-center justify-between gap-3 border-b border-border bg-surface/85 px-4 backdrop-blur sm:px-6">
          <div className="flex items-center gap-2.5">
            <Button
              isIconOnly
              size="sm"
              variant="ghost"
              aria-label="打开导航菜单"
              className="md:hidden"
              onPress={() => setMobileNavOpen(true)}
            >
              <Menu className="size-5" />
            </Button>

            <button
              type="button"
              onClick={openSearch}
              className="flex h-9 w-48 items-center justify-between gap-2 rounded-xl border border-border bg-surface-secondary/70 px-3 text-xs text-muted transition-colors hover:border-accent/40 hover:text-foreground sm:w-72"
            >
              <span className="flex items-center gap-2 truncate">
                <Search className="size-3.5 shrink-0" />
                <span className="truncate">搜索资产或呼出 AI 副驾...</span>
              </span>
              <Kbd variant="light" className="hidden sm:inline-flex">
                <Kbd.Abbr keyValue="command" />
                <Kbd.Content>K</Kbd.Content>
              </Kbd>
            </button>
          </div>

          <div className="flex items-center gap-2 sm:gap-3">
            {/* Global Privacy Masking Switch */}
            <Tooltip>
              <Tooltip.Trigger>
                <div className="flex items-center rounded-xl border border-border bg-surface-secondary/60 px-2.5 py-1">
                  <Switch
                    size="sm"
                    isSelected={privacyMode}
                    onChange={setPrivacyMode}
                    aria-label="全局隐私打码开关"
                  >
                    <Switch.Content className="gap-1.5 text-xs font-medium">
                      <Switch.Control>
                        <Switch.Thumb />
                      </Switch.Control>
                      <span className="hidden items-center gap-1 sm:inline-flex">
                        {privacyMode ? (
                          <EyeOff className="size-3.5 text-warning" />
                        ) : (
                          <Eye className="size-3.5 text-muted" />
                        )}
                        隐私打码
                      </span>
                    </Switch.Content>
                  </Switch>
                </div>
              </Tooltip.Trigger>
              <Tooltip.Content>
                <p>{privacyMode ? "隐私打码已开启：金额与 IP 已隐藏" : "一键隐藏所有金额与真实 IP，便于截图"}</p>
              </Tooltip.Content>
            </Tooltip>

            {/* Agent Inbox Bell / Badge */}
            <Tooltip>
              <Tooltip.Trigger>
                <Badge.Anchor>
                  <Button
                    isIconOnly
                    size="sm"
                    variant="ghost"
                    aria-label="Agent 待确认收件箱"
                    onPress={() => void navigate({ to: "/inbox" })}
                  >
                    <Inbox className="size-4" />
                  </Button>
                  {pendingCount > 0 ? (
                    <Badge color="danger" variant="primary" size="sm" placement="top-right">
                      {pendingCount > 99 ? "99+" : pendingCount}
                    </Badge>
                  ) : null}
                </Badge.Anchor>
              </Tooltip.Trigger>
              <Tooltip.Content>
                <p>待确认收件箱（{pendingCount} 条待审）</p>
              </Tooltip.Content>
            </Tooltip>

            {/* Theme Switcher */}
            <Dropdown>
              <Button isIconOnly size="sm" variant="ghost" aria-label="切换主题">
                {resolvedTheme === "dark" ? (
                  <Moon className="size-4" />
                ) : (
                  <Sun className="size-4" />
                )}
              </Button>
              <Dropdown.Popover placement="bottom end">
                <Dropdown.Menu
                  selectionMode="single"
                  selectedKeys={new Set([theme ?? "system"])}
                  onAction={(key) => setTheme(String(key) as AppThemeMode)}
                >
                  <Dropdown.Item id="light" textValue="浅色主题">
                    <Sun className="size-4 text-muted" />
                    <Label>浅色模式</Label>
                    <Dropdown.ItemIndicator />
                  </Dropdown.Item>
                  <Dropdown.Item id="dark" textValue="深色主题">
                    <Moon className="size-4 text-muted" />
                    <Label>深色模式</Label>
                    <Dropdown.ItemIndicator />
                  </Dropdown.Item>
                  <Dropdown.Item id="system" textValue="跟随系统">
                    <Monitor className="size-4 text-muted" />
                    <Label>跟随系统</Label>
                    <Dropdown.ItemIndicator />
                  </Dropdown.Item>
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>

            {/* User Account Dropdown */}
            <Dropdown>
              <Button size="sm" variant="ghost" className="gap-2 px-1.5">
                <Avatar size="sm" color="accent" variant="soft">
                  <Avatar.Fallback>
                    {(user?.username ?? "RN").slice(0, 2).toUpperCase()}
                  </Avatar.Fallback>
                </Avatar>
                <span className="hidden max-w-24 truncate text-xs font-medium sm:inline">
                  {user?.username ?? "账号"}
                </span>
              </Button>
              <Dropdown.Popover placement="bottom end">
                <Dropdown.Menu
                  onAction={(key) => {
                    if (key === "settings") void navigate({ to: "/settings" });
                    if (key === "logout") void handleLogout();
                  }}
                >
                  <Dropdown.Item id="settings" textValue="个人与系统设置">
                    <Settings className="size-4 text-muted" />
                    <Label>个人与系统设置</Label>
                  </Dropdown.Item>
                  <Separator />
                  <Dropdown.Item id="logout" textValue="退出登录" variant="danger">
                    <LogOut className="size-4 text-danger" />
                    <Label>退出登录</Label>
                  </Dropdown.Item>
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>
          </div>
        </header>

        {/* Page Content */}
        <main className="mx-auto w-full max-w-[1440px] flex-1 px-4 py-6 sm:px-6 lg:px-8">
          {children}
        </main>
      </div>

      {/* Global ⌘K Multimodal Copilot */}
      <CmdKPaletteModal />
    </div>
  );
}
