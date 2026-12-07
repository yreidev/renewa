import { useState } from "react";
import { formatDateTimeShort } from "@/lib/format";
import type { MonitorHeartbeat } from "@/lib/types";

interface PulsePoint {
  status: "up" | "down";
  latencyMs: number | null;
  checkedAt: string;
  errorMessage?: string | null;
}

interface PulseBarSvgProps {
  heartbeats: readonly (MonitorHeartbeat | PulsePoint)[];
  slots?: number;
  height?: number;
  compact?: boolean;
}

export function PulseBarSvg({
  heartbeats,
  slots = 48,
  height = 28,
  compact = false,
}: PulseBarSvgProps) {
  const [hoveredSlot, setHoveredSlot] = useState<number | null>(null);

  // Heartbeats may arrive newest-first or oldest-first; normalize chronological oldest -> newest
  const sorted = [...heartbeats].sort(
    (a, b) => new Date(a.checkedAt).getTime() - new Date(b.checkedAt).getTime(),
  );
  const sliced = sorted.slice(-slots);
  const padCount = Math.max(slots - sliced.length, 0);
  const items: Array<PulsePoint | null> = [
    ...Array.from({ length: padCount }, () => null),
    ...sliced,
  ];

  const active = hoveredSlot !== null ? items[hoveredSlot] ?? null : null;

  return (
    <div className="flex flex-col gap-1.5">
      <div
        className="flex w-full items-center gap-[3px]"
        style={{ height: `${height}px` }}
        role="img"
        aria-label={`最近 ${slots} 次心跳脉冲条`}
      >
        {items.map((beat, idx) => {
          const bg =
            beat === null
              ? "bg-border/60"
              : beat.status === "up"
                ? "bg-success"
                : "bg-danger";
          const isHovered = hoveredSlot === idx;
          return (
            <button
              key={idx}
              type="button"
              tabIndex={-1}
              aria-label={
                beat
                  ? `${beat.status === "up" ? "在线" : "离线"} ${beat.latencyMs ?? "--"}ms`
                  : "无数据"
              }
              onMouseEnter={() => setHoveredSlot(idx)}
              onMouseLeave={() => setHoveredSlot(null)}
              className={`h-full flex-1 rounded-[3px] transition-all duration-150 ${bg} ${
                isHovered ? "scale-y-110 brightness-110" : "opacity-90 hover:opacity-100"
              }`}
            />
          );
        })}
      </div>

      {!compact ? (
        <div className="flex min-h-[16px] items-center justify-between text-[11px] text-muted tabular-nums">
          {active ? (
            <>
              <span className={active.status === "up" ? "text-success-soft-foreground" : "text-danger-soft-foreground"}>
                {active.status === "up" ? "在线" : "离线"} · {formatDateTimeShort(active.checkedAt)}
              </span>
              <span className="truncate pl-2">
                {active.status === "up"
                  ? `${active.latencyMs ?? "--"} ms`
                  : active.errorMessage || "连接失败"}
              </span>
            </>
          ) : (
            <>
              <span>较早记录</span>
              <span>最新心跳</span>
            </>
          )}
        </div>
      ) : null}
    </div>
  );
}
