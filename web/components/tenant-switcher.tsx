"use client"

import { Building2Icon, CheckIcon, ChevronDownIcon, Loader2Icon } from "lucide-react"
import { usePathname } from "next/navigation"
import { useState } from "react"
import { toast } from "sonner"

import { useTenants } from "@/components/tenant-provider"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { useI18n } from "@/i18n/provider"
import { switchOrganization, type OrganizationItem } from "@/lib/api/organization"
import { dashboardEntryPath, isPlatformDashboardRoute } from "@/lib/navigation"
import { rememberTenantInTab, tenantHref } from "@/lib/tenant"

export function TenantSwitcher() {
  const t = useI18n()
  const pathname = usePathname()
  const { current, organizations, canManageTenants } = useTenants()
  const [switching, setSwitching] = useState(false)
  const organization = current?.organization
  if (!organization && organizations.length === 0) return null

  async function selectTenant(item: OrganizationItem) {
    if (switching || item.id === organization?.id) return
    setSwitching(true)
    try {
      const selected = await switchOrganization(item.id)
      rememberTenantInTab(selected.id)
      const destination = canManageTenants && isPlatformDashboardRoute(pathname)
        ? pathname
        : dashboardEntryPath(selected.role, canManageTenants)
      window.location.assign(tenantHref(destination, selected.id))
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("tenant.switchFailed"))
      setSwitching(false)
    }
  }

  const name = organization?.name ?? t("tenant.select")
  const role = organization?.role ? t(`tenant.roles.${organization.role}`) : ""
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="sm" className="max-w-28 gap-2 sm:max-w-48 xl:max-w-56" disabled={switching} aria-busy={switching} aria-label={t("tenant.switcherLabel", { name, role })} />}
      >
        {switching ? <Loader2Icon className="size-4 shrink-0 animate-spin" /> : <Building2Icon className="size-4 shrink-0" />}
        <span className="truncate">{name}</span>
        {role ? <span className="hidden shrink-0 text-xs text-muted-foreground xl:inline">{role}</span> : null}
        <ChevronDownIcon className="size-4 shrink-0" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-72 max-w-[calc(100vw-2rem)]">
        <DropdownMenuGroup>
          {organizations.map((item) => {
            const selected = item.id === organization?.id
            return (
              <DropdownMenuItem
                key={item.id}
                onClick={() => void selectTenant(item)}
                aria-current={selected ? "true" : undefined}
              >
                <Building2Icon className="shrink-0" />
                <span className="grid min-w-0 flex-1 gap-0.5">
                  <span className="truncate">{item.name}</span>
                  {item.role ? <span className="text-xs text-muted-foreground">{t(`tenant.roles.${item.role}`)}</span> : null}
                </span>
                {item.unreadCount > 0 ? <Badge variant="secondary" aria-label={t("tenant.unread", { count: item.unreadCount })}>{item.unreadCount > 99 ? "99+" : item.unreadCount}</Badge> : null}
                {selected ? <CheckIcon aria-label={t("tenant.current")} /> : null}
              </DropdownMenuItem>
            )
          })}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
