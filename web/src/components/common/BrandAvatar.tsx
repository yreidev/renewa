import { Globe, Layers, Lock, Server, Sparkles } from "lucide-react";
import { useEffect, useState } from "react";
import { resolveBrandIcon } from "@/lib/brand-icons";
import { pickBrandColor } from "@/lib/format";
import type { AssetKind } from "@/lib/types";

interface BrandAvatarProps {
  name: string;
  kind: AssetKind;
  providerName?: string | null;
  renewalUrl?: string | null;
  brandColor?: string | null;
  iconUrl?: string | null;
  size?: "sm" | "md" | "lg";
}

const SIZE_CLASSES = {
  sm: "size-8 rounded-lg",
  md: "size-10 rounded-xl",
  lg: "size-12 rounded-2xl",
};

const ICON_SIZE_CLASSES = {
  sm: "size-4",
  md: "size-5",
  lg: "size-6",
};

export function BrandAvatar({
  name,
  kind,
  providerName,
  renewalUrl,
  brandColor,
  iconUrl,
  size = "md",
}: BrandAvatarProps) {
  const [imgFailed, setImgFailed] = useState(false);

  useEffect(() => {
    setImgFailed(false);
  }, [iconUrl]);

  const matchedBrand = resolveBrandIcon({ name, providerName, renewalUrl });
  const color = brandColor
    ? pickBrandColor(brandColor, kind)
    : matchedBrand
      ? `#${matchedBrand.hex}`
      : pickBrandColor(null, kind);

  if (iconUrl && !imgFailed) {
    const isManagedVector =
      iconUrl.startsWith("/api/icons/svg/") ||
      iconUrl.startsWith("/api/icons/iconify/") ||
      iconUrl.endsWith(".svg");
    return (
      <div
        className={`${SIZE_CLASSES[size]} relative flex shrink-0 items-center justify-center overflow-hidden border shadow-xs ${
          isManagedVector ? "p-1.5" : "p-1"
        }`}
        style={{
          borderColor: `${color}40`,
          background: `linear-gradient(145deg, ${color}1c, ${color}0a)`,
        }}
        title={name}
      >
        <img
          src={iconUrl}
          alt={name}
          className="size-full object-contain"
          loading="lazy"
          onError={() => setImgFailed(true)}
        />
      </div>
    );
  }

  if (matchedBrand) {
    const isMono = Boolean(matchedBrand.monochrome);
    return (
      <div
        className={`${SIZE_CLASSES[size]} relative flex shrink-0 items-center justify-center border shadow-xs ${
          isMono ? "border-border bg-surface-secondary text-foreground" : ""
        }`}
        style={
          isMono
            ? undefined
            : {
                borderColor: `${color}40`,
                background: `linear-gradient(145deg, ${color}20, ${color}0d)`,
                color,
              }
        }
        title={matchedBrand.label}
      >
        <svg
          viewBox="0 0 24 24"
          className={ICON_SIZE_CLASSES[size]}
          fill="currentColor"
          aria-hidden="true"
        >
          <path d={matchedBrand.path} />
        </svg>
      </div>
    );
  }

  const KindIcon =
    kind === "vps"
      ? Server
      : kind === "domain"
        ? Globe
        : kind === "ssl"
          ? Lock
          : kind === "subscription"
            ? Sparkles
            : Layers;

  return (
    <div
      className={`${SIZE_CLASSES[size]} relative flex shrink-0 items-center justify-center border shadow-xs`}
      style={{
        borderColor: `${color}45`,
        background: `linear-gradient(145deg, ${color}22, ${color}0c)`,
        color,
      }}
      title={name}
    >
      <KindIcon className={ICON_SIZE_CLASSES[size]} />
    </div>
  );
}
