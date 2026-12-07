import { z } from "zod";
import {
  AssetKindSchema,
  AssetStatusSchema,
  BillingModeSchema,
  CalendarDateSchema,
  CostSharePaidStatusSchema,
  CurrencyCodeSchema,
  CycleUnitSchema,
  HexColorSchema,
  HttpUrlSchema,
  IdSchema,
  IsoDatetimeSchema,
  NonNegativeMinorAmountSchema,
} from "./common.js";

export const AssetVpsProfileSchema = z.object({
  assetId: IdSchema,
  userId: IdSchema,
  ipAddress: z.string().trim().max(128).nullable().default(null),
  ipv6Address: z.string().trim().max(128).nullable().default(null),
  regionCode: z.string().trim().max(32).nullable().default(null),
  datacenter: z.string().trim().max(120).nullable().default(null),
  routeTags: z.array(z.string().trim().min(1).max(40)).max(20).default([]),
  cpuCores: z.number().positive().max(1024).nullable().default(null),
  memoryMb: z.number().int().positive().max(16_777_216).nullable().default(null),
  diskGb: z.number().int().positive().max(1_048_576).nullable().default(null),
  diskType: z.string().trim().max(32).nullable().default(null),
  bandwidthMbps: z.number().int().positive().max(1_000_000).nullable().default(null),
  trafficLimitGb: z.number().int().nonnegative().max(100_000_000).nullable().default(null),
  trafficResetDay: z.number().int().min(1).max(31).nullable().default(null),
  panelUrl: HttpUrlSchema.nullable().default(null),
});
export type AssetVpsProfile = z.infer<typeof AssetVpsProfileSchema>;

export const AssetVpsProfileInputSchema = AssetVpsProfileSchema.omit({
  assetId: true,
  userId: true,
}).partial();
export type AssetVpsProfileInput = z.infer<typeof AssetVpsProfileInputSchema>;

export const AssetDomainProfileSchema = z.object({
  assetId: IdSchema,
  userId: IdSchema,
  domainName: z.string().trim().min(1).max(255),
  registrar: z.string().trim().max(120).nullable().default(null),
  nameservers: z.array(z.string().trim().min(1).max(255)).max(16).default([]),
  autoSyncRdap: z.boolean().default(true),
  sslHost: z.string().trim().max(255).nullable().default(null),
  sslPort: z.number().int().min(1).max(65535).default(443),
  autoSyncSsl: z.boolean().default(true),
  lastSyncedAt: IsoDatetimeSchema.nullable().default(null),
  lastSyncError: z.string().max(1000).nullable().default(null),
});
export type AssetDomainProfile = z.infer<typeof AssetDomainProfileSchema>;

export const AssetDomainProfileInputSchema = AssetDomainProfileSchema.omit({
  assetId: true,
  userId: true,
  lastSyncedAt: true,
  lastSyncError: true,
}).partial({
  registrar: true,
  nameservers: true,
  autoSyncRdap: true,
  sslHost: true,
  sslPort: true,
  autoSyncSsl: true,
});
export type AssetDomainProfileInput = z.infer<typeof AssetDomainProfileInputSchema>;

export const AssetCostShareSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  assetId: IdSchema,
  memberName: z.string().trim().min(1).max(80),
  contact: z.string().trim().max(160).nullable().default(null),
  shareAmountMinor: NonNegativeMinorAmountSchema,
  currency: CurrencyCodeSchema,
  nextCollectAt: CalendarDateSchema.nullable().default(null),
  paidStatus: CostSharePaidStatusSchema.default("pending"),
  notes: z.string().max(1000).nullable().default(null),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type AssetCostShare = z.infer<typeof AssetCostShareSchema>;

export const CreateAssetCostShareInputSchema = z.object({
  memberName: z.string().trim().min(1).max(80),
  contact: z.string().trim().max(160).nullable().optional(),
  shareAmountMinor: NonNegativeMinorAmountSchema,
  currency: CurrencyCodeSchema,
  nextCollectAt: CalendarDateSchema.nullable().optional(),
  paidStatus: CostSharePaidStatusSchema.default("pending"),
  notes: z.string().max(1000).nullable().optional(),
});
export type CreateAssetCostShareInput = z.infer<typeof CreateAssetCostShareInputSchema>;

export const UpdateAssetCostShareInputSchema = CreateAssetCostShareInputSchema.partial();
export type UpdateAssetCostShareInput = z.infer<typeof UpdateAssetCostShareInputSchema>;

