"use client"

import {
  createContext,
  startTransition,
  useContext,
  useCallback,
  useEffect,
  type ReactNode,
} from "react"
import { usePathname, useRouter } from "next/navigation"

import { SessionProvider, useSession } from "@/components/session-provider"
import { TenantProvider, useTenants } from "@/components/tenant-provider"
import { type AuthSession } from "@/lib/auth"
import { isPlatformDashboardRoute } from "@/lib/navigation"

type AuthContextValue = {
  session: AuthSession | null
  ready: boolean
  refreshProfile: () => Promise<void>
  signOut: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  return (
    <SessionProvider>
      <TenantProvider>
        <DashboardAuthProvider>{children}</DashboardAuthProvider>
      </TenantProvider>
    </SessionProvider>
  )
}

function DashboardAuthProvider({ children }: { children: ReactNode }) {
  const pathname = usePathname()
  const router = useRouter()
  const { session, ready, refreshSession, signOut: endSession } = useSession()
  const tenants = useTenants()
  const isDashboardLoginRoute = pathname?.startsWith("/dashboard/login") ?? false
  const requiresAuth =
    ((pathname?.startsWith("/dashboard") ?? false) ||
      (pathname?.startsWith("/workbench") ?? false)) &&
    !isDashboardLoginRoute

  const refreshProfile = useCallback(() => refreshSession(), [refreshSession])

  async function signOut() {
    try {
      await endSession()
    } finally {
      startTransition(() => {
        router.replace("/dashboard/login")
      })
    }
  }

  useEffect(() => {
    if (ready && !session && requiresAuth) {
      startTransition(() => {
        router.replace("/dashboard/login")
      })
    }
  }, [ready, requiresAuth, router, session])

  const organizationRole = tenants.current?.organization.role
  const platformPage = tenants.canManageTenants && isPlatformDashboardRoute(pathname)
  const scopedSession = session && !isDashboardLoginRoute && !platformPage ? {
    ...session,
    permissions: tenants.current?.permissions ?? [],
    roles: tenants.canManageTenants ? session.roles : organizationRole ? [organizationRole] : [],
  } : session

  return (
    <AuthContext.Provider value={{ session: scopedSession, ready: ready && (isDashboardLoginRoute || platformPage || tenants.ready), refreshProfile, signOut }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) {
    throw new Error("useAuth must be used within AuthProvider")
  }
  return ctx
}
