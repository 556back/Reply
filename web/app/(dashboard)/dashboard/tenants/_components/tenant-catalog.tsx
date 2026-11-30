"use client"

import { BanIcon, CheckIcon, Trash2Icon, UsersIcon } from "lucide-react"
import { useMemo, useState } from "react"
import { toast } from "sonner"

import { createDashboardStatusColumn, DashboardCrudFormDialog, DashboardCrudPage, type DashboardCrudDialogProps, type DashboardCrudFormField } from "@/components/dashboard/crud"
import { useTenants } from "@/components/tenant-provider"
import { Badge } from "@/components/ui/badge"
import { ProjectDialog } from "@/components/project-dialog"
import { useI18n } from "@/i18n/provider"
import { createTenant, deleteTenant, listTenants, updateTenant, type OrganizationItem, type TenantCreatePayload } from "@/lib/api/organization"
import { Status } from "@/lib/generated/enums"
import { forgetTenantInTab, readTenantSelection } from "@/lib/tenant"

import { tenantCrudLabels, tenantFormLabels } from "./tenant-crud-labels"
import { TenantMembers } from "./tenant-members"

export function TenantCatalog() {
  const { refresh } = useTenants()
  const t = useI18n()
  const [memberTenant, setMemberTenant] = useState<OrganizationItem | null>(null)
  return (
    <section aria-labelledby="tenant-catalog-title" className="space-y-3">
      <h2 id="tenant-catalog-title" className="text-lg font-semibold">{t("tenant.catalog")}</h2>
      <DashboardCrudPage<OrganizationItem, TenantCreatePayload>
        layout="fragment"
        filters={[]}
        columns={[
          { key: "name", label: t("tenant.name"), render: (item) => <span className="font-medium">{item.name}</span> },
          { key: "code", label: t("tenant.code"), render: (item) => item.code },
          { key: "business", label: t("tenant.business"), render: (item) => <Badge variant="outline">{t(item.businessReady ? "tenant.businessOpen" : "tenant.businessSetup")}</Badge> },
          createDashboardStatusColumn<OrganizationItem, Status | "deletionPending">({
            label: t("common.status"),
            getStatus: (item) => item.deletionPending ? "deletionPending" : item.status,
            getLabel: (status) => t(status === "deletionPending" ? "tenant.deletionPending" : status === Status.Ok ? "status.ok" : "status.disabled"),
            getBadgeVariant: (status) => status === Status.Ok ? "default" : "secondary",
          }),
        ]}
        getItemId={(item) => item.id}
        fetchList={listTenants}
        createItem={async (payload) => { await createTenant(payload); refresh() }}
        updateItem={async (item, payload) => { await updateTenant({ id: item.id, name: payload.name, status: item.status }); refresh() }}
        canEdit={(item) => !item.deletionPending}
        renderEditDialog={(props) => <TenantCatalogDialog {...props} />}
        rowActions={[
          {
            key: "view-members",
            label: t("tenant.openMembers"),
            icon: <UsersIcon />,
            visible: (item) => item.status === Status.Ok,
            run: ({ item }) => setMemberTenant(item),
          },
          {
            key: "change-status",
            label: (item) => t(item.status === Status.Ok ? "tenant.disable" : "tenant.enable"),
            icon: (item) => item.status === Status.Ok ? <BanIcon /> : <CheckIcon />,
            visible: (item) => !item.businessReady && !item.deletionPending,
            confirm: (item) => ({
              title: t(item.status === Status.Ok ? "tenant.disable" : "tenant.enable"),
              description: t(item.status === Status.Ok ? "tenant.disableDescription" : "tenant.enableDescription", { name: item.name }),
              confirmText: t(item.status === Status.Ok ? "tenant.disable" : "tenant.enable"),
              variant: item.status === Status.Ok ? "destructive" : "default",
            }),
            run: async ({ item, reload }) => {
              await updateTenant({ id: item.id, name: item.name, status: item.status === Status.Ok ? Status.Disabled : Status.Ok })
              toast.success(t("tenant.saved"))
              refresh()
              await reload()
            },
          },
          {
            key: "delete-tenant",
            label: (item) => t(item.deletionPending ? "tenant.retryDelete" : "tenant.delete"),
            icon: <Trash2Icon />,
            variant: "destructive",
            visible: (item) => !item.businessReady,
            confirm: (item) => ({
              title: t("tenant.delete"),
              description: t("tenant.deleteDescription", { name: item.name, code: item.code }),
              confirmText: t("tenant.delete"),
              variant: "destructive",
            }),
            run: async ({ item, reload }) => {
              try {
                await deleteTenant(item.id)
              } catch (error) {
                toast.error(error instanceof Error ? error.message : t("api.requestFailed"))
                refresh()
                await reload()
                return
              }
              toast.success(t("tenant.deleted"))
              if (Number(readTenantSelection()) === item.id) {
                forgetTenantInTab()
                window.location.replace("/dashboard/tenants")
                return
              }
              refresh()
              await reload()
            },
          },
        ]}
        labels={tenantCrudLabels(t, { create: t("tenant.create"), edit: t("tenant.edit"), empty: t("tenant.catalogEmpty") })}
      />
      {memberTenant ? (
        <ProjectDialog open onOpenChange={(open) => { if (!open) setMemberTenant(null) }} title={t("tenant.members", { name: memberTenant.name })} size="lg">
          <TenantMembers key={memberTenant.id} organization={memberTenant} inDialog />
        </ProjectDialog>
      ) : null}
    </section>
  )
}

function TenantCatalogDialog(props: DashboardCrudDialogProps<OrganizationItem, TenantCreatePayload>) {
  const t = useI18n()
  const editing = props.item !== null
  const fields = useMemo<DashboardCrudFormField<OrganizationItem>[]>(() => [
    { name: "name", label: t("tenant.name"), required: true, trim: true },
    ...(!editing ? [{
      name: "code", label: t("tenant.code"), required: true, trim: true,
      description: t("tenant.codeHint"), pattern: /^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$/i,
      patternMessage: t("tenant.codeHint"),
    }] : []),
  ], [editing, t])

  return <DashboardCrudFormDialog {...props} fields={fields} labels={tenantFormLabels(t, t("tenant.create"), t("tenant.edit"))} />
}
