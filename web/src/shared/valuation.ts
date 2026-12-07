import {
  daysBetweenCalendarDates,
  parseCalendarDate,
  subtractCycle,
  toCalendarDateString,
  type BillingMode,
  type CycleUnit,
} from "./billing.js";
import {
  assertSafeInteger,
  bigIntToSafeNumber,
  convertAmountMinor,
  divRoundHalfAwayFromZero,
  normalizeCurrencyCode,
  resolveExchangeRate,
  type ExchangeRateQuote,
} from "./currency.js";

export interface VpsRemainingValueInput {
  readonly amountMinor: number;
  readonly currency: string;
  readonly billingMode: BillingMode;
  readonly cycleUnit?: CycleUnit | null;
  readonly cycleCount?: number | null;
  readonly startedAt?: string | null;
  readonly nextRenewalAt?: string | null;
  readonly asOfDate?: string | Date;
  readonly primaryCurrency: string;
  readonly exchangeRates: readonly ExchangeRateQuote[];
  readonly askingPriceMinor?: number | null;
  readonly askingCurrency?: string | null;
}

export interface VpsRemainingValueResult {
  readonly isCalculable: boolean;
  readonly isExpired: boolean;
  readonly asOfDate: string;
  readonly cycleStartDate: string | null;
  readonly nextRenewalAt: string | null;
  readonly totalCycleDays: number;
  readonly rawRemainingDays: number;
  readonly remainingDays: number;
  readonly remainingRatio: number;
  readonly originalCurrency: string;
  readonly primaryCurrency: string;
  readonly exchangeRate: number;
  readonly remainingValueMinor: number;
  readonly remainingValuePrimaryMinor: number;
  readonly askingPricePrimaryMinor: number | null;
  readonly premiumDeltaPrimaryMinor: number | null;
  readonly premiumPercent: number | null;
}

/**
 * Calculates real-time VPS resale remaining value, remaining days, primary-currency equivalent,
 * and optional asking-price premium/discount delta using integer-safe BigInt arithmetic.
 */
