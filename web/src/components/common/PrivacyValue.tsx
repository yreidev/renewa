import { usePrivacy } from "@/contexts/privacy-context";
import { formatIpSafe, formatMoneySafe } from "@/lib/format";

interface MoneyTextProps {
  amountMinor: number | null | undefined;
  currency: string;
  showCode?: boolean;
  forceMasked?: boolean;
  className?: string;
}

export function MoneyText({
  amountMinor,
  currency,
  showCode = false,
  forceMasked,
  className = "",
}: MoneyTextProps) {
  const { privacyMode } = usePrivacy();
  const masked = forceMasked ?? privacyMode;

  return (
    <span className={`tabular-nums ${masked ? "tracking-wider text-muted" : ""} ${className}`}>
      {formatMoneySafe(amountMinor, currency, { masked, showCode })}
    </span>
  );
}

interface IpTextProps {
  ip: string | null | undefined;
  forceMasked?: boolean;
  className?: string;
}

export function IpText({ ip, forceMasked, className = "" }: IpTextProps) {
  const { privacyMode } = usePrivacy();
  const masked = forceMasked ?? privacyMode;

  return (
    <span className={`font-mono tabular-nums ${className}`}>
      {formatIpSafe(ip, masked)}
    </span>
  );
}
