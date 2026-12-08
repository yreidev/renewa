import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";

export type CmdKMode = "search" | "agent";
export type SupportedImageMime = "image/png" | "image/jpeg" | "image/webp" | "image/gif";

export interface RenderedImagePayload {
  name: string;
  imageBase64: string;
  mimeType: SupportedImageMime;
}

export interface CmdKAttachment {
  id: string;
  kind: "image" | "pdf";
  name: string;
  mimeType: SupportedImageMime | "application/pdf";
  /** Image base64 or raw PDF base64 */
  base64: string;
  /** Preview data URL (image dataUrl or rendered Page 1 PNG thumbnail for PDF) */
  dataUrl: string;
  /** Total page count when kind === "pdf" */
  pageCount?: number;
  /** Selectable text extracted from PDF in browser */
  extractedText?: string;
  /** Rendered page images when PDF is a scanned/image-only document */
  renderedPages?: RenderedImagePayload[];
}

export const ACCEPT_MULTIMODAL_FILES =
  "image/png,image/jpeg,image/webp,image/gif,application/pdf,.pdf";
export const MAX_MULTIMODAL_ATTACHMENTS = 6;
const MAX_IMAGE_BYTES = 12 * 1024 * 1024;
const MAX_PDF_BYTES = 20 * 1024 * 1024;

interface CmdKContextValue {
  isOpen: boolean;
  mode: CmdKMode;
  pendingAttachments: CmdKAttachment[];
  pendingPrompt: string;
  openSearch: () => void;
  openAgent: (opts?: {
    prompt?: string;
    attachment?: CmdKAttachment;
    attachments?: CmdKAttachment[];
  }) => void;
  setOpen: (open: boolean) => void;
  setMode: (mode: CmdKMode) => void;
  clearPending: () => void;
}

const CmdKContext = createContext<CmdKContextValue | null>(null);

