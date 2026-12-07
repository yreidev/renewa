import { getCurrencySymbol } from "./currency.js";

const IPV4_REGEX = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;

/**
 * Masks an IPv4 address by replacing the last two octets (e.g. 198.51.100.42 -> 198.51.*.*).
 */
export function maskIpv4(ip: string): string {
  const trimmed = ip.trim();
  const match = IPV4_REGEX.exec(trimmed);
  if (!match) {
    return trimmed;
  }
  const octets = [match[1]!, match[2]!, match[3]!, match[4]!].map((o) => Number.parseInt(o, 10));
  if (octets.some((o) => o < 0 || o > 255)) {
    return trimmed;
  }
  return `${match[1]}.${match[2]}.*.*`;
}

/**
 * Masks an IPv6 address while preserving at most the first two groups for network identification.
 */
export function maskIpv6(ip: string): string {
  const trimmed = ip.trim().replace(/^\[|\]$/g, "");
  if (!trimmed.includes(":")) {
    return trimmed;
  }
  const groups = trimmed.split(":").filter((g) => g.length > 0);
  if (groups.length === 0) {
    return "::****";
  }
  if (groups.length === 1) {
    return `${groups[0]}:****`;
  }
  return `${groups[0]}:${groups[1]}:****:****`;
}

/**
 * Auto-detects IPv4, IPv6, or host:port targets and masks the IP portion.
 */
export function maskIpAddress(input: string): string {
  const trimmed = input.trim();
  if (!trimmed) {
    return "";
  }

  // Bracketed IPv6 with optional port: [2001:db8::1]:443
  const bracketed = /^\[([^\]]+)\](:\d+)?$/.exec(trimmed);
  if (bracketed) {
    return `[${maskIpv6(bracketed[1]!)}]${bracketed[2] ?? ""}`;
  }

  // IPv4 with optional port: 198.51.100.42:22
  const ipv4Port = /^(\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})(:\d+)?$/.exec(trimmed);
  if (ipv4Port) {
    return `${maskIpv4(ipv4Port[1]!)}${ipv4Port[2] ?? ""}`;
  }

  if (trimmed.includes(":")) {
    return maskIpv6(trimmed);
  }

  return trimmed;
}

/**
 * Masks an email address while preserving domain context (e.g. alice@example.com -> al***@example.com).
 */
export function maskEmail(email: string): string {
  const trimmed = email.trim();
  const atIndex = trimmed.indexOf("@");
  if (atIndex <= 0 || atIndex === trimmed.length - 1) {
    return "***";
  }
  const local = trimmed.slice(0, atIndex);
  const domain = trimmed.slice(atIndex + 1);
  const visibleCount = local.length <= 2 ? 1 : 2;
  return `${local.slice(0, visibleCount)}***@${domain}`;
}

export interface MaskSecretOptions {
  readonly prefixLength?: number;
  readonly suffixLength?: number;
}

/**
 * Masks API keys, tokens, and passwords so raw secrets are never returned over APIs or logs.
 */
export function maskSecret(secret: string, options: MaskSecretOptions = {}): string {
  const trimmed = secret.trim();
  if (!trimmed) {
    return "";
  }
  const prefixLength = options.prefixLength ?? 4;
  const suffixLength = options.suffixLength ?? 4;
  const minLengthToPartialMask = prefixLength + suffixLength + 4;

  if (trimmed.length < minLengthToPartialMask) {
    return "********";
  }
  return `${trimmed.slice(0, prefixLength)}****${trimmed.slice(-suffixLength)}`;
}

/**
 * Masks embedded username:password credentials inside URLs (e.g. webhook or proxy URLs).
 */
export function maskUrlCredentials(rawUrl: string): string {
  const trimmed = rawUrl.trim();
  const match = /^([a-zA-Z][a-zA-Z0-9+.-]*:\/\/)([^/?#@]+)@(.*)$/.exec(trimmed);
  if (!match) {
    return trimmed;
  }
  const [, scheme, userInfo, rest] = match;
  const hasPassword = userInfo!.includes(":");
  return `${scheme}${hasPassword ? "***:***" : "***"}@${rest}`;
}

/**
 * Returns a masked monetary display string suitable for privacy mode / public screenshots.
 */
export function maskAmount(currency?: string): string {
  if (!currency) {
    return "****";
  }
  try {
    const symbol = getCurrencySymbol(currency);
    return `${symbol}****`;
  } catch {
    return "****";
  }
}
