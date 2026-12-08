import { z } from "zod";
import {
  CreateAssetInputSchema,
  DisposeAssetInputSchema,
  RenewAssetInputSchema,
  UpdateAssetInputSchema,
} from "./asset.js";
import {
  AiProviderTypeSchema,
  AssetKindSchema,
  BillingModeSchema,
  CalendarDateSchema,
  CurrencyCodeSchema,
  CycleUnitSchema,
  HttpUrlSchema,
  IdSchema,
  IsoDatetimeSchema,
  MailSourceTypeSchema,
  NonNegativeMinorAmountSchema,
  ProposalActionTypeSchema,
  ProposalSourceSchema,
  ProposalStatusSchema,
} from "./common.js";
import { UpdateNotificationRuleInputSchema } from "./notification.js";

// --- AI BYOK Configuration -------------------------------------------------

export const AiConfigSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  providerType: AiProviderTypeSchema,
  baseUrl: HttpUrlSchema.nullable().default(null),
  maskedApiKey: z.string(),
  hasApiKey: z.boolean(),
  visionModel: z.string().trim().min(1).max(120),
  chatModel: z.string().trim().min(1).max(120),
  enabled: z.boolean().default(true),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type AiConfig = z.infer<typeof AiConfigSchema>;

export const UpsertAiConfigInputSchema = z.object({
  providerType: AiProviderTypeSchema,
  baseUrl: HttpUrlSchema.nullable().optional(),
  apiKey: z.string().trim().min(1).max(512).optional(), // optional on update to retain stored key
  visionModel: z.string().trim().min(1).max(120),
  chatModel: z.string().trim().min(1).max(120),
  enabled: z.boolean().default(true),
});
export type UpsertAiConfigInput = z.infer<typeof UpsertAiConfigInputSchema>;

// --- Mail Sources (IMAP / Webhook) -----------------------------------------

export const ImapMailSourceConfigSchema = z.object({
  type: z.literal("imap"),
  host: z.string().trim().min(1).max(255),
  port: z.number().int().min(1).max(65535).default(993),
  secure: z.boolean().default(true),
  username: z.string().trim().min(1).max(255),
  password: z.string().min(1).max(256),
  mailbox: z.string().trim().min(1).max(120).default("INBOX"),
  senderFilter: z.array(z.string().trim().min(1).max(255)).max(50).default([]),
  subjectKeywords: z
    .array(z.string().trim().min(1).max(100))
    .max(50)
    .default(["invoice", "receipt", "renewal", "billing", "账单", "续费"]),
  pollIntervalMinutes: z.number().int().min(5).max(1440).default(30),
});
export type ImapMailSourceConfig = z.infer<typeof ImapMailSourceConfigSchema>;

export const WebhookMailSourceConfigSchema = z.object({
  type: z.literal("webhook"),
  webhookSecret: z.string().trim().min(16).max(256),
  allowedSenders: z.array(z.string().trim().min(1).max(255)).max(50).default([]),
});
export type WebhookMailSourceConfig = z.infer<typeof WebhookMailSourceConfigSchema>;

export const MailSourceConfigSchema = z.discriminatedUnion("type", [
  ImapMailSourceConfigSchema,
  WebhookMailSourceConfigSchema,
]);
export type MailSourceConfig = z.infer<typeof MailSourceConfigSchema>;

export const MailSourceSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  type: MailSourceTypeSchema,
  name: z.string().trim().min(1).max(120),
  maskedConfig: z.record(z.string(), z.unknown()),
  lastUid: z.number().int().nonnegative().nullable().default(null),
  lastPolledAt: IsoDatetimeSchema.nullable().default(null),
  lastError: z.string().max(1000).nullable().default(null),
  enabled: z.boolean().default(true),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type MailSource = z.infer<typeof MailSourceSchema>;

export const CreateMailSourceInputSchema = z.object({
  name: z.string().trim().min(1).max(120),
  config: MailSourceConfigSchema,
  enabled: z.boolean().default(true),
});
export type CreateMailSourceInput = z.infer<typeof CreateMailSourceInputSchema>;

export const UpdateMailSourceInputSchema = z.object({
  name: z.string().trim().min(1).max(120).optional(),
  config: MailSourceConfigSchema.optional(),
  enabled: z.boolean().optional(),
});
export type UpdateMailSourceInput = z.infer<typeof UpdateMailSourceInputSchema>;

// --- Telegram Bidirectional Binding ----------------------------------------

export const TelegramBindingSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  chatId: z.string().trim().min(1).max(64),
  telegramUserId: z.string().trim().max(64).nullable().default(null),
  telegramUsername: z.string().trim().max(120).nullable().default(null),
  sessionContext: z.record(z.string(), z.unknown()).default({}),
  enabled: z.boolean().default(true),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type TelegramBinding = z.infer<typeof TelegramBindingSchema>;

export const TelegramBindTokenResponseSchema = z.object({
  bindCode: z.string().min(6).max(64),
  expiresAt: IsoDatetimeSchema,
  botUsername: z.string().nullable(),
});
export type TelegramBindTokenResponse = z.infer<typeof TelegramBindTokenResponseSchema>;

