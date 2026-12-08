import type {
  AgentChatMessage,
  AgentProposal,
  AgentProposalPayload,
  AiConfig,
  AssetCostShare,
  CreateAssetCostShareInput,
  CreateAssetInput,
  CreateMailSourceInput,
  CreateMonitorInput,
  CreateNotificationChannelInput,
  CreateNotificationRuleInput,
  CreateShareLinkInput,
  DisposeAssetInput,
  IconCandidate,
  ImportPreviewResult,
  ImportSourceFormat,
  LoginInput,
  MailSource,
  NotificationChannel,
  NotificationLog,
  NotificationRule,
  PublicStatusWallPayload,
  PublicVpsCardPayload,
  RegisterInput,
  RenewAssetInput,
  RenewaExportBundle,
  SetupAdminInput,
  ShareLink,
  SystemSettings,
  TelegramBindTokenResponse,
  UpdateAssetCostShareInput,
  UpdateAssetInput,
  UpdateMailSourceInput,
  UpdateMonitorInput,
  UpdateNotificationChannelInput,
  UpdateShareLinkInput,
  UpdateSystemSettings,
  UpsertAiConfigInput,
  UpsertExchangeRateInput,
  User,
} from "@renewa/shared";
import type {
  AgentChatCard,
  AgentChatResponse,
  AssetEnriched,
  CalendarResponse,
  DashboardSummary,
  MonitorEnriched,
  RatesResponse,
  SystemStatus,
  TelegramIntegrationState,
  WatchdogRunResult,
} from "./types";

export class ApiClientError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: unknown;

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message);
    this.name = "ApiClientError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

async function apiRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  if (init?.body && !headers.has("Content-Type") && !(init.body instanceof FormData)) {
    headers.set("Content-Type", "application/json");
  }

  const res = await fetch(path, {
    credentials: "include",
    ...init,
    headers,
  });

  if (!res.ok) {
    let code = "HTTP_ERROR";
    let message = `请求失败 (${res.status})`;
    let details: unknown;
    try {
      const json = (await res.json()) as {
        error?: { code?: string; message?: string; details?: unknown };
        message?: string;
      };
      if (json.error) {
        code = json.error.code ?? code;
        message = json.error.message ?? message;
        details = json.error.details;
      } else if (json.message) {
        message = json.message;
      }
    } catch {
      const text = await res.text().catch(() => "");
      if (text) message = text.slice(0, 240);
    }
    throw new ApiClientError(res.status, code, message, details);
  }

  if (res.status === 204) {
    return undefined as T;
  }

  return (await res.json()) as T;
}

function normalizeMonitor(raw: Record<string, unknown>): MonitorEnriched {
  const summary = (raw.summary ?? null) as Record<string, unknown> | null;
  const heartbeats = (
    Array.isArray(raw.heartbeats)
      ? raw.heartbeats
      : Array.isArray(summary?.recentHeartbeats)
        ? summary.recentHeartbeats
        : []
  ) as MonitorEnriched["heartbeats"];

  const uptime24h =
    typeof raw.uptime24h === "number"
      ? raw.uptime24h
      : typeof summary?.uptime24hPercent === "number"
        ? summary.uptime24hPercent
        : null;

  const avgLatencyMs =
    typeof raw.avgLatencyMs === "number"
      ? raw.avgLatencyMs
      : typeof summary?.avgLatencyMs === "number"
        ? summary.avgLatencyMs
        : null;

  return {
    ...(raw as unknown as MonitorEnriched),
    heartbeats,
    uptime24h,
    avgLatencyMs,
  };
}

export interface StreamChatCallbacks {
  onDelta?: (chunk: string) => void;
  onCard?: (card: AgentChatCard) => void;
  onProposal?: (proposal: AgentProposal) => void;
}

