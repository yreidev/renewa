import { Button, Tooltip, toast } from "@heroui/react";
import { Check, Copy } from "lucide-react";
import { useState } from "react";

interface CopyButtonProps {
  value: string;
  label?: string;
  successMessage?: string;
  size?: "sm" | "md" | "lg";
  variant?: "ghost" | "secondary" | "tertiary";
  className?: string;
}

export function CopyButton({
  value,
  label = "复制",
  successMessage = "已复制到剪贴板",
  size = "sm",
  variant = "ghost",
  className,
}: CopyButtonProps) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      toast.success(successMessage);
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      toast.danger("复制失败，请手动选中复制");
    }
  };

  return (
    <Tooltip>
      <Button
        isIconOnly
        size={size}
        variant={variant}
        aria-label={label}
        className={className}
        onPress={() => void handleCopy()}
      >
        {copied ? <Check className="size-3.5 text-success" /> : <Copy className="size-3.5" />}
      </Button>
      <Tooltip.Content>
        <p>{copied ? "已复制" : label}</p>
      </Tooltip.Content>
    </Tooltip>
  );
}