// --- Agent Proposal Diff Contracts (Human-in-the-loop) ---------------------

export const IconCandidateSourceSchema = z.enum(["builtin", "iconify", "favicon"]);
export type IconCandidateSource = z.infer<typeof IconCandidateSourceSchema>;

export const IconCandidateSchema = z.object({
  id: z.string().trim().min(1).max(160),
  label: z.string().trim().min(1).max(120),
  source: IconCandidateSourceSchema,
  /** Persistent local URL or preview endpoint (e.g. /api/icons/svg/netflix or /api/icons/iconify/logos/netflix-icon) */
  iconUrl: z.string().trim().min(1).max(500),
  brandColor: z
    .string()
    .trim()
    .regex(/^#[0-9a-fA-F]{6}$/)
    .nullable()
    .optional(),
  monochrome: z.boolean().optional(),
});
export type IconCandidate = z.infer<typeof IconCandidateSchema>;

export const ProposalDiffFieldSchema = z.object({
  field: z.string().min(1),
  label: z.string().min(1),
  before: z.unknown(),
  after: z.unknown(),
});
export type ProposalDiffField = z.infer<typeof ProposalDiffFieldSchema>;

export const CreateAssetProposalPayloadSchema = z.object({
  actionType: z.literal("create_asset"),
  asset: CreateAssetInputSchema,
  iconCandidates: z.array(IconCandidateSchema).max(12).optional(),
});
export type CreateAssetProposalPayload = z.infer<typeof CreateAssetProposalPayloadSchema>;

export const UpdateAssetProposalPayloadSchema = z.object({
  actionType: z.literal("update_asset"),
  targetAssetId: IdSchema,
  patch: UpdateAssetInputSchema,
  diffFields: z.array(ProposalDiffFieldSchema).default([]),
  iconCandidates: z.array(IconCandidateSchema).max(12).optional(),
});
export type UpdateAssetProposalPayload = z.infer<typeof UpdateAssetProposalPayloadSchema>;

export const RenewAssetProposalPayloadSchema = z.object({
  actionType: z.literal("renew_asset"),
  targetAssetId: IdSchema,
  renewal: RenewAssetInputSchema,
  diffFields: z.array(ProposalDiffFieldSchema).default([]),
});
export type RenewAssetProposalPayload = z.infer<typeof RenewAssetProposalPayloadSchema>;

export const ArchiveAssetProposalPayloadSchema = z.object({
  actionType: z.literal("archive_asset"),
  targetAssetId: IdSchema,
  archiveStatus: z.enum(["archived_sold", "expired", "paused", "pending_cancel"]).default("archived_sold"),
  disposal: DisposeAssetInputSchema.optional(),
  diffFields: z.array(ProposalDiffFieldSchema).default([]),
});
export type ArchiveAssetProposalPayload = z.infer<typeof ArchiveAssetProposalPayloadSchema>;

export const BatchUpdateRulesProposalPayloadSchema = z.object({
  actionType: z.literal("batch_update_rules"),
  assetIds: z.array(IdSchema).min(1).max(200),
  rulePatch: UpdateNotificationRuleInputSchema,
  diffFields: z.array(ProposalDiffFieldSchema).default([]),
});
export type BatchUpdateRulesProposalPayload = z.infer<
  typeof BatchUpdateRulesProposalPayloadSchema
>;

export const AgentProposalPayloadSchema = z.discriminatedUnion("actionType", [
  CreateAssetProposalPayloadSchema,
  UpdateAssetProposalPayloadSchema,
  RenewAssetProposalPayloadSchema,
  ArchiveAssetProposalPayloadSchema,
  BatchUpdateRulesProposalPayloadSchema,
]);
export type AgentProposalPayload = z.infer<typeof AgentProposalPayloadSchema>;

export const AgentProposalSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  source: ProposalSourceSchema,
  actionType: ProposalActionTypeSchema,
  targetAssetId: IdSchema.nullable().default(null),
  beforeSnapshot: z.record(z.string(), z.unknown()).nullable().default(null),
  proposedPayload: AgentProposalPayloadSchema,
  confidence: z.number().min(0).max(1).default(0.8),
  reasoningSummary: z.string().max(2000),
  rawExcerpt: z.string().max(10000).nullable().default(null),
  attachmentPath: z.string().max(500).nullable().default(null),
  status: ProposalStatusSchema.default("pending"),
  createdAt: IsoDatetimeSchema,
  resolvedAt: IsoDatetimeSchema.nullable().default(null),
});
export type AgentProposal = z.infer<typeof AgentProposalSchema>;

export const CreateAgentProposalInputSchema = z.object({
  source: ProposalSourceSchema,
  actionType: ProposalActionTypeSchema,
  targetAssetId: IdSchema.nullable().optional(),
  beforeSnapshot: z.record(z.string(), z.unknown()).nullable().optional(),
  proposedPayload: AgentProposalPayloadSchema,
  confidence: z.number().min(0).max(1).default(0.8),
  reasoningSummary: z.string().min(1).max(2000),
  rawExcerpt: z.string().max(10000).nullable().optional(),
  attachmentPath: z.string().max(500).nullable().optional(),
});
export type CreateAgentProposalInput = z.infer<typeof CreateAgentProposalInputSchema>;

