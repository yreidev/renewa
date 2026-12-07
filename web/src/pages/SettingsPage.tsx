import { Tabs } from "@heroui/react";
import { ArrowRightLeft, Bell, Bot, Cpu, Share2, User } from "lucide-react";
import { useState } from "react";
import { AiByokSettingsPanel } from "@/components/settings/AiByokSettingsPanel";
import { IntegrationsSettingsPanel } from "@/components/settings/IntegrationsSettingsPanel";
import { NotificationsSettingsPanel } from "@/components/settings/NotificationsSettingsPanel";
import { ProfileSettingsPanel } from "@/components/settings/ProfileSettingsPanel";
import { RatesSettingsPanel } from "@/components/settings/RatesSettingsPanel";
import { SharesAndDataPanel } from "@/components/settings/SharesAndDataPanel";

export function SettingsPage() {
  const [selectedTab, setSelectedTab] = useState("profile");

  return (
    <div className="flex flex-col gap-5">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-foreground">系统与集成设置</h1>
        <p className="mt-0.5 text-xs text-muted">
          管理多币种汇率、7 类通知渠道、AI BYOK 模型、Telegram 双向 Bot、IMAP 账单抓取、公开分享与数据导入导出
        </p>
      </div>

      <Tabs
        variant="secondary"
        selectedKey={selectedTab}
        onSelectionChange={(k) => setSelectedTab(String(k))}
      >
        <Tabs.ListContainer>
          <Tabs.List aria-label="设置分类">
            <Tabs.Tab id="profile">
              <span className="inline-flex items-center gap-1.5">
                <User className="size-3.5" />
                账号与策略
              </span>
              <Tabs.Indicator />
            </Tabs.Tab>
            <Tabs.Tab id="rates">
              <span className="inline-flex items-center gap-1.5">
                <ArrowRightLeft className="size-3.5" />
                多币种汇率
              </span>
              <Tabs.Indicator />
            </Tabs.Tab>
            <Tabs.Tab id="notifications">
              <span className="inline-flex items-center gap-1.5">
                <Bell className="size-3.5" />
                通知与规则
              </span>
              <Tabs.Indicator />
            </Tabs.Tab>
            <Tabs.Tab id="ai">
              <span className="inline-flex items-center gap-1.5">
                <Cpu className="size-3.5" />
                AI BYOK
              </span>
              <Tabs.Indicator />
            </Tabs.Tab>
            <Tabs.Tab id="integrations">
              <span className="inline-flex items-center gap-1.5">
                <Bot className="size-3.5" />
                TG / 邮箱接入
              </span>
              <Tabs.Indicator />
            </Tabs.Tab>
            <Tabs.Tab id="shares">
              <span className="inline-flex items-center gap-1.5">
                <Share2 className="size-3.5" />
                分享与迁移
              </span>
              <Tabs.Indicator />
            </Tabs.Tab>
          </Tabs.List>
        </Tabs.ListContainer>

        <Tabs.Panel id="profile" className="pt-5">
          <ProfileSettingsPanel />
        </Tabs.Panel>
        <Tabs.Panel id="rates" className="pt-5">
          <RatesSettingsPanel />
        </Tabs.Panel>
        <Tabs.Panel id="notifications" className="pt-5">
          <NotificationsSettingsPanel />
        </Tabs.Panel>
        <Tabs.Panel id="ai" className="pt-5">
          <AiByokSettingsPanel />
        </Tabs.Panel>
        <Tabs.Panel id="integrations" className="pt-5">
          <IntegrationsSettingsPanel />
        </Tabs.Panel>
        <Tabs.Panel id="shares" className="pt-5">
          <SharesAndDataPanel />
        </Tabs.Panel>
      </Tabs>
    </div>
  );
}
