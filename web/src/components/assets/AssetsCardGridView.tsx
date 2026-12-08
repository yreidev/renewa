import { Card, EmptyState } from "@heroui/react";
import { Sparkles } from "lucide-react";
import { PassTicketCard } from "@/components/assets/PassTicketCard";
import type { AssetEnriched } from "@/lib/types";

interface AssetsCardGridViewProps {
  items: AssetEnriched[];
  primaryCurrency: string;
  onEdit: (asset: AssetEnriched) => void;
  onRenew: (asset: AssetEnriched) => void;
  onCreateTradeCard: (asset: AssetEnriched) => void;
  renewingId?: string | null;
}

export function AssetsCardGridView({
  items,
  primaryCurrency,
  onEdit,
  onRenew,
  onCreateTradeCard,
  renewingId,
}: AssetsCardGridViewProps) {
  if (items.length === 0) {
    return (
      <Card className="border border-dashed border-border py-14">
        <EmptyState className="flex flex-col items-center justify-center gap-2 text-center">
          <Sparkles className="size-8 text-muted" />
          <div className="text-sm font-medium text-foreground">暂无匹配通行证</div>
          <p className="text-xs text-muted">
            尝试调整筛选条件，或按 ⌘K 投递你的第一个订阅 / VPS / 域名票据
          </p>
        </EmptyState>
      </Card>
    );
  }

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      {items.map((asset, idx) => (
        <PassTicketCard
          key={asset.id}
          asset={asset}
          index={idx}
          primaryCurrency={primaryCurrency}
          onEdit={onEdit}
          onRenew={onRenew}
          onCreateTradeCard={onCreateTradeCard}
          renewingId={renewingId}
        />
      ))}
    </div>
  );
}
