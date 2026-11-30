"use client"

import { useCallback, useMemo } from "react"

import { DashboardCrudFormDialog, DashboardCrudPage, type DashboardCrudDialogProps, type DashboardCrudFormField, type DashboardCrudQueryValue } from "@/components/dashboard/crud"
import { useTenants } from "@/components/tenant-provider"
import { useI18n } from "@/i18n/provider"
import { listTenantMembers, removeTenantMember, saveTenantMember, type OrganizationItem, type TenantMember, type TenantMemberPayload } from "@/lib/api/organization"

import { tenantCrudLabels, tenantFormLabels } from "./tenant-crud-labels"

const memberRoles = ["admin", "cs_team_leader", "cs_user"]

export function TenantMembers({ organization, inDialog = false }: { organization: OrganizationItem; inDialog?: boolean }) {
  const { refresh } = useTenants()
  const t = useI18n()
  const fetchList = useCallback((query: Record<string, DashboardCrudQueryValue>) => listTenantMembers(organization.id, query), [organization.id])

  async function save(payload: TenantMemberPayload) {
    await saveTenantMember(organization.id, payload)
    refresh()
  }

  return (
    <section aria-label={t("tenant.members", { name: organization.name })} className="min-w-0 space-y-3">
      {inDialog ? null : <h2 className="text-lg font-semibold">{t("tenant.members", { name: organization.name })}</h2>}
      <DashboardCrudPage<TenantMember, TenantMemberPayload>
        layout="fragment"
        filters={[]}
        columns={[
          { key: "username", label: t("tenant.username"), render: (item) => <span className="font-medium">{item.nickname || item.username}</span> },
          { key: "role", label: t("tenant.role"), render: (item) => t(`tenant.roles.${item.role}`) },
        ]}
        getItemId={(item) => item.userId}
        fetchList={fetchList}
        createItem={save}
        updateItem={(item, payload) => save({ username: item.username, role: payload.role })}
        renderEditDialog={(props) => <TenantMemberDialog {...props} />}
        deleteItem={async (item) => { await removeTenantMember(organization.id, item.userId); refresh() }}
        deleteConfirm={(item) => ({
          title: t("tenant.removeMember"),
          description: t("tenant.removeDescription", { name: item.nickname || item.username }),
          confirmText: t("tenant.removeMember"),
          variant: "destructive",
        })}
        labels={tenantCrudLabels(t, { create: t("tenant.addMember"), edit: t("tenant.editMember"), remove: t("tenant.removeMember"), empty: t("tenant.memberEmpty") })}
      />
    </section>
  )
}

function TenantMemberDialog(props: DashboardCrudDialogProps<TenantMember, TenantMemberPayload>) {
  const t = useI18n()
  const editing = props.item !== null
  const fields = useMemo<DashboardCrudFormField<TenantMember>[]>(() => [
    ...(!editing ? [{ name: "username", label: t("tenant.username"), description: t("tenant.usernameHint"), required: true, trim: true }] : []),
    { name: "role", label: t("tenant.role"), type: "select", required: true, defaultValue: "cs_user", options: memberRoles.map((role) => ({ value: role, label: t(`tenant.roles.${role}`) })) },
  ], [editing, t])

  return <DashboardCrudFormDialog {...props} fields={fields} labels={tenantFormLabels(t, t("tenant.addMember"), t("tenant.editMember"))} />
}
