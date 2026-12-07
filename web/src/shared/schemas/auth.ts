import { z } from "zod";
import {
  CurrencyCodeSchema,
  IdSchema,
  IsoDatetimeSchema,
  UserRoleSchema,
} from "./common.js";

export const UserSchema = z.object({
  id: IdSchema,
  email: z.email(),
  username: z.string().trim().min(2).max(40),
  role: UserRoleSchema,
  primaryCurrency: CurrencyCodeSchema,
  timezone: z.string().trim().min(1).max(64),
  locale: z.string().trim().min(2).max(16),
  createdAt: IsoDatetimeSchema,
});
export type User = z.infer<typeof UserSchema>;

export const SetupAdminInputSchema = z.object({
  email: z.email().trim().toLowerCase(),
  username: z
    .string()
    .trim()
    .min(2)
    .max(40)
    .regex(/^[a-zA-Z0-9_.-]+$/, "Username may only contain letters, digits, _, ., and -"),
  password: z.string().min(8).max(128),
  primaryCurrency: CurrencyCodeSchema.default("CNY"),
  timezone: z.string().trim().min(1).max(64).default("Asia/Shanghai"),
  locale: z.string().trim().min(2).max(16).default("zh-CN"),
});
export type SetupAdminInput = z.infer<typeof SetupAdminInputSchema>;

export const RegisterInputSchema = SetupAdminInputSchema;
export type RegisterInput = z.infer<typeof RegisterInputSchema>;

export const LoginInputSchema = z.object({
  identifier: z.string().trim().min(1).max(128), // email or username
  password: z.string().min(1).max(128),
});
export type LoginInput = z.infer<typeof LoginInputSchema>;

export const UpdateUserProfileSchema = z.object({
  username: z
    .string()
    .trim()
    .min(2)
    .max(40)
    .regex(/^[a-zA-Z0-9_.-]+$/)
    .optional(),
  primaryCurrency: CurrencyCodeSchema.optional(),
  timezone: z.string().trim().min(1).max(64).optional(),
  locale: z.string().trim().min(2).max(16).optional(),
});
export type UpdateUserProfile = z.infer<typeof UpdateUserProfileSchema>;

export const ChangePasswordInputSchema = z.object({
  currentPassword: z.string().min(1).max(128),
  newPassword: z.string().min(8).max(128),
});
export type ChangePasswordInput = z.infer<typeof ChangePasswordInputSchema>;

export const SessionSummarySchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  deviceSummary: z.string().nullable(),
  expiresAt: IsoDatetimeSchema,
  createdAt: IsoDatetimeSchema,
  isCurrent: z.boolean().optional(),
});
export type SessionSummary = z.infer<typeof SessionSummarySchema>;

export const ExchangeRateSourceSchema = z.enum(["frankfurter", "open_er_api", "manual"]);
export type ExchangeRateSource = z.infer<typeof ExchangeRateSourceSchema>;

export const SystemSettingsSchema = z.object({
  allowRegistration: z.boolean().default(false),
  exchangeRateSource: ExchangeRateSourceSchema.default("frankfurter"),
  exchangeRateSyncIntervalHours: z.number().int().min(1).max(168).default(12),
  outboundProxyNote: z.string().max(500).nullable().default(null),
  allowLanMonitoring: z.boolean().default(false),
  demoMode: z.boolean().default(false),
  demoResetCron: z.string().max(64).default("0 */6 * * *"),
  updatedAt: IsoDatetimeSchema.optional(),
});
export type SystemSettings = z.infer<typeof SystemSettingsSchema>;

export const UpdateSystemSettingsSchema = SystemSettingsSchema.omit({
  demoMode: true,
  updatedAt: true,
}).partial();
export type UpdateSystemSettings = z.infer<typeof UpdateSystemSettingsSchema>;

export const ExchangeRateSchema = z.object({
  id: IdSchema,
  userId: IdSchema.nullable(), // null = global system rate, non-null = user override
  baseCurrency: CurrencyCodeSchema,
  quoteCurrency: CurrencyCodeSchema,
  rate: z.number().positive(),
  isManualOverride: z.boolean().default(false),
  fetchedAt: IsoDatetimeSchema,
});
export type ExchangeRate = z.infer<typeof ExchangeRateSchema>;

export const UpsertExchangeRateInputSchema = z
  .object({
    baseCurrency: CurrencyCodeSchema,
    quoteCurrency: CurrencyCodeSchema,
    rate: z.number().positive().finite(),
    isManualOverride: z.boolean().default(true),
  })
  .refine((data) => data.baseCurrency !== data.quoteCurrency, {
    message: "baseCurrency and quoteCurrency must be different",
    path: ["quoteCurrency"],
  });
export type UpsertExchangeRateInput = z.infer<typeof UpsertExchangeRateInputSchema>;
