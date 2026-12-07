import { z } from "zod";
import {
  AssetKindSchema,
  AssetStatusSchema,
  CalendarDateSchema,
  CurrencyCodeSchema,
  CycleUnitSchema,
  HexColorSchema,
  IdSchema,
  IsoDatetimeSchema,
  MonitorStateSchema,
  NonNegativeMinorAmountSchema,
  ShareLinkTypeSchema,
  SignedMinorAmountSchema,
} from "./common.js";

export const ShareLinkConfigSchema = z.object({
  title: z.string().trim().max(120).optional(),
  subtitle: z.string().trim().max(240).optional(),
  hideAmounts: z.boolean().default(true),
  hideIpAddresses: z.boolean().default(true),
  showPulseBars: z.boolean().default(true),
  includedAssetIds: z.array(IdSchema).max(500).optional(),
  // VPS resale card specific overrides
  askingPriceMinor: NonNegativeMinorAmountSchema.nullable().optional(),
  askingCurrency: CurrencyCodeSchema.nullable().optional(),
  contactNote: z.string().trim().max(240).optional(),
});
export type ShareLinkConfig = z.infer<typeof ShareLinkConfigSchema>;

export const ShareLinkSchema = z.object({
  id: IdSchema,
  userId: IdSchema,
  type: ShareLinkTypeSchema,
  token: z.string().trim().min(16).max(128),
  assetId: IdSchema.nullable().default(null), // required when type === 'vps_card'
  config: ShareLinkConfigSchema,
  enabled: z.boolean().default(true),
  expiresAt: IsoDatetimeSchema.nullable().default(null),
  createdAt: IsoDatetimeSchema,
  updatedAt: IsoDatetimeSchema,
});
export type ShareLink = z.infer<typeof ShareLinkSchema>;

const CreateShareLinkBaseSchema = z.object({
  type: ShareLinkTypeSchema,
  assetId: IdSchema.nullable().optional(),
  config: ShareLinkConfigSchema.default({
    hideAmounts: true,
    hideIpAddresses: true,
    showPulseBars: true,
  }),
  enabled: z.boolean().default(true),
  expiresAt: IsoDatetimeSchema.nullable().optional(),
});

export const CreateShareLinkInputSchema = CreateShareLinkBaseSchema.superRefine((data, ctx) => {
  if (data.type === "vps_card" && !data.assetId) {
    ctx.addIssue({
      code: "custom",
      path: ["assetId"],
      message: "assetId is required when share link type is vps_card",
    });
  }
});
export type CreateShareLinkInput = z.infer<typeof CreateShareLinkInputSchema>;

export const UpdateShareLinkInputSchema = z.object({
  config: ShareLinkConfigSchema.partial().optional(),
  enabled: z.boolean().optional(),
  expiresAt: IsoDatetimeSchema.nullable().optional(),
});
export type UpdateShareLinkInput = z.infer<typeof UpdateShareLinkInputSchema>;

export const PublicPulseBarPointSchema = z.object({
  status: z.enum(["up", "down"]),
  latencyMs: z.number().int().nullable(),
  checkedAt: IsoDatetimeSchema,
});
export type PublicPulseBarPoint = z.infer<typeof PublicPulseBarPointSchema>;

export const PublicStatusWallAssetSchema = z.object({
  id: IdSchema,
  name: z.string(),
  kind: AssetKindSchema,
  providerName: z.string().nullable(),
  category: z.string().nullable(),
  brandColor: HexColorSchema.nullable(),
  status: AssetStatusSchema,
  nextRenewalAt: CalendarDateSchema.nullable(),
  displayAmount: z.string().nullable(), // null or masked when hideAmounts = true
  maskedIpAddress: z.string().nullable(),
  regionCode: z.string().nullable(),
  routeTags: z.array(z.string()).default([]),
  monitorState: MonitorStateSchema.nullable(),
  uptime24hPercent: z.number().min(0).max(100).nullable(),
  pulseBars: z.array(PublicPulseBarPointSchema).default([]),
});
export type PublicStatusWallAsset = z.infer<typeof PublicStatusWallAssetSchema>;

export const PublicStatusWallPayloadSchema = z.object({
  title: z.string(),
  subtitle: z.string().nullable(),
  generatedAt: IsoDatetimeSchema,
  hideAmounts: z.boolean(),
  hideIpAddresses: z.boolean(),
  showPulseBars: z.boolean(),
  totalActiveAssets: z.number().int().min(0),
  monthlyTotalDisplay: z.string().nullable(),
  assets: z.array(PublicStatusWallAssetSchema),
});
export type PublicStatusWallPayload = z.infer<typeof PublicStatusWallPayloadSchema>;

export const PublicVpsCardPayloadSchema = z.object({
  title: z.string(),
  assetName: z.string(),
  providerName: z.string().nullable(),
  brandColor: HexColorSchema.nullable(),
  maskedIpAddress: z.string().nullable(),
  regionCode: z.string().nullable(),
  datacenter: z.string().nullable(),
  routeTags: z.array(z.string()).default([]),
  specs: z.object({
    cpuCores: z.number().nullable(),
    memoryMb: z.number().int().nullable(),
    diskGb: z.number().int().nullable(),
    diskType: z.string().nullable(),
    bandwidthMbps: z.number().int().nullable(),
    trafficLimitGb: z.number().int().nullable(),
    trafficResetDay: z.number().int().nullable(),
  }),
  billing: z.object({
    amountMinor: NonNegativeMinorAmountSchema,
    currency: CurrencyCodeSchema,
    cycleUnit: CycleUnitSchema.nullable(),
    cycleCount: z.number().int().nullable(),
    nextRenewalAt: CalendarDateSchema.nullable(),
  }),
  valuation: z.object({
    asOfDate: CalendarDateSchema,
    remainingDays: z.number().int().min(0),
    totalCycleDays: z.number().int().min(0),
    remainingRatio: z.number().min(0).max(1),
    originalCurrency: CurrencyCodeSchema,
    primaryCurrency: CurrencyCodeSchema,
    exchangeRate: z.number().positive(),
    remainingValueMinor: NonNegativeMinorAmountSchema,
    remainingValuePrimaryMinor: NonNegativeMinorAmountSchema,
    askingPricePrimaryMinor: NonNegativeMinorAmountSchema.nullable(),
    premiumDeltaPrimaryMinor: SignedMinorAmountSchema.nullable(),
    premiumPercent: z.number().nullable(),
  }),
  pulse: z
    .object({
      state: MonitorStateSchema,
      uptime24hPercent: z.number().min(0).max(100).nullable(),
      avgLatencyMs: z.number().min(0).nullable(),
      bars: z.array(PublicPulseBarPointSchema),
    })
    .nullable(),
  contactNote: z.string().nullable(),
  generatedAt: IsoDatetimeSchema,
});
export type PublicVpsCardPayload = z.infer<typeof PublicVpsCardPayloadSchema>;
