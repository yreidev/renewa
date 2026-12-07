import { useState } from "react";
import { usePrivacy } from "@/contexts/privacy-context";
import { formatMoneySafe } from "@/lib/format";
import type { DashboardBreakdownItem } from "@/lib/types";

const PALETTE = [
  "#6366f1",
  "#0ea5e9",
  "#10b981",
  "#f59e0b",
  "#ec4899",
  "#8b5cf6",
  "#14b8a6",
  "#f97316",
];

interface SpendDonutChartProps {
  items: DashboardBreakdownItem[];
  currency: string;
  centerLabel?: string;
}

export function SpendDonutChart({
  items,
  currency,
  centerLabel = "月均支出",
}: SpendDonutChartProps) {
  const { privacyMode } = usePrivacy();
  const [hoveredIdx, setHoveredIdx] = useState<number | null>(null);

  const positiveItems = items.filter((item) => item.monthlyMinor > 0);
  const totalMinor = positiveItems.reduce((acc, item) => acc + item.monthlyMinor, 0);

  if (positiveItems.length === 0 || totalMinor <= 0) {
    return (
      <div className="flex h-44 items-center justify-center text-sm text-muted">
        暂无周期支出分布数据
      </div>
    );
  }

  const radius = 58;
  const strokeWidth = 18;
  const circumference = 2 * Math.PI * radius;

  let cumulative = 0;
  const segments = positiveItems.map((item, idx) => {
    const ratio = item.monthlyMinor / totalMinor;
    const dashLength = Math.max(ratio * circumference - 2, 2);
    const dashOffset = -cumulative * circumference;
    cumulative += ratio;
    return {
      ...item,
      ratio,
      color: PALETTE[idx % PALETTE.length]!,
      dashArray: `${dashLength} ${circumference}`,
      dashOffset,
    };
  });

  const activeSeg = hoveredIdx !== null ? segments[hoveredIdx] ?? null : null;

  return (
    <div className="flex flex-col items-center gap-4">
      <div className="relative size-44 shrink-0">
        <svg viewBox="0 0 160 160" className="size-full -rotate-90">
          <circle
            cx="80"
            cy="80"
            r={radius}
            fill="none"
            stroke="var(--border)"
            strokeWidth={strokeWidth}
            opacity={0.4}
          />
          {segments.map((seg, idx) => {
            const isHovered = hoveredIdx === idx;
            return (
              <circle
                key={seg.key}
                cx="80"
                cy="80"
                r={radius}
                fill="none"
                stroke={seg.color}
                strokeWidth={isHovered ? strokeWidth + 3 : strokeWidth}
                strokeDasharray={seg.dashArray}
                strokeDashoffset={seg.dashOffset}
                strokeLinecap="butt"
                className="cursor-pointer transition-all duration-200"
                opacity={hoveredIdx !== null && !isHovered ? 0.45 : 1}
                onMouseEnter={() => setHoveredIdx(idx)}
                onMouseLeave={() => setHoveredIdx(null)}
              />
            );
          })}
        </svg>
        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-4 text-center">
          <span className="max-w-full truncate text-[11px] text-muted">
            {activeSeg ? activeSeg.label : centerLabel}
          </span>
          <span className="mt-0.5 text-sm font-semibold tabular-nums text-foreground">
            {formatMoneySafe(activeSeg ? activeSeg.monthlyMinor : totalMinor, currency, {
              masked: privacyMode,
            })}
          </span>
          {activeSeg ? (
            <span className="text-[11px] text-muted tabular-nums">
              {(activeSeg.ratio * 100).toFixed(1)}%
            </span>
          ) : null}
        </div>
      </div>

      <div className="flex w-full min-w-0 flex-col gap-1.5">
        {segments.slice(0, 6).map((seg, idx) => (
          <div
            key={seg.key}
            className={`flex cursor-pointer items-center justify-between gap-3 rounded-lg px-2 py-1 text-xs transition-colors ${
              hoveredIdx === idx ? "bg-surface-secondary" : "hover:bg-surface-secondary/60"
            }`}
            onMouseEnter={() => setHoveredIdx(idx)}
            onMouseLeave={() => setHoveredIdx(null)}
          >
            <div className="flex min-w-0 items-center gap-2">
              <span
                className="size-2.5 shrink-0 rounded-full"
                style={{ backgroundColor: seg.color }}
              />
              <span className="truncate font-medium text-foreground">{seg.label}</span>
              <span className="shrink-0 text-muted">({seg.count})</span>
            </div>
            <div className="flex shrink-0 items-center gap-2 tabular-nums">
              <span className="font-medium text-foreground">
                {formatMoneySafe(seg.monthlyMinor, currency, { masked: privacyMode })}
              </span>
              <span className="w-9 text-right text-muted">{(seg.ratio * 100).toFixed(0)}%</span>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
