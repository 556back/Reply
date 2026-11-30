"use client"

import { useState } from "react"
import { toast } from "sonner"

import { useConfirm } from "@/components/confirm-provider"
import { DashboardListPage, type DashboardListRenderContext } from "@/components/dashboard/list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { useI18n } from "@/i18n/provider"
import { fetchMessageOutbox, reviewMessageOutbox, type ChannelMessageOutbox } from "@/lib/api/admin"
import { formatDateTime } from "@/lib/utils"

type Action = "retry" | "ignore" | "confirm_sent"

const statuses = {
  pending: "statusPending",
  sending: "statusSending",
  sent: "statusSent",
  failed: "statusFailed",
  ignored: "statusIgnored",
  uncertain: "statusUncertain",
  all: "statusAll",
} as const

function OutboxActions({
  item,
  reload,
}: {
  item: ChannelMessageOutbox
  reload: DashboardListRenderContext<ChannelMessageOutbox>["reload"]
}) {
  const t = useI18n()
  const confirm = useConfirm()
  const [running, setRunning] = useState(false)
  const uncertain = item.sendStatus === "uncertain"
  const failed = item.sendStatus === "failed"
  const ignored = item.sendStatus === "ignored"

  async function run(action: Action) {
    if (running) return
    setRunning(true)
    try {
      if (action === "confirm_sent" || (action === "retry" && (uncertain || ignored))) {
        const accepted = await confirm({
          title: t("wxworkOutbox.reviewTitle", { id: item.id }),
          description: t(action === "retry" ? "wxworkOutbox.confirmRetry" : "wxworkOutbox.confirmDelivered"),
        })
        if (!accepted) return
      }
      await reviewMessageOutbox(item.id, action)
      toast.success(t(action === "retry" ? "wxworkOutbox.retrySuccess" :
        action === "ignore" ? "wxworkOutbox.ignoreSuccess" : "wxworkOutbox.deliveredSuccess"))
      await reload()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("wxworkOutbox.actionFailed"))
    } finally {
      setRunning(false)
    }
  }

  return (
    <div className="flex flex-wrap justify-end gap-1">
      {(uncertain || failed || ignored) && (
        <Button type="button" variant="outline" size="sm" disabled={running} onClick={() => void run("retry")}>
          {t("wxworkOutbox.retry")}
        </Button>
      )}
      {uncertain && (
        <Button type="button" variant="ghost" size="sm" disabled={running} onClick={() => void run("confirm_sent")}>
          {t("wxworkOutbox.markDelivered")}
        </Button>
      )}
      {failed && (
        <Button type="button" variant="ghost" size="sm" disabled={running} onClick={() => void run("ignore")}>
          {t("wxworkOutbox.ignore")}
        </Button>
      )}
    </div>
  )
}

export default function DashboardMessageOutboxPage() {
  const t = useI18n()
  const statusOptions = ["failed", "uncertain", "ignored", "all"] as const

  return (
    <DashboardListPage<ChannelMessageOutbox>
      filters={[
        {
          name: "sendStatus", label: t("wxworkOutbox.columnStatus"), defaultValue: "all", type: "segment",
          options: statusOptions.map((value) => ({ value, label: t("wxworkOutbox." + statuses[value]) })),
        },
        {
          name: "conversationId", label: t("wxworkOutbox.conversationId"), defaultValue: "",
          valueType: "number", className: "w-full sm:w-40",
        },
        {
          name: "messageId", label: t("wxworkOutbox.messageId"), defaultValue: "",
          valueType: "number", className: "w-full sm:w-40",
        },
      ]}
      fetchList={fetchMessageOutbox}
      getItemId={(item) => item.id}
      columns={[
        { key: "id", label: "ID", render: (item) => item.id },
        {
          key: "channelType", label: t("wxworkOutbox.channelType"),
          render: (item) => item.channelType === "ai_reply" ? t("wxworkOutbox.aiReply") : item.channelType,
        },
        {
          key: "message", label: t("wxworkOutbox.columnMessage"),
          render: (item) => (
            <div className="space-y-1 whitespace-nowrap text-xs">
              <div>{t("wxworkOutbox.conversationLine", { id: item.conversationId })}</div>
              <div>{t("wxworkOutbox.messageLine", { id: item.messageId })}</div>
            </div>
          ),
        },
        {
          key: "status", label: t("wxworkOutbox.columnStatus"),
          render: (item) => {
            const status = statuses[item.sendStatus as keyof typeof statuses]
            return (
              <Badge variant={item.sendStatus === "failed" ? "destructive" : "outline"}>
                {status ? t("wxworkOutbox." + status) : item.sendStatus}
              </Badge>
            )
          },
        },
        {
          key: "retry", label: t("wxworkOutbox.columnRetry"),
          render: (item) => (
            <div className="space-y-1 whitespace-nowrap text-xs">
              <div>{t("wxworkOutbox.retriesCount", { count: item.retryCount })}</div>
              {item.nextRetryAt && <div>{t("wxworkOutbox.nextRetry", { time: formatDateTime(item.nextRetryAt) })}</div>}
            </div>
          ),
        },
        {
          key: "error", label: t("wxworkOutbox.columnError"), className: "min-w-32 max-w-xs",
          render: (item) => (
            <span className="block wrap-anywhere text-xs">
              {item.lastError === "delivery_receipt_unknown" ? t("wxworkOutbox.confirmRetry") :
                item.lastError === "ai_reply_failed" ? t("wxworkOutbox.aiReplyFailed") : item.lastError || "–"}
            </span>
          ),
        },
        {
          key: "updatedAt", label: t("wxworkOutbox.columnUpdatedAt"), className: "whitespace-nowrap text-xs",
          render: (item) => item.updatedAt ? formatDateTime(item.updatedAt) : "–",
        },
        {
          key: "actions", label: t("wxworkOutbox.columnActions"),
          render: (item, context) => <OutboxActions item={item} reload={context.reload} />,
        },
      ]}
      labels={{
        refresh: t("wxworkOutbox.refresh"), query: t("wxworkOutbox.query"),
        loading: t("wxworkOutbox.loading"), empty: t("wxworkOutbox.empty"), loadFailed: t("wxworkOutbox.loadFailed"),
      }}
    />
  )
}
