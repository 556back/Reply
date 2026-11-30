"use client"

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react"

import { useSession } from "@/components/session-provider"
import { fetchTenantContext, listMyOrganizations, type OrganizationItem, type TenantContext } from "@/lib/api/organization"
import { DASHBOARD_ROLE_SUPER_ADMIN } from "@/lib/navigation"
import { readTenantSelection, rememberTenantInTab } from "@/lib/tenant"

type TenantSnapshot = {
  userId: number
  organizations: OrganizationItem[]
  current: TenantContext | null
  loadFailed: boolean
  selectionUnavailable: boolean
}

const emptySnapshot = {
  organizations: [],
  current: null,
  loadFailed: false,
  selectionUnavailable: false,
}

type TenantContextValue = Omit<TenantSnapshot, "userId"> & {
  canManageTenants: boolean
  ready: boolean
  refresh: () => void
}

const CurrentTenantContext = createContext<TenantContextValue | null>(null)

export function TenantProvider({ children }: { children: ReactNode }) {
  const { session, ready: sessionReady } = useSession()
  const userId = session?.user.id ?? 0
  const canManageTenants = session?.user.userType === "employee" && session.roles.includes(DASHBOARD_ROLE_SUPER_ADMIN)
  const [snapshot, setSnapshot] = useState<TenantSnapshot | null>(null)
  const [revision, setRevision] = useState(0)
  const refresh = useCallback(() => setRevision((current) => current + 1), [])

  useEffect(() => {
    if (!sessionReady || !userId) return
    window.addEventListener("focus", refresh)
    return () => window.removeEventListener("focus", refresh)
  }, [refresh, sessionReady, userId])

  useEffect(() => {
    if (!sessionReady || !userId) return
    let cancelled = false

    async function load() {
      const selection = readTenantSelection()
      const result = await listMyOrganizations().catch(() => null)
      if (cancelled) return

      const id = selection === null ? result?.currentOrganizationId ?? 0 : Number(selection)
      const selectionUnavailable = selection !== null && (
        !Number.isSafeInteger(id) || id <= 0 || Boolean(result && !result.organizations.some((organization) => organization.id === id))
      )
      const next: TenantSnapshot = {
        ...emptySnapshot,
        userId,
        organizations: result?.organizations ?? [],
        loadFailed: !result,
        selectionUnavailable,
      }
      if (id > 0 && !selectionUnavailable) {
        try {
          next.current = await fetchTenantContext(id)
          if (cancelled) return
          rememberTenantInTab(id)
        } catch {
          next.loadFailed = true
        }
      }
      if (!cancelled) setSnapshot(next)
    }

    void load()
    return () => { cancelled = true }
  }, [sessionReady, userId, revision])

  const current = snapshot?.userId === userId ? snapshot : null
  return (
    <CurrentTenantContext.Provider value={{ ...(current ?? emptySnapshot), canManageTenants, ready: sessionReady && (!userId || current !== null), refresh }}>
      {children}
    </CurrentTenantContext.Provider>
  )
}

export function useTenants() {
  const context = useContext(CurrentTenantContext)
  if (!context) throw new Error("useTenants must be used within TenantProvider")
  return context
}
