export interface CurrencyInfo {
  readonly code: string;
  readonly decimals: number;
  readonly symbol: string;
  readonly name: string;
}

export interface ExchangeRateQuote {
  readonly baseCurrency: string;
  readonly quoteCurrency: string;
  readonly rate: number | string;
}

export interface FormatMoneyOptions {
  readonly locale?: string;
  readonly showSymbol?: boolean;
  readonly showCode?: boolean;
  readonly masked?: boolean;
}

export interface Rational {
  readonly numerator: bigint;
  readonly denominator: bigint;
}

/**
 * ISO 4217 currency precision table.
 * Amounts are ALWAYS stored and summed in integer minor units.
 * Examples: USD/CNY/TWD = 2 decimals (100 minor = 1 major), JPY/KRW = 0 decimals, KWD = 3 decimals.
 */
export const CURRENCY_CATALOG: readonly CurrencyInfo[] = [
  { code: "CNY", decimals: 2, symbol: "¥", name: "Chinese Yuan" },
  { code: "USD", decimals: 2, symbol: "$", name: "US Dollar" },
  { code: "EUR", decimals: 2, symbol: "€", name: "Euro" },
  { code: "GBP", decimals: 2, symbol: "£", name: "British Pound" },
  { code: "HKD", decimals: 2, symbol: "HK$", name: "Hong Kong Dollar" },
  { code: "TWD", decimals: 2, symbol: "NT$", name: "New Taiwan Dollar" },
  { code: "JPY", decimals: 0, symbol: "¥", name: "Japanese Yen" },
  { code: "KRW", decimals: 0, symbol: "₩", name: "South Korean Won" },
  { code: "SGD", decimals: 2, symbol: "S$", name: "Singapore Dollar" },
  { code: "AUD", decimals: 2, symbol: "A$", name: "Australian Dollar" },
  { code: "CAD", decimals: 2, symbol: "C$", name: "Canadian Dollar" },
  { code: "CHF", decimals: 2, symbol: "CHF", name: "Swiss Franc" },
  { code: "RUB", decimals: 2, symbol: "₽", name: "Russian Ruble" },
  { code: "TRY", decimals: 2, symbol: "₺", name: "Turkish Lira" },
  { code: "MYR", decimals: 2, symbol: "RM", name: "Malaysian Ringgit" },
  { code: "THB", decimals: 2, symbol: "฿", name: "Thai Baht" },
  { code: "PHP", decimals: 2, symbol: "₱", name: "Philippine Peso" },
  { code: "INR", decimals: 2, symbol: "₹", name: "Indian Rupee" },
  { code: "BRL", decimals: 2, symbol: "R$", name: "Brazilian Real" },
  { code: "PLN", decimals: 2, symbol: "zł", name: "Polish Zloty" },
  { code: "SEK", decimals: 2, symbol: "kr", name: "Swedish Krona" },
  { code: "NOK", decimals: 2, symbol: "kr", name: "Norwegian Krone" },
  { code: "DKK", decimals: 2, symbol: "kr", name: "Danish Krone" },
  { code: "NZD", decimals: 2, symbol: "NZ$", name: "New Zealand Dollar" },
  { code: "MXN", decimals: 2, symbol: "MX$", name: "Mexican Peso" },
  { code: "AED", decimals: 2, symbol: "AED", name: "UAE Dirham" },
  { code: "SAR", decimals: 2, symbol: "SAR", name: "Saudi Riyal" },
  { code: "IDR", decimals: 2, symbol: "Rp", name: "Indonesian Rupiah" },
  { code: "VND", decimals: 0, symbol: "₫", name: "Vietnamese Dong" },
  { code: "CLP", decimals: 0, symbol: "CLP$", name: "Chilean Peso" },
  { code: "ISK", decimals: 0, symbol: "kr", name: "Icelandic Krona" },
  { code: "ZAR", decimals: 2, symbol: "R", name: "South African Rand" },
  { code: "CZK", decimals: 2, symbol: "Kč", name: "Czech Koruna" },
  { code: "HUF", decimals: 2, symbol: "Ft", name: "Hungarian Forint" },
  { code: "UAH", decimals: 2, symbol: "₴", name: "Ukrainian Hryvnia" },
  { code: "ARS", decimals: 2, symbol: "ARS$", name: "Argentine Peso" },
  { code: "BHD", decimals: 3, symbol: "BD", name: "Bahraini Dinar" },
  { code: "JOD", decimals: 3, symbol: "JD", name: "Jordanian Dinar" },
  { code: "KWD", decimals: 3, symbol: "KD", name: "Kuwaiti Dinar" },
  { code: "OMR", decimals: 3, symbol: "OMR", name: "Omani Rial" },
  { code: "TND", decimals: 3, symbol: "DT", name: "Tunisian Dinar" },
] as const;

