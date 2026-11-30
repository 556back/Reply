import { readSession } from "@/lib/auth"

export const TENANT_HEADER = "X-Reply-Organization"

function tenantStorageKey(userId = readSession()?.user.id) {
  return userId ? `reply-tenant:${userId}` : null
}

export function readTenantSelection() {
  if (typeof window === "undefined") return null

  const explicit = new URLSearchParams(window.location.search).get("tenant")
  if (explicit !== null) return explicit

  const key = tenantStorageKey()
  return key ? window.sessionStorage.getItem(key) : null
}

export function rememberTenantInTab(id: number, userId?: number) {
  const key = tenantStorageKey(userId)
  if (key) window.sessionStorage.setItem(key, String(id))
}

export function forgetTenantInTab() {
  const key = tenantStorageKey()
  if (key) window.sessionStorage.removeItem(key)
}

export function tenantHref(path: string, id: number) {
  const url = new URL(path, "https://reply.invalid")
  url.searchParams.set("tenant", String(id))
  return `${url.pathname}${url.search}${url.hash}`
}

export function canOpenTenantScopedRoute(path: string, permissions: readonly string[] = []) {
  switch (path.replace(/\/+$/, "")) {
    case "/dashboard":
      return permissions.includes("agentTeam.view")
    case "/dashboard/conversations":
    case "/dashboard/conversation-monitor":
      return permissions.includes("conversation.view")
    case "/dashboard/tickets":
      return permissions.includes("ticket.view")
    case "/dashboard/customers":
      return permissions.includes("customer.view")
    case "/dashboard/companies":
      return permissions.includes("company.view")
    case "/dashboard/tags":
      return permissions.includes("tag.view")
    case "/dashboard/notifications":
      return permissions.includes("notification.view")
    case "/dashboard/channels":
      return permissions.includes("channel.view")
    case "/dashboard/ai-agents":
    case "/dashboard/ai-workflows":
    case "/dashboard/agent-runs":
    case "/dashboard/ai-workflow-runs":
      return permissions.includes("aiAgent.view")
    case "/dashboard/ai-configs":
      return permissions.includes("aiConfig.view")
    case "/dashboard/knowledge":
    case "/dashboard/knowledge/detail":
      return permissions.includes("knowledgeBase.view")
    case "/dashboard/agents":
      return permissions.includes("agent.view")
    case "/dashboard/agent-team-schedules":
      return permissions.includes("agentTeamSchedule.view")
    default:
      return false
  }
}
