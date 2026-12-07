import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";

export type CmdKMode = "search" | "agent";

export interface CmdKAttachment {
  name: string;
  mimeType: "image/png" | "image/jpeg" | "image/webp" | "image/gif";
  base64: string;
  dataUrl: string;
}

interface CmdKContextValue {
  isOpen: boolean;
  mode: CmdKMode;
  pendingAttachment: CmdKAttachment | null;
  pendingPrompt: string;
  openSearch: () => void;
  openAgent: (opts?: { prompt?: string; attachment?: CmdKAttachment }) => void;
  setOpen: (open: boolean) => void;
  setMode: (mode: CmdKMode) => void;
  clearPending: () => void;
}

const CmdKContext = createContext<CmdKContextValue | null>(null);

export function CmdKProvider({ children }: { children: ReactNode }) {
  const [isOpen, setIsOpen] = useState(false);
  const [mode, setMode] = useState<CmdKMode>("search");
  const [pendingAttachment, setPendingAttachment] = useState<CmdKAttachment | null>(null);
  const [pendingPrompt, setPendingPrompt] = useState("");

  const openSearch = useCallback(() => {
    setMode("search");
    setIsOpen(true);
  }, []);

  const openAgent = useCallback((opts?: { prompt?: string; attachment?: CmdKAttachment }) => {
    setMode("agent");
    if (opts?.prompt) setPendingPrompt(opts.prompt);
    if (opts?.attachment) setPendingAttachment(opts.attachment);
    setIsOpen(true);
  }, []);

  const clearPending = useCallback(() => {
    setPendingAttachment(null);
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
        pendingAttachment,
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

export async function fileToCmdKAttachment(file: File): Promise<CmdKAttachment> {
  const allowed = ["image/png", "image/jpeg", "image/webp", "image/gif"] as const;
  const mimeType = allowed.includes(file.type as (typeof allowed)[number])
    ? (file.type as CmdKAttachment["mimeType"])
    : "image/png";

  const dataUrl = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ""));
    reader.onerror = () => reject(new Error("读取图片文件失败"));
    reader.readAsDataURL(file);
  });

  const commaIdx = dataUrl.indexOf(",");
  const base64 = commaIdx >= 0 ? dataUrl.slice(commaIdx + 1) : dataUrl;

  return {
    name: file.name || "screenshot.png",
    mimeType,
    base64,
    dataUrl,
  };
}
