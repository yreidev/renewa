import { Button, Input, Spinner, toast } from "@heroui/react";
import type { IconCandidate } from "@renewa/shared";
import { Check, Globe, Search, Sparkles, Upload, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";

interface IconPickerStripProps {
  selectedIconUrl: string | null;
  onSelect: (candidate: { iconUrl: string | null; brandColor?: string | null }) => void;
  initialCandidates?: IconCandidate[];
  defaultQuery?: string;
  defaultWebsiteUrl?: string | null;
  compact?: boolean;
  readOnly?: boolean;
}

const SOURCE_LABELS: Record<IconCandidate["source"], string> = {
  builtin: "品牌库",
  iconify: "在线库",
  favicon: "官网",
};

export function IconPickerStrip({
  selectedIconUrl,
  onSelect,
  initialCandidates,
  defaultQuery = "",
  defaultWebsiteUrl = null,
  compact = false,
  readOnly = false,
}: IconPickerStripProps) {
  const [candidates, setCandidates] = useState<IconCandidate[]>(initialCandidates ?? []);
  const [searchOpen, setSearchOpen] = useState(false);
  const [query, setQuery] = useState(defaultQuery);
  const [websiteUrl, setWebsiteUrl] = useState(defaultWebsiteUrl ?? "");
  const [searching, setSearching] = useState(false);
  const [fetchingFavicon, setFetchingFavicon] = useState(false);
  const [uploadingCustom, setUploadingCustom] = useState(false);
  const uploadInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (initialCandidates && initialCandidates.length > 0) {
      setCandidates(initialCandidates);
    }
  }, [initialCandidates]);

  useEffect(() => {
    if (defaultWebsiteUrl && !websiteUrl) {
      setWebsiteUrl(defaultWebsiteUrl);
    }
  }, [defaultWebsiteUrl, websiteUrl]);

  const handleSearch = async (overrideQuery?: string) => {
    const q = (overrideQuery ?? query).trim();
    if (!q) {
      toast.info("请输入品牌或关键词再搜索图标");
      return;
    }
    setSearching(true);
    try {
      const looksLikeUrl = /^https?:\/\//i.test(q) || (/^[a-z0-9.-]+\.[a-z]{2,}(\/.*)?$/i.test(q) && !q.includes(" "));
      const res = await api.searchIcons(q, { limit: 8, online: true });
      if (res.items.length === 0) {
        if (looksLikeUrl) {
          const favRes = await api.fetchWebsiteFavicon(q);
          const item = favRes.item;
          setCandidates((prev) => [item, ...prev.filter((c) => c.iconUrl !== item.iconUrl)].slice(0, 10));
          onSelect({ iconUrl: item.iconUrl, brandColor: item.brandColor ?? undefined });
          toast.success("已自动从该域名抓取官网图标并保存到本地");
          return;
        }
        toast.info(`未在品牌库或在线图标库找到「${q}」，可在下方粘贴官网或图片直链抓取，或上传本地图标`);
      } else {
        setCandidates((prev) => {
          const map = new Map<string, IconCandidate>();
          for (const item of res.items) map.set(item.iconUrl, item);
          for (const item of prev) {
            if (!map.has(item.iconUrl) && map.size < 10) {
              map.set(item.iconUrl, item);
            }
          }
          return Array.from(map.values());
        });
      }
    } catch (err) {
      toast.danger(err instanceof Error ? err.message : "图标检索失败");
    } finally {
      setSearching(false);
    }
  };

  const handleUploadCustomFile = async (file: File) => {
    if (file.size > 512 * 1024) {
      toast.warning("自定义图标文件大小不能超过 512 KB");
      return;
    }
    setUploadingCustom(true);
    try {
      const dataUrl = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result ?? ""));
        reader.onerror = () => reject(new Error("读取本地图标文件失败"));
        reader.readAsDataURL(file);
      });
      const res = await api.uploadCustomIcon({
        name: file.name.replace(/\.[^.]+$/, "") || "自定义图标",
        base64: dataUrl,
        mimeType: file.type || undefined,
      });
      const item = res.item;
      setCandidates((prev) => [item, ...prev.filter((c) => c.iconUrl !== item.iconUrl)].slice(0, 10));
      onSelect({ iconUrl: item.iconUrl, brandColor: item.brandColor ?? undefined });
      toast.success("自定义图标已上传并持久化到本地");
    } catch (err) {
      toast.danger(err instanceof Error ? err.message : "上传自定义图标失败");
    } finally {
      setUploadingCustom(false);
    }
  };

  const handleFetchFavicon = async () => {
    const target = (websiteUrl || defaultWebsiteUrl || "").trim();
    if (!target) {
      toast.info("请先填写官网或续费网址");
      return;
    }
    setFetchingFavicon(true);
    try {
      const res = await api.fetchWebsiteFavicon(target);
      const item = res.item;
      setCandidates((prev) => [item, ...prev.filter((c) => c.iconUrl !== item.iconUrl)].slice(0, 10));
      onSelect({ iconUrl: item.iconUrl, brandColor: item.brandColor ?? undefined });
      toast.success("已抓取官网图标并保存到本地");
    } catch (err) {
      toast.danger(err instanceof Error ? err.message : "抓取官网图标失败");
    } finally {
      setFetchingFavicon(false);
    }
  };

  return (
    <div className="flex flex-col gap-2.5 rounded-xl border border-border/80 bg-surface-secondary/35 p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 font-mono text-xs font-medium text-foreground">
          <Sparkles className="size-3.5 text-accent" />
          <span>{compact ? "图标键帽落盘（盖章入库时自动持久化至本地）" : "品牌图标键帽（保存时自动持久化至本地）"}</span>
        </div>
        {!readOnly ? (
          <div className="flex flex-wrap items-center gap-1.5">
            {selectedIconUrl ? (
              <Button
                size="sm"
                variant="ghost"
                onPress={() => onSelect({ iconUrl: null })}
              >
                <X className="size-3" />
                清除
              </Button>
            ) : null}
            <input
              ref={uploadInputRef}
              type="file"
              accept=".svg,.png,.webp,.ico,.jpg,.jpeg,.gif,image/svg+xml,image/png,image/webp,image/x-icon,image/jpeg,image/gif"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f) void handleUploadCustomFile(f);
                e.target.value = "";
              }}
            />
            <Button
              size="sm"
              variant="secondary"
              isPending={uploadingCustom}
              onPress={() => uploadInputRef.current?.click()}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Upload className="size-3.5" />}
                  上传本地图
                </>
              )}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              onPress={() => {
                if (!searchOpen && defaultQuery && !query) {
                  setQuery(defaultQuery);
                }
                setSearchOpen((v) => !v);
              }}
            >
              <Search className="size-3.5" />
              {searchOpen ? "收起搜图" : "搜库 / 抓官网"}
            </Button>
          </div>
        ) : null}
      </div>

      {candidates.length > 0 ? (
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
          {candidates.slice(0, 6).map((item) => {
            const isSelected = selectedIconUrl === item.iconUrl;
            return (
              <button
                key={item.id}
                type="button"
                disabled={readOnly}
                onClick={() =>
                  onSelect({
                    iconUrl: item.iconUrl,
                    brandColor: item.brandColor ?? undefined,
                  })
                }
                className={`group relative flex items-center gap-2 rounded-xl border px-2.5 py-2 text-left transition-all ${
                  isSelected
                    ? "border-accent bg-accent/10 shadow-xs"
                    : "border-border bg-surface hover:border-accent/50 hover:bg-surface-secondary/60"
                } ${readOnly ? "cursor-default" : "cursor-pointer"}`}
              >
                <div
                  className="flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-background p-1"
                  style={
                    item.brandColor
                      ? {
                          borderColor: `${item.brandColor}45`,
                          backgroundColor: `${item.brandColor}14`,
                        }
                      : undefined
                  }
                >
                  <img
                    src={item.iconUrl}
                    alt={item.label}
                    className="size-full object-contain"
                    loading="lazy"
                  />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-xs font-medium text-foreground">{item.label}</div>
                  <div className="text-[10px] text-muted">{SOURCE_LABELS[item.source]}</div>
                </div>
                {isSelected ? (
                  <span className="flex size-4 shrink-0 items-center justify-center rounded-full bg-accent text-accent-foreground">
                    <Check className="size-2.5" />
                  </span>
                ) : null}
              </button>
            );
          })}
        </div>
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-dashed border-border px-3 py-2 text-xs text-muted">
          <span>暂无候选图标，可按品牌名搜本地/在线库或从官网抓取 Favicon</span>
          {!readOnly && defaultQuery ? (
            <Button
              size="sm"
              variant="secondary"
              isPending={searching}
              onPress={() => void handleSearch(defaultQuery)}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Sparkles className="size-3.5" />}
                  智能找图标
                </>
              )}
            </Button>
          ) : null}
        </div>
      )}

      {searchOpen && !readOnly ? (
        <div className="flex flex-col gap-2 border-t border-border/60 pt-2.5">
          <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2">
            <Input
              aria-label="搜索图标关键词"
              variant="secondary"
              className="w-full min-w-0"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void handleSearch();
                }
              }}
              placeholder="输入品牌名，如 youtube / hetzner / 搬瓦工 / cursor..."
            />
            <Button
              size="sm"
              variant="primary"
              className="shrink-0 whitespace-nowrap"
              isPending={searching}
              onPress={() => void handleSearch()}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Search className="size-3.5" />}
                  搜图标库
                </>
              )}
            </Button>
          </div>
          <div className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2">
            <Input
              aria-label="官网网址用于抓取 Favicon"
              variant="secondary"
              className="w-full min-w-0"
              value={websiteUrl}
              onChange={(e) => setWebsiteUrl(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void handleFetchFavicon();
                }
              }}
              placeholder="输入官网地址或图标图片直链，如 https://www.dmit.io 或 .../logo.png"
            />
            <Button
              size="sm"
              variant="secondary"
              className="shrink-0 whitespace-nowrap"
              isPending={fetchingFavicon}
              onPress={() => void handleFetchFavicon()}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Globe className="size-3.5" />}
                  抓官网图标
                </>
              )}
            </Button>
          </div>
          <div className="text-[11px] text-muted">
            覆盖内置 3,477+ 品牌矢量库与 Iconify 在线库；确认或保存后将自动下载持久化到本地存储目录。
          </div>
        </div>
      ) : null}
    </div>
  );
}
