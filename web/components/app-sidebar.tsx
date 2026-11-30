"use client"

import type { ComponentProps } from "react"
import { useMemo } from "react"
import { Building2Icon } from "lucide-react"
import Link from "next/link"
import { usePathname } from "next/navigation"

import { useI18n } from "@/i18n/provider"
import {
  DASHBOARD_ROLE_SUPER_ADMIN,
  filterDashboardNavForSession,
  filterDashboardSecondaryNavForSession,
} from "@/lib/navigation"
import { useAuth } from "@/components/auth-provider"
import { NavMain } from "@/components/nav-main"
import { NavSecondary } from "@/components/nav-secondary"
import { NavUser } from "@/components/nav-user"
import { WorkspaceSwitcher } from "@/components/workspace-switcher"
import { useTenants } from "@/components/tenant-provider"
import { canOpenTenantScopedRoute, tenantHref } from "@/lib/tenant"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar"

export function AppSidebar({ ...props }: ComponentProps<typeof Sidebar>) {
  const t = useI18n()
  const { session } = useAuth()
  const { current, canManageTenants } = useTenants()
  const organization = current?.organization
  const tenantRole = organization?.role
  const tenantPermissions = current?.permissions
  const pathname = usePathname()
  const navSections = useMemo(
    () => filterDashboardNavForSession(tenantPermissions, canManageTenants ? [DASHBOARD_ROLE_SUPER_ADMIN] : tenantRole ? [tenantRole] : []),
    [tenantPermissions, canManageTenants, tenantRole]
  )
  const secondaryNavItems = useMemo(
    () => filterDashboardSecondaryNavForSession(session?.permissions, session?.roles),
    [session?.permissions, session?.roles]
  )
  const user = {
    name: session?.user.nickname || session?.user.username || t("common.notSignedIn"),
    email: session?.user.username || t("common.guest"),
    avatar: session?.user.avatar || "",
  }

  return (
    <Sidebar collapsible="icon" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <WorkspaceSwitcher
              currentWorkspace="dashboard"
              variant="sidebar"
            />
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        {(canManageTenants || organization?.role === "admin") ? (
          <SidebarMenu className="px-2 pt-2">
            <SidebarMenuItem>
              <SidebarMenuButton
                render={<Link href={organization ? tenantHref("/dashboard/tenants", organization.id) : "/dashboard/tenants"} />}
                isActive={pathname === "/dashboard/tenants"}
                tooltip={t("tenant.title")}
              >
                <Building2Icon />
                <span>{t("tenant.title")}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        ) : null}
        {navSections.map((section) => {
          const platformSection = section.titleKey === "nav.system"
          if (platformSection ? !canManageTenants : !organization) return null
          const items = platformSection ? section.items : section.items.filter((item) => organization?.businessReady || canOpenTenantScopedRoute(item.url, current?.permissions))
          if (items.length === 0) return null
          return <NavMain
            key={section.titleKey}
            icon={section.icon}
            sectionKey={section.titleKey}
            title={t(section.titleKey)}
            items={items.map((item) => ({
              ...item,
              url: organization ? tenantHref(item.url, organization.id) : item.url,
              title: t(item.titleKey),
            }))}
          />
        })}
        {organization?.businessReady && secondaryNavItems.length > 0 ? (
          <NavSecondary items={secondaryNavItems} className="mt-auto" />
        ) : null}
      </SidebarContent>
      <SidebarFooter>
        <NavUser user={user} />
      </SidebarFooter>
    </Sidebar>
  )
}
