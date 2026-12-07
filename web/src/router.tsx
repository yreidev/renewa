import { Spinner } from "@heroui/react";
import {
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  useNavigate,
} from "@tanstack/react-router";
import { useEffect, type ReactNode } from "react";
import { AppShell } from "@/components/layout/AppShell";
import { AuthProvider, useAuth } from "@/contexts/auth-context";
import { CmdKProvider } from "@/contexts/cmdk-context";
import { AssetDetailPage } from "@/pages/AssetDetailPage";
import { AssetsPage } from "@/pages/AssetsPage";
import { CalendarPage } from "@/pages/CalendarPage";
import { DashboardPage } from "@/pages/DashboardPage";
import { InboxPage } from "@/pages/InboxPage";
import { LoginPage } from "@/pages/LoginPage";
import { PublicStatusWallPage } from "@/pages/PublicStatusWallPage";
import { PublicVpsCardPage } from "@/pages/PublicVpsCardPage";
import { PulsePage } from "@/pages/PulsePage";
import { RegisterPage } from "@/pages/RegisterPage";
import { SettingsPage } from "@/pages/SettingsPage";
import { SetupPage } from "@/pages/SetupPage";

function FullscreenLoading() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-3 bg-background text-foreground">
      <Spinner size="lg" color="accent" />
      <span className="text-xs text-muted">正在加载 Renewa...</span>
    </div>
  );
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

  return <AppShell>{children}</AppShell>;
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
      <SetupPage />
    </AuthPageGuard>
  ),
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: () => (
    <AuthPageGuard mode="login">
      <LoginPage />
    </AuthPageGuard>
  ),
});

const registerRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/register",
  component: () => (
    <AuthPageGuard mode="register">
      <RegisterPage />
    </AuthPageGuard>
  ),
});

const publicWallRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/s/$slug",
  component: function PublicWallRouteComponent() {
    const { slug } = publicWallRoute.useParams();
    return <PublicStatusWallPage slug={slug} />;
  },
});

const publicCardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/card/$slug",
  component: function PublicCardRouteComponent() {
    const { slug } = publicCardRoute.useParams();
    return <PublicVpsCardPage slug={slug} />;
  },
});

const dashboardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: () => (
    <ProtectedShell>
      <DashboardPage />
    </ProtectedShell>
  ),
});

const assetsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/assets",
  component: () => (
    <ProtectedShell>
      <AssetsPage />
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
        <AssetDetailPage assetId={assetId} />
      </ProtectedShell>
    );
  },
});

const calendarRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/calendar",
  component: () => (
    <ProtectedShell>
      <CalendarPage />
    </ProtectedShell>
  ),
});

const pulseRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/pulse",
  component: () => (
    <ProtectedShell>
      <PulsePage />
    </ProtectedShell>
  ),
});

const inboxRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/inbox",
  component: () => (
    <ProtectedShell>
      <InboxPage />
    </ProtectedShell>
  ),
});

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  component: () => (
    <ProtectedShell>
      <SettingsPage />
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