export function CmdKProvider({ children }: { children: ReactNode }) {
  const [isOpen, setIsOpen] = useState(false);
  const [mode, setMode] = useState<CmdKMode>("search");
  const [pendingAttachments, setPendingAttachments] = useState<CmdKAttachment[]>([]);
  const [pendingPrompt, setPendingPrompt] = useState("");

  const openSearch = useCallback(() => {
    setMode("search");
    setIsOpen(true);
  }, []);

  const openAgent = useCallback(
    (opts?: {
      prompt?: string;
      attachment?: CmdKAttachment;
      attachments?: CmdKAttachment[];
    }) => {
      setMode("agent");
      if (opts?.prompt) setPendingPrompt(opts.prompt);
      const incoming = [
        ...(opts?.attachments ?? []),
        ...(opts?.attachment ? [opts.attachment] : []),
      ];
      if (incoming.length > 0) {
        setPendingAttachments((prev) =>
          [...prev, ...incoming].slice(0, MAX_MULTIMODAL_ATTACHMENTS),
        );
      }
      setIsOpen(true);
    },
    [],
  );

  const clearPending = useCallback(() => {
    setPendingAttachments([]);
    setPendingPrompt("");
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setIsOpen((prev) => !prev);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  return (
    <CmdKContext.Provider
      value={{
        isOpen,
        mode,
        pendingAttachments,
        pendingPrompt,
        openSearch,
        openAgent,
        setOpen: setIsOpen,
        setMode,
        clearPending,
      }}
    >
      {children}
    </CmdKContext.Provider>
  );
}

export function useCmdK(): CmdKContextValue {
  const ctx = useContext(CmdKContext);
  if (!ctx) {
    throw new Error("useCmdK must be used inside CmdKProvider");
  }
  return ctx;
}

export function isSupportedMultimodalFile(file: File): boolean {
  const mime = file.type.toLowerCase();
  if (mime.startsWith("image/") || mime === "application/pdf") {
    return true;
  }
  return /\.(png|jpe?g|webp|gif|pdf)$/i.test(file.name);
}

function isPdfFile(file: File): boolean {
  return file.type.toLowerCase() === "application/pdf" || /\.pdf$/i.test(file.name);
}

function arrayBufferToBase64(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  const chunkSize = 0x8000;
  const chunks: string[] = [];
  for (let i = 0; i < bytes.length; i += chunkSize) {
    chunks.push(String.fromCharCode(...bytes.subarray(i, i + chunkSize)));
  }
  return btoa(chunks.join(""));
}

function makeAttachmentId(): string {
  return `att-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

let pdfWorkerConfigured = false;

async function parsePdfAttachment(file: File): Promise<CmdKAttachment> {
  if (file.size > MAX_PDF_BYTES) {
    throw new Error(`PDF 文件「${file.name}」超过 20 MiB 大小上限`);
  }
  const buffer = await file.arrayBuffer();
  const rawBase64 = arrayBufferToBase64(buffer);
  const name = file.name || "invoice.pdf";

  try {
    const [pdfjs, workerMod] = await Promise.all([
      import("pdfjs-dist"),
      import("pdfjs-dist/build/pdf.worker.min.mjs?url"),
    ]);
    if (!pdfWorkerConfigured) {
      pdfjs.GlobalWorkerOptions.workerSrc = workerMod.default;
      pdfWorkerConfigured = true;
    }

    const loadingTask = pdfjs.getDocument({ data: new Uint8Array(buffer) });
    const doc = await loadingTask.promise;
    try {
      const totalPages = doc.numPages;
      const textLimit = Math.min(totalPages, 12);
      const pageTexts: string[] = [];

      for (let pageNum = 1; pageNum <= textLimit; pageNum++) {
        const page = await doc.getPage(pageNum);
        const content = await page.getTextContent();
        const parts: string[] = [];
        let lastY: number | null = null;
        for (const item of content.items) {
          if ("str" in item && typeof item.str === "string") {
            const y = Array.isArray(item.transform) ? Number(item.transform[5]) : null;
            if (lastY !== null && y !== null && !Number.isNaN(y) && Math.abs(y - lastY) > 2.5) {
              if (parts.length > 0 && !parts[parts.length - 1]?.endsWith("\n")) {
                parts.push("\n");
              }
            }
            parts.push(item.str);
            parts.push(item.hasEOL ? "\n" : " ");
            if (y !== null && !Number.isNaN(y)) {
              lastY = y;
            }
          }
        }
        const cleaned = parts
          .join("")
          .replace(/[ \t]+/g, " ")
          .replace(/\n{3,}/g, "\n\n")
          .trim();
        if (cleaned) {
          pageTexts.push(
            totalPages > 1 ? `--- 第 ${pageNum} / ${totalPages} 页 ---\n${cleaned}` : cleaned,
          );
        }
      }

      const extractedText = pageTexts.join("\n\n").trim();
      const nonSpaceChars = extractedText.replace(/\s+/g, "").length;
      const isScannedPdf = nonSpaceChars < 24;

      const renderPageToDataUrl = async (
        pageNum: number,
        maxDimension: number,
        mime: "image/jpeg" | "image/png",
        quality?: number,
      ): Promise<string> => {
        const page = await doc.getPage(pageNum);
        const baseViewport = page.getViewport({ scale: 1 });
        const longest = Math.max(baseViewport.width, baseViewport.height, 1);
        const scale = Math.min(Math.max(maxDimension / longest, 0.6), 2.0);
        const viewport = page.getViewport({ scale });
        const canvas = document.createElement("canvas");
        canvas.width = Math.max(1, Math.floor(viewport.width));
        canvas.height = Math.max(1, Math.floor(viewport.height));
        const ctx = canvas.getContext("2d");
        if (ctx) {
          ctx.fillStyle = "#ffffff";
          ctx.fillRect(0, 0, canvas.width, canvas.height);
        }
        await page.render({ canvas, viewport }).promise;
        return canvas.toDataURL(mime, quality);
      };

      // Render Page 1 preview thumbnail
      let previewDataUrl = "";
      if (totalPages >= 1) {
        previewDataUrl = await renderPageToDataUrl(1, 360, "image/jpeg", 0.82);
      }

      // If PDF has little/no selectable text (scanned image PDF), render up to 4 pages for vision LLM
      const renderedPages: RenderedImagePayload[] = [];
      if (isScannedPdf && totalPages >= 1) {
        const renderCount = Math.min(totalPages, 4);
        for (let p = 1; p <= renderCount; p++) {
          const pageDataUrl = await renderPageToDataUrl(p, 1500, "image/jpeg", 0.88);
          const commaIdx = pageDataUrl.indexOf(",");
          const b64 = commaIdx >= 0 ? pageDataUrl.slice(commaIdx + 1) : pageDataUrl;
          renderedPages.push({
            name: `${name}#page-${p}`,
            imageBase64: b64,
            mimeType: "image/jpeg",
          });
        }
      }

      return {
        id: makeAttachmentId(),
        kind: "pdf",
        name,
        mimeType: "application/pdf",
        base64: rawBase64,
        dataUrl: previewDataUrl,
        pageCount: totalPages,
        extractedText: extractedText || undefined,
        renderedPages: renderedPages.length > 0 ? renderedPages : undefined,
      };
    } finally {
      await doc.cleanup();
      await loadingTask.destroy();
    }
  } catch {
    // Fallback to server-side pure-Go PDF parser when browser PDF rendering is unavailable
    return {
      id: makeAttachmentId(),
      kind: "pdf",
      name,
      mimeType: "application/pdf",
      base64: rawBase64,
      dataUrl: "",
    };
  }
}

