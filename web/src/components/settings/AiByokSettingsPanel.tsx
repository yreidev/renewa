import {
  Button,
  Card,
  Chip,
  Description,
  Input,
  Label,
  ListBox,
  Select,
  Spinner,
  Switch,
  TextField,
  toast,
} from "@heroui/react";
import type { AiProviderType } from "@renewa/shared";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Cpu, PlugZap } from "lucide-react";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/query-keys";

const PROVIDER_DEFAULTS: Record<
  AiProviderType,
  { label: string; chatModel: string; visionModel: string; baseUrl: string }
> = {
  openai: {
    label: "OpenAI",
    chatModel: "gpt-4.1-mini",
    visionModel: "gpt-4.1-mini",
    baseUrl: "",
  },
  anthropic: {
    label: "Anthropic Claude",
    chatModel: "claude-sonnet-4-5",
    visionModel: "claude-sonnet-4-5",
    baseUrl: "",
  },
  gemini: {
    label: "Google Gemini",
    chatModel: "gemini-2.5-flash",
    visionModel: "gemini-2.5-flash",
    baseUrl: "",
  },
  openai_compatible: {
    label: "OpenAI-Compatible（DeepSeek / OpenRouter / 本地 Ollama 等）",
    chatModel: "gpt-4o-mini",
    visionModel: "gpt-4o-mini",
    baseUrl: "https://openrouter.ai/api/v1",
  },
};