export const CURRENCY_MAP: ReadonlyMap<string, CurrencyInfo> = new Map(
  CURRENCY_CATALOG.map((info) => [info.code, info]),
);

const MAX_SAFE_BIGINT = BigInt(Number.MAX_SAFE_INTEGER);
const MIN_SAFE_BIGINT = BigInt(Number.MIN_SAFE_INTEGER);

export function normalizeCurrencyCode(currency: string): string {
  const normalized = currency.trim().toUpperCase();
  if (!/^[A-Z]{3}$/.test(normalized)) {
    throw new RangeError(`Invalid ISO 4217 currency code: "${currency}"`);
  }
  return normalized;
}

export function getCurrencyInfo(currency: string): CurrencyInfo {
  const code = normalizeCurrencyCode(currency);
  return (
    CURRENCY_MAP.get(code) ?? {
      code,
      decimals: 2,
      symbol: code,
      name: code,
    }
  );
}

export function getCurrencyDecimals(currency: string): number {
  return getCurrencyInfo(currency).decimals;
}

export function getCurrencySymbol(currency: string): string {
  return getCurrencyInfo(currency).symbol;
}

export function assertSafeInteger(value: number, label = "value"): void {
  if (!Number.isSafeInteger(value)) {
    throw new RangeError(`${label} must be a safe integer, received: ${String(value)}`);
  }
}

export function bigIntToSafeNumber(value: bigint, label = "value"): number {
  if (value > MAX_SAFE_BIGINT || value < MIN_SAFE_BIGINT) {
    throw new RangeError(`${label} exceeds JavaScript safe integer range: ${value.toString()}`);
  }
  return Number(value);
}

/**
 * Exact BigInt division using round-half-away-from-zero.
 */
export function divRoundHalfAwayFromZero(numerator: bigint, denominator: bigint): bigint {
  if (denominator === 0n) {
    throw new RangeError("Division by zero");
  }
  const negative = (numerator < 0n) !== (denominator < 0n);
  const absNum = numerator < 0n ? -numerator : numerator;
  const absDen = denominator < 0n ? -denominator : denominator;

  let quotient = absNum / absDen;
  const remainder = absNum % absDen;
  if (remainder * 2n >= absDen) {
    quotient += 1n;
  }
  return negative ? -quotient : quotient;
}

function gcdBigInt(a: bigint, b: bigint): bigint {
  let x = a < 0n ? -a : a;
  let y = b < 0n ? -b : b;
  while (y !== 0n) {
    const t = x % y;
    x = y;
    y = t;
  }
  return x === 0n ? 1n : x;
}

function reduceRational(numerator: bigint, denominator: bigint): Rational {
  if (denominator === 0n) {
    throw new RangeError("Rational denominator cannot be zero");
  }
  const sign = denominator < 0n ? -1n : 1n;
  const n = numerator * sign;
  const d = denominator * sign;
  const g = gcdBigInt(n, d);
  return { numerator: n / g, denominator: d / g };
}

/**
 * Parses a decimal string or finite number (including scientific notation) into an exact Rational.
 */
