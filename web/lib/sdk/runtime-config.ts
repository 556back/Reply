import type { SupportChatRuntimeConfig } from "@/lib/sdk/config-types"

let directEntryCode = ""

export function readSupportChatRuntimeConfig(): SupportChatRuntimeConfig {
  if (typeof window === "undefined") {
    return {
      channelId: "",
      baseUrl: "",
      apiBaseUrl: "",
    }
  }

  const query = new URLSearchParams(window.location.search)
  if (window.parent === window) {
    const fragment = new URLSearchParams(window.location.hash.slice(1))
    const entryCode = fragment.get("entryCode")
    if (entryCode) {
      directEntryCode = entryCode
      fragment.delete("entryCode")
      const remaining = fragment.toString()
      window.history.replaceState(
        { ...window.history.state, replyDirectChat: false },
        "",
        window.location.pathname + window.location.search + (remaining ? `#${remaining}` : "")
      )
    }
  }
  const fallback: SupportChatRuntimeConfig = {
    channelId:
      query.get("channelId") ??
      process.env.NEXT_PUBLIC_OPEN_IM_CHANNEL_ID?.trim() ??
      "",
    baseUrl:
      query.get("baseUrl") ??
      process.env.NEXT_PUBLIC_API_BASE_URL?.trim() ??
      window.location.origin,
    apiBaseUrl:
      query.get("apiBaseUrl") ??
      process.env.NEXT_PUBLIC_API_BASE_URL?.trim() ??
      undefined,
    externalId: query.get("externalId") ?? undefined,
    externalName: query.get("externalName") ?? undefined,
    entryCode: directEntryCode || undefined,
    directChat: Boolean(directEntryCode || window.history.state?.replyDirectChat),
    title: query.get("title") ?? undefined,
    subtitle: query.get("subtitle") ?? undefined,
    position: (query.get("position") as "left" | "right" | null) ?? undefined,
    themeColor: query.get("themeColor") ?? undefined,
    width: query.get("width") ?? undefined,
  }

  if (window.__CS_AI_AGENT_WIDGET_CONFIG__) {
    const config = window.__CS_AI_AGENT_WIDGET_CONFIG__
    return { ...config, entryCode: fallback.entryCode, directChat: fallback.directChat }
  }
  const widgetConfig = window.ReplyAgentConfig ?? window.AgentDeskConfig
  if (widgetConfig) {
    const { getUserToken: _getUserToken, ...hostConfig } = widgetConfig
    return {
      ...fallback,
      ...hostConfig,
    }
  }
  return fallback
}

export function completeDirectChatEntry() {
  directEntryCode = ""
  window.history.replaceState({ ...window.history.state, replyDirectChat: true }, "")
}

export function setSupportChatRuntimeConfig(config: SupportChatRuntimeConfig) {
  if (typeof window === "undefined") {
    return
  }
  window.__CS_AI_AGENT_WIDGET_CONFIG__ = config
}
