import {
  Avatar,
  Button,
  Drawer,
  Dropdown,
  Label,
  Separator,
  Spinner,
  toast,
} from "@heroui/react";
import { resolveExchangeRate } from "@renewa/shared";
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
  Sun,
} from "lucide-react";
import { lazy, Suspense, useEffect, useMemo, useState, type ReactNode } from "react";
import { useAuth } from "@/contexts/auth-context";
import {
  filesToCmdKAttachments,
  isSupportedMultimodalFile,
  useCmdK,
} from "@/contexts/cmdk-context";
import { usePrivacy } from "@/contexts/privacy-context";
import { useAppTheme, type AppThemeMode } from "@/contexts/theme-context";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";

const CmdKPaletteModal = lazy(() =>
  import("@/components/agent/CmdKPaletteModal").then((m) => ({
    default: m.CmdKPaletteModal,
  })),
);

const NAV_ITEMS = [
  { to: "/", label: "首页概览", icon: LayoutDashboard, exact: true },
  { to: "/assets", label: "全部资产", icon: Server, exact: false },
  { to: "/calendar", label: "续费日历", icon: CalendarDays, exact: false },
  { to: "/pulse", label: "在线监控", icon: Activity, exact: false },
  { to: "/inbox", label: "待确认", icon: Inbox, exact: false },
  { to: "/settings", label: "设置", icon: Settings, exact: false },
] as const;

