import { Spinner } from "@heroui/react";
import {
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  useNavigate,
} from "@tanstack/react-router";
import { lazy, Suspense, useEffect, type ReactNode } from "react";
import { AuthProvider, useAuth } from "@/contexts/auth-context";
import { CmdKProvider } from "@/contexts/cmdk-context";

const AppShell = lazy(() =>
  import("@/components/layout/AppShell").then((m) => ({ default: m.AppShell })),
);
const SetupPage = lazy(() => import("@/pages/SetupPage").then((m) => ({ default: m.SetupPage })));
const LoginPage = lazy(() => import("@/pages/LoginPage").then((m) => ({ default: m.LoginPage })));
const RegisterPage = lazy(
  () => import("@/pages/RegisterPage").then((m) => ({ default: m.RegisterPage })),
);
const PublicStatusWallPage = lazy(
  () =>
    import("@/pages/PublicStatusWallPage").then((m) => ({
      default: m.PublicStatusWallPage,
    })),
);
const PublicVpsCardPage = lazy(
  () =>
    import("@/pages/PublicVpsCardPage").then((m) => ({
      default: m.PublicVpsCardPage,
    })),
);
const DashboardPage = lazy(
  () => import("@/pages/DashboardPage").then((m) => ({ default: m.DashboardPage })),
);
const AssetsPage = lazy(() => import("@/pages/AssetsPage").then((m) => ({ default: m.AssetsPage })));
const AssetDetailPage = lazy(
  () => import("@/pages/AssetDetailPage").then((m) => ({ default: m.AssetDetailPage })),
);
const CalendarPage = lazy(
  () => import("@/pages/CalendarPage").then((m) => ({ default: m.CalendarPage })),
);
const PulsePage = lazy(() => import("@/pages/PulsePage").then((m) => ({ default: m.PulsePage })));
const InboxPage = lazy(() => import("@/pages/InboxPage").then((m) => ({ default: m.InboxPage })));
const SettingsPage = lazy(
  () => import("@/pages/SettingsPage").then((m) => ({ default: m.SettingsPage })),
);

function FullscreenLoading() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-3 bg-background text-foreground">
      <Spinner size="lg" color="accent" />
      <span className="text-xs text-muted">正在加载 Renewa...</span>
    </div>
  );
}

function PageLoading({ children }: { children: ReactNode }) {
  return <Suspense fallback={<FullscreenLoading />}>{children}</Suspense>;
}

function ProtectedShell({ children }: { children: ReactNode }) {
  const { systemStatus, isAuthenticated, isLoading } = useAuth();
  const navigate = useNavigate();

  useEffect(() => {
    if (isLoading) return;
    if (systemStatus && !systemStatus.initialized) {
      void navigate({ to: "/setup", replace: true });
      return;
    }
    if (!isAuthenticated) {
      void navigate({ to: "/login", replace: true });
    }
  }, [isLoading, systemStatus, isAuthenticated, navigate]);

  if (isLoading || !isAuthenticated) {
    return <FullscreenLoading />;
  }

  return (
    <Suspense fallback={<FullscreenLoading />}>
      <AppShell>{children}</AppShell>
    </Suspense>
  );
}

function AuthPageGuard({
  mode,
  children,
}: {
  mode: "setup" | "login" | "register";
  children: ReactNode;
}) {
  const { systemStatus, isAuthenticated, isLoading } = useAuth();
  const navigate = useNavigate();

  useEffect(() => {
    if (isLoading) return;
    if (mode === "setup") {
      if (systemStatus?.initialized) {
        void navigate({ to: isAuthenticated ? "/" : "/login", replace: true });
      }
      return;
    }
    if (systemStatus && !systemStatus.initialized) {
      void navigate({ to: "/setup", replace: true });
      return;
    }
    if (isAuthenticated) {
      void navigate({ to: "/", replace: true });
    }
  }, [isLoading, systemStatus, isAuthenticated, mode, navigate]);

  if (isLoading) {
    return <FullscreenLoading />;
  }

  return <>{children}</>;
}

const rootRoute = createRootRoute({
  component: () => (
    <AuthProvider>
      <CmdKProvider>
        <Outlet />
      </CmdKProvider>
    </AuthProvider>
  ),
});

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/setup",
  component: () => (
    <AuthPageGuard mode="setup">
      <PageLoading>
        <SetupPage />
      </PageLoading>
    </AuthPageGuard>
  ),
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: () => (
    <AuthPageGuard mode="login">
      <PageLoading>
        <LoginPage />
      </PageLoading>
    </AuthPageGuard>
  ),
});

const registerRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/register",
  component: () => (
    <AuthPageGuard mode="register">
      <PageLoading>
        <RegisterPage />
      </PageLoading>
    </AuthPageGuard>
  ),
});

const publicWallRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/s/$slug",
  component: function PublicWallRouteComponent() {
    const { slug } = publicWallRoute.useParams();
    return (
      <PageLoading>
        <PublicStatusWallPage slug={slug} />
      </PageLoading>
    );
  },
});

const publicCardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/card/$slug",
  component: function PublicCardRouteComponent() {
    const { slug } = publicCardRoute.useParams();
    return (
      <PageLoading>
        <PublicVpsCardPage slug={slug} />
      </PageLoading>
    );
  },
});

const dashboardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: () => (
    <ProtectedShell>
      <PageLoading>
        <DashboardPage />
      </PageLoading>
    </ProtectedShell>
  ),
});

const assetsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/assets",
  component: () => (
    <ProtectedShell>
      <PageLoading>
        <AssetsPage />
      </PageLoading>
    </ProtectedShell>
  ),
});

const assetDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/assets/$assetId",
  component: function AssetDetailRouteComponent() {
    const { assetId } = assetDetailRoute.useParams();
    return (
      <ProtectedShell>
        <PageLoading>
          <AssetDetailPage assetId={assetId} />
        </PageLoading>
      </ProtectedShell>
    );
  },
});

const calendarRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/calendar",
  component: () => (
    <ProtectedShell>
      <PageLoading>
        <CalendarPage />
      </PageLoading>
    </ProtectedShell>
  ),
});

const pulseRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/pulse",
  component: () => (
    <ProtectedShell>
      <PageLoading>
        <PulsePage />
      </PageLoading>
    </ProtectedShell>
  ),
});

const inboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox",
  component: () => (
    <ProtectedShell>
      <PageLoading>
        <InboxPage />
      </PageLoading>
    </ProtectedShell>
  ),
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  component: () => (
    <ProtectedShell>
      <PageLoading>
        <SettingsPage />
      </PageLoading>
    </ProtectedShell>
  ),
});

const routeTree = rootRoute.addChildren([
  dashboardRoute,
  assetsRoute,
  assetDetailRoute,
  calendarRoute,
  pulseRoute,
  inboxRoute,
  settingsRoute,
  setupRoute,
  loginRoute,
  registerRoute,
  publicWallRoute,
  publicCardRoute,
]);

export const router = createRouter({
  routeTree,
  defaultPreload: "intent",
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