export function AiByokSettingsPanel() {
  const queryClient = useQueryClient();

  const aiQuery = useQuery({
    queryKey: queryKeys.aiConfig,
    queryFn: () => api.getAiConfig(),
  });

  const [providerType, setProviderType] = useState<AiProviderType>("openai");
  const [baseUrl, setBaseUrl] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [chatModel, setChatModel] = useState("gpt-4.1-mini");
  const [visionModel, setVisionModel] = useState("gpt-4.1-mini");
  const [enabled, setEnabled] = useState(true);

  useEffect(() => {
    const cfg = aiQuery.data;
    if (cfg) {
      setProviderType(cfg.providerType);
      setBaseUrl(cfg.baseUrl ?? "");
      setChatModel(cfg.chatModel);
      setVisionModel(cfg.visionModel);
      setEnabled(cfg.enabled);
      setApiKey("");
    }
  }, [aiQuery.data]);

  const handleProviderChange = (next: AiProviderType) => {
    setProviderType(next);
    const d = PROVIDER_DEFAULTS[next];
    if (!aiQuery.data || aiQuery.data.providerType !== next) {
      setChatModel(d.chatModel);
      setVisionModel(d.visionModel);
      setBaseUrl(d.baseUrl);
    }
  };

  const saveMutation = useMutation({
    mutationFn: () =>
      api.saveAiConfig({
        providerType,
        baseUrl: baseUrl.trim() || null,
        apiKey: apiKey.trim() || undefined,
        chatModel: chatModel.trim(),
        visionModel: visionModel.trim(),
        enabled,
      }),
    onSuccess: () => {
      toast.success("AI BYOK 模型配置已加密保存");
      setApiKey("");
      void queryClient.invalidateQueries({ queryKey: queryKeys.aiConfig });
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "保存 AI 配置失败"),
  });

  const testMutation = useMutation({
    mutationFn: () => api.testAiConfig(),
    onSuccess: (res) => {
      if (res.ok) {
        toast.success(
          `连通性测试成功${res.latencyMs ? ` (${res.latencyMs}ms)` : ""}${res.message ? `：${res.message}` : ""}`,
        );
      } else {
        toast.danger(res.message || "连通性测试未通过");
      }
    },
    onError: (err) => toast.danger(err instanceof Error ? err.message : "模型连通性测试失败"),
  });

  return (
    <Card className="border border-border">
      <Card.Header className="flex flex-row flex-wrap items-center justify-between gap-3">
        <div>
          <Card.Title className="flex items-center gap-2 text-sm">
            <Cpu className="size-4 text-accent" />
            AI 模型接口设置（自带 API Key）
          </Card.Title>
          <Card.Description className="text-xs">
            填写你自己的大模型 API Key；平时记账与定时监控不消耗额度，仅在 AI 对话、识别截图 / PDF 账单与解析邮件时调用
          </Card.Description>
        </div>
        {aiQuery.data?.hasApiKey ? (
          <Chip size="sm" color="success" variant="soft">
            已配置密钥 {aiQuery.data.maskedApiKey}
          </Chip>
        ) : (
          <Chip size="sm" color="warning" variant="soft">
            尚未配置 API Key（使用规则兜底）
          </Chip>
        )}
      </Card.Header>

      <Card.Content className="flex flex-col gap-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Select
            fullWidth
            variant="secondary"
            value={providerType}
            onChange={(v) => handleProviderChange(String(v ?? "openai") as AiProviderType)}
          >
            <Label>模型提供商</Label>
            <Select.Trigger>
              <Select.Value />
              <Select.Indicator />
            </Select.Trigger>
            <Select.Popover>
              <ListBox>
                {(Object.keys(PROVIDER_DEFAULTS) as AiProviderType[]).map((key) => (
                  <ListBox.Item key={key} id={key} textValue={PROVIDER_DEFAULTS[key].label}>
                    {PROVIDER_DEFAULTS[key].label}
                    <ListBox.ItemIndicator />
                  </ListBox.Item>
                ))}
              </ListBox>
            </Select.Popover>
          </Select>

          <TextField fullWidth value={apiKey} onChange={setApiKey}>
            <Label>API Key（留空保持已加密密钥不变）</Label>
            <Input
              type="password"
              variant="secondary"
              placeholder={aiQuery.data?.maskedApiKey || "sk-..."}
            />
          </TextField>
        </div>

        <TextField fullWidth value={baseUrl} onChange={setBaseUrl}>
          <Label>自定义 Base URL（OpenAI-Compatible 或反向代理时必填）</Label>
          <Input variant="secondary" placeholder="https://api.openai.com/v1" />
          <Description>留空则使用官方默认端点</Description>
        </TextField>

        <div className="grid gap-4 sm:grid-cols-2">
          <TextField fullWidth isRequired value={chatModel} onChange={setChatModel}>
            <Label>文字对话模型 (Chat Model)</Label>
            <Input variant="secondary" placeholder="gpt-4.1-mini" />
          </TextField>

          <TextField fullWidth isRequired value={visionModel} onChange={setVisionModel}>
            <Label>图片 / 扫描账单识别模型 (Vision Model)</Label>
            <Input variant="secondary" placeholder="gpt-4.1-mini" />
          </TextField>
        </div>

        <Switch isSelected={enabled} onChange={setEnabled} size="sm">
          <Switch.Content>
            <Switch.Control>
              <Switch.Thumb />
            </Switch.Control>
            启用 AI 识单与对话助手（所有识别结果需你确认后才会保存）
          </Switch.Content>
        </Switch>
      </Card.Content>

      <Card.Footer className="flex flex-wrap items-center justify-end gap-2 border-t border-border/60 pt-3">
        <Button
          size="sm"
          variant="secondary"
          isPending={testMutation.isPending}
          onPress={() => testMutation.mutate()}
        >
          {({ isPending }) => (
            <>
              {isPending ? <Spinner color="current" size="sm" /> : <PlugZap className="size-3.5" />}
              测试连通性
            </>
          )}
        </Button>
        <Button
          size="sm"
          variant="primary"
          isPending={saveMutation.isPending}
          onPress={() => saveMutation.mutate()}
        >
          {({ isPending }) => (
            <>
              {isPending && <Spinner color="current" size="sm" />}
              保存配置
            </>
          )}
        </Button>
      </Card.Footer>
    </Card>
  );
}