export async function fileToCmdKAttachment(file: File): Promise<CmdKAttachment> {
  if (!isSupportedMultimodalFile(file)) {
    throw new Error(`不支持的文件类型「${file.name}」，请上传 PDF 账单或 PNG/JPG/WebP/GIF 截图`);
  }
  if (isPdfFile(file)) {
    return parsePdfAttachment(file);
  }
  if (file.size > MAX_IMAGE_BYTES) {
    throw new Error(`图片「${file.name}」超过 12 MiB 大小上限`);
  }

  const allowed: SupportedImageMime[] = ["image/png", "image/jpeg", "image/webp", "image/gif"];
  const lowerType = file.type.toLowerCase() as SupportedImageMime;
  const mimeType: SupportedImageMime = allowed.includes(lowerType) ? lowerType : "image/png";

  const dataUrl = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ""));
    reader.onerror = () => reject(new Error(`读取图片「${file.name}」失败`));
    reader.readAsDataURL(file);
  });

  const commaIdx = dataUrl.indexOf(",");
  const base64 = commaIdx >= 0 ? dataUrl.slice(commaIdx + 1) : dataUrl;

  return {
    id: makeAttachmentId(),
    kind: "image",
    name: file.name || "screenshot.png",
    mimeType,
    base64,
    dataUrl,
  };
}

export async function filesToCmdKAttachments(
  files: FileList | File[],
  maxCount = MAX_MULTIMODAL_ATTACHMENTS,
): Promise<CmdKAttachment[]> {
  const validFiles = Array.from(files).filter(isSupportedMultimodalFile).slice(0, maxCount);
  const results: CmdKAttachment[] = [];
  for (const file of validFiles) {
    results.push(await fileToCmdKAttachment(file));
  }
  return results;
}

export function buildMultimodalPayload(attachments: CmdKAttachment[]): {
  images: Array<{ name: string; imageBase64: string; mimeType: SupportedImageMime }>;
  pdfs: Array<{ name: string; base64?: string; extractedText?: string }>;
} {
  const images: Array<{ name: string; imageBase64: string; mimeType: SupportedImageMime }> = [];
  const pdfs: Array<{ name: string; base64?: string; extractedText?: string }> = [];

  for (const att of attachments) {
    if (att.kind === "image") {
      images.push({
        name: att.name,
        imageBase64: att.base64,
        mimeType: att.mimeType as SupportedImageMime,
      });
      continue;
    }
    if (att.renderedPages && att.renderedPages.length > 0) {
      for (const pageImg of att.renderedPages) {
        if (images.length < 8) {
          images.push(pageImg);
        }
      }
      if (att.extractedText) {
        pdfs.push({ name: att.name, extractedText: att.extractedText });
      }
    } else {
      pdfs.push({
        name: att.name,
        base64: att.base64,
        extractedText: att.extractedText,
      });
    }
  }

  return {
    images: images.slice(0, 8),
    pdfs: pdfs.slice(0, 4),
  };
}
