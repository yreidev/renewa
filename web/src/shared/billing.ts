import {
  assertSafeInteger,
  bigIntToSafeNumber,
  divRoundHalfAwayFromZero,
} from "./currency.js";

export type BillingMode = "recurring" | "one_time" | "trial" | "free";
export type CycleUnit = "day" | "week" | "month" | "quarter" | "year";

export interface CalendarDateParts {
  readonly year: number;
  readonly month: number; // 1-12
  readonly day: number; // 1-31
}

export interface AdvanceRenewalOptions {
  readonly asOfDate?: string | Date;
  readonly anchorDay?: number;
  readonly minAdvances?: number;
}

export interface NormalizedCycleAmounts {
  readonly dailyMinor: number;
  readonly monthlyMinor: number;
  readonly yearlyMinor: number;
}

const MS_PER_DAY = 86_400_000;

export function isLeapYear(year: number): boolean {
  return (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
}

export function daysInMonth(year: number, month: number): number {
  if (!Number.isInteger(month) || month < 1 || month > 12) {
    throw new RangeError(`Invalid month: ${String(month)}`);
  }
  switch (month) {
    case 2:
      return isLeapYear(year) ? 29 : 28;
    case 4:
    case 6:
    case 9:
    case 11:
      return 30;
    default:
      return 31;
  }
}

export function formatCalendarDate(parts: CalendarDateParts): string {
  const y = String(parts.year).padStart(4, "0");
  const m = String(parts.month).padStart(2, "0");
  const d = String(parts.day).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

export function parseCalendarDate(input: string | Date): CalendarDateParts {
  if (input instanceof Date) {
    if (Number.isNaN(input.getTime())) {
      throw new RangeError("Invalid Date instance");
    }
    return {
      year: input.getUTCFullYear(),
      month: input.getUTCMonth() + 1,
      day: input.getUTCDate(),
    };
  }

  const trimmed = input.trim();
  const dateOnlyMatch = /^(\d{4})-(\d{2})-(\d{2})$/.exec(trimmed);
  if (dateOnlyMatch) {
    const year = Number.parseInt(dateOnlyMatch[1]!, 10);
    const month = Number.parseInt(dateOnlyMatch[2]!, 10);
    const day = Number.parseInt(dateOnlyMatch[3]!, 10);
    if (month < 1 || month > 12 || day < 1 || day > daysInMonth(year, month)) {
      throw new RangeError(`Invalid calendar date: "${input}"`);
    }
    return { year, month, day };
  }

  const isoDatePrefix = /^(\d{4})-(\d{2})-(\d{2})T/.exec(trimmed);
  if (isoDatePrefix) {
    const year = Number.parseInt(isoDatePrefix[1]!, 10);
    const month = Number.parseInt(isoDatePrefix[2]!, 10);
    const day = Number.parseInt(isoDatePrefix[3]!, 10);
    if (month < 1 || month > 12 || day < 1 || day > daysInMonth(year, month)) {
      throw new RangeError(`Invalid ISO date prefix: "${input}"`);
    }
  }

  const parsed = new Date(trimmed);
  if (Number.isNaN(parsed.getTime())) {
    throw new RangeError(`Invalid date string: "${input}"`);
  }
  return {
    year: parsed.getUTCFullYear(),
    month: parsed.getUTCMonth() + 1,
    day: parsed.getUTCDate(),
  };
}

export function toCalendarDateString(input: string | Date): string {
  return formatCalendarDate(parseCalendarDate(input));
}

export function toUtcMidnightMs(input: string | Date): number {
  const { year, month, day } = parseCalendarDate(input);
  return Date.UTC(year, month - 1, day);
}

/**
 * Exact integer calendar days from `from` to `to` (positive when `to` is after `from`).
 */
export function daysBetweenCalendarDates(from: string | Date, to: string | Date): number {
  return Math.trunc((toUtcMidnightMs(to) - toUtcMidnightMs(from)) / MS_PER_DAY);
}

function addDays(parts: CalendarDateParts, deltaDays: number): CalendarDateParts {
  const utcMs = Date.UTC(parts.year, parts.month - 1, parts.day) + deltaDays * MS_PER_DAY;
  const d = new Date(utcMs);
  return {
    year: d.getUTCFullYear(),
    month: d.getUTCMonth() + 1,
    day: d.getUTCDate(),
  };
}

function addMonthsClamped(
  parts: CalendarDateParts,
  deltaMonths: number,
  anchorDay?: number,
): CalendarDateParts {
  const zeroBasedMonth = parts.year * 12 + (parts.month - 1) + deltaMonths;
  const targetYear = Math.floor(zeroBasedMonth / 12);
  const targetMonth = ((zeroBasedMonth % 12) + 12) % 12 + 1;
  const desiredDay = anchorDay ?? parts.day;
  const clampedDay = Math.min(desiredDay, daysInMonth(targetYear, targetMonth));
  return {
    year: targetYear,
    month: targetMonth,
    day: clampedDay,
  };
}

function assertPositiveCycleCount(count: number): void {
  if (!Number.isSafeInteger(count) || count < 1) {
    throw new RangeError(`cycleCount must be a positive integer, received: ${String(count)}`);
  }
}

function assertOptionalAnchorDay(anchorDay: number | undefined): void {
  if (anchorDay !== undefined && (!Number.isInteger(anchorDay) || anchorDay < 1 || anchorDay > 31)) {
    throw new RangeError(`anchorDay must be an integer between 1 and 31, received: ${String(anchorDay)}`);
  }
}

/**
 * Deterministically adds `count` billing cycles of `unit` to a date.
 * Month/quarter/year progressions clamp end-of-month days (e.g. Jan 31 + 1 month -> Feb 28/29).
 */
export function addCycle(
  date: string | Date,
  unit: CycleUnit,
  count = 1,
  anchorDay?: number,
): string {
  assertPositiveCycleCount(count);
  assertOptionalAnchorDay(anchorDay);
  const parts = parseCalendarDate(date);

  switch (unit) {
    case "day":
      return formatCalendarDate(addDays(parts, count));
    case "week":
      return formatCalendarDate(addDays(parts, count * 7));
    case "month":
      return formatCalendarDate(addMonthsClamped(parts, count, anchorDay));
    case "quarter":
      return formatCalendarDate(addMonthsClamped(parts, count * 3, anchorDay));
    case "year":
      return formatCalendarDate(addMonthsClamped(parts, count * 12, anchorDay));
  }
}

/**
 * Deterministically subtracts `count` billing cycles of `unit` from a date.
 */
export function subtractCycle(
  date: string | Date,
  unit: CycleUnit,
  count = 1,
  anchorDay?: number,
): string {
  assertPositiveCycleCount(count);
  assertOptionalAnchorDay(anchorDay);
  const parts = parseCalendarDate(date);

  switch (unit) {
    case "day":
      return formatCalendarDate(addDays(parts, -count));
    case "week":
      return formatCalendarDate(addDays(parts, -count * 7));
    case "month":
      return formatCalendarDate(addMonthsClamped(parts, -count, anchorDay));
    case "quarter":
      return formatCalendarDate(addMonthsClamped(parts, -count * 3, anchorDay));
    case "year":
      return formatCalendarDate(addMonthsClamped(parts, -count * 12, anchorDay));
  }
}

/**
 * Advances a renewal date by at least `minAdvances` (default 1) cycles.
 * When `asOfDate` is provided, advances using exact multiples from the base date (avoiding
 * end-of-month day drift) until the resulting date is strictly after `asOfDate`.
 */
export function advanceRenewalDate(
  currentRenewalAt: string | Date,
  unit: CycleUnit,
  count = 1,
  options: AdvanceRenewalOptions = {},
): string {
  assertPositiveCycleCount(count);
  const { asOfDate, anchorDay, minAdvances = 1 } = options;
  assertOptionalAnchorDay(anchorDay);
  if (!Number.isSafeInteger(minAdvances) || minAdvances < 0) {
    throw new RangeError(`minAdvances must be a non-negative integer, received: ${String(minAdvances)}`);
  }

  const baseParts = parseCalendarDate(currentRenewalAt);
  const effectiveAnchor = anchorDay ?? baseParts.day;

  if (asOfDate === undefined) {
    const steps = Math.max(minAdvances, 1);
    return addCycle(formatCalendarDate(baseParts), unit, count * steps, effectiveAnchor);
  }

  const targetMs = toUtcMidnightMs(asOfDate);
  let steps = minAdvances;
  let candidate =
    steps === 0
      ? formatCalendarDate(baseParts)
      : addCycle(formatCalendarDate(baseParts), unit, count * steps, effectiveAnchor);

  const MAX_ITERATIONS = 10_000;
  while (toUtcMidnightMs(candidate) <= targetMs) {
    steps += 1;
    if (steps > MAX_ITERATIONS) {
      throw new RangeError("Exceeded maximum cycle advancement iterations");
    }
    candidate = addCycle(formatCalendarDate(baseParts), unit, count * steps, effectiveAnchor);
  }

  return candidate;
}

/**
 * Normalizes a recurring cycle amount (integer minor units) into exact integer daily, monthly,
 * and yearly equivalent costs using BigInt rational arithmetic (365 days/year, 12 months/year).
 * Non-recurring items (`free`, `one_time`) normalize to 0 recurring spend.
 */
export function normalizeCycleAmounts(params: {
  readonly amountMinor: number;
  readonly billingMode: BillingMode;
  readonly cycleUnit?: CycleUnit | null;
  readonly cycleCount?: number | null;
}): NormalizedCycleAmounts {
  assertSafeInteger(params.amountMinor, "amountMinor");
  if (
    params.billingMode === "free" ||
    params.billingMode === "one_time" ||
    !params.cycleUnit
  ) {
    return { dailyMinor: 0, monthlyMinor: 0, yearlyMinor: 0 };
  }

  const count = params.cycleCount ?? 1;
  assertPositiveCycleCount(count);

  const amount = BigInt(params.amountMinor);
  const c = BigInt(count);

  let daily: bigint;
  let monthly: bigint;
  let yearly: bigint;

  switch (params.cycleUnit) {
    case "day":
      daily = divRoundHalfAwayFromZero(amount, c);
      yearly = divRoundHalfAwayFromZero(amount * 365n, c);
      monthly = divRoundHalfAwayFromZero(amount * 365n, 12n * c);
      break;
    case "week":
      daily = divRoundHalfAwayFromZero(amount, 7n * c);
      yearly = divRoundHalfAwayFromZero(amount * 365n, 7n * c);
      monthly = divRoundHalfAwayFromZero(amount * 365n, 84n * c);
      break;
    case "month":
      monthly = divRoundHalfAwayFromZero(amount, c);
      yearly = divRoundHalfAwayFromZero(amount * 12n, c);
      daily = divRoundHalfAwayFromZero(amount * 12n, 365n * c);
      break;
    case "quarter":
      monthly = divRoundHalfAwayFromZero(amount, 3n * c);
      yearly = divRoundHalfAwayFromZero(amount * 4n, c);
      daily = divRoundHalfAwayFromZero(amount * 4n, 365n * c);
      break;
    case "year":
      yearly = divRoundHalfAwayFromZero(amount, c);
      monthly = divRoundHalfAwayFromZero(amount, 12n * c);
      daily = divRoundHalfAwayFromZero(amount, 365n * c);
      break;
  }

  return {
    dailyMinor: bigIntToSafeNumber(daily, "dailyMinor"),
    monthlyMinor: bigIntToSafeNumber(monthly, "monthlyMinor"),
    yearlyMinor: bigIntToSafeNumber(yearly, "yearlyMinor"),
  };
}