export const AssetBaseSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  name: z.string().trim().min(1).max(160),
  kind: AssetKindSchema,
  providerName: z.string().trim().max(120).nullable().default(null),
  category: z.string().trim().max(80).nullable().default(null),
  tags: z.array(z.string().trim().min(1).max(40)).max(30).default([]),
  iconUrl: z.string().trim().max(500).nullable().default(null),
  brandColor: HexColorSchema.nullable().default(null),
  renewalUrl: HttpUrlSchema.nullable().default(null),
  notes: z.string().max(5000).nullable().default(null),
  amountMinor: NonNegativeMinorAmountSchema,
  currency: CurrencyCodeSchema,
  billingMode: BillingModeSchema,
  cycleUnit: CycleUnitSchema.nullable().default(null),
  cycleCount: z.number().int().min(1).max(1000).nullable().default(null),
  startedAt: CalendarDateSchema.nullable().default(null),
  nextRenewalAt: CalendarDateSchema.nullable().default(null),
  autoRenew: z.boolean().default(true),
  cancelByAt: CalendarDateSchema.nullable().default(null),
  status: AssetStatusSchema.default("active"),
  disposedAt: CalendarDateSchema.nullable().default(null),
  disposedAmountMinor: NonNegativeMinorAmountSchema.nullable().default(null),
  disposedCurrency: CurrencyCodeSchema.nullable().default(null),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type AssetBase = z.infer<typeof AssetBaseSchema>;

export const AssetDetailSchema = AssetBaseSchema.extend({
  vpsProfile: AssetVpsProfileSchema.nullable().optional(),
  domainProfile: AssetDomainProfileSchema.nullable().optional(),
  costShares: z.array(AssetCostShareSchema).default([]),
});
export type AssetDetail = z.infer<typeof AssetDetailSchema>;

const CreateAssetBaseObjectSchema = z.object({
  name: z.string().trim().min(1).max(160),
  kind: AssetKindSchema.default("subscription"),
  providerName: z.string().trim().max(120).nullable().optional(),
  category: z.string().trim().max(80).nullable().optional(),
  tags: z.array(z.string().trim().min(1).max(40)).max(30).default([]),
  iconUrl: z.string().trim().max(500).nullable().optional(),
  brandColor: HexColorSchema.nullable().optional(),
  renewalUrl: HttpUrlSchema.nullable().optional(),
  notes: z.string().max(5000).nullable().optional(),
  amountMinor: NonNegativeMinorAmountSchema.default(0),
  currency: CurrencyCodeSchema.default("USD"),
  billingMode: BillingModeSchema.default("recurring"),
  cycleUnit: CycleUnitSchema.nullable().optional(),
  cycleCount: z.number().int().min(1).max(1000).nullable().optional(),
  startedAt: CalendarDateSchema.nullable().optional(),
  nextRenewalAt: CalendarDateSchema.nullable().optional(),
  autoRenew: z.boolean().default(true),
  cancelByAt: CalendarDateSchema.nullable().optional(),
  status: AssetStatusSchema.default("active"),
  disposedAt: CalendarDateSchema.nullable().optional(),
  disposedAmountMinor: NonNegativeMinorAmountSchema.nullable().optional(),
  disposedCurrency: CurrencyCodeSchema.nullable().optional(),
  vpsProfile: AssetVpsProfileInputSchema.nullable().optional(),
  domainProfile: AssetDomainProfileInputSchema.nullable().optional(),
});

export const CreateAssetInputSchema = CreateAssetBaseObjectSchema.superRefine((data, ctx) => {
  if (data.billingMode === "recurring" && !data.cycleUnit) {
    ctx.addIssue({
      code: "custom",
      path: ["cycleUnit"],
      message: "cycleUnit is required when billingMode is recurring",
    });
  }
  if (data.kind !== "vps" && data.vpsProfile) {
    ctx.addIssue({
      code: "custom",
      path: ["vpsProfile"],
      message: "vpsProfile is only valid when kind is vps",
    });
  }
  if (data.kind !== "domain" && data.kind !== "ssl" && data.domainProfile) {
    ctx.addIssue({
      code: "custom",
      path: ["domainProfile"],
      message: "domainProfile is only valid when kind is domain or ssl",
    });
  }
});
export type CreateAssetInput = z.infer<typeof CreateAssetInputSchema>;

export const UpdateAssetInputSchema = CreateAssetBaseObjectSchema.partial();
export type UpdateAssetInput = z.infer<typeof UpdateAssetInputSchema>;

export const RenewAssetInputSchema = z.object({
  cycles: z.number().int().min(1).max(120).default(1),
  nextRenewalAt: CalendarDateSchema.optional(),
  amountMinor: NonNegativeMinorAmountSchema.optional(),
  currency: CurrencyCodeSchema.optional(),
  notes: z.string().max(1000).optional(),
});
export type RenewAssetInput = z.infer<typeof RenewAssetInputSchema>;

export const DisposeAssetInputSchema = z.object({
  disposedAt: CalendarDateSchema,
  disposedAmountMinor: NonNegativeMinorAmountSchema,
  disposedCurrency: CurrencyCodeSchema,
  notes: z.string().max(1000).optional(),
});
export type DisposeAssetInput = z.infer<typeof DisposeAssetInputSchema>;

export const AssetListFilterSchema = z.object({
  kind: AssetKindSchema.optional(),
  status: AssetStatusSchema.optional(),
  category: z.string().trim().max(80).optional(),
  tag: z.string().trim().max(40).optional(),
  search: z.string().trim().max(160).optional(),
  dueWithinDays: z.coerce.number().int().min(0).max(3650).optional(),
});
export type AssetListFilter = z.infer<typeof AssetListFilterSchema>;
