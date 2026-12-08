import {
  Alert,
  Button,
  Card,
  Chip,
  EmptyState,
  Skeleton,
  Spinner,
  TextArea,
  ToggleButton,
  ToggleButtonGroup,
  toast,
} from "@heroui/react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { FileText, ImagePlus, Inbox, ShieldAlert, Sparkles, X } from "lucide-react";
import { useRef, useState } from "react";
import { ProposalDiffCard } from "@/components/agent/ProposalDiffCard";
import {
  ACCEPT_MULTIMODAL_FILES,
  MAX_MULTIMODAL_ATTACHMENTS,
  buildMultimodalPayload,
  filesToCmdKAttachments,
  isSupportedMultimodalFile,
  useCmdK,
  type CmdKAttachment,
} from "@/contexts/cmdk-context";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";
import type { WatchdogRunResult } from "@/lib/types";

export function InboxPage() {
  const queryClient = useQueryClient();
  const { openAgent } = useCmdK();
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const [statusFilter, setStatusFilter] = useState<"pending" | "all">("pending");
  const [quickText, setQuickText] = useState("");
  const [queuedAttachments, setQueuedAttachments] = useState<CmdKAttachment[]>([]);
  const [isParsingFiles, setIsParsingFiles] = useState(false);
  const [watchdogResult, setWatchdogResult] = useState<WatchdogRunResult | null>(null);

  const proposalsQuery = useQuery({
    queryKey: queryKeys.proposals(statusFilter),
    queryFn: () => api.listProposals(statusFilter),
  });

  const ingestMutation = useMutation({
    mutationFn: (payload: {
      text?: string;
      images?: Array<{ name?: string; imageBase64: string; mimeType: string }>;
      pdfs?: Array<{ name?: string; base64?: string; extractedText?: string }>;
      source: "web_drop" | "web_cmdk";
    }) => api.ingestMultimodal(payload),
    onSuccess: (res) => {
      toast.success(`解析完成，新增 ${res.proposals.length} 条待确认提案`);
      setQuickText("");
      setQueuedAttachments([]);
      void queryClient.invalidateQueries({ queryKey: ["inbox"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "多模态解析失败"),
  });

  const watchdogMutation = useMutation({
    mutationFn: () => api.runWatchdog(),
    onSuccess: (res) => {
      setWatchdogResult(res);
      toast.success(
        `巡检完成：发现 ${res.findings.length} 项风险提示，生成 ${res.createdProposals.length} 条建议提案`,
      );
      void queryClient.invalidateQueries({ queryKey: ["inbox"] });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "主动巡检失败"),
  });

  const handleQueueFiles = async (fileList: FileList | File[], submitImmediately = false) => {
    const valid = Array.from(fileList).filter(isSupportedMultimodalFile);
    if (valid.length === 0) {
      toast.warning("仅支持 PDF 账单（.pdf）或 PNG / JPG / WebP / GIF 图片");
      return;
    }
    const remainingSlots = MAX_MULTIMODAL_ATTACHMENTS - queuedAttachments.length;
    if (remainingSlots <= 0 && !submitImmediately) {
      toast.warning(`单次最多排队 ${MAX_MULTIMODAL_ATTACHMENTS} 个附件`);
      return;
    }

    setIsParsingFiles(true);
    try {
      const parsed = await filesToCmdKAttachments(
        valid,
        submitImmediately ? MAX_MULTIMODAL_ATTACHMENTS : remainingSlots,
      );
      if (submitImmediately && queuedAttachments.length === 0 && !quickText.trim()) {
        const { images, pdfs } = buildMultimodalPayload(parsed);
        ingestMutation.mutate({
          source: "web_drop",
          images: images.length > 0 ? images : undefined,
          pdfs: pdfs.length > 0 ? pdfs : undefined,
        });
      } else {
        setQueuedAttachments((prev) =>
          [...prev, ...parsed].slice(0, MAX_MULTIMODAL_ATTACHMENTS),
        );
      }
    } catch (err) {
      toast.danger(err instanceof Error ? err.message : "读取账单附件失败");
    } finally {
      setIsParsingFiles(false);
    }
  };

  const handleSubmitQuickIngest = () => {
    if (!quickText.trim() && queuedAttachments.length === 0) return;
    const { images, pdfs } = buildMultimodalPayload(queuedAttachments);
    ingestMutation.mutate({
      source: "web_drop",
      text: quickText.trim() || undefined,
      images: images.length > 0 ? images : undefined,
      pdfs: pdfs.length > 0 ? pdfs : undefined,
    });
  };

  const proposals = proposalsQuery.data?.items ?? [];
  const pendingCount = proposalsQuery.data?.pendingCount ?? 0;

  return (
    <div className="flex flex-col gap-5">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">Agent 待确认收件箱</h1>
          <p className="mt-0.5 text-xs text-muted">
            集中审核来自 Web 拖拽、⌘K 副驾、Telegram 转发、IMAP/Webhook 邮件与 Watchdog 巡检的结构化变更提案（Human-in-the-loop）
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="secondary"
            isPending={watchdogMutation.isPending}
            onPress={() => watchdogMutation.mutate()}
          >
            {({ isPending }) => (
              <>
                {isPending ? <Spinner color="current" size="sm" /> : <ShieldAlert className="size-3.5" />}
                立即执行吃灰 VPS 与防反薅巡检
              </>
            )}
          </Button>
          <Button size="sm" variant="primary" onPress={() => openAgent()}>
            <Sparkles className="size-3.5" />
            打开 ⌘K 智能副驾
          </Button>
        </div>
      </div>

      {/* Watchdog Findings Brief */}
      {watchdogResult ? (
        <Card className="border border-warning/40 bg-warning-soft/15">
          <Card.Header className="pb-2">
            <Card.Title className="flex items-center gap-2 text-sm">
              <ShieldAlert className="size-4 text-warning" />
              Watchdog 主动巡检简报
            </Card.Title>
            <Card.Description className="text-xs text-foreground">
              {watchdogResult.summary}
            </Card.Description>
          </Card.Header>
          {watchdogResult.findings.length > 0 ? (
            <Card.Content className="flex flex-col gap-2 pt-1">
              {watchdogResult.findings.map((f, idx) => (
                <div
                  key={f.id ?? idx}
                  className="flex flex-wrap items-start justify-between gap-2 rounded-xl border border-border bg-surface px-3.5 py-2.5 text-xs"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <Chip
                        size="sm"
                        variant="soft"
                        color={
                          f.severity === "high"
                            ? "danger"
                            : f.severity === "medium"
                              ? "warning"
                              : "default"
                        }
                      >
                        {f.severity === "high" ? "高优" : f.severity === "medium" ? "关注" : "提示"}
                      </Chip>
                      <span className="font-semibold text-foreground">{f.title}</span>
                    </div>
                    <p className="mt-1 text-muted">{f.description}</p>
                    {f.suggestion ? (
                      <p className="mt-0.5 text-accent">建议：{f.suggestion}</p>
                    ) : null}
                  </div>
                  {f.assetId ? (
                    <Link
                      to="/assets/$assetId"
                      params={{ assetId: f.assetId }}
                      className="shrink-0 font-medium text-accent hover:underline"
                    >
                      查看资产 →
                    </Link>
                  ) : null}
                </div>
              ))}
            </Card.Content>
          ) : null}
        </Card>
      ) : null}

      {/* Quick Multimodal Drop / Paste Strip */}
      <Card
        className="border border-border"
        onDragOver={(e) => {
          if (Array.from(e.dataTransfer.types).includes("Files")) {
            e.preventDefault();
            e.stopPropagation();
          }
        }}
        onDrop={(e) => {
          if (e.dataTransfer.files && e.dataTransfer.files.length > 0) {
            e.preventDefault();
            e.stopPropagation();
            void handleQueueFiles(e.dataTransfer.files);
          }
        }}
      >
        <Card.Content className="flex flex-col gap-3 py-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold text-foreground">
              快速投递账单文本 / PDF 电子发票 / 多张截图批量解析（自动去重匹配已有资产）
            </span>
            <span className="text-[11px] text-muted">支持扫描件 PDF · 生成后需人工确认入库</span>
          </div>
          <TextArea
            fullWidth
            variant="secondary"
            rows={2}
            placeholder="粘贴 VPS 开通邮件、续费发票正文、连续 Ctrl+V 粘贴多张截图，或把 PDF 账单拖入此处..."
            value={quickText}
            onChange={(e) => setQuickText(e.target.value)}
            onPaste={(e) => {
              const pasted = Array.from(e.clipboardData.files).filter(isSupportedMultimodalFile);
              if (pasted.length > 0) {
                e.preventDefault();
                void handleQueueFiles(pasted);
              }
            }}
          />

          {queuedAttachments.length > 0 ? (
            <div className="flex flex-wrap items-center gap-2 rounded-xl border border-border bg-surface-secondary p-2">
              {queuedAttachments.map((att) => (
                <div
                  key={att.id}
                  className="flex items-center gap-2 rounded-lg border border-border bg-surface py-1 pr-1 pl-2 text-xs"
                >
                  {att.dataUrl ? (
                    <img
                      src={att.dataUrl}
                      alt={att.name}
                      className="size-8 shrink-0 rounded object-cover"
                    />
                  ) : (
                    <FileText className="size-4 shrink-0 text-accent" />
                  )}
                  <div className="max-w-44 min-w-0">
                    <div className="truncate font-medium text-foreground">{att.name}</div>
                    <div className="truncate text-[10px] text-muted">
                      {att.kind === "pdf"
                        ? att.renderedPages?.length
                          ? `扫描 PDF · ${att.renderedPages.length} 页图像`
                          : `PDF${att.pageCount ? ` · ${att.pageCount} 页` : ""}`
                        : "图片截图"}
                    </div>
                  </div>
                  <Button
                    isIconOnly
                    size="sm"
                    variant="ghost"
                    aria-label={`移除附件 ${att.name}`}
                    onPress={() =>
                      setQueuedAttachments((prev) => prev.filter((item) => item.id !== att.id))
                    }
                  >
                    <X className="size-3.5" />
                  </Button>
                </div>
              ))}
            </div>
          ) : null}

          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <input
                ref={fileInputRef}
                type="file"
                multiple
                accept={ACCEPT_MULTIMODAL_FILES}
                className="hidden"
                onChange={(e) => {
                  if (e.target.files && e.target.files.length > 0) {
                    void handleQueueFiles(e.target.files, true);
                  }
                  e.target.value = "";
                }}
              />
              <Button
                size="sm"
                variant="secondary"
                isDisabled={ingestMutation.isPending || isParsingFiles}
                onPress={() => fileInputRef.current?.click()}
              >
                {isParsingFiles ? (
                  <Spinner color="current" size="sm" />
                ) : (
                  <ImagePlus className="size-3.5" />
                )}
                上传 PDF 账单 / 多张截图
              </Button>
            </div>
            <Button
              size="sm"
              variant="primary"
              isDisabled={
                (!quickText.trim() && queuedAttachments.length === 0) || isParsingFiles
              }
              isPending={ingestMutation.isPending}
              onPress={handleSubmitQuickIngest}
            >
              {({ isPending }) => (
                <>
                  {isPending ? <Spinner color="current" size="sm" /> : <Sparkles className="size-3.5" />}
                  {queuedAttachments.length > 0
                    ? `解析全部 (${queuedAttachments.length} 个附件) 为提案`
                    : "解析为待确认提案"}
                </>
              )}
            </Button>
          </div>
        </Card.Content>
      </Card>

      {/* Filter Bar */}
      <div className="flex items-center justify-between">
        <ToggleButtonGroup
          selectionMode="single"
          disallowEmptySelection
          size="sm"
          selectedKeys={new Set([statusFilter])}
          onSelectionChange={(keys) => {
            const next = Array.from(keys)[0];
            if (next) setStatusFilter(String(next) as "pending" | "all");
          }}
        >
          <ToggleButton id="pending">待确认 ({pendingCount})</ToggleButton>
          <ToggleButton id="all">
            <ToggleButtonGroup.Separator />
            全部历史
          </ToggleButton>
        </ToggleButtonGroup>
      </div>

      {/* Proposals List */}
      {proposalsQuery.isLoading ? (
        <div className="space-y-3">
          <Skeleton className="h-44 rounded-2xl" />
          <Skeleton className="h-44 rounded-2xl" />
        </div>
      ) : proposalsQuery.isError ? (
        <Alert status="danger">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Title>加载收件箱失败</Alert.Title>
            <Alert.Description>
              {proposalsQuery.error instanceof Error ? proposalsQuery.error.message : "请求异常"}
            </Alert.Description>
          </Alert.Content>
        </Alert>
      ) : proposals.length === 0 ? (
        <Card className="border border-border py-14">
          <EmptyState className="flex flex-col items-center justify-center gap-2 text-center">
            <Inbox className="size-8 text-muted" />
            <div className="text-sm font-medium text-foreground">
              {statusFilter === "pending" ? "收件箱已清空，暂无待审核提案" : "暂无历史提案记录"}
            </div>
            <p className="text-xs text-muted">
              你可以在上方粘贴邮件文本、拖入账单截图，或配置 Telegram Bot / IMAP 自动抓取账单。
            </p>
          </EmptyState>
        </Card>
      ) : (
        <div className="flex flex-col gap-4">
          {proposals.map((prop) => (
            <ProposalDiffCard key={prop.id} proposal={prop} />
          ))}
        </div>
      )}
    </div>
  );
}
