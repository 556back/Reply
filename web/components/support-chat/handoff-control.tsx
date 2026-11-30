"use client"

import { HeadsetIcon, LoaderCircleIcon } from "lucide-react"
import { useShallow } from "zustand/react/shallow"

import { Button } from "@/components/ui/button"
import { useI18n } from "@/i18n/provider"
import { IMConversationServiceMode, IMConversationStatus } from "@/lib/generated/enums"
import { useSupportChatStore } from "@/lib/stores/support-chat"

export function SupportChatHandoffControl() {
  const t = useI18n()
  const { status, serviceMode, requesting, closing, offHours, error, requestHandoff } =
    useSupportChatStore(useShallow((state) => ({
      status: state.conversation?.status,
      serviceMode: state.conversation?.serviceMode,
      requesting: state.requestingHandoff,
      closing: state.closingConversation,
      offHours: state.handoffOffHours,
      error: state.handoffError,
      requestHandoff: state.requestHandoff,
    })))
  const canRequest = status === IMConversationStatus.AIServing &&
    serviceMode === IMConversationServiceMode.AIFirst
  const waiting = status === IMConversationStatus.Pending
  const assigned = status === IMConversationStatus.Active

  if (!canRequest && !waiting && !assigned) {
    return null
  }

  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-border/60 px-3 py-2 sm:px-4">
      {canRequest && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-8 shrink-0 rounded-md shadow-none"
          disabled={requesting || closing}
          onClick={() => void requestHandoff()}
        >
          {requesting
            ? <LoaderCircleIcon className="motion-safe:animate-spin" aria-hidden="true" />
            : <HeadsetIcon aria-hidden="true" />}
          {t(requesting ? "supportChat.handoffRequesting" : "supportChat.handoffAction")}
        </Button>
      )}
      <div role="status" className="text-xs leading-5 text-muted-foreground">
        {waiting && t("supportChat.handoffQueued")}
        {assigned && t("supportChat.handoffAssigned")}
        {canRequest && offHours && t("supportChat.handoffOffHours")}
      </div>
      {canRequest && error && (
        <p role="alert" className="text-xs leading-5 text-destructive">{error}</p>
      )}
    </div>
  )
}
