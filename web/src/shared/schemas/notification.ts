import { z } from "zod";
import {
  HttpUrlSchema,
  IdSchema,
  IsoDatetimeSchema,
  NotificationChannelTypeSchema,
  NotificationEventTypeSchema,
  NotificationLogStatusSchema,
} from "./common.js";

const TimeHmSchema = z
  .string()
  .trim()
  .regex(/^([01]\d|2[0-3]):[0-5]\d$/, "Time must use 24-hour HH:mm format");

export const TelegramChannelConfigSchema = z.object({
  type: z.literal("telegram"),
  botToken: z.string().trim().min(10).max(256),
  chatId: z.string().trim().min(1).max(64),
  parseMode: z.enum(["HTML", "MarkdownV2", "Plain"]).default("HTML"),
  threadId: z.number().int().positive().nullable().optional(),
});
export type TelegramChannelConfig = z.infer<typeof TelegramChannelConfigSchema>;

export const BarkChannelConfigSchema = z.object({
  type: z.literal("bark"),
  serverUrl: HttpUrlSchema.default("https://api.day.app"),
  deviceKey: z.string().trim().min(1).max(256),
  group: z.string().trim().max(64).optional(),
  sound: z.string().trim().max(64).optional(),
  icon: HttpUrlSchema.optional(),
});
export type BarkChannelConfig = z.infer<typeof BarkChannelConfigSchema>;

export const SmtpChannelConfigSchema = z.object({
  type: z.literal("smtp"),
  host: z.string().trim().min(1).max(255),
  port: z.number().int().min(1).max(65535).default(465),
  secure: z.boolean().default(true),
  username: z.string().trim().min(1).max(255),
  password: z.string().min(1).max(256),
  from: z.string().trim().min(3).max(255),
  to: z.array(z.email()).min(1).max(20),
});
export type SmtpChannelConfig = z.infer<typeof SmtpChannelConfigSchema>;

export const WecomChannelConfigSchema = z.object({
  type: z.literal("wecom"),
  webhookUrl: HttpUrlSchema,
  mentionedList: z.array(z.string().trim().min(1).max(64)).max(20).optional(),
});
export type WecomChannelConfig = z.infer<typeof WecomChannelConfigSchema>;

export const FeishuChannelConfigSchema = z.object({
  type: z.literal("feishu"),
  webhookUrl: HttpUrlSchema,
  secret: z.string().trim().max(256).optional(),
});
export type FeishuChannelConfig = z.infer<typeof FeishuChannelConfigSchema>;

export const NtfyChannelConfigSchema = z.object({
  type: z.literal("ntfy"),
  serverUrl: HttpUrlSchema.default("https://ntfy.sh"),
  topic: z.string().trim().min(1).max(128),
  token: z.string().trim().max(256).optional(),
  username: z.string().trim().max(128).optional(),
  password: z.string().max(256).optional(),
  priority: z.number().int().min(1).max(5).default(3),
});
export type NtfyChannelConfig = z.infer<typeof NtfyChannelConfigSchema>;

export const WebhookChannelConfigSchema = z.object({
  type: z.literal("webhook"),
  url: HttpUrlSchema,
  method: z.enum(["POST", "PUT"]).default("POST"),
  headers: z.record(z.string(), z.string()).optional(),
  secret: z.string().trim().max(256).optional(),
  bodyTemplate: z.string().max(8000).optional(),
});
export type WebhookChannelConfig = z.infer<typeof WebhookChannelConfigSchema>;

export const NotificationChannelConfigSchema = z.discriminatedUnion("type", [
  TelegramChannelConfigSchema,
  BarkChannelConfigSchema,
  SmtpChannelConfigSchema,
  WecomChannelConfigSchema,
  FeishuChannelConfigSchema,
  NtfyChannelConfigSchema,
  WebhookChannelConfigSchema,
]);
export type NotificationChannelConfig = z.infer<typeof NotificationChannelConfigSchema>;

export const NotificationChannelSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  type: NotificationChannelTypeSchema,
  name: z.string().trim().min(1).max(120),
  maskedConfig: z.record(z.string(), z.unknown()),
  enabled: z.boolean().default(true),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type NotificationChannel = z.infer<typeof NotificationChannelSchema>;

export const CreateNotificationChannelInputSchema = z.object({
  name: z.string().trim().min(1).max(120),
  config: NotificationChannelConfigSchema,
  enabled: z.boolean().default(true),
});
export type CreateNotificationChannelInput = z.infer<
  typeof CreateNotificationChannelInputSchema
>;

export const UpdateNotificationChannelInputSchema = z.object({
  name: z.string().trim().min(1).max(120).optional(),
  config: NotificationChannelConfigSchema.optional(),
  enabled: z.boolean().optional(),
});
export type UpdateNotificationChannelInput = z.infer<
  typeof UpdateNotificationChannelInputSchema
>;

export const NotificationRuleSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  assetId: IdSchema.nullable().default(null), // null = global default rule
  name: z.string().trim().min(1).max(120),
  renewalDaysBefore: z.array(z.number().int().min(0).max(365)).max(15).default([7, 3, 1, 0]),
  cancelByDaysBefore: z.array(z.number().int().min(0).max(90)).max(15).default([3, 2, 1, 0]),
  monitorFailureThreshold: z.number().int().min(1).max(100).default(3),
  notifyOnMonitorRecover: z.boolean().default(true),
  allowedWindowStart: TimeHmSchema.nullable().default("08:00"),
  allowedWindowEnd: TimeHmSchema.nullable().default("22:00"),
  channelIds: z.array(IdSchema).default([]),
  enabled: z.boolean().default(true),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type NotificationRule = z.infer<typeof NotificationRuleSchema>;

export const CreateNotificationRuleInputSchema = NotificationRuleSchema.omit({
  id: true,
  userId: true,
  createdAt: true,
  updatedAt: true,
});
export type CreateNotificationRuleInput = z.infer<typeof CreateNotificationRuleInputSchema>;

export const UpdateNotificationRuleInputSchema = CreateNotificationRuleInputSchema.partial();
export type UpdateNotificationRuleInput = z.infer<typeof UpdateNotificationRuleInputSchema>;

export const NotificationLogSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  channelId: IdSchema.nullable(),
  assetId: IdSchema.nullable(),
  monitorId: IdSchema.nullable().optional(),
  eventType: NotificationEventTypeSchema,
  dedupeKey: z.string().trim().min(1).max(255),
  status: NotificationLogStatusSchema,
  responseSummary: z.string().max(2000).nullable(),
  sentAt: IsoDatetimeSchema,
});
export type NotificationLog = z.infer<typeof NotificationLogSchema>;
