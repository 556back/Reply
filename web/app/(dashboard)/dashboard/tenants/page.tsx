"use client"

import { DashboardPage } from "@/components/dashboard-page"
import { TenantBusinessState } from "@/components/tenant-business-state"
import { useTenants } from "@/components/tenant-provider"
import { useI18n } from "@/i18n/provider"

import { TenantCatalog } from "./_components/tenant-catalog"
import { TenantMembers } from "./_components/tenant-members"

export default function TenantsPage() {
  const { canManageTenants, current } = useTenants()
  const t = useI18n()
  const organization = current?.organization
  const canManageMembers = organization?.role === "super_admin" || organization?.role === "admin"

  if (!canManageTenants && !canManageMembers) {
    return organization?.businessReady ? (
      <DashboardPage><p role="status" className="text-sm text-muted-foreground">{t("tenant.managementUnavailable")}</p></DashboardPage>
    ) : <TenantBusinessState />
  }

  return (
    <DashboardPage className="gap-6">
      <h1 className="sr-only">{t("tenant.title")}</h1>
      {canManageTenants ? <TenantCatalog /> : null}
      {organization && canManageMembers ? <TenantMembers key={organization.id} organization={organization} /> : null}
    </DashboardPage>
  )
}