export const api = {
  // --- System & Auth -------------------------------------------------------
  getSystemStatus: () => apiRequest<SystemStatus>("/api/system/status"),

  setupAdmin: (input: SetupAdminInput) =>
    apiRequest<{ user: User }>("/api/auth/setup", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  register: (input: RegisterInput) =>
    apiRequest<{ user: User }>("/api/auth/register", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  login: (input: LoginInput) =>
    apiRequest<{ user: User }>("/api/auth/login", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  logout: () => apiRequest<{ ok: boolean }>("/api/auth/logout", { method: "POST" }),

  getMe: () => apiRequest<{ user: User }>("/api/auth/me"),

  updateMe: (input: {
    username?: string;
    primaryCurrency?: string;
    timezone?: string;
    locale?: string;
    currentPassword?: string;
    newPassword?: string;
  }) =>
    apiRequest<{ user?: User; ok?: boolean }>("/api/auth/me", {
      method: "PATCH",
      body: JSON.stringify(input),
    }),

  getSystemSettings: async (): Promise<SystemSettings> => {
    const res = await apiRequest<SystemSettings | { settings: SystemSettings }>(
      "/api/system/settings",
    );
    return "settings" in res ? res.settings : res;
  },

  updateSystemSettings: async (input: UpdateSystemSettings): Promise<SystemSettings> => {
    const res = await apiRequest<SystemSettings | { settings: SystemSettings }>(
      "/api/system/settings",
      {
        method: "PATCH",
        body: JSON.stringify(input),
      },
    );
    return "settings" in res ? res.settings : res;
  },

  resetDemo: () => apiRequest<{ ok: boolean }>("/api/system/demo/reset", { method: "POST" }),

  // --- Exchange Rates ------------------------------------------------------
  getRates: () => apiRequest<RatesResponse>("/api/rates"),

  syncRates: () => apiRequest<RatesResponse>("/api/rates/sync", { method: "POST" }),

  upsertRateOverride: (input: UpsertExchangeRateInput) =>
    apiRequest<{ rate?: unknown; ok?: boolean }>("/api/rates/override", {
      method: "PUT",
      body: JSON.stringify(input),
    }),

  deleteRateOverride: (id: string) =>
    apiRequest<{ ok?: boolean }>(`/api/rates/override/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  // --- Dashboard, Assets & Calendar ---------------------------------------
  getDashboardSummary: () => apiRequest<DashboardSummary>("/api/dashboard/summary"),

  listAssets: (params?: { kind?: string; status?: string; category?: string; search?: string }) => {
    const qs = new URLSearchParams();
    if (params?.kind && params.kind !== "all") qs.set("kind", params.kind);
    if (params?.status && params.status !== "all") qs.set("status", params.status);
    if (params?.category) qs.set("category", params.category);
    if (params?.search) qs.set("search", params.search);
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return apiRequest<{ items: AssetEnriched[]; primaryCurrency: string }>(`/api/assets${suffix}`);
  },

  getAsset: async (id: string): Promise<AssetEnriched> => {
    const res = await apiRequest<AssetEnriched | { item: AssetEnriched; asset?: AssetEnriched }>(
      `/api/assets/${encodeURIComponent(id)}`,
    );
    if ("item" in res && res.item) return res.item;
    if ("asset" in res && res.asset) return res.asset;
    return res as AssetEnriched;
  },

  createAsset: (input: CreateAssetInput) =>
    apiRequest<{ item?: AssetEnriched; asset?: AssetEnriched }>("/api/assets", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  updateAsset: (id: string, input: UpdateAssetInput) =>
    apiRequest<{ item?: AssetEnriched; asset?: AssetEnriched }>(
      `/api/assets/${encodeURIComponent(id)}`,
      {
        method: "PATCH",
        body: JSON.stringify(input),
      },
    ),

  deleteAsset: (id: string) =>
    apiRequest<{ ok?: boolean }>(`/api/assets/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  renewAsset: (id: string, input?: Partial<RenewAssetInput>) =>
    apiRequest<{ item?: AssetEnriched; asset?: AssetEnriched }>(
      `/api/assets/${encodeURIComponent(id)}/renew`,
      {
        method: "POST",
        body: JSON.stringify(input ?? { cycles: 1 }),
      },
    ),

  disposeAsset: (id: string, input: DisposeAssetInput) =>
    apiRequest<{ item?: AssetEnriched; asset?: AssetEnriched }>(
      `/api/assets/${encodeURIComponent(id)}/dispose`,
      {
        method: "POST",
        body: JSON.stringify(input),
      },
    ),

  syncAssetDomain: (id: string) =>
    apiRequest<Record<string, unknown>>(
      `/api/assets/${encodeURIComponent(id)}/sync-domain`,
      { method: "POST" },
    ),

  createCostShare: (assetId: string, input: CreateAssetCostShareInput) =>
    apiRequest<{ item?: AssetCostShare }>(
      `/api/assets/${encodeURIComponent(assetId)}/cost-shares`,
      {
        method: "POST",
        body: JSON.stringify(input),
      },
    ),

  updateCostShare: (assetId: string, shareId: string, input: UpdateAssetCostShareInput) =>
    apiRequest<{ item?: AssetCostShare }>(
      `/api/assets/${encodeURIComponent(assetId)}/cost-shares/${encodeURIComponent(shareId)}`,
      {
        method: "PATCH",
        body: JSON.stringify(input),
      },
    ),

  deleteCostShare: (assetId: string, shareId: string) =>
    apiRequest<{ ok?: boolean }>(
      `/api/assets/${encodeURIComponent(assetId)}/cost-shares/${encodeURIComponent(shareId)}`,
      { method: "DELETE" },
    ),

  getCalendar: (year: number, month: number) =>
    apiRequest<CalendarResponse>(
      `/api/calendar?year=${year}&month=${String(month).padStart(2, "0")}`,
    ),

  // --- Pulse Monitors ------------------------------------------------------
  listMonitors: async (): Promise<{ items: MonitorEnriched[] }> => {
    const res = await apiRequest<{ items: Record<string, unknown>[] }>("/api/monitors");
    return {
      items: (res.items ?? []).map(normalizeMonitor),
    };
  },

  createMonitor: (input: CreateMonitorInput) =>
    apiRequest<{ item?: MonitorEnriched }>("/api/monitors", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  updateMonitor: (id: string, input: UpdateMonitorInput) =>
    apiRequest<{ item?: MonitorEnriched }>(`/api/monitors/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    }),

  deleteMonitor: (id: string) =>
    apiRequest<{ ok?: boolean }>(`/api/monitors/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  checkMonitorNow: (id: string) =>
    apiRequest<Record<string, unknown>>(`/api/monitors/${encodeURIComponent(id)}/check`, {
      method: "POST",
    }),

  // --- Notifications -------------------------------------------------------
  listNotificationChannels: () =>
    apiRequest<{ items: NotificationChannel[] }>("/api/notifications/channels"),

  createNotificationChannel: (input: CreateNotificationChannelInput) =>
    apiRequest<{ item?: NotificationChannel }>("/api/notifications/channels", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  updateNotificationChannel: (id: string, input: UpdateNotificationChannelInput) =>
    apiRequest<{ item?: NotificationChannel }>(
      `/api/notifications/channels/${encodeURIComponent(id)}`,
      {
        method: "PATCH",
        body: JSON.stringify(input),
      },
    ),

  deleteNotificationChannel: (id: string) =>
    apiRequest<{ ok?: boolean }>(`/api/notifications/channels/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  testNotificationChannel: (id: string) =>
    apiRequest<{ ok?: boolean; status?: string; message?: string; responseSummary?: string }>(
      `/api/notifications/channels/${encodeURIComponent(id)}/test`,
      { method: "POST" },
    ),

  getNotificationRules: async (): Promise<{ items: NotificationRule[] }> => {
    const res = await apiRequest<{ items?: NotificationRule[]; rules?: NotificationRule[] }>(
      "/api/notifications/rules",
    );
    return { items: res.items ?? res.rules ?? [] };
  },

  saveNotificationRule: (input: Partial<CreateNotificationRuleInput> & { id?: string }) =>
    apiRequest<{ item?: NotificationRule; rule?: NotificationRule }>("/api/notifications/rules", {
      method: "PUT",
      body: JSON.stringify(input),
    }),

  listNotificationLogs: () =>
    apiRequest<{ items: NotificationLog[] }>("/api/notifications/logs"),

  // --- Shares, Public & Data Import/Export ---------------------------------
  listShares: () => apiRequest<{ items: ShareLink[] }>("/api/shares"),

  createShare: (input: CreateShareLinkInput) =>
    apiRequest<{ item?: ShareLink; share?: ShareLink }>("/api/shares", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  updateShare: (id: string, input: UpdateShareLinkInput) =>
    apiRequest<{ item?: ShareLink }>(`/api/shares/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    }),

  deleteShare: (id: string) =>
    apiRequest<{ ok?: boolean }>(`/api/shares/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  getPublicWall: (slug: string) =>
    apiRequest<PublicStatusWallPayload>(`/api/public/wall/${encodeURIComponent(slug)}`),

  getPublicVpsCard: (slug: string) =>
    apiRequest<PublicVpsCardPayload>(`/api/public/vps-card/${encodeURIComponent(slug)}`),

  exportData: () => apiRequest<RenewaExportBundle>("/api/data/export"),

  importData: (input: {
    format: ImportSourceFormat;
    payload: unknown;
    dryRun?: boolean;
    skipDuplicates?: boolean;
  }) =>
    apiRequest<ImportPreviewResult & { importedCount?: number }>("/api/data/import", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  // --- Agent, Inbox & Integrations -----------------------------------------
  getAiConfig: async (): Promise<AiConfig | null> => {
    const res = await apiRequest<{ config: AiConfig | null } | AiConfig | null>(
      "/api/agent/config",
    );
    if (res && typeof res === "object" && "config" in res) {
      return res.config;
    }
    return (res as AiConfig | null) ?? null;
  },

  saveAiConfig: (input: UpsertAiConfigInput) =>
    apiRequest<{ config: AiConfig }>("/api/agent/config", {
      method: "PUT",
      body: JSON.stringify(input),
    }),

  testAiConfig: () =>
    apiRequest<{ ok: boolean; message?: string; latencyMs?: number; model?: string }>(
      "/api/agent/config/test",
      { method: "POST" },
    ),

  ingestMultimodal: (input: {
    source?: "web_cmdk" | "web_drop";
    text?: string;
    imageBase64?: string;
    mimeType?: string;
    images?: Array<{ name?: string; imageBase64: string; mimeType: string }>;
    pdfs?: Array<{ name?: string; base64?: string; extractedText?: string }>;
    url?: string;
    rawEmail?: string;
  }) =>
    apiRequest<{ proposals: AgentProposal[] }>("/api/agent/ingest", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  chatWithAgent: async (
    input: {
      messages: AgentChatMessage[];
      attachments?: Array<{ name?: string; imageBase64: string; mimeType: string }>;
      pdfs?: Array<{ name?: string; base64?: string; extractedText?: string }>;
      stream?: boolean;
    },
    callbacks?: StreamChatCallbacks,
  ): Promise<AgentChatResponse> => {
    const res = await fetch("/api/agent/chat", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    });

    if (!res.ok) {
      let msg = `Agent 请求失败 (${res.status})`;
      let code = "AGENT_ERROR";
      try {
        const err = (await res.json()) as { error?: { code?: string; message?: string } };
        if (err.error?.message) msg = err.error.message;
        if (err.error?.code) code = err.error.code;
      } catch {
        // ignore parse failure
      }
      throw new ApiClientError(res.status, code, msg);
    }

    const contentType = res.headers.get("content-type") ?? "";
    if (!contentType.includes("text/event-stream") || !res.body) {
      const data = (await res.json()) as Partial<AgentChatResponse>;
      const result: AgentChatResponse = {
        reply: data.reply ?? "",
        cards: Array.isArray(data.cards) ? data.cards : [],
        proposals: Array.isArray(data.proposals) ? data.proposals : [],
      };
      if (result.reply) callbacks?.onDelta?.(result.reply);
      result.cards.forEach((c) => callbacks?.onCard?.(c));
      result.proposals.forEach((p) => callbacks?.onProposal?.(p));
      return result;
    }

    // Parse SSE stream: supports event: delta|card|proposal|done|error
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    let reply = "";
    const cards: AgentChatCard[] = [];
    const proposals: AgentProposal[] = [];

    const handleBlock = (block: string) => {
      const lines = block.split("\n");
      let eventName = "message";
      const dataLines: string[] = [];
      for (const line of lines) {
        if (line.startsWith("event:")) {
          eventName = line.slice(6).trim();
        } else if (line.startsWith("data:")) {
          dataLines.push(line.slice(5).trim());
        }
      }
      if (dataLines.length === 0) return;
      const rawData = dataLines.join("\n");
      if (rawData === "[DONE]") return;

      let parsed: unknown = rawData;
      try {
        parsed = JSON.parse(rawData);
      } catch {
        // plain text chunk
      }

      const obj = parsed && typeof parsed === "object" ? (parsed as Record<string, unknown>) : null;
      const effectiveEvent = (obj?.type as string | undefined) ?? eventName;

      if (effectiveEvent === "delta") {
        const text =
          typeof parsed === "string"
            ? parsed
            : typeof obj?.text === "string"
              ? obj.text
              : typeof obj?.delta === "string"
                ? obj.delta
                : "";
        if (text) {
          reply += text;
          callbacks?.onDelta?.(text);
        }
      } else if (effectiveEvent === "card" && obj) {
        const card = (obj.card ?? obj) as AgentChatCard;
        cards.push(card);
        callbacks?.onCard?.(card);
      } else if (effectiveEvent === "proposal" && obj) {
        const proposal = (obj.proposal ?? obj) as AgentProposal;
        proposals.push(proposal);
        callbacks?.onProposal?.(proposal);
      } else if (effectiveEvent === "done" && obj) {
        if (typeof obj.reply === "string" && !reply) {
          reply = obj.reply;
          callbacks?.onDelta?.(reply);
        }
      } else if (effectiveEvent === "error") {
        const errMsg =
          (obj && typeof obj.message === "string" && obj.message) || "Agent 流式生成中断";
        throw new ApiClientError(500, "STREAM_ERROR", errMsg);
      }
    };

    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      const blocks = buffer.split("\n\n");
      buffer = blocks.pop() ?? "";
      for (const block of blocks) {
        if (block.trim()) handleBlock(block);
      }
    }
    if (buffer.trim()) handleBlock(buffer);

    return { reply, cards, proposals };
  },

  runWatchdog: () => apiRequest<WatchdogRunResult>("/api/agent/watchdog/run", { method: "POST" }),

  listProposals: (status: "pending" | "all" = "pending") =>
    apiRequest<{ items: AgentProposal[]; pendingCount: number }>(
      `/api/inbox/proposals?status=${status}`,
    ),

  approveProposal: (id: string, overridePayload?: AgentProposalPayload) =>
    apiRequest<{ proposal: AgentProposal; appliedResult?: unknown }>(
      `/api/inbox/proposals/${encodeURIComponent(id)}/approve`,
      {
        method: "POST",
        body: JSON.stringify(overridePayload ? { overridePayload } : {}),
      },
    ),

  rejectProposal: (id: string) =>
    apiRequest<{ proposal: AgentProposal }>(
      `/api/inbox/proposals/${encodeURIComponent(id)}/reject`,
      { method: "POST" },
    ),

  listMailSources: () => apiRequest<{ items: MailSource[] }>("/api/integrations/mail-sources"),

  createMailSource: (input: CreateMailSourceInput) =>
    apiRequest<{ item?: MailSource }>("/api/integrations/mail-sources", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  updateMailSource: (id: string, input: UpdateMailSourceInput) =>
    apiRequest<{ item?: MailSource }>(`/api/integrations/mail-sources/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    }),

  deleteMailSource: (id: string) =>
    apiRequest<{ ok?: boolean }>(`/api/integrations/mail-sources/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  pollMailSource: (id: string) =>
    apiRequest<{ polled?: number; createdProposals?: number; message?: string }>(
      `/api/integrations/mail-sources/${encodeURIComponent(id)}/poll`,
      { method: "POST" },
    ),

  getTelegramIntegration: () => apiRequest<TelegramIntegrationState>("/api/integrations/telegram"),

  saveTelegramConfig: (input: {
    botToken?: string;
    mode?: "polling" | "webhook";
    webhookBaseUrl?: string;
    enabled?: boolean;
  }) =>
    apiRequest<TelegramIntegrationState>("/api/integrations/telegram/config", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  createTelegramBindCode: () =>
    apiRequest<TelegramBindTokenResponse>("/api/integrations/telegram/bind-code", {
      method: "POST",
    }),

  unbindTelegram: () =>
    apiRequest<{ ok: boolean }>("/api/integrations/telegram/binding", {
      method: "DELETE",
    }),

  // --- Icon Catalog, Online Search, Favicon Fetch & Local Persistence ------
  searchIcons: (query: string, opts?: { limit?: number; online?: boolean }) => {
    const qs = new URLSearchParams();
    qs.set("q", query);
    if (opts?.limit) qs.set("limit", String(opts.limit));
    if (opts?.online === false) qs.set("online", "false");
    return apiRequest<{ items: IconCandidate[] }>(`/api/icons/search?${qs.toString()}`);
  },

  recommendIcons: (input: {
    name?: string | null;
    providerName?: string | null;
    keywords?: string[];
    renewalUrl?: string | null;
    limit?: number;
    includeOnline?: boolean;
    includeFavicon?: boolean;
  }) =>
    apiRequest<{ items: IconCandidate[] }>("/api/icons/recommend", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  fetchWebsiteFavicon: (url: string) =>
    apiRequest<{ item: IconCandidate }>("/api/icons/favicon", {
      method: "POST",
      body: JSON.stringify({ url }),
    }),

  uploadCustomIcon: (input: { name: string; base64: string; mimeType?: string }) =>
    apiRequest<{ item: IconCandidate }>("/api/icons/upload", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  localizeIcon: (iconUrl: string) =>
    apiRequest<{ iconUrl: string; filename: string | null }>("/api/icons/localize", {
      method: "POST",
      body: JSON.stringify({ iconUrl }),
    }),
};