export function parseDecimalToRational(value: string | number): Rational {
  let raw: string;
  if (typeof value === "number") {
    if (!Number.isFinite(value)) {
      throw new RangeError(`Expected finite number, received: ${String(value)}`);
    }
    raw = value.toString();
  } else {
    raw = value.trim().replaceAll(",", "");
  }

  const match = /^([+-]?)(?:(\d+)(?:\.(\d*))?|\.(\d+))(?:[eE]([+-]?\d+))?$/.exec(raw);
  if (!match) {
    throw new RangeError(`Invalid decimal numeric value: "${String(value)}"`);
  }

  const signStr = match[1] ?? "";
  const intPart = match[2] ?? "0";
  const fracPart = match[3] ?? match[4] ?? "";
  const expPart = match[5] ? Number.parseInt(match[5], 10) : 0;

  if (!Number.isSafeInteger(expPart) || Math.abs(expPart) > 100) {
    throw new RangeError(`Decimal exponent out of supported range: "${String(value)}"`);
  }

  const digits = `${intPart}${fracPart}`;
  const sign = signStr === "-" ? -1n : 1n;
  const scale = expPart - fracPart.length;

  if (scale >= 0) {
    const numerator = sign * BigInt(digits) * 10n ** BigInt(scale);
    return { numerator, denominator: 1n };
  }
  const numerator = sign * BigInt(digits);
  const denominator = 10n ** BigInt(-scale);
  return reduceRational(numerator, denominator);
}

/**
 * Converts a major-unit decimal value (e.g. "19.99" USD) to exact minor-unit integer (1999).
 * Uses exact rational arithmetic and half-away-from-zero rounding (no IEEE-754 multiplication drift).
 */
export function majorToMinor(major: string | number, currency: string): number {
  const decimals = getCurrencyDecimals(currency);
  const rational = parseDecimalToRational(major);
  const factor = 10n ** BigInt(decimals);
  const minorBigInt = divRoundHalfAwayFromZero(rational.numerator * factor, rational.denominator);
  return bigIntToSafeNumber(minorBigInt, "amountMinor");
}

/**
 * Formats an integer minor-unit amount as an exact decimal string without floating-point artifacts.
 */
export function minorToMajorString(amountMinor: number, currency: string): string {
  assertSafeInteger(amountMinor, "amountMinor");
  const decimals = getCurrencyDecimals(currency);
  if (decimals === 0) {
    return String(amountMinor);
  }

  const negative = amountMinor < 0;
  const absVal = BigInt(amountMinor) < 0n ? -BigInt(amountMinor) : BigInt(amountMinor);
  const factor = 10n ** BigInt(decimals);
  const intPart = absVal / factor;
  const fracPart = (absVal % factor).toString().padStart(decimals, "0");
  return `${negative ? "-" : ""}${intPart.toString()}.${fracPart}`;
}

export function minorToMajorNumber(amountMinor: number, currency: string): number {
  return Number(minorToMajorString(amountMinor, currency));
}

/**
 * Formats integer minor-unit money for UI display.
 */
export function formatMoney(
  amountMinor: number,
  currency: string,
  options: FormatMoneyOptions = {},
): string {
  assertSafeInteger(amountMinor, "amountMinor");
  const info = getCurrencyInfo(currency);
  const { locale = "en-US", showSymbol = true, showCode = false, masked = false } = options;

  if (masked) {
    const base = showSymbol ? `${info.symbol}****` : "****";
    return showCode ? `${base} ${info.code}` : base;
  }

  const negative = amountMinor < 0;
  const absMinor = Math.abs(amountMinor);
  const majorStr = minorToMajorString(absMinor, info.code);
  const [intRaw = "0", fracRaw] = majorStr.split(".");

  const groupedInt = new Intl.NumberFormat(locale, {
    useGrouping: true,
    maximumFractionDigits: 0,
  }).format(BigInt(intRaw));

  const decimalSeparator =
    new Intl.NumberFormat(locale).formatToParts(1.1).find((p) => p.type === "decimal")?.value ?? ".";

  const formattedMagnitude = fracRaw !== undefined ? `${groupedInt}${decimalSeparator}${fracRaw}` : groupedInt;
  const signPrefix = negative ? "-" : "";
  const symbolPrefix = showSymbol ? info.symbol : "";
  const needsSpaceAfterSymbol =
    showSymbol && info.symbol.length > 1 && /^[A-Z]+$/.test(info.symbol);
  const body = `${signPrefix}${symbolPrefix}${needsSpaceAfterSymbol ? " " : ""}${formattedMagnitude}`;

  return showCode ? `${body} ${info.code}` : body;
}

/**
 * Exact integer-safe sum of minor-unit amounts.
 */
