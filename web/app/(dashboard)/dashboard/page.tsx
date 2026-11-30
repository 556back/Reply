"use client"

import { useEffect } from "react"
import { useRouter } from "next/navigation"
import { useAuth } from "@/components/auth-provider"
import { isDashboardAdmin } from "@/lib/navigation"
import { DashboardHome } from "./_components/dashboard-home"

export default function DashboardHomePage() {
  const router = useRouter()
  const { session, ready } = useAuth()
  const admin = isDashboardAdmin(session?.roles)

  useEffect(() => {
    if (ready && session && !admin) router.replace("/workbench")
  }, [admin, ready, router, session])

  return ready && admin ? <DashboardHome /> : null
}