export const ResolveAgentProposalInputSchema = z.object({
  decision: z.enum(["approve", "reject"]),
  editedPayload: AgentProposalPayloadSchema.optional(),
});
export type ResolveAgentProposalInput = z.infer<typeof ResolveAgentProposalInputSchema>;

// --- Multimodal Extraction & Copilot Chat Contracts ------------------------

export const MultimodalExtractedAssetSchema = z.object({
  suggestedAction: z.enum(["create_asset", "renew_asset", "update_asset"]),
  matchedAssetId: IdSchema.nullable().optional(),
  confidence: z.number().min(0).max(1),
  reasoningSummary: z.string().max(1000),
  name: z.string().trim().min(1).max(160),
  kind: AssetKindSchema,
  providerName: z.string().trim().max(120).nullable().optional(),
  category: z.string().trim().max(80).nullable().optional(),
  tags: z.array(z.string().trim().min(1).max(40)).max(20).default([]),
  amountMajor: z.string().trim().nullable().optional(), // Decimal string e.g. "19.99", converted deterministically via majorToMinor
  amountMinor: NonNegativeMinorAmountSchema.nullable().optional(),
  currency: CurrencyCodeSchema.default("USD"),
  billingMode: BillingModeSchema.default("recurring"),
  cycleUnit: CycleUnitSchema.nullable().optional(),
  cycleCount: z.number().int().min(1).max(1000).nullable().optional(),
  startedAt: CalendarDateSchema.nullable().optional(),
  nextRenewalAt: CalendarDateSchema.nullable().optional(),
  autoRenew: z.boolean().nullable().optional(),
  cancelByAt: CalendarDateSchema.nullable().optional(),
  renewalUrl: HttpUrlSchema.nullable().optional(),
  iconKeywords: z.array(z.string().trim().min(1).max(60)).max(6).optional(),
  notes: z.string().max(2000).nullable().optional(),
  vps: z
    .object({
      ipAddress: z.string().trim().max(128).nullable().optional(),
      ipv6Address: z.string().trim().max(128).nullable().optional(),
      regionCode: z.string().trim().max(32).nullable().optional(),
      datacenter: z.string().trim().max(120).nullable().optional(),
      routeTags: z.array(z.string().trim().min(1).max(40)).max(20).optional(),
      cpuCores: z.number().positive().max(1024).nullable().optional(),
      memoryMb: z.number().int().positive().nullable().optional(),
      diskGb: z.number().int().positive().nullable().optional(),
      diskType: z.string().trim().max(32).nullable().optional(),
      bandwidthMbps: z.number().int().positive().nullable().optional(),
      trafficLimitGb: z.number().int().nonnegative().nullable().optional(),
      trafficResetDay: z.number().int().min(1).max(31).nullable().optional(),
      panelUrl: HttpUrlSchema.nullable().optional(),
    })
    .nullable()
    .optional(),
  domain: z
    .object({
      domainName: z.string().trim().max(255).nullable().optional(),
      registrar: z.string().trim().max(120).nullable().optional(),
      sslHost: z.string().trim().max(255).nullable().optional(),
      sslPort: z.number().int().min(1).max(65535).nullable().optional(),
    })
    .nullable()
    .optional(),
});
export type MultimodalExtractedAsset = z.infer<typeof MultimodalExtractedAssetSchema>;

export const AgentImageMimeSchema = z.enum([
  "image/png",
  "image/jpeg",
  "image/webp",
  "image/gif",
]);

export const AgentImageAttachmentSchema = z.object({
  name: z.string().max(255).optional(),
  imageBase64: z.string().max(15_000_000),
  mimeType: AgentImageMimeSchema,
});
export type AgentImageAttachment = z.infer<typeof AgentImageAttachmentSchema>;

export const AgentPdfAttachmentSchema = z.object({
  name: z.string().max(255).optional(),
  base64: z.string().max(30_000_000).optional(),
  extractedText: z.string().max(50_000).optional(),
});
export type AgentPdfAttachment = z.infer<typeof AgentPdfAttachmentSchema>;

export const AgentChatMessageSchema = z.object({
  role: z.enum(["user", "assistant"]),
  content: z.string().max(20000),
  imageBase64: z.string().max(15_000_000).optional(),
  imageMimeType: AgentImageMimeSchema.optional(),
  images: z.array(AgentImageAttachmentSchema).max(8).optional(),
  pdfs: z.array(AgentPdfAttachmentSchema).max(4).optional(),
});
export type AgentChatMessage = z.infer<typeof AgentChatMessageSchema>;

export const AgentChatRequestSchema = z.object({
  messages: z.array(AgentChatMessageSchema).min(1).max(50),
  attachments: z.array(AgentImageAttachmentSchema).max(8).optional(),
  pdfs: z.array(AgentPdfAttachmentSchema).max(4).optional(),
  source: ProposalSourceSchema.default("web_cmdk"),
});
export type AgentChatRequest = z.infer<typeof AgentChatRequestSchema>;
