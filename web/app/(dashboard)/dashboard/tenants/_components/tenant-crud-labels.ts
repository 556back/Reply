type Translate = (key: string, values?: Record<string, string | number>) => string

export function tenantCrudLabels(t: Translate, labels: { create: string; edit: string; remove?: string; empty: string }) {
  return {
    refresh: t("tenant.refresh"),
    create: labels.create,
    query: t("tenant.refresh"),
    loading: t("common.loadingData"),
    empty: labels.empty,
    actions: t("tenant.actions"),
    edit: labels.edit,
    delete: labels.remove ?? "",
    processing: t("tenant.saving"),
    moreActions: () => t("tenant.actions"),
    loadFailed: t("tenant.loadFailed"),
    saveFailed: t("api.requestFailed"),
    deleteFailed: t("api.requestFailed"),
    created: () => t("tenant.saved"),
    updated: () => t("tenant.saved"),
    deleted: () => t("organization.memberRemoved"),
  }
}

export function tenantFormLabels(t: Translate, create: string, edit: string) {
  return {
    createTitle: create,
    editTitle: edit,
    create,
    save: t("common.save"),
    saving: t("tenant.saving"),
    cancel: t("common.cancel"),
    loadingDetail: t("common.loadingData"),
    required: t("tenant.required"),
    invalidNumber: t("tenant.required"),
    minValue: () => t("tenant.required"),
    maxValue: () => t("tenant.required"),
  }
}