export function calculateVpsRemainingValue(
  input: VpsRemainingValueInput,
): VpsRemainingValueResult {
  assertSafeInteger(input.amountMinor, "amountMinor");
  const originalCurrency = normalizeCurrencyCode(input.currency);
  const primaryCurrency = normalizeCurrencyCode(input.primaryCurrency);
  const asOfDate = toCalendarDateString(input.asOfDate ?? new Date());
  const exchangeRate = resolveExchangeRate(originalCurrency, primaryCurrency, input.exchangeRates);

  const askingPricePrimaryMinor =
    input.askingPriceMinor !== undefined && input.askingPriceMinor !== null
      ? convertAmountMinor(
          input.askingPriceMinor,
          input.askingCurrency ?? primaryCurrency,
          primaryCurrency,
          input.exchangeRates,
        )
      : null;

  if (
    !input.nextRenewalAt ||
    input.billingMode === "free" ||
    input.billingMode === "one_time" ||
    !input.cycleUnit
  ) {
    return {
      isCalculable: false,
      isExpired: false,
      asOfDate,
      cycleStartDate: null,
      nextRenewalAt: input.nextRenewalAt ? toCalendarDateString(input.nextRenewalAt) : null,
      totalCycleDays: 0,
      rawRemainingDays: 0,
      remainingDays: 0,
      remainingRatio: 0,
      originalCurrency,
      primaryCurrency,
      exchangeRate,
      remainingValueMinor: 0,
      remainingValuePrimaryMinor: 0,
      askingPricePrimaryMinor,
      premiumDeltaPrimaryMinor: null,
      premiumPercent: null,
    };
  }

  const nextRenewalDate = toCalendarDateString(input.nextRenewalAt);
  const cycleCount = input.cycleCount ?? 1;
  const anchorDay = input.startedAt ? parseCalendarDate(input.startedAt).day : undefined;
  const cycleStartDate = subtractCycle(nextRenewalDate, input.cycleUnit, cycleCount, anchorDay);
  const totalCycleDays = Math.max(daysBetweenCalendarDates(cycleStartDate, nextRenewalDate), 1);

  const rawRemainingDays = daysBetweenCalendarDates(asOfDate, nextRenewalDate);
  const isExpired = rawRemainingDays <= 0;
  const remainingDays = Math.max(rawRemainingDays, 0);
  const effectiveDays = Math.min(remainingDays, totalCycleDays);

  const ratioScaled = divRoundHalfAwayFromZero(
    BigInt(effectiveDays) * 1_000_000n,
    BigInt(totalCycleDays),
  );
  const remainingRatio = Number(ratioScaled) / 1_000_000;

  const remainingValueMinor = isExpired
    ? 0
    : bigIntToSafeNumber(
        divRoundHalfAwayFromZero(
          BigInt(input.amountMinor) * BigInt(effectiveDays),
          BigInt(totalCycleDays),
        ),
        "remainingValueMinor",
      );

  const remainingValuePrimaryMinor = isExpired
    ? 0
    : convertAmountMinor(
        remainingValueMinor,
        originalCurrency,
        primaryCurrency,
        input.exchangeRates,
      );

  let premiumDeltaPrimaryMinor: number | null = null;
  let premiumPercent: number | null = null;

  if (askingPricePrimaryMinor !== null) {
    premiumDeltaPrimaryMinor = bigIntToSafeNumber(
      BigInt(askingPricePrimaryMinor) - BigInt(remainingValuePrimaryMinor),
      "premiumDeltaPrimaryMinor",
    );
    if (remainingValuePrimaryMinor > 0) {
      const pctScaled = divRoundHalfAwayFromZero(
        BigInt(premiumDeltaPrimaryMinor) * 10_000n,
        BigInt(remainingValuePrimaryMinor),
      );
      premiumPercent = Number(pctScaled) / 100;
    }
  }

  return {
    isCalculable: true,
    isExpired,
    asOfDate,
    cycleStartDate,
    nextRenewalAt: nextRenewalDate,
    totalCycleDays,
    rawRemainingDays,
    remainingDays,
    remainingRatio,
    originalCurrency,
    primaryCurrency,
    exchangeRate,
    remainingValueMinor,
    remainingValuePrimaryMinor,
    askingPricePrimaryMinor,
    premiumDeltaPrimaryMinor,
    premiumPercent,
  };
}

export type CostSharePaidStatus = "paid" | "pending" | "overdue";

export interface CostShareItemInput {
  readonly id?: string;
  readonly memberName: string;
  readonly shareAmountMinor: number;
  readonly currency: string;
  readonly paidStatus: CostSharePaidStatus;
}

export interface CostShareCalculationInput {
  readonly assetAmountMinor: number;
  readonly assetCurrency: string;
  readonly primaryCurrency: string;
  readonly exchangeRates: readonly ExchangeRateQuote[];
  readonly shares: readonly CostShareItemInput[];
}

export interface CostShareBreakdownItem {
  readonly id?: string;
  readonly memberName: string;
  readonly originalCurrency: string;
  readonly shareAmountMinor: number;
  readonly shareAmountAssetMinor: number;
  readonly shareAmountPrimaryMinor: number;
  readonly paidStatus: CostSharePaidStatus;
}

export interface CostShareSummary {
  readonly assetCurrency: string;
  readonly primaryCurrency: string;
  readonly grossAssetMinor: number;
  readonly grossPrimaryMinor: number;
  readonly totalSharedAssetMinor: number;
  readonly totalSharedPrimaryMinor: number;
  readonly paidSharedPrimaryMinor: number;
  readonly unpaidSharedPrimaryMinor: number;
  readonly netOwnerAssetMinor: number;
  readonly netOwnerPrimaryMinor: number;
  readonly netOwnerAfterPaidPrimaryMinor: number;
  readonly shareCount: number;
  readonly paidShareCount: number;
  readonly unpaidShareCount: number;
  readonly isOverRecovered: boolean;
  readonly breakdown: readonly CostShareBreakdownItem[];
}

