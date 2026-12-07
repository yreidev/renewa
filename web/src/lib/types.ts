import type {
  AgentProposal,
  AiConfig,
  AssetCostShare,
  AssetDetail,
  AssetDomainProfile,
  AssetKind,
  AssetStatus,
  AssetVpsProfile,
  CostShareSummary,
  ExchangeRate,
  MailSource,
  Monitor,
  MonitorHeartbeat,
  MonitorState,
  NotificationChannel,
  NotificationLog,
  NotificationRule,
  PublicStatusWallPayload,
  PublicVpsCardPayload,
  ShareLink,
  SystemSettings,
  TelegramBinding,
  User,
  VpsRemainingValueResult,
} from "@renewa/shared";

export interface SystemStatus {
  initialized: boolean;
  allowRegistration: boolean;
  demoMode: boolean;
  version: string;
  appName: string;
  demoCredentials?: {
    identifier: string;
    password: string;
  } | null;
}

export interface RatesResponse {
  rates: ExchangeRate[];
  overrides: ExchangeRate[];
  lastSyncedAt: string | null;
}

export interface AssetMonitorSummary {
  id: string;
  name: string;
  type: "http" | "tcp";
  currentState: MonitorState;
  uptime24h: number | null;
  avgLatencyMs: number | null;
  lastCheckedAt: string | null;
  heartbeats: MonitorHeartbeat[];
}

export interface AssetEnriched extends AssetDetail {
  vpsProfile?: AssetVpsProfile | null;
  domainProfile?: AssetDomainProfile | null;
  costShares: AssetCostShare[];
  convertedAmountMinor: number;
  monthlyEquivalentMinor: number;
  yearlyEquivalentMinor?: number;
  remainingValue?: VpsRemainingValueResult | null;
  costShareSummary?: CostShareSummary | null;
  monitorSummary?: AssetMonitorSummary | null;
}

export interface DashboardUpcomingRenewal {
  assetId: string;
  name: string;
  kind: AssetKind;
  providerName: string | null;
  brandColor: string | null;
  nextRenewalAt: string;
  daysUntil: number;
  amountMinor: number;
  currency: string;
  convertedAmountMinor: number;
  autoRenew: boolean;
  status: AssetStatus;
}

export interface DashboardTrialWarning {
  assetId: string;
  name: string;
  kind: AssetKind;
  providerName: string | null;
  cancelByAt: string;
  daysUntil: number;
  amountMinor: number;
  currency: string;
  convertedAmountMinor: number;
  status: AssetStatus;
}

export interface DashboardBreakdownItem {
  key: string;
  label: string;
  monthlyMinor: number;
  yearlyMinor?: number;
  count: number;
}

export interface DashboardPulseMonitorItem {
  id: string;
  name: string;
  assetId: string | null;
  assetName?: string | null;
  type: "http" | "tcp";
  target: string;
  currentState: MonitorState;
  uptime24h: number | null;
  avgLatencyMs: number | null;
  heartbeats: MonitorHeartbeat[];
}

export interface DashboardSummary {
  primaryCurrency: string;
  monthlyTotalMinor: number;
  yearlyTotalMinor: number;
  activeCount: number;
  trialingCount: number;
  pendingCancelCount: number;
  vpsTotalRemainingMinor: number;
  pendingProposalsCount: number;
  upcomingRenewals: DashboardUpcomingRenewal[];
  categoryBreakdown: DashboardBreakdownItem[];
  kindBreakdown: DashboardBreakdownItem[];
  currencyBreakdown: DashboardBreakdownItem[];
  pulseSummary: {
    total: number;
    up: number;
    down: number;
    unknown: number;
    avgLatencyMs: number | null;
    monitors: DashboardPulseMonitorItem[];
  };
  trialWarnings: DashboardTrialWarning[];
}

export interface CalendarEventItem {
  assetId: string;
  name: string;
  kind: AssetKind;
  providerName: string | null;
  brandColor: string | null;
  eventType?: "renewal" | "cancel_by";
  amountMinor: number;
  currency: string;
  convertedAmountMinor: number;
  status: AssetStatus;
  autoRenew: boolean;
}

export interface CalendarDayBucket {
  totalMinor: number;
  events: CalendarEventItem[];
}

export interface CalendarResponse {
  year: number;
  month: number;
  primaryCurrency: string;
  days: Record<string, CalendarDayBucket>;
}

export interface MonitorEnriched extends Monitor {
  assetName?: string | null;
  uptime24h: number | null;
  avgLatencyMs: number | null;
  heartbeats: MonitorHeartbeat[];
}

export interface AgentChatCard {
  type: string;
  title: string;
  subtitle?: string;
  metrics?: Array<{ label: string; value: string; tone?: "default" | "accent" | "success" | "warning" | "danger" }>;
  items?: Array<{ label: string; value: string; sublabel?: string; assetId?: string }>;
  data?: Record<string, unknown>;
}

export interface AgentChatResponse {
  reply: string;
  cards: AgentChatCard[];
  proposals: AgentProposal[];
}

export interface WatchdogFinding {
  id?: string;
  severity: "high" | "medium" | "low";
  category: string;
  title: string;
  description: string;
  assetId?: string | null;
  assetName?: string | null;
  suggestion?: string;
}

export interface WatchdogRunResult {
  summary: string;
  findings: WatchdogFinding[];
  createdProposals: AgentProposal[];
}

export interface TelegramIntegrationState {
  configured: boolean;
  enabled: boolean;
  mode: "polling" | "webhook";
  botUsername: string | null;
  maskedBotToken?: string | null;
  webhookUrl?: string | null;
  binding: TelegramBinding | null;
}

export type {
  AgentProposal,
  AiConfig,
  AssetCostShare,
  AssetDetail,
  AssetDomainProfile,
  AssetKind,
  AssetStatus,
  AssetVpsProfile,
  ExchangeRate,
  MailSource,
  Monitor,
  MonitorHeartbeat,
  MonitorState,
  NotificationChannel,
  NotificationLog,
  NotificationRule,
  PublicStatusWallPayload,
  PublicVpsCardPayload,
  ShareLink,
  SystemSettings,
  TelegramBinding,
  User,
  VpsRemainingValueResult,
};
