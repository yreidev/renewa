import {
  Button,
  Chip,
  Input,
  Kbd,
  Modal,
  Spinner,
  TextArea,
  toast,
} from "@heroui/react";
import type { AgentChatMessage, AgentProposal } from "@renewa/shared";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import {
  Activity,
  ArrowUpRight,
  CalendarDays,
  ImagePlus,
  Inbox,
  LayoutDashboard,
  Link2,
  Paperclip,
  Search,
  Send,
  Server,
  Settings,
  Sparkles,
  X,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { BrandAvatar } from "@/components/common/BrandAvatar";
import { MoneyText } from "@/components/common/PrivacyValue";
import { fileToCmdKAttachment, useCmdK, type CmdKAttachment } from "@/contexts/cmdk-context";
import { api } from "@/lib/api";
import { ASSET_KIND_LABELS } from "@/lib/format";
import { queryKeys } from "@/lib/query-keys";
import type { AgentChatCard } from "@/lib/types";
import { ProposalDiffCard } from "./ProposalDiffCard";

interface ChatTurn {
  id: string;
  role: "user" | "assistant";
  content: string;
  attachmentUrl?: string;
  cards?: AgentChatCard[];
  proposals?: AgentProposal[];
  streaming?: boolean;
}

const NAV_COMMANDS = [
  { id: "nav-dashboard", label: "Bento 总览仪表盘", to: "/", icon: LayoutDashboard, keywords: "home dashboard 首页 仪表盘" },
  { id: "nav-assets", label: "多态资产账本", to: "/assets", icon: Server, keywords: "assets vps domain subscription 资产 订阅 服务器 域名" },
  { id: "nav-calendar", label: "续费日历视图", to: "/calendar", icon: CalendarDays, keywords: "calendar renewal 日历 续费" },
  { id: "nav-pulse", label: "Pulse 在线拨测面板", to: "/pulse", icon: Activity, keywords: "pulse monitor uptime ping 拨测 监控 在线" },
  { id: "nav-inbox", label: "Agent 待确认收件箱", to: "/inbox", icon: Inbox, keywords: "inbox proposal agent 收件箱 提案 巡检" },
  { id: "nav-settings", label: "设置中心（通知 / BYOK / 集成）", to: "/settings", icon: Settings, keywords: "settings notify ai telegram imap 汇率 导出 设置" },
] as const;

const QUICK_PROMPTS = [
  "下个月有哪些即将续费的资产，总计多少？",
  "帮我统计每台 VPS 的实时二手剩余价值",
  "新建一条月付 20 USD 的 ChatGPT Plus 订阅，下月 15 号续费",
];

export function CmdKPaletteModal() {
  const { isOpen, setOpen, mode, setMode, pendingAttachment, pendingPrompt, clearPending } =
    useCmdK();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [searchQuery, setSearchQuery] = useState("");
  const [prompt, setPrompt] = useState("");
  const [urlInput, setUrlInput] = useState("");
  const [showUrlBar, setShowUrlBar] = useState(false);
  const [attachment, setAttachment] = useState<CmdKAttachment | null>(null);
  const [turns, setTurns] = useState<ChatTurn[]>([]);
  const [isSending, setIsSending] = useState(false);
  const [isDragging, setIsDragging] = useState(false);

  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const scrollEndRef = useRef<HTMLDivElement | null>(null);

  const assetsQuery = useQuery({
    queryKey: queryKeys.assets(),
    queryFn: () => api.listAssets(),
    enabled: isOpen,
    staleTime: 30_000,
  });

  useEffect(() => {
    if (isOpen && (pendingAttachment || pendingPrompt)) {
      if (pendingAttachment) setAttachment(pendingAttachment);
      if (pendingPrompt) setPrompt(pendingPrompt);
      clearPending();
    }
  }, [isOpen, pendingAttachment, pendingPrompt, clearPending]);

  useEffect(() => {
    scrollEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [turns]);

  const matchedPages = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return NAV_COMMANDS;
    return NAV_COMMANDS.filter(
      (item) => item.label.toLowerCase().includes(q) || item.keywords.toLowerCase().includes(q),
    );
  }, [searchQuery]);

  const matchedAssets = useMemo(() => {
    const list = assetsQuery.data?.items ?? [];
    const q = searchQuery.trim().toLowerCase();
    if (!q) return list.slice(0, 6);
    return list
      .filter((a) => {
        const hay = [
          a.name,
          a.providerName ?? "",
          a.category ?? "",
          a.vpsProfile?.ipAddress ?? "",
          a.vpsProfile?.datacenter ?? "",
          a.domainProfile?.domainName ?? "",
          ...a.tags,
        ]
          .join(" ")
          .toLowerCase();
        return hay.includes(q);
      })
      .slice(0, 8);
  }, [assetsQuery.data?.items, searchQuery]);

  const handleAttachFile = async (file: File) => {
    try {
      const next = await fileToCmdKAttachment(file);
      setAttachment(next);
      setMode("agent");
    } catch (err) {
      toast.danger(err instanceof Error ? err.message : "图片读取失败");
    }
  };

  const handleDirectIngest = async () => {
    if (!prompt.trim() && !attachment && !urlInput.trim()) return;
    setIsSending(true);
    const userTurnId = `u-${Date.now()}`;
    const assistantTurnId = `a-${Date.now()}`;

    const summaryInput = [
      prompt.trim() || null,
      urlInput.trim() ? `URL: ${urlInput.trim()}` : null,
      attachment ? `[图片附件: ${attachment.name}]` : null,
    ]
      .filter(Boolean)
      .join("\n");

    setTurns((prev) => [
      ...prev,
      {
        id: userTurnId,
        role: "user",
        content: summaryInput,
        attachmentUrl: attachment?.dataUrl,
      },
      {
        id: assistantTurnId,
        role: "assistant",
        content: "正在多模态解析账单并匹配已有资产...",
        streaming: true,
      },
    ]);

    const payload = {
      source: attachment ? ("web_drop" as const) : ("web_cmdk" as const),
      text: prompt.trim() || undefined,
      imageBase64: attachment?.base64,
      mimeType: attachment?.mimeType,
      url: urlInput.trim() || undefined,
    };

    setPrompt("");
    setUrlInput("");
    setAttachment(null);
    setShowUrlBar(false);

    try {
      const res = await api.ingestMultimodal(payload);
      void queryClient.invalidateQueries({ queryKey: ["inbox"] });
      setTurns((prev) =>
        prev.map((t) =>
          t.id === assistantTurnId
            ? {
                ...t,
                streaming: false,
                content:
                  res.proposals.length > 0
                    ? `已提取 ${res.proposals.length} 条结构化待确认提案，请核对下方 Diff 卡片后点击“确认入库”：`
                    : "未从输入中提取到可入库的资产变更，请补充更清晰的金额或到期日信息。",
                proposals: res.proposals,
              }
            : t,
        ),
      );
    } catch (err) {
      const msg = err instanceof Error ? err.message : "多模态提取失败";
      setTurns((prev) =>
        prev.map((t) =>
          t.id === assistantTurnId
            ? { ...t, streaming: false, content: `解析失败：${msg}` }
            : t,
        ),
      );
    } finally {
      setIsSending(false);
    }
  };

  const handleChatSend = async (customText?: string) => {
    const text = (customText ?? prompt).trim();
    if (!text && !attachment && !urlInput.trim()) return;

    // If URL is provided or user attached an image without a question, prefer direct multimodal ingest
    if (urlInput.trim() || (attachment && !text)) {
      await handleDirectIngest();
      return;
    }

    setIsSending(true);
    const userTurnId = `u-${Date.now()}`;
    const assistantTurnId = `a-${Date.now()}`;

    const historyMessages: AgentChatMessage[] = [
      ...turns
        .filter((t) => !t.streaming)
        .map((t) => ({ role: t.role, content: t.content })),
      {
        role: "user" as const,
        content: text,
        ...(attachment
          ? { imageBase64: attachment.base64, imageMimeType: attachment.mimeType }
          : {}),
      },
    ];

    const currentAttachment = attachment;
    setTurns((prev) => [
      ...prev,
      {
        id: userTurnId,
        role: "user",
        content: text,
        attachmentUrl: currentAttachment?.dataUrl,
      },
      {
        id: assistantTurnId,
        role: "assistant",
        content: "",
        cards: [],
        proposals: [],
        streaming: true,
      },
    ]);

    setPrompt("");
    setAttachment(null);

    try {
      await api.chatWithAgent(
        {
          messages: historyMessages,
          attachments: currentAttachment
            ? [{ imageBase64: currentAttachment.base64, mimeType: currentAttachment.mimeType }]
            : undefined,
          stream: true,
        },
        {
          onDelta: (chunk) => {
            setTurns((prev) =>
              prev.map((t) =>
                t.id === assistantTurnId ? { ...t, content: t.content + chunk } : t,
              ),
            );
          },
          onCard: (card) => {
            setTurns((prev) =>
              prev.map((t) =>
                t.id === assistantTurnId ? { ...t, cards: [...(t.cards ?? []), card] } : t,
              ),
            );
          },
          onProposal: (proposal) => {
            void queryClient.invalidateQueries({ queryKey: ["inbox"] });
            setTurns((prev) =>
              prev.map((t) =>
                t.id === assistantTurnId
                  ? { ...t, proposals: [...(t.proposals ?? []), proposal] }
                  : t,
              ),
            );
          },
        },
      );

      setTurns((prev) =>
        prev.map((t) =>
          t.id === assistantTurnId
            ? {
                ...t,
                streaming: false,
                content: t.content || "已完成处理。",
              }
            : t,
        ),
      );
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Agent 对话失败";
      setTurns((prev) =>
        prev.map((t) =>
          t.id === assistantTurnId
            ? { ...t, streaming: false, content: `请求失败：${msg}` }
            : t,
        ),
      );
    } finally {
      setIsSending(false);
    }
  };

  const handleJump = (to: string) => {
    setOpen(false);
    void navigate({ to });
  };

  return (
    <Modal.Backdrop isOpen={isOpen} onOpenChange={setOpen} variant="blur">
      <Modal.Container placement="top" size="lg" scroll="inside">
        <Modal.Dialog
          aria-label="Renewa 全局命令与智能副驾"
          className="mt-[6vh] w-full max-w-3xl overflow-hidden border border-border bg-overlay p-0 shadow-overlay"
        >
          <div
            className="flex max-h-[82vh] flex-col"
            onDragOver={(e) => {
              e.preventDefault();
              setIsDragging(true);
            }}
            onDragLeave={() => setIsDragging(false)}
            onDrop={(e) => {
              e.preventDefault();
              setIsDragging(false);
              const file = e.dataTransfer.files?.[0];
              if (file && file.type.startsWith("image/")) {
                void handleAttachFile(file);
              }
            }}
          >
            {/* Header Mode Switcher */}
            <div className="flex items-center justify-between gap-3 border-b border-border px-4 py-3">
              <div className="flex items-center gap-1.5 rounded-xl bg-surface-secondary p-1">
                <button
                  type="button"
                  onClick={() => setMode("search")}
                  className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
                    mode === "search"
                      ? "bg-surface text-foreground shadow-sm"
                      : "text-muted hover:text-foreground"
                  }`}
                >
                  <Search className="size-3.5" />
                  快速跳转
                </button>
                <button
                  type="button"
                  onClick={() => setMode("agent")}
                  className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition-colors ${
                    mode === "agent"
                      ? "bg-accent text-accent-foreground shadow-sm"
                      : "text-muted hover:text-foreground"
                  }`}
                >
                  <Sparkles className="size-3.5" />
                  AI 多模态副驾
                </button>
              </div>

              <div className="flex items-center gap-2">
                <Kbd variant="light">
                  <Kbd.Content>ESC</Kbd.Content>
                </Kbd>
                <Modal.CloseTrigger className="static" />
              </div>
            </div>

            {isDragging ? (
              <div className="flex items-center justify-center gap-2 border-b border-accent/40 bg-accent-soft/40 px-4 py-3 text-xs font-medium text-accent-soft-foreground">
                <ImagePlus className="size-4" />
                松开即可将账单/VPS 截图交由 Agent 解析为待确认提案
              </div>
            ) : null}

            {/* Mode 1: Instant Local Search */}
            {mode === "search" ? (
              <div className="flex flex-col overflow-hidden">
                <div className="flex items-center gap-2 border-b border-border px-4 py-2.5">
                  <Search className="size-4 shrink-0 text-muted" />
                  <Input
                    autoFocus
                    fullWidth
                    variant="secondary"
                    className="border-none bg-transparent shadow-none"
                    placeholder="搜索资产名称、商家、IP、域名，或输入页面名快速跳转..."
                    value={searchQuery}
                    onChange={(e) => setSearchQuery(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" && searchQuery.trim()) {
                        const firstAsset = matchedAssets[0];
                        if (firstAsset) {
                          handleJump(`/assets/${firstAsset.id}`);
                        } else if (matchedPages[0]) {
                          handleJump(matchedPages[0].to);
                        } else {
                          setPrompt(searchQuery.trim());
                          setMode("agent");
                        }
                      }
                    }}
                  />
                  {searchQuery.trim() ? (
                    <Button
                      size="sm"
                      variant="primary"
                      onPress={() => {
                        setPrompt(searchQuery.trim());
                        setMode("agent");
                      }}
                    >
                      <Sparkles className="size-3.5" />
                      问 AI
                    </Button>
                  ) : null}
                </div>

                <div className="max-h-[55vh] overflow-y-auto p-3">
                  <div className="mb-3">
                    <div className="px-2 pb-1.5 text-[11px] font-medium text-muted">快捷页面</div>
                    <div className="grid gap-1 sm:grid-cols-2">
                      {matchedPages.map((item) => {
                        const Icon = item.icon;
                        return (
                          <button
                            key={item.id}
                            type="button"
                            onClick={() => handleJump(item.to)}
                            className="flex items-center justify-between rounded-xl px-3 py-2 text-left text-sm transition-colors hover:bg-surface-secondary"
                          >
                            <span className="flex items-center gap-2.5 text-foreground">
                              <Icon className="size-4 text-muted" />
                              {item.label}
                            </span>
                            <ArrowUpRight className="size-3.5 text-muted" />
                          </button>
                        );
                      })}
                    </div>
                  </div>

                  <div>
                    <div className="flex items-center justify-between px-2 pb-1.5 text-[11px] font-medium text-muted">
                      <span>资产直达 ({matchedAssets.length})</span>
                      <span>点击查看详情</span>
                    </div>
                    {assetsQuery.isLoading ? (
                      <div className="flex items-center justify-center py-6">
                        <Spinner size="sm" />
                      </div>
                    ) : matchedAssets.length === 0 ? (
                      <div className="rounded-xl border border-dashed border-border p-4 text-center text-xs text-muted">
                        没有匹配的本地资产，按 Enter 或点击右上角切换至 AI 副驾直接录入。
                      </div>
                    ) : (
                      <div className="flex flex-col gap-1">
                        {matchedAssets.map((asset) => (
                          <button
                            key={asset.id}
                            type="button"
                            onClick={() => handleJump(`/assets/${asset.id}`)}
                            className="flex items-center justify-between gap-3 rounded-xl px-3 py-2 text-left transition-colors hover:bg-surface-secondary"
                          >
                            <div className="flex min-w-0 items-center gap-2.5">
                              <BrandAvatar
                                name={asset.name}
                                kind={asset.kind}
                                providerName={asset.providerName}
                                renewalUrl={asset.renewalUrl}
                                brandColor={asset.brandColor}
                                iconUrl={asset.iconUrl}
                                size="sm"
                              />
                              <div className="min-w-0">
                                <div className="truncate text-sm font-medium text-foreground">
                                  {asset.name}
                                </div>
                                <div className="truncate text-xs text-muted">
                                  {ASSET_KIND_LABELS[asset.kind]}
                                  {asset.providerName ? ` · ${asset.providerName}` : ""}
                                  {asset.nextRenewalAt ? ` · 到期 ${asset.nextRenewalAt}` : ""}
                                </div>
                              </div>
                            </div>
                            <MoneyText
                              amountMinor={asset.amountMinor}
                              currency={asset.currency}
                              className="shrink-0 text-xs font-semibold text-foreground"
                            />
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              </div>
            ) : (
              /* Mode 2: Multimodal AI Copilot */
              <div className="flex flex-1 flex-col overflow-hidden">
                <div className="flex-1 space-y-4 overflow-y-auto px-4 py-4">
                  {turns.length === 0 ? (
                    <div className="flex flex-col gap-4 py-4">
                      <div className="rounded-2xl border border-accent/25 bg-accent-soft/20 p-4">
                        <div className="flex items-center gap-2 text-sm font-semibold text-foreground">
                          <Sparkles className="size-4 text-accent" />
                          Human-in-the-loop 多模态智能副驾
                        </div>
                        <p className="mt-1 text-xs leading-relaxed text-muted">
                          支持自然语言查账、粘贴 VPS 开通邮件/付款账单文本、输入商家页面 URL 或直接拖入/粘贴截图。所有资产新增与修改均会先生成结构化 Diff 提案，经你确认后才会写入账本。
                        </p>
                      </div>

                      <div className="flex flex-wrap gap-2">
                        {QUICK_PROMPTS.map((q) => (
                          <button
                            key={q}
                            type="button"
                            onClick={() => void handleChatSend(q)}
                            className="rounded-xl border border-border bg-surface px-3 py-1.5 text-left text-xs text-foreground transition-colors hover:border-accent/50 hover:bg-surface-secondary"
                          >
                            {q}
                          </button>
                        ))}
                      </div>
                    </div>
                  ) : (
                    turns.map((turn) => (
                      <div
                        key={turn.id}
                        className={`flex flex-col gap-2 ${
                          turn.role === "user" ? "items-end" : "items-start"
                        }`}
                      >
                        <div
                          className={`max-w-[90%] rounded-2xl px-3.5 py-2.5 text-sm leading-relaxed whitespace-pre-wrap ${
                            turn.role === "user"
                              ? "bg-accent text-accent-foreground"
                              : "border border-border bg-surface text-foreground"
                          }`}
                        >
                          {turn.attachmentUrl ? (
                            <img
                              src={turn.attachmentUrl}
                              alt="上传截图"
                              className="mb-2 max-h-40 rounded-lg border border-white/20 object-contain"
                            />
                          ) : null}
                          <div className="flex items-center gap-2">
                            {turn.streaming && !turn.content ? <Spinner size="sm" /> : null}
                            <span>{turn.content}</span>
                          </div>
                        </div>

                        {turn.cards && turn.cards.length > 0 ? (
                          <div className="grid w-full gap-2 sm:grid-cols-2">
                            {turn.cards.map((card, idx) => (
                              <div
                                key={`${turn.id}-card-${idx}`}
                                className="rounded-xl border border-border bg-surface p-3"
                              >
                                <div className="text-xs font-semibold text-foreground">
                                  {card.title}
                                </div>
                                {card.subtitle ? (
                                  <div className="mt-0.5 text-[11px] text-muted">
                                    {card.subtitle}
                                  </div>
                                ) : null}
                                {card.metrics && card.metrics.length > 0 ? (
                                  <div className="mt-2 grid grid-cols-2 gap-2">
                                    {card.metrics.map((m, mIdx) => (
                                      <div
                                        key={mIdx}
                                        className="rounded-lg bg-surface-secondary px-2 py-1.5"
                                      >
                                        <div className="text-[10px] text-muted">{m.label}</div>
                                        <div className="text-xs font-semibold tabular-nums text-foreground">
                                          {m.value}
                                        </div>
                                      </div>
                                    ))}
                                  </div>
                                ) : null}
                                {card.type === "icon_candidates" &&
                                Array.isArray(
                                  (card.data as { candidates?: unknown })?.candidates,
                                ) ? (
                                  <div className="mt-2 grid grid-cols-2 gap-1.5">
                                    {(
                                      (card.data as {
                                        candidates: Array<{
                                          id: string;
                                          label: string;
                                          source: string;
                                          iconUrl: string;
                                          brandColor?: string | null;
                                        }>;
                                      }).candidates ?? []
                                    )
                                      .slice(0, 6)
                                      .map((ic) => (
                                        <div
                                          key={ic.id}
                                          className="flex items-center gap-2 rounded-lg border border-border/80 bg-surface-secondary/50 px-2 py-1.5"
                                        >
                                          <div
                                            className="flex size-7 shrink-0 items-center justify-center overflow-hidden rounded-md border border-border/60 bg-background p-1"
                                            style={
                                              ic.brandColor
                                                ? {
                                                    borderColor: `${ic.brandColor}45`,
                                                    backgroundColor: `${ic.brandColor}14`,
                                                  }
                                                : undefined
                                            }
                                          >
                                            <img
                                              src={ic.iconUrl}
                                              alt={ic.label}
                                              className="size-full object-contain"
                                            />
                                          </div>
                                          <div className="min-w-0">
                                            <div className="truncate text-[11px] font-medium text-foreground">
                                              {ic.label}
                                            </div>
                                            <div className="text-[10px] text-muted">
                                              {ic.source === "builtin"
                                                ? "品牌库"
                                                : ic.source === "iconify"
                                                  ? "在线库"
                                                  : "官网"}
                                            </div>
                                          </div>
                                        </div>
                                      ))}
                                  </div>
                                ) : card.items && card.items.length > 0 ? (
                                  <div className="mt-2 space-y-1">
                                    {card.items.slice(0, 6).map((item, iIdx) => (
                                      <div
                                        key={iIdx}
                                        className="flex items-center justify-between gap-2 text-xs"
                                      >
                                        <span className="truncate text-foreground">
                                          {item.label}
                                        </span>
                                        <span className="shrink-0 font-mono text-muted">
                                          {item.value}
                                        </span>
                                      </div>
                                    ))}
                                  </div>
                                ) : null}
                              </div>
                            ))}
                          </div>
                        ) : null}

                        {turn.proposals && turn.proposals.length > 0 ? (
                          <div className="flex w-full flex-col gap-2.5">
                            {turn.proposals.map((prop) => (
                              <ProposalDiffCard key={prop.id} proposal={prop} compact />
                            ))}
                          </div>
                        ) : null}
                      </div>
                    ))
                  )}
                  <div ref={scrollEndRef} />
                </div>

                {/* Composer */}
                <div className="border-t border-border bg-surface p-3">
                  {attachment ? (
                    <div className="mb-2 flex items-center justify-between rounded-xl border border-border bg-surface-secondary px-3 py-2">
                      <div className="flex items-center gap-2.5">
                        <img
                          src={attachment.dataUrl}
                          alt={attachment.name}
                          className="size-10 rounded-lg object-cover"
                        />
                        <div className="text-xs">
                          <div className="font-medium text-foreground">{attachment.name}</div>
                          <div className="text-muted">已附带图片，可直接解析生成提案</div>
                        </div>
                      </div>
                      <Button
                        isIconOnly
                        size="sm"
                        variant="ghost"
                        aria-label="移除图片"
                        onPress={() => setAttachment(null)}
                      >
                        <X className="size-4" />
                      </Button>
                    </div>
                  ) : null}

                  {showUrlBar ? (
                    <div className="mb-2 flex items-center gap-2">
                      <Input
                        fullWidth
                        variant="secondary"
                        placeholder="输入商家产品页或账单 URL（如 https://...）"
                        value={urlInput}
                        onChange={(e) => setUrlInput(e.target.value)}
                      />
                      <Button
                        isIconOnly
                        size="sm"
                        variant="ghost"
                        aria-label="关闭 URL 输入"
                        onPress={() => {
                          setShowUrlBar(false);
                          setUrlInput("");
                        }}
                      >
                        <X className="size-4" />
                      </Button>
                    </div>
                  ) : null}

                  <div className="flex flex-col gap-2">
                    <TextArea
                      fullWidth
                      variant="secondary"
                      rows={2}
                      placeholder="输入问题、粘贴账单/买鸡信息，或 Ctrl+V 直接粘贴截图... (Enter 发送，Shift+Enter 换行)"
                      value={prompt}
                      onChange={(e) => setPrompt(e.target.value)}
                      onPaste={(e) => {
                        const file = Array.from(e.clipboardData.files).find((f) =>
                          f.type.startsWith("image/"),
                        );
                        if (file) {
                          e.preventDefault();
                          void handleAttachFile(file);
                        }
                      }}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                          e.preventDefault();
                          void handleChatSend();
                        }
                      }}
                    />

                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5">
                        <input
                          ref={fileInputRef}
                          type="file"
                          accept="image/png,image/jpeg,image/webp,image/gif"
                          className="hidden"
                          onChange={(e) => {
                            const f = e.target.files?.[0];
                            if (f) void handleAttachFile(f);
                            e.target.value = "";
                          }}
                        />
                        <Button
                          size="sm"
                          variant="tertiary"
                          onPress={() => fileInputRef.current?.click()}
                        >
                          <Paperclip className="size-3.5" />
                          上传截图
                        </Button>
                        <Button
                          size="sm"
                          variant={showUrlBar ? "secondary" : "tertiary"}
                          onPress={() => setShowUrlBar((v) => !v)}
                        >
                          <Link2 className="size-3.5" />
                          解析 URL
                        </Button>
                        <Button
                          size="sm"
                          variant="tertiary"
                          isDisabled={isSending || (!prompt.trim() && !attachment && !urlInput.trim())}
                          onPress={() => void handleDirectIngest()}
                        >
                          <Sparkles className="size-3.5" />
                          提取提案
                        </Button>
                      </div>

                      <div className="flex items-center gap-2">
                        {turns.length > 0 ? (
                          <Chip color="default" variant="soft" size="sm">
                            <button
                              type="button"
                              onClick={() => setTurns([])}
                              className="cursor-pointer"
                            >
                              清空对话
                            </button>
                          </Chip>
                        ) : null}
                        <Button
                          size="sm"
                          variant="primary"
                          isPending={isSending}
                          isDisabled={!prompt.trim() && !attachment && !urlInput.trim()}
                          onPress={() => void handleChatSend()}
                        >
                          {({ isPending }) => (
                            <>
                              {isPending ? (
                                <Spinner color="current" size="sm" />
                              ) : (
                                <Send className="size-3.5" />
                              )}
                              发送
                            </>
                          )}
                        </Button>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            )}
          </div>
        </Modal.Dialog>
      </Modal.Container>
    </Modal.Backdrop>
  );
}
