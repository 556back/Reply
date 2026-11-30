"use client"

import { useTenants } from "@/components/tenant-provider"
import { Button } from "@/components/ui/button"
import { useI18n } from "@/i18n/provider"

export function TenantBusinessState() {
  const { current, loadFailed, selectionUnavailable, refresh } = useTenants()
  const t = useI18n()
  const description = loadFailed ? "loadFailed" : selectionUnavailable ? "unavailable" : current ? "businessPending" : "noMembership"
  return (
    <div className="grid gap-3 p-5 sm:p-6" role={loadFailed ? "alert" : "status"}>
      <p className="text-sm text-muted-foreground">{t(`tenant.${description}`)}</p>
      {loadFailed ? <Button onClick={refresh} variant="outline" className="w-fit">{t("tenant.refresh")}</Button> : null}
    </div>
  )
}
