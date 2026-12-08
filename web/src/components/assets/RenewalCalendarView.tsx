import { Button, Card, Chip, Skeleton } from "@heroui/react";
import { getLocalTimeZone, today } from "@internationalized/date";
import { daysInMonth } from "@renewa/shared";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react";
import { useMemo, useState } from "react";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { MoneyText } from "@/components/common/PrivacyValue";
import { api } from "@/lib/api";
import { ASSET_KIND_LABELS, pickBrandColor } from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

const WEEKDAYS = ["周一", "周二", "周三", "周四", "周五", "周六", "周日"];

interface RenewalCalendarViewProps {
  initialYear?: number;
  initialMonth?: number;
}

export function RenewalCalendarView({ initialYear, initialMonth }: RenewalCalendarViewProps) {
  const now = today(getLocalTimeZone());
  const [year, setYear] = useState(initialYear ?? now.year);
  const [month, setMonth] = useState(initialMonth ?? now.month);
  const [selectedDayKey, setSelectedDayKey] = useState<string>(now.toString());

  const calQuery = useQuery({
    queryKey: queryKeys.calendar(year, month),
    queryFn: () => api.getCalendar(year, month),
    staleTime: 30_000,
  });

  const primaryCurrency = calQuery.data?.primaryCurrency ?? "CNY";
  const dayBuckets = calQuery.data?.days ?? {};

  const gridCells = useMemo(() => {
    const totalDays = daysInMonth(year, month);
    const firstDow = new Date(Date.UTC(year, month - 1, 1)).getUTCDay(); // 0=Sun..6=Sat
    const leadingBlanks = firstDow === 0 ? 6 : firstDow - 1; // Mon-first

    const cells: Array<{ dateKey: string | null; dayNum: number | null }> = [];
    for (let i = 0; i < leadingBlanks; i += 1) {
      cells.push({ dateKey: null, dayNum: null });
    }
    for (let d = 1; d <= totalDays; d += 1) {
      const dateKey = `${String(year).padStart(4, "0")}-${String(month).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
      cells.push({ dateKey, dayNum: d });
    }
    while (cells.length % 7 !== 0) {
      cells.push({ dateKey: null, dayNum: null });
    }
    return cells;
  }, [year, month]);

  const monthTotalMinor = useMemo(
    () => Object.values(dayBuckets).reduce((acc, b) => acc + b.totalMinor, 0),
    [dayBuckets],
  );

  const monthEventCount = useMemo(
    () => Object.values(dayBuckets).reduce((acc, b) => acc + b.events.length, 0),
    [dayBuckets],
  );

  const goPrevMonth = () => {
    if (month === 1) {
      setYear((y) => y - 1);
      setMonth(12);
    } else {
      setMonth((m) => m - 1);
    }
  };

  const goNextMonth = () => {
    if (month === 12) {
      setYear((y) => y + 1);
      setMonth(1);
    } else {
      setMonth((m) => m + 1);
    }
  };

  const goToday = () => {
    setYear(now.year);
    setMonth(now.month);
    setSelectedDayKey(now.toString());
  };

  const selectedBucket = dayBuckets[selectedDayKey] ?? { totalMinor: 0, events: [] };
  const todayStr = now.toString();

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_340px]">
      <Card className="border border-border">
        <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3 pb-3">
          <div className="flex items-center gap-2">
            <Button isIconOnly size="sm" variant="secondary" aria-label="上个月" onPress={goPrevMonth}>
              <ChevronLeft className="size-4" />
            </Button>
            <h2 className="min-w-28 text-center text-base font-semibold tabular-nums text-foreground">
              {year} 年 {month} 月
            </h2>
            <Button isIconOnly size="sm" variant="secondary" aria-label="下个月" onPress={goNextMonth}>
              <ChevronRight className="size-4" />
            </Button>
            <Button size="sm" variant="tertiary" onPress={goToday}>
              本月
            </Button>
          </div>

          <div className="flex items-center gap-3 text-xs">
            <span className="text-muted">本月 {monthEventCount} 笔到期</span>
            <Chip color="accent" variant="soft" size="sm">
              预计 <MoneyText amountMinor={monthTotalMinor} currency={primaryCurrency} className="ml-1 font-semibold" />
            </Chip>
          </div>
        </Card.Header>

        <Card.Content>
          {calQuery.isLoading ? (
            <div className="grid grid-cols-7 gap-2">
              {Array.from({ length: 35 }).map((_, i) => (
                <Skeleton key={i} className="h-20 rounded-xl" />
              ))}
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              <div className="grid grid-cols-7 gap-1 text-center text-[11px] font-medium text-muted sm:gap-1.5 sm:text-xs">
                {WEEKDAYS.map((w) => (
                  <div key={w} className="py-1">
                    <span className="hidden sm:inline">周</span>
                    {w.slice(1)}
                  </div>
                ))}
              </div>
              <div className="grid grid-cols-7 gap-1 sm:gap-1.5">
                {gridCells.map((cell, idx) => {
                  if (!cell.dateKey || !cell.dayNum) {
                    return <div key={`blank-${idx}`} className="min-h-14 rounded-xl bg-surface-secondary/25 sm:min-h-20" />;
                  }
                  const bucket = dayBuckets[cell.dateKey];
                  const isToday = cell.dateKey === todayStr;
                  const isSelected = cell.dateKey === selectedDayKey;
                  const events = bucket?.events ?? [];

                  return (
                    <button
                      key={cell.dateKey}
                      type="button"
                      onClick={() => setSelectedDayKey(cell.dateKey!)}
                      className={`flex min-h-14 flex-col items-center justify-between rounded-xl border p-1.5 text-left transition-all sm:min-h-20 sm:items-start sm:p-2 ${
                        isSelected
                          ? "border-accent bg-accent-soft/25 shadow-sm"
                          : isToday
                            ? "border-accent/50 bg-surface-secondary/50"
                            : "border-border/70 bg-surface hover:border-accent/40 hover:bg-surface-secondary/40"
                      }`}
                    >
                      <div className="flex w-full items-center justify-center sm:justify-between">
                        <span
                          className={`inline-flex size-5 items-center justify-center rounded-full text-[11px] font-medium tabular-nums sm:size-6 sm:text-xs ${
                            isToday
                              ? "bg-accent text-accent-foreground"
                              : "text-foreground"
                          }`}
                        >
                          {cell.dayNum}
                        </span>
                        {events.length > 0 ? (
                          <span className="hidden text-[10px] font-medium text-muted tabular-nums sm:inline">
                            {events.length}笔
                          </span>
                        ) : null}
                      </div>

                      {events.length > 0 ? (
                        <div className="mt-1 flex w-full flex-col items-center gap-1 sm:items-start">
                          <div className="flex flex-wrap justify-center gap-1 sm:justify-start">
                            {events.slice(0, 4).map((ev) => (
                              <span
                                key={`${ev.assetId}-${ev.eventType ?? "renewal"}`}
                                className="size-1.5 rounded-full sm:size-2"
                                style={{ backgroundColor: pickBrandColor(ev.brandColor, ev.kind) }}
                                title={ev.name}
                              />
                            ))}
                          </div>
                          <MoneyText
                            amountMinor={bucket?.totalMinor ?? 0}
                            currency={primaryCurrency}
                            className="hidden w-full truncate text-[11px] font-semibold text-foreground sm:block"
                          />
                        </div>
                      ) : null}
                    </button>
                  );
                })}
              </div>
            </div>
          )}
        </Card.Content>
      </Card>

      {/* Selected Day Sidebar */}
      <Card className="h-fit border border-border">
        <Card.Header className="pb-2">
          <div className="flex items-center justify-between">
            <Card.Title className="flex items-center gap-2 text-sm">
              <CalendarDays className="size-4 text-accent" />
              {selectedDayKey}
            </Card.Title>
            <MoneyText
              amountMinor={selectedBucket.totalMinor}
              currency={primaryCurrency}
              className="text-sm font-bold text-accent"
            />
          </div>
          <Card.Description className="text-xs">
            当日预计扣费与退订提醒明细
          </Card.Description>
        </Card.Header>
        <Card.Content className="flex flex-col gap-2.5 pt-2">
          {selectedBucket.events.length === 0 ? (
            <div className="rounded-xl border border-dashed border-border py-8 text-center text-xs text-muted">
              当日暂无计划扣费项
            </div>
          ) : (
            selectedBucket.events.map((ev) => (
              <Link
                key={`${ev.assetId}-${ev.eventType ?? "renewal"}`}
                to="/assets/$assetId"
                params={{ assetId: ev.assetId }}
                className="flex items-center justify-between gap-2.5 rounded-xl border border-border/70 bg-surface-secondary/40 p-2.5 transition-colors hover:border-accent/50"
              >
                <div className="flex min-w-0 items-center gap-2.5">
                  <BrandAvatar
                    name={ev.name}
                    kind={ev.kind}
                    brandColor={ev.brandColor}
                    size="sm"
                  />
                  <div className="min-w-0">
                    <div className="truncate text-xs font-semibold text-foreground">
                      {ev.name}
                    </div>
                    <div className="flex items-center gap-1 text-[11px] text-muted">
                      <span>{ASSET_KIND_LABELS[ev.kind]}</span>
                      {ev.eventType === "cancel_by" ? (
                        <Chip size="sm" color="warning" variant="soft">
                          退订截止
                        </Chip>
                      ) : null}
                    </div>
                  </div>
                </div>
                <div className="shrink-0 text-right">
                  <MoneyText
                    amountMinor={ev.amountMinor}
                    currency={ev.currency}
                    className="block text-xs font-semibold text-foreground"
                  />
                  {ev.currency !== primaryCurrency ? (
                    <MoneyText
                      amountMinor={ev.convertedAmountMinor}
                      currency={primaryCurrency}
                      className="text-[10px] text-muted"
                    />
                  ) : null}
                </div>
              </Link>
            ))
          )}
        </Card.Content>
      </Card>
    </div>
  );
}
