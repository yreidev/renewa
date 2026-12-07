import { Alert, Button, Card, Chip, Skeleton } from "@heroui/react";
import { useQuery } from "@tanstack/react-query";
import { Activity, Moon, Shield, Sparkles, Sun } from "lucide-react";
import { PulseBarSvg } from "@/components/charts/PulseBarSvg";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { useAppTheme } from "@/contexts/theme-context";
import { api } from "@/lib/api";
import {
  ASSET_KIND_LABELS,
  ASSET_STATUS_META,
  formatDateTimeShort,
  MONITOR_STATE_META,
  pickBrandColor,
} from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";

export function PublicStatusWallPage({ slug }: { slug: string }) {
  const { resolvedTheme, setTheme } = useAppTheme();

  const wallQuery = useQuery({
    queryKey: queryKeys.publicWall(slug),
    queryFn: () => api.getPublicWall(slug),
    retry: 1,
  });

  if (wallQuery.isLoading) {
    return (
      <div className="mx-auto max-w-5xl space-y-4 px-4 py-10">
        <Skeleton className="h-24 rounded-2xl" />
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-44 rounded-2xl" />
          ))}
        </div>
      </div>
    );
  }

  if (wallQuery.isError || !wallQuery.data) {
    return (
      <div className="mx-auto flex min-h-screen max-w-lg items-center px-4">
        <Alert status="danger" className="w-full">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>无法加载公开状态墙</Alert.Title>
            <Alert.Description>
              {wallQuery.error instanceof Error
                ? wallQuery.error.message
                : "链接不存在、已过期或已被主人关闭。"}
            </Alert.Description>
          </Alert.Content>
        </Alert>
      </div>
    );
  }

  const wall = wallQuery.data;

  return (
    <div className="min-h-screen bg-background text-foreground">
      <div className="mx-auto max-w-6xl px-4 py-8 sm:px-6">
        <header className="mb-8 flex flex-wrap items-start justify-between gap-4 rounded-3xl border border-border bg-surface p-6 shadow-surface">
          <div>
            <div className="mb-2 flex items-center gap-2">
              <Chip size="sm" color="accent" variant="soft">
                <Sparkles className="size-3" />
                <Chip.Label>Renewa 公开状态墙</Chip.Label>
              </Chip>
              {wall.hideAmounts || wall.hideIpAddresses ? (
                <Chip size="sm" color="default" variant="secondary">
                  <Shield className="size-3" />
                  <Chip.Label>隐私脱敏保护</Chip.Label>
                </Chip>
              ) : null}
            </div>
            <h1 className="text-2xl font-bold tracking-tight text-foreground">{wall.title}</h1>
            {wall.subtitle ? <p className="mt-1 text-sm text-muted">{wall.subtitle}</p> : null}
            <div className="mt-3 flex flex-wrap items-center gap-4 text-xs text-muted">
              <span>在线托管资产：{wall.totalActiveAssets} 项</span>
              {!wall.hideAmounts && wall.monthlyTotalDisplay ? (
                <span>月均规模：{wall.monthlyTotalDisplay}</span>
              ) : null}
              <span>更新时间：{formatDateTimeShort(wall.generatedAt)}</span>
            </div>
          </div>

          <Button
            isIconOnly
            size="sm"
            variant="secondary"
            aria-label="切换深浅色"
            onPress={() => setTheme(resolvedTheme === "dark" ? "light" : "dark")}
          >
            {resolvedTheme === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </Button>
        </header>

        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {wall.assets.map((item) => {
            const color = pickBrandColor(item.brandColor, item.kind);
            const statusMeta = ASSET_STATUS_META[item.status];
            const monMeta = item.monitorState ? MONITOR_STATE_META[item.monitorState] : null;

            return (
              <Card
                key={item.id}
                className="overflow-hidden border border-border"
                style={{
                  borderColor: `${color}38`,
                  backgroundImage: `radial-gradient(circle at top right, ${color}14, transparent 55%)`,
                }}
              >
                <Card.Header className="flex flex-row items-start justify-between gap-2 pb-2">
                  <div className="flex min-w-0 items-center gap-2.5">
                    <BrandAvatar
                      name={item.name}
                      kind={item.kind}
                      providerName={item.providerName}
                      brandColor={item.brandColor}
                      size="sm"
                    />
                    <div className="min-w-0">
                      <div className="truncate text-sm font-semibold text-foreground">
                        {item.name}
                      </div>
                      <div className="truncate text-xs text-muted">
                        {item.providerName || ASSET_KIND_LABELS[item.kind]}
                        {item.regionCode ? ` · ${item.regionCode}` : ""}
                      </div>
                    </div>
                  </div>
                  <Chip size="sm" variant="soft" color={statusMeta.color}>
                    {statusMeta.label}
                  </Chip>
                </Card.Header>

                <Card.Content className="flex flex-col gap-3 pt-1">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                    {item.displayAmount ? (
                      <span className="font-semibold text-foreground tabular-nums">
                        {item.displayAmount}
                      </span>
                    ) : (
                      <span className="text-muted">金额已隐藏</span>
                    )}
                    {item.nextRenewalAt ? (
                      <span className="font-mono text-muted">续期 {item.nextRenewalAt}</span>
                    ) : null}
                  </div>

                  {item.maskedIpAddress ? (
                    <div className="font-mono text-xs text-muted">IP: {item.maskedIpAddress}</div>
                  ) : null}

                  {item.routeTags.length > 0 ? (
                    <div className="flex flex-wrap gap-1">
                      {item.routeTags.map((tag) => (
                        <Chip key={tag} size="sm" variant="secondary" color="default">
                          {tag}
                        </Chip>
                      ))}
                    </div>
                  ) : null}

                  {wall.showPulseBars && item.pulseBars.length > 0 ? (
                    <div className="rounded-xl bg-surface-secondary/50 p-2.5">
                      <div className="mb-1.5 flex items-center justify-between text-[11px]">
                        <span className="inline-flex items-center gap-1 font-medium text-foreground">
                          <Activity className="size-3 text-accent" />
                          {monMeta?.label ?? "监控"}
                        </span>
                        {item.uptime24hPercent !== null ? (
                          <span className="font-mono font-semibold text-success-soft-foreground">
                            {item.uptime24hPercent.toFixed(2)}%
                          </span>
                        ) : null}
                      </div>
                      <PulseBarSvg heartbeats={item.pulseBars} slots={30} height={18} compact />
                    </div>
                  ) : null}
                </Card.Content>
              </Card>
            );
          })}
        </div>
      </div>
    </div>
  );
}