export function AppShell({ children }: { children: ReactNode }) {
  const { user, systemStatus, logout } = useAuth();
  const { privacyMode, setPrivacyMode } = usePrivacy();
  const { theme, resolvedTheme, setTheme } = useAppTheme();
  const { isOpen, openSearch, openAgent } = useCmdK();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [dropActive, setDropActive] = useState(false);
  const [hasOpenedCmdK, setHasOpenedCmdK] = useState(false);

  useEffect(() => {
    if (isOpen) setHasOpenedCmdK(true);
  }, [isOpen]);

  const primaryCurrency = user?.primaryCurrency ?? "CNY";

  const inboxQuery = useQuery({
    queryKey: queryKeys.proposals("pending"),
    queryFn: () => api.listProposals("pending"),
    staleTime: 20_000,
    retry: false,
  });

  const summaryQuery = useQuery({
    queryKey: queryKeys.dashboard,
    queryFn: () => api.getDashboardSummary(),
    staleTime: 20_000,
    retry: false,
  });

  const ratesQuery = useQuery({
    queryKey: queryKeys.rates,
    queryFn: () => api.getRates(),
    staleTime: 60_000,
    retry: false,
  });

  const pendingCount = inboxQuery.data?.pendingCount ?? summaryQuery.data?.pendingProposalsCount ?? 0;
  const activeCount = summaryQuery.data?.activeCount;
  const pulseUp = summaryQuery.data?.pulseSummary.up;
  const pulseTotal = summaryQuery.data?.pulseSummary.total;

  const fxReadouts = useMemo(() => {
    const quotes = ratesQuery.data?.rates ?? [];
    if (quotes.length === 0) return [];
    const watchCodes = ["USD", "HKD", "EUR", "JPY", "CNY"].filter((c) => c !== primaryCurrency);
    const items: string[] = [];
    for (const code of watchCodes) {
      if (items.length >= 3) break;
      try {
        const rate = resolveExchangeRate(code, primaryCurrency, quotes);
        items.push(`${code} ${rate >= 10 ? rate.toFixed(2) : rate.toFixed(2)}`);
      } catch {
        // skip currency if quote path is unavailable
      }
    }
    return items;
  }, [ratesQuery.data?.rates, primaryCurrency]);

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

  const formatNavSuffix = (to: string): string | null => {
    if (to === "/assets" && typeof activeCount === "number") {
      return `(${activeCount})`;
    }
    if (to === "/pulse" && typeof pulseTotal === "number" && pulseTotal > 0) {
      return `(${pulseUp ?? 0}/${pulseTotal})`;
    }
    if (to === "/inbox" && pendingCount > 0) {
      return `(${pendingCount})`;
    }
    return null;
  };

  return (
    <div
      className="relative flex min-h-screen flex-col bg-background text-foreground"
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
        const dropped = Array.from(e.dataTransfer.files ?? []).filter(isSupportedMultimodalFile);
        if (dropped.length === 0) {
          if ((e.dataTransfer.files?.length ?? 0) > 0) {
            toast.warning("请拖入 PDF 账单（.pdf）或 PNG / JPG / WebP / GIF 票据截图");
          }
          return;
        }
        void filesToCmdKAttachments(dropped)
          .then((attachments) => {
            if (attachments.length > 0) {
              openAgent({ attachments });
            }
          })
          .catch((err) => {
            toast.danger(err instanceof Error ? err.message : "解析拖入附件失败");
          });
      }}
    >
      {/* Global Drag-and-Drop Overlay for Multimodal Screenshot & PDF Ingestion */}
      {dropActive ? (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-backdrop backdrop-blur-sm"
          onDragLeave={() => setDropActive(false)}
        >
          <div className="flex flex-col items-center gap-3 rounded-2xl border-2 border-dashed border-accent bg-overlay px-10 py-8 text-center shadow-overlay">
            <div className="braun-keycap flex size-13 items-center justify-center rounded-xl">
              <ImagePlus className="size-6" />
            </div>
            <div className="text-base font-semibold text-foreground">
              松开即可用 AI 识别账单或截图
            </div>
            <p className="text-xs text-muted">
              支持多张图片与 PDF 账单，识别结果需你确认后才会保存
            </p>
          </div>
        </div>
      ) : null}

      {/* Compact Demo Instrument Ribbon */}
      {systemStatus?.demoMode ? (
        <div className="border-b border-border/80 bg-surface-secondary/75 px-4 py-1.5 text-xs sm:px-7">
          <div className="mx-auto flex max-w-[1392px] flex-wrap items-center justify-between gap-2">
            <span className="font-mono text-[11px] text-muted">
              <strong className="font-semibold text-foreground">演示模式 ·</strong>{" "}
              已关闭外部通知与内网检测，演示数据定时自动重置
            </span>
            <button
              type="button"
              disabled={resetDemoMutation.isPending}
              onClick={() => resetDemoMutation.mutate()}
              className="inline-flex cursor-pointer items-center gap-1.5 rounded-md bg-surface px-2.5 py-0.5 font-mono text-[11px] font-medium text-foreground transition-colors hover:bg-default disabled:opacity-50"
            >
              {resetDemoMutation.isPending ? (
                <Spinner color="current" size="sm" />
              ) : (
                <RotateCcw className="size-3" />
              )}
              重置演示数据
            </button>
          </div>
        </div>
      ) : null}

      {/* 07 Braun Anodized Hardware Top Bezel */}
      <header className="sticky top-0 z-30 bg-background/92 px-4 pt-3 backdrop-blur-md sm:px-7">
        <div className="mx-auto flex max-w-[1392px] items-center justify-between gap-3 border-b border-dashed border-foreground/22 pb-3">
          {/* Brand Nameplate + Live FX LCD Window */}
          <div className="flex min-w-0 items-center gap-3">
            <Button
              isIconOnly
              size="sm"
              variant="secondary"
              aria-label="打开导航菜单"
              className="lg:hidden"
              onPress={() => setMobileNavOpen(true)}
            >
              <Menu className="size-4" />
            </Button>

            <Link to="/" className="flex shrink-0 items-center gap-2 whitespace-nowrap">
              <span
                className="size-2.5 shrink-0 rounded-full bg-[var(--signal-orange)]"
                aria-hidden="true"
              />
              <span className="font-mono text-sm font-semibold tracking-wider text-foreground sm:text-[15px]">
                RENEWA
              </span>
            </Link>

            {fxReadouts.length > 0 ? (
              <Link
                to="/settings"
                title={`主折算币种 ${primaryCurrency}，点击管理汇率`}
                className="hidden shrink-0 items-center gap-2 rounded-md bg-surface-secondary px-2.5 py-1 font-mono text-xs whitespace-nowrap text-muted transition-colors hover:text-foreground xl:inline-flex"
              >
                {fxReadouts.slice(0, 2).join(" · ")}
                <span className="hidden 2xl:inline">
                  {fxReadouts[2] ? ` · ${fxReadouts[2]}` : ""}
                </span>
              </Link>
            ) : null}
          </div>

          {/* Segmented Rocker Switch Navigation */}
          <nav
            aria-label="主导航"
            className="hidden items-center gap-1 rounded-[10px] bg-surface-secondary p-1 text-[13px] lg:flex"
          >
            {NAV_ITEMS.map((item) => {
              const active = item.exact
                ? pathname === item.to
                : pathname === item.to || pathname.startsWith(`${item.to}/`);
              const suffix = formatNavSuffix(item.to);
              const isHotInbox = item.to === "/inbox" && pendingCount > 0;

              return (
                <Link
                  key={item.to}
                  to={item.to}
                  className={`inline-flex items-center gap-1 rounded-[7px] px-3 py-1 whitespace-nowrap transition-all ${
                    active
                      ? "bg-surface font-medium text-foreground shadow-2xs"
                      : "text-muted hover:text-foreground"
                  }`}
                >
                  <span>{item.label}</span>
                  {suffix ? (
                    <span
                      className={`font-mono text-xs tabular-nums ${
                        isHotInbox && !active ? "font-semibold text-accent" : "opacity-80"
                      }`}
                    >
                      {suffix}
                    </span>
                  ) : null}
                </Link>
              );
            })}
          </nav>

          {/* Right Hardware Controls: Search, Privacy Rocker, Theme, Account & Signal-Orange ⌘K Keycap */}
          <div className="flex shrink-0 items-center gap-1 sm:gap-2">
            <button
              type="button"
              onClick={openSearch}
              title="快速检索资产与命令"
              aria-label="快速搜索资产"
              className="hidden h-8 cursor-pointer items-center justify-center rounded-md bg-surface-secondary px-2 text-muted transition-colors hover:text-foreground sm:inline-flex"
            >
              <Search className="size-3.5" />
            </button>

            <button
              type="button"
              onClick={() => setPrivacyMode(!privacyMode)}
              aria-pressed={privacyMode}
              title={
                privacyMode
                  ? "隐私打码已开启：金额与真实 IP 已模糊隐藏"
                  : "一键隐藏所有金额与真实 IP，方便截图分享"
              }
              aria-label="全局隐私打码开关"
              className={`inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-md px-2.5 font-mono text-xs whitespace-nowrap transition-colors ${
                privacyMode
                  ? "bg-warning/20 font-medium text-foreground ring-1 ring-warning/50"
                  : "bg-surface-secondary text-foreground hover:bg-default"
              }`}
            >
              {privacyMode ? (
                <EyeOff className="size-3.5 text-warning" />
              ) : (
                <Eye className="size-3.5 text-muted" />
              )}
              <span className="hidden sm:inline">{privacyMode ? "已隐藏金额" : "隐藏金额"}</span>
            </button>

            {/* Theme Switcher */}
            <Dropdown>
              <Button isIconOnly size="sm" variant="secondary" aria-label="切换主题">
                {resolvedTheme === "dark" ? (
                  <Moon className="size-3.5" />
                ) : (
                  <Sun className="size-3.5" />
                )}
              </Button>
              <Dropdown.Popover placement="bottom end">
                <Dropdown.Menu
                  selectionMode="single"
                  selectedKeys={new Set([theme ?? "light"])}
                  onAction={(key) => setTheme(String(key) as AppThemeMode)}
                >
                  <Dropdown.Item id="light" textValue="浅色模式">
                    <Sun className="size-4 text-muted" />
                    <Label>浅色模式</Label>
                    <Dropdown.ItemIndicator />
                  </Dropdown.Item>
                  <Dropdown.Item id="dark" textValue="深色模式">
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

            {/* User Account Menu */}
            <Dropdown>
              <Button size="sm" variant="ghost" className="h-8 min-w-0 px-1.5">
                <Avatar size="sm" color="default" variant="soft" className="size-6">
                  <Avatar.Fallback className="font-mono text-[10px]">
                    {(user?.username ?? "RN").slice(0, 2).toUpperCase()}
                  </Avatar.Fallback>
                </Avatar>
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
                    <Label>账号：{user?.username ?? "管理员"}（设置）</Label>
                  </Dropdown.Item>
                  <Separator />
                  <Dropdown.Item id="logout" textValue="退出登录" variant="danger">
                    <LogOut className="size-4 text-danger" />
                    <Label>退出登录</Label>
                  </Dropdown.Item>
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>

            {/* Signal-Orange Mechanical ⌘K Keycap */}
            <button
              type="button"
              onClick={() => openAgent()}
              className="braun-keycap inline-flex h-8 cursor-pointer items-center gap-1 rounded-[7px] px-2.5 font-mono text-xs font-semibold whitespace-nowrap transition-transform sm:gap-1.5 sm:px-3"
            >
              <span>⌘K</span>
              <span className="sm:hidden">AI</span>
              <span className="hidden sm:inline">AI 记账</span>
            </button>
          </div>
        </div>
      </header>

      {/* Mobile Navigation Drawer */}
      <Drawer.Backdrop isOpen={mobileNavOpen} onOpenChange={setMobileNavOpen} variant="blur">
        <Drawer.Content placement="left">
          <Drawer.Dialog className="w-72 max-w-[85vw]">
            <Drawer.CloseTrigger />
            <Drawer.Header>
              <Drawer.Heading className="flex items-center gap-2 font-mono text-sm">
                <span className="size-2.5 rounded-full bg-[var(--signal-orange)]" />
                RENEWA
              </Drawer.Heading>
            </Drawer.Header>
            <Drawer.Body className="flex flex-col justify-between gap-6">
              <nav className="flex flex-col gap-1.5" aria-label="移动端主导航">
                {NAV_ITEMS.map((item) => {
                  const Icon = item.icon;
                  const active = item.exact
                    ? pathname === item.to
                    : pathname === item.to || pathname.startsWith(`${item.to}/`);
                  const suffix = formatNavSuffix(item.to);
                  return (
                    <Link
                      key={item.to}
                      to={item.to}
                      onClick={() => setMobileNavOpen(false)}
                      className={`flex items-center justify-between rounded-xl px-3 py-2.5 text-sm transition-colors ${
                        active
                          ? "bg-surface-secondary font-semibold text-foreground"
                          : "text-muted hover:bg-surface-secondary/60 hover:text-foreground"
                      }`}
                    >
                      <span className="flex items-center gap-2.5">
                        <Icon className="size-4 shrink-0" />
                        <span>{item.label}</span>
                      </span>
                      {suffix ? <span className="font-mono text-xs">{suffix}</span> : null}
                    </Link>
                  );
                })}
              </nav>

              <div className="flex flex-col gap-2 rounded-xl bg-surface-secondary p-3 font-mono text-xs text-muted">
                {fxReadouts.length > 0 ? <div>FX: {fxReadouts.join(" · ")}</div> : null}
                <div className="flex items-center justify-between">
                  <span>主币种 · {primaryCurrency}</span>
                  <span>v{systemStatus?.version ?? "0.1.0"}</span>
                </div>
              </div>
            </Drawer.Body>
          </Drawer.Dialog>
        </Drawer.Content>
      </Drawer.Backdrop>

      {/* Main Content Canvas */}
      <main className="mx-auto w-full max-w-[1392px] flex-1 px-4 py-5 sm:px-7 sm:py-6">
        {children}
      </main>

      {/* Global ⌘K Multimodal Copilot */}
      {(isOpen || hasOpenedCmdK) && (
        <Suspense fallback={null}>
          <CmdKPaletteModal />
        </Suspense>
      )}
    </div>
  );
}