export function sumMinorAmounts(amounts: readonly number[]): number {
  let total = 0n;
  for (let i = 0; i < amounts.length; i += 1) {
    const amount = amounts[i]!;
    assertSafeInteger(amount, `amounts[${i}]`);
    total += BigInt(amount);
  }
  return bigIntToSafeNumber(total, "sumMinorAmounts");
}

function buildDirectLookup(
  from: string,
  to: string,
  quotes: readonly { base: string; quote: string; rational: Rational }[],
): Rational | null {
  for (const q of quotes) {
    if (q.base === from && q.quote === to) {
      return q.rational;
    }
  }
  for (const q of quotes) {
    if (q.base === to && q.quote === from) {
      return reduceRational(q.rational.denominator, q.rational.numerator);
    }
  }
  return null;
}

/**
 * Resolves an exact rational exchange rate (1 major unit of fromCurrency = rate major units of toCurrency).
 * Supports direct quote, inverse quote, and single-hop pivot (prioritizing USD, CNY, EUR).
 */
export function resolveExchangeRateRational(
  fromCurrency: string,
  toCurrency: string,
  rates: readonly ExchangeRateQuote[],
): Rational {
  const from = normalizeCurrencyCode(fromCurrency);
  const to = normalizeCurrencyCode(toCurrency);
  if (from === to) {
    return { numerator: 1n, denominator: 1n };
  }

  const parsedQuotes: { base: string; quote: string; rational: Rational }[] = [];
  const currencies = new Set<string>();

  for (const item of rates) {
    const base = normalizeCurrencyCode(item.baseCurrency);
    const quote = normalizeCurrencyCode(item.quoteCurrency);
    const rational = parseDecimalToRational(item.rate);
    if (rational.numerator <= 0n) {
      throw new RangeError(`Exchange rate for ${base}/${quote} must be positive, received: ${String(item.rate)}`);
    }
    parsedQuotes.push({ base, quote, rational });
    currencies.add(base);
    currencies.add(quote);
  }

  const direct = buildDirectLookup(from, to, parsedQuotes);
  if (direct) {
    return direct;
  }

  const preferredPivots = ["USD", "CNY", "EUR"];
  const pivotCandidates = [
    ...preferredPivots.filter((c) => c !== from && c !== to && currencies.has(c)),
    ...[...currencies].filter((c) => c !== from && c !== to && !preferredPivots.includes(c)),
  ];

  for (const pivot of pivotCandidates) {
    const leg1 = buildDirectLookup(from, pivot, parsedQuotes);
    if (!leg1) continue;
    const leg2 = buildDirectLookup(pivot, to, parsedQuotes);
    if (!leg2) continue;
    return reduceRational(leg1.numerator * leg2.numerator, leg1.denominator * leg2.denominator);
  }

  throw new Error(`No exchange rate path found from ${from} to ${to}`);
}

export function resolveExchangeRate(
  fromCurrency: string,
  toCurrency: string,
  rates: readonly ExchangeRateQuote[],
): number {
  const rational = resolveExchangeRateRational(fromCurrency, toCurrency, rates);
  // Compute high-precision decimal representation via BigInt scaling (12 decimal digits)
  const scaled = divRoundHalfAwayFromZero(rational.numerator * 1_000_000_000_000n, rational.denominator);
  return Number(scaled) / 1_000_000_000_000;
}

/**
 * Converts an integer minor-unit amount from one currency to another using exact BigInt rational math.
 */
export function convertAmountMinor(
  amountMinor: number,
  fromCurrency: string,
  toCurrency: string,
  rates: readonly ExchangeRateQuote[],
): number {
  assertSafeInteger(amountMinor, "amountMinor");
  const from = normalizeCurrencyCode(fromCurrency);
  const to = normalizeCurrencyCode(toCurrency);
  if (from === to) {
    return amountMinor;
  }

  const fromDecimals = getCurrencyDecimals(from);
  const toDecimals = getCurrencyDecimals(to);
  const rate = resolveExchangeRateRational(from, to, rates);

  const numerator = BigInt(amountMinor) * rate.numerator * 10n ** BigInt(toDecimals);
  const denominator = rate.denominator * 10n ** BigInt(fromDecimals);
  const converted = divRoundHalfAwayFromZero(numerator, denominator);
  return bigIntToSafeNumber(converted, "convertedAmountMinor");
}
