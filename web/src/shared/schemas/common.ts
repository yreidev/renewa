import { z } from "zod";
import { parseCalendarDate } from "../billing.js";

export const IdSchema = z.string().trim().min(1).max(64);

export const CurrencyCodeSchema = z
  .string()
  .trim()
  .toUpperCase()
  .regex(/^[A-Z]{3}$/, "Currency must be a 3-letter ISO 4217 code");

export const CalendarDateSchema = z
  .string()
  .trim()
  .regex(/^\d{4}-\d{2}-\d{2}$/, "Date must use YYYY-MM-DD format")
  .refine(
    (value) => {
      try {
        parseCalendarDate(value);
        return true;
      } catch {
        return false;
      }
    },
    { message: "Invalid calendar date" },
  );

export const IsoDatetimeSchema = z
  .string()
  .trim()
  .refine((value) => !Number.isNaN(Date.parse(value)), {
    message: "Invalid ISO 8601 datetime string",
  });

export const NonNegativeMinorAmountSchema = z
  .number()
  .int("Amount must be stored as an integer in minor currency units")
  .min(0)
  .max(Number.MAX_SAFE_INTEGER);

export const SignedMinorAmountSchema = z
  .number()
  .int("Amount must be stored as an integer in minor currency units")
  .min(Number.MIN_SAFE_INTEGER)
  .max(Number.MAX_SAFE_INTEGER);

export const HttpUrlSchema = z
  .string()
  .trim()
  .url()
  .refine((url) => url.startsWith("http://") || url.startsWith("https://"), {
    message: "URL must start with http:// or https://",
  });

export const HexColorSchema = z
  .string()
  .trim()
  .regex(/^#[0-9a-fA-F]{6}$/, "Color must be a 6-digit hex code like #3b82f6");

export const UserRoleSchema = z.enum(["admin", "member"]);
export type UserRole = z.infer<typeof UserRoleSchema>;

export const AssetKindSchema = z.enum(["subscription", "vps", "domain", "ssl", "other"]);
export type AssetKind = z.infer<typeof AssetKindSchema>;

export const BillingModeSchema = z.enum(["recurring", "one_time", "trial", "free"]);
export const CycleUnitSchema = z.enum(["day", "week", "month", "quarter", "year"]);

export const AssetStatusSchema = z.enum([
  "active",
  "trialing",
  "pending_cancel",
  "paused",
  "archived_sold",
  "expired",
]);
export type AssetStatus = z.infer<typeof AssetStatusSchema>;

export const CostSharePaidStatusSchema = z.enum(["paid", "pending", "overdue"]);

export const MonitorTypeSchema = z.enum(["http", "tcp"]);
export type MonitorType = z.infer<typeof MonitorTypeSchema>;

export const MonitorStateSchema = z.enum(["up", "down", "unknown"]);
export type MonitorState = z.infer<typeof MonitorStateSchema>;

export const HeartbeatStatusSchema = z.enum(["up", "down"]);
export type HeartbeatStatus = z.infer<typeof HeartbeatStatusSchema>;

export const NotificationChannelTypeSchema = z.enum([
  "telegram",
  "bark",
  "smtp",
  "wecom",
  "feishu",
  "ntfy",
  "webhook",
]);
export type NotificationChannelType = z.infer<typeof NotificationChannelTypeSchema>;

export const NotificationEventTypeSchema = z.enum([
  "renewal_reminder",
  "cancel_by_reminder",
  "monitor_down",
  "monitor_recovered",
  "domain_expiring",
  "ssl_expiring",
  "agent_proposal_created",
  "watchdog_digest",
  "test",
]);
export type NotificationEventType = z.infer<typeof NotificationEventTypeSchema>;

export const NotificationLogStatusSchema = z.enum(["sent", "failed", "skipped"]);
export type NotificationLogStatus = z.infer<typeof NotificationLogStatusSchema>;

export const ShareLinkTypeSchema = z.enum(["status_wall", "vps_card", "ical"]);
export type ShareLinkType = z.infer<typeof ShareLinkTypeSchema>;

export const AiProviderTypeSchema = z.enum([
  "openai",
  "anthropic",
  "gemini",
  "openai_compatible",
]);
export type AiProviderType = z.infer<typeof AiProviderTypeSchema>;

export const MailSourceTypeSchema = z.enum(["imap", "webhook"]);
export type MailSourceType = z.infer<typeof MailSourceTypeSchema>;

export const ProposalSourceSchema = z.enum([
  "web_cmdk",
  "web_drop",
  "telegram",
  "email_imap",
  "email_webhook",
  "watchdog",
]);
export type ProposalSource = z.infer<typeof ProposalSourceSchema>;

export const ProposalActionTypeSchema = z.enum([
  "create_asset",
  "update_asset",
  "renew_asset",
  "archive_asset",
  "batch_update_rules",
]);
export type ProposalActionType = z.infer<typeof ProposalActionTypeSchema>;

export const ProposalStatusSchema = z.enum(["pending", "approved", "rejected", "expired"]);
export type ProposalStatus = z.infer<typeof ProposalStatusSchema>;

export const PaginationQuerySchema = z.object({
  page: z.coerce.number().int().min(1).default(1),
  pageSize: z.coerce.number().int().min(1).max(200).default(50),
});
export type PaginationQuery = z.infer<typeof PaginationQuerySchema>;

export const ApiErrorSchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
    details: z.unknown().optional(),
  }),
});
export type ApiError = z.infer<typeof ApiErrorSchema>;
