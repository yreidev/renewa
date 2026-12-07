import { Button, Chip, toast } from "@heroui/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarPlus, Copy } from "lucide-react";
import { RenewalCalendarView } from "@/components/assets/RenewalCalendarView";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";

export function CalendarPage() {
  const queryClient = useQueryClient();

  const sharesQuery = useQuery({
    queryKey: queryKeys.shares,
    queryFn: () => api.listShares(),
  });

  const icalShare = sharesQuery.data?.items.find((s) => s.type === "ical" && s.enabled) ?? null;

  const createIcalMutation = useMutation({
    mutationFn: () =>
      api.createShare({
        type: "ical",
        enabled: true,
        config: {
          title: "Renewa 续费日历订阅",
          hideAmounts: false,
          hideIpAddresses: true,
          showPulseBars: false,
        },
      }),
    onSuccess: (res) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.shares });
      const token = (res.item ?? res.share)?.token;
      if (token) {
        const url = `${window.location.origin}/api/public/ical/${token}/renewals.ics`;
        void navigator.clipboard.writeText(url);
        toast.success("已创建 iCal 订阅源并复制链接到剪贴板");
      }
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "生成 iCal 链接失败"),
  });

  const handleCopyIcal = async () => {
    if (!icalShare) return;
    const url = `${window.location.origin}/api/public/ical/${icalShare.token}/renewals.ics`;
    await navigator.clipboard.writeText(url);
    toast.success("已复制 .ics 日历订阅地址，可直接导入 Apple / Google 日历");
  };

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">续费日历</h1>
          <p className="mt-0.5 text-xs text-muted">
            按月纵览每日扣费节点与防反薅退订截止日，支持一键导出 RFC 5545 标准 iCal 订阅
          </p>
        </div>

        <div className="flex items-center gap-2">
          {icalShare ? (
            <>
              <Chip size="sm" color="success" variant="soft">
                iCal 订阅已启用
              </Chip>
              <Button size="sm" variant="secondary" onPress={() => void handleCopyIcal()}>
                <Copy className="size-3.5" />
                复制 .ics 订阅链接
              </Button>
            </>
          ) : (
            <Button
              size="sm"
              variant="secondary"
              isPending={createIcalMutation.isPending}
              onPress={() => createIcalMutation.mutate()}
            >
              <CalendarPlus className="size-3.5" />
              生成 iCal 订阅链接
            </Button>
          )}
        </div>
      </div>

      <RenewalCalendarView />
    </div>
  );
}