/**
 * Calculates owner net cost after subtracting family/group cost-sharing seats.
 * All accumulations use exact integer BigInt arithmetic across currencies.
 */
export function calculateCostShareSummary(
  input: CostShareCalculationInput,
): CostShareSummary {
  assertSafeInteger(input.assetAmountMinor, "assetAmountMinor");
  const assetCurrency = normalizeCurrencyCode(input.assetCurrency);
  const primaryCurrency = normalizeCurrencyCode(input.primaryCurrency);

  const grossAssetMinor = input.assetAmountMinor;
  const grossPrimaryMinor = convertAmountMinor(
    grossAssetMinor,
    assetCurrency,
    primaryCurrency,
    input.exchangeRates,
  );

  let totalSharedAsset = 0n;
  let totalSharedPrimary = 0n;
  let paidSharedPrimary = 0n;
  let unpaidSharedPrimary = 0n;
  let paidShareCount = 0;
  let unpaidShareCount = 0;

  const breakdown: CostShareBreakdownItem[] = [];

  for (const share of input.shares) {
    assertSafeInteger(share.shareAmountMinor, "shareAmountMinor");
    const shareCurrency = normalizeCurrencyCode(share.currency);
    const shareAmountAssetMinor = convertAmountMinor(
      share.shareAmountMinor,
      shareCurrency,
      assetCurrency,
      input.exchangeRates,
    );
    const shareAmountPrimaryMinor = convertAmountMinor(
      share.shareAmountMinor,
      shareCurrency,
      primaryCurrency,
      input.exchangeRates,
    );

    totalSharedAsset += BigInt(shareAmountAssetMinor);
    totalSharedPrimary += BigInt(shareAmountPrimaryMinor);

    if (share.paidStatus === "paid") {
      paidSharedPrimary += BigInt(shareAmountPrimaryMinor);
      paidShareCount += 1;
    } else {
      unpaidSharedPrimary += BigInt(shareAmountPrimaryMinor);
      unpaidShareCount += 1;
    }

    breakdown.push({
      ...(share.id !== undefined ? { id: share.id } : {}),
      memberName: share.memberName,
      originalCurrency: shareCurrency,
      shareAmountMinor: share.shareAmountMinor,
      shareAmountAssetMinor,
      shareAmountPrimaryMinor,
      paidStatus: share.paidStatus,
    });
  }

  const totalSharedAssetMinor = bigIntToSafeNumber(totalSharedAsset, "totalSharedAssetMinor");
  const totalSharedPrimaryMinor = bigIntToSafeNumber(totalSharedPrimary, "totalSharedPrimaryMinor");
  const paidSharedPrimaryMinor = bigIntToSafeNumber(paidSharedPrimary, "paidSharedPrimaryMinor");
  const unpaidSharedPrimaryMinor = bigIntToSafeNumber(
    unpaidSharedPrimary,
    "unpaidSharedPrimaryMinor",
  );
  const netOwnerAssetMinor = bigIntToSafeNumber(
    BigInt(grossAssetMinor) - totalSharedAsset,
    "netOwnerAssetMinor",
  );
  const netOwnerPrimaryMinor = bigIntToSafeNumber(
    BigInt(grossPrimaryMinor) - totalSharedPrimary,
    "netOwnerPrimaryMinor",
  );
  const netOwnerAfterPaidPrimaryMinor = bigIntToSafeNumber(
    BigInt(grossPrimaryMinor) - paidSharedPrimary,
    "netOwnerAfterPaidPrimaryMinor",
  );

  return {
    assetCurrency,
    primaryCurrency,
    grossAssetMinor,
    grossPrimaryMinor,
    totalSharedAssetMinor,
    totalSharedPrimaryMinor,
    paidSharedPrimaryMinor,
    unpaidSharedPrimaryMinor,
    netOwnerAssetMinor,
    netOwnerPrimaryMinor,
    netOwnerAfterPaidPrimaryMinor,
    shareCount: input.shares.length,
    paidShareCount,
    unpaidShareCount,
    isOverRecovered: netOwnerPrimaryMinor < 0,
    breakdown,
  };
}
