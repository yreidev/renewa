import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouterState } from "@tanstack/react-router";
import { createContext, useCallback, useContext, type ReactNode } from "react";
import { api, ApiClientError } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";
import type { SystemStatus, User } from "@/lib/types";

interface AuthContextValue {
  systemStatus: SystemStatus | undefined;
  user: User | null;
  isLoading: boolean;
  isAuthenticated: boolean;
  refetchAll: () => Promise<void>;
  setAuthenticatedUser: (user: User) => void;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const isPublicShareRoute = pathname.startsWith("/s/") || pathname.startsWith("/card/");

  const statusQuery = useQuery({
    queryKey: queryKeys.systemStatus,
    queryFn: () => api.getSystemStatus(),
    enabled: !isPublicShareRoute,
    staleTime: 60_000,
    retry: 1,
  });

  const meQuery = useQuery({
    queryKey: queryKeys.me,
    queryFn: async () => {
      try {
        const res = await api.getMe();
        return res.user;
      } catch (err) {
        if (err instanceof ApiClientError && err.status === 401) {
          return null;
        }
        throw err;
      }
    },
    enabled: !isPublicShareRoute && statusQuery.data?.initialized === true,
    staleTime: 30_000,
    retry: false,
  });

  const setAuthenticatedUser = useCallback(
    (nextUser: User) => {
      queryClient.setQueryData(queryKeys.me, nextUser);
      void queryClient.invalidateQueries({ queryKey: queryKeys.systemStatus });
    },
    [queryClient],
  );

  const refetchAll = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: queryKeys.systemStatus });
    await queryClient.invalidateQueries({ queryKey: queryKeys.me });
  }, [queryClient]);

  const logout = useCallback(async () => {
    try {
      await api.logout();
    } finally {
      queryClient.setQueryData(queryKeys.me, null);
      queryClient.removeQueries({
        predicate: (q) => q.queryKey[0] !== "system" && q.queryKey[0] !== "auth",
      });
    }
  }, [queryClient]);

  const user = !isPublicShareRoute && statusQuery.data?.initialized ? (meQuery.data ?? null) : null;
  const isLoading =
    !isPublicShareRoute &&
    (statusQuery.isLoading || (statusQuery.data?.initialized === true && meQuery.isLoading));

  return (
    <AuthContext.Provider
      value={{
        systemStatus: statusQuery.data,
        user,
        isLoading,
        isAuthenticated: Boolean(user),
        refetchAll,
        setAuthenticatedUser,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used inside AuthProvider");
  }
  return ctx;
}
