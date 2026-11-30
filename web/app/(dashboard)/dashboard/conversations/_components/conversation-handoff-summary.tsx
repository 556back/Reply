"use client";

import { useI18n } from "@/i18n/provider";
import type { AgentConversation } from "@/lib/api/agent";
import { IMSenderType, IMMessageStatus } from "@/lib/generated/enums";
import { summarizeIMMessage } from "@/lib/im-message";
import { useAgentConversationsStore } from "@/lib/stores/agent-conversations";
import { formatDateTime } from "@/lib/utils";

export function ConversationHandoffSummary({ conversation }: { conversation: AgentConversation }) {
  const t = useI18n();
  const messages = useAgentConversationsStore((state) =>
    state.messagesLoadedConversationId === conversation.id ? state.messages : null,
  );
  const recentCustomerMessage = messages?.findLast((message) =>
    message.senderType === IMSenderType.Customer && message.sendStatus !== IMMessageStatus.Recalled,
  );
  const recentAIMessage = messages?.findLast((message) =>
    message.senderType === IMSenderType.AI && message.sendStatus !== IMMessageStatus.Recalled,
  );
  const handoffReason = conversation.handoffReason === "customer_requested"
    ? t("conversation.summaryCustomerRequested")
    : conversation.handoffReason;

  return (
    <section className="space-y-2 border-y py-3">
      <h3 className="text-sm font-medium">{t("conversation.summaryTitle")}</h3>
      <dl className="space-y-2 text-sm">
        <SummaryItem
          label={t("conversation.summarySource")}
          value={conversation.channelName || t("conversation.channelNumber", { id: conversation.channelId || "-" })}
        />
        {conversation.handoffAt ? (
          <SummaryItem label={t("conversation.summaryHandoffAt")} value={formatDateTime(conversation.handoffAt)} />
        ) : null}
        {handoffReason ? <SummaryItem label={t("conversation.summaryHandoffReason")} value={handoffReason} /> : null}
        {conversation.transferReason ? (
          <SummaryItem label={t("conversation.summaryTransferReason")} value={conversation.transferReason} />
        ) : null}
        {recentCustomerMessage ? (
          <SummaryItem label={t("conversation.summaryLatestCustomer")} value={summarizeIMMessage(recentCustomerMessage)} />
        ) : null}
        {recentAIMessage ? (
          <SummaryItem label={t("conversation.summaryLatestAI")} value={summarizeIMMessage(recentAIMessage)} />
        ) : null}
      </dl>
    </section>
  );
}

function SummaryItem({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="wrap-anywhere whitespace-pre-wrap">{value}</dd>
    </div>
  );
}
