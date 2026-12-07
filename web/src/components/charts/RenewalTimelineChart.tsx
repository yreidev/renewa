import { addCycle, toCalendarDateString } from "@renewa/shared";
import { useMemo, useState } from "react";
import { usePrivacy } from "@/contexts/privacy-context";
import { formatMoneySafe } from "@/lib/format";
import type { DashboardUpcomingRenewal } from "@/lib/types";

interface RenewalTimelineChartProps {
  renewals: DashboardUpcomingRenewal[];
  currency: string;
  days?: number;
}

export function RenewalTimelineChart({
  renewals,
  currency,
  days = 30,
}: RenewalTimelineChartProps) {
  const { privacyMode } = usePrivacy();
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);

  const buckets = useMemo(() => {
    const todayStr = toCalendarDateString(new Date());
    const map = new Map<string, { date: string; totalMinor: number; names: string[] }>();

    for (let i = 0; i < days; i += 1) {
      const dateStr = i === 0 ? todayStr : addCycle(todayStr, "day", i);
      map.set(dateStr, { date: dateStr, totalMinor: 0, names: [] });
    }

    for (const item of renewals) {
      const key = item.nextRenewalAt.slice(0, 10);
      const bucket = map.get(key);
      if (bucket) {
        bucket.totalMinor += item.convertedAmountMinor;
        bucket.names.push(item.name);
      }
    }

    return Array.from(map.values());
  }, [renewals, days]);

  const maxMinor = Math.max(...buckets.map((b) => b.totalMinor), 1);
  const total30d = buckets.reduce((sum, b) => sum + b.totalMinor, 0);
  const activeBucket = hoveredIdx !== null ? buckets[hoveredIdx] ?? null : null;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between text-xs text-muted">
        <span>
          {activeBucket
            ? `${activeBucket.date} · ${
                activeBucket.names.length > 0
                  ? activeBucket.names.join("、")
                  : "当日无预计扣费"
              }`
            : `未来 ${days} 天预计扣费总计`}
        </span>
        <span className="font-semibold text-foreground tabular-nums">
          {formatMoneySafe(activeBucket ? activeBucket.totalMinor : total30d, currency, {
            masked: privacyMode,
          })}
        </span>
      </div>

      <div className="relative h-24 w-full">
        <svg viewBox={`0 0 ${days * 12} 88`} preserveAspectRatio="none" className="h-full w-full">
          <line
            x1="0"
            y1="82"
            x2={days * 12}
            y2="82"
            stroke="var(--border)"
            strokeWidth="1"
          />
          {buckets.map((bucket, idx) => {
            const hasBill = bucket.totalMinor > 0;
            const barHeight = hasBill
              ? Math.max((bucket.totalMinor / maxMinor) * 68, 8)
              : 4;
            const x = idx * 12 + 2;
            const y = 82 - barHeight;
            const isHovered = hoveredIdx === idx;
            const fill = !hasBill
              ? "var(--border)"
              : idx <= 3
                ? "var(--danger)"
                : idx <= 10
                  ? "var(--warning)"
                  : "var(--accent)";

            return (
              <g
                key={bucket.date}
                className="cursor-pointer"
                onMouseEnter={() => setHoveredIdx(idx)}
                onMouseLeave={() => setHoveredIdx(null)}
              >
                <rect x={idx * 12} y="0" width="12" height="88" fill="transparent" />
                <rect
                  x={x}
                  y={y}
                  width="8"
                  height={barHeight}
                  rx="3"
                  fill={fill}
                  opacity={hasBill ? (isHovered ? 1 : 0.82) : isHovered ? 0.65 : 0.35}
                />
              </g>
            );
          })}
        </svg>
      </div>

      <div className="flex items-center justify-between text-[11px] text-muted tabular-nums">
        <span>今天</span>
        <span>+10 天</span>
        <span>+20 天</span>
        <span>+{days} 天</span>
      </div>
    </div>
  );
}
