import { z } from "zod";
import { CreateAssetInputSchema } from "./asset.js";
import {
  AssetKindSchema,
  AssetStatusSchema,
  CalendarDateSchema,
  CurrencyCodeSchema,
  IsoDatetimeSchema,
} from "./common.js";

// --- Renewa Native Export / Import Bundle ----------------------------------

export const RenewaExportBundleSchema = z.object({
  format: z.literal("renewa"),
  version: z.literal(1),
  exportedAt: IsoDatetimeSchema,
  primaryCurrency: CurrencyCodeSchema.optional(),
  assets: z.array(CreateAssetInputSchema),
});
export type RenewaExportBundle = z.infer<typeof RenewaExportBundleSchema>;

// --- Wallos JSON Import Contract -------------------------------------------
// Wallos exports cycle as 1=Daily, 2=Weekly, 3=Monthly, 4=Yearly (or string names)

export const WallosCycleSchema = z.union([
  z.number().int().min(1).max(4),
  z.enum(["Daily", "Weekly", "Monthly", "Yearly", "day", "week", "month", "year"]),
]);

export const WallosExportItemSchema = z.object({
  name: z.string().trim().min(1).max(160),
  price: z.union([z.number(), z.string()]),
  currency_code: z.string().trim().min(3).max(3).optional(),
  currency: z.string().trim().min(3).max(3).optional(),
  cycle: WallosCycleSchema.optional(),
  frequency: z.coerce.number().int().min(1).max(1000).optional(),
  next_payment: z.string().trim().nullable().optional(),
  start_date: z.string().trim().nullable().optional(),
  auto_renew: z.union([z.boolean(), z.number().int().min(0).max(1)]).optional(),
  notes: z.string().max(5000).nullable().optional(),
  url: z.string().trim().max(500).nullable().optional(),
  category: z.string().trim().max(80).nullable().optional(),
  category_name: z.string().trim().max(80).nullable().optional(),
  payment_method: z.string().trim().max(80).nullable().optional(),
  inactive: z.union([z.boolean(), z.number().int().min(0).max(1)]).optional(),
});
export type WallosExportItem = z.infer<typeof WallosExportItemSchema>;

export const WallosImportPayloadSchema = z.union([
  z.array(WallosExportItemSchema),
  z.object({
    subscriptions: z.array(WallosExportItemSchema),
  }),
]);
export type WallosImportPayload = z.infer<typeof WallosImportPayloadSchema>;

// --- Renewlet JSON Import Contract -----------------------------------------

export const RenewletExportItemSchema = z.object({
  name: z.string().trim().min(1).max(160),
  kind: AssetKindSchema.optional(),
  provider: z.string().trim().max(120).nullable().optional(),
  providerName: z.string().trim().max(120).nullable().optional(),
  category: z.string().trim().max(80).nullable().optional(),
  tags: z.array(z.string().trim().min(1).max(40)).optional(),
  amount: z.union([z.number(), z.string()]).optional(),
  price: z.union([z.number(), z.string()]).optional(),
  currency: z.string().trim().min(3).max(3).default("USD"),
  billingCycle: z
    .enum(["daily", "weekly", "monthly", "quarterly", "yearly", "one_time", "day", "week", "month", "quarter", "year"])
    .optional(),
  cycleUnit: z.enum(["day", "week", "month", "quarter", "year"]).optional(),
  cycleCount: z.coerce.number().int().min(1).max(1000).optional(),
  startedAt: CalendarDateSchema.nullable().optional(),
  nextRenewalAt: z.string().trim().nullable().optional(),
  nextRenewalDate: z.string().trim().nullable().optional(),
  autoRenew: z.boolean().optional(),
  status: AssetStatusSchema.optional(),
  url: z.string().trim().max(500).nullable().optional(),
  notes: z.string().max(5000).nullable().optional(),
});
export type RenewletExportItem = z.infer<typeof RenewletExportItemSchema>;

export const RenewletImportPayloadSchema = z.union([
  z.array(RenewletExportItemSchema),
  z.object({
    items: z.array(RenewletExportItemSchema).optional(),
    subscriptions: z.array(RenewletExportItemSchema).optional(),
    assets: z.array(RenewletExportItemSchema).optional(),
  }),
]);
export type RenewletImportPayload = z.infer<typeof RenewletImportPayloadSchema>;

export const ImportSourceFormatSchema = z.enum(["renewa", "wallos", "renewlet"]);
export type ImportSourceFormat = z.infer<typeof ImportSourceFormatSchema>;

export const ImportRequestSchema = z.object({
  format: ImportSourceFormatSchema,
  payload: z.unknown(),
  dryRun: z.boolean().default(true),
  skipDuplicates: z.boolean().default(true),
});
export type ImportRequest = z.infer<typeof ImportRequestSchema>;

export const ImportPreviewResultSchema = z.object({
  format: ImportSourceFormatSchema,
  totalParsed: z.number().int().min(0),
  readyToImport: z.number().int().min(0),
  duplicateCount: z.number().int().min(0),
  errors: z.array(
    z.object({
      index: z.number().int().min(0),
      name: z.string().optional(),
      message: z.string(),
    }),
  ),
  previewAssets: z.array(CreateAssetInputSchema),
});
export type ImportPreviewResult = z.infer<typeof ImportPreviewResultSchema>;
