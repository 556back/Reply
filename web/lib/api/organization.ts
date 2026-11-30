import { request } from "@/lib/api/client"
import type { PageResult } from "@/lib/api/admin"
import type { Status } from "@/lib/generated/enums"
import { TENANT_HEADER } from "@/lib/tenant"

export type OrganizationItem = {
  id: number
  code: string
  name: string
  logo: string
  plan: string
  status: Status
  role?: string
  isActive: boolean
  createdAt: string
  businessReady: boolean
  unreadCount: number
  deletionPending: boolean
}

export type UserOrganizationListResponse = {
  currentOrganizationId: number
  organizations: OrganizationItem[]
  canManageTenants: boolean
}

export type TenantContext = {
  organization: OrganizationItem
  permissions: string[]
}

export type TenantMember = {
  userId: number
  username: string
  nickname: string
  role: string
}

export type TenantMemberPayload = Pick<TenantMember, "username" | "role">
export type TenantCreatePayload = Pick<OrganizationItem, "name" | "code">
export type TenantUpdatePayload = Pick<OrganizationItem, "id" | "name" | "status">

function tenantHeaders(id: number) {
  return { [TENANT_HEADER]: String(id) }
}

export async function listMyOrganizations() {
  return request<UserOrganizationListResponse>("/api/dashboard/organization/my_list", {
    method: "GET",
  })
}

export async function switchOrganization(organizationId: number) {
  return request<OrganizationItem>("/api/dashboard/organization/switch", {
    method: "POST",
    body: JSON.stringify({ organizationId }),
  })
}

export function fetchTenantContext(organizationId: number) {
  return request<TenantContext>("/api/dashboard/organization/context", { headers: tenantHeaders(organizationId) })
}

function tenantQuery(query: Record<string, string | number | undefined>) {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== "") params.set(key, String(value))
  }
  return params.toString()
}

export function listTenants(query: Record<string, string | number | undefined>) {
  return request<PageResult<OrganizationItem>>(`/api/dashboard/organization/list?${tenantQuery(query)}`)
}

export function createTenant(payload: TenantCreatePayload) {
  return request<OrganizationItem>("/api/dashboard/organization/create", { method: "POST", body: JSON.stringify(payload) })
}

export function updateTenant(payload: TenantUpdatePayload) {
  return request<void>("/api/dashboard/organization/update", { method: "POST", body: JSON.stringify(payload) })
}

export function deleteTenant(id: number) {
  return request<void>("/api/dashboard/organization/delete", { method: "POST", body: JSON.stringify({ id }) })
}

export function listTenantMembers(id: number, query: Record<string, string | number | undefined>) {
  return request<PageResult<TenantMember>>(`/api/dashboard/organization/member/list?${tenantQuery(query)}`, { headers: tenantHeaders(id) })
}

export function listTenantMemberOptions() {
  return request<TenantMember[]>("/api/dashboard/organization/member/options")
}

export function saveTenantMember(id: number, payload: TenantMemberPayload) {
  return request<void>("/api/dashboard/organization/member/save", { method: "POST", headers: tenantHeaders(id), body: JSON.stringify(payload) })
}

export function removeTenantMember(id: number, userId: number) {
  return request<void>("/api/dashboard/organization/member/remove", { method: "POST", headers: tenantHeaders(id), body: JSON.stringify({ userId }) })
}
