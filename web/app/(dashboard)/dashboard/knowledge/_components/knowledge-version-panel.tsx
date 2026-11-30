"use client"

import { useCallback, useState } from "react"
import { LoaderCircleIcon, RocketIcon, RotateCcwIcon } from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/components/auth-provider"
import { DashboardListPage } from "@/components/dashboard/list"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Textarea } from "@/components/ui/textarea"
import { useI18n } from "@/i18n/provider"
import { fetchKnowledgeVersions, publishKnowledgeVersion, rollbackKnowledgeVersion, type KnowledgeBase, type KnowledgeVersion } from "@/lib/api/admin"
import { KnowledgeVersionStatus } from "@/lib/generated/enums"
import { formatDateTime } from "@/lib/utils"

type VersionAction = { kind: "publish" } | { kind: "rollback"; version: KnowledgeVersion }

export function KnowledgeVersionPanel({
  base,
  onVersionChange,
  onRefresh,
}: {
  base: KnowledgeBase
  onVersionChange: (patch: Partial<KnowledgeBase>) => void
  onRefresh: () => Promise<void>
}) {
  const t = useI18n()
  const { session } = useAuth()
  const canPublish = session?.permissions.includes("knowledgeBase.update") ?? false
  const [action, setAction] = useState<VersionAction | null>(null)
  const [note, setNote] = useState("")
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState("")
  const publishing = action?.kind === "publish"
  const buildPending = base.pendingVersionId > 0
  const fetchList = useCallback(({ page, limit }: Record<string, unknown>) => (
    fetchKnowledgeVersions(base.id, Number(page), Number(limit))
  ), [base.id])

  function openAction(next: VersionAction) {
    setNote("")
    setError("")
    setAction(next)
  }

  async function confirmAction() {
    if (!action || submitting) return
    setSubmitting(true)
    setError("")
    try {
      if (action.kind === "publish") {
        const version = await publishKnowledgeVersion(base.id, base.publishedVersionId, note)
        onVersionChange({ pendingVersionId: version.id })
        toast.success(t("knowledgeVersion.queued"))
      } else {
        await rollbackKnowledgeVersion(base.id, base.publishedVersionId, action.version.id)
        onVersionChange({ publishedVersionId: action.version.id })
        toast.success(t("knowledgeVersion.rollbackSuccess"))
      }
      setAction(null)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("knowledgeVersion.actionFailed"))
    } finally {
      setSubmitting(false)
      void onRefresh()
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col gap-4 overflow-auto px-4 py-4 md:px-6">
      <div className="space-y-1">
        <h2 className="text-base font-semibold">{t("knowledgeVersion.title")}</h2>
        <p className="max-w-3xl text-sm text-muted-foreground">
          {t(base.versioned ? "knowledgeVersion.description" : "knowledgeVersion.legacyDescription")}
        </p>
        {buildPending && (
          <p role="status" className="flex items-center gap-2 pt-1 text-sm">
            <LoaderCircleIcon className="size-4 motion-safe:animate-spin" aria-hidden="true" />
            {t("knowledgeVersion.building")}
          </p>
        )}
      </div>
      <DashboardListPage<KnowledgeVersion>
        layout="fragment"
        pageSize={15}
        reloadKey={`${base.publishedVersionId}:${base.pendingVersionId}`}
        fetchList={fetchList}
        getItemId={(item) => item.id}
        tableShellClassName="min-w-0"
        labels={{
          refresh: t("knowledgeVersion.refresh"), loading: t("common.loading"),
          empty: t("knowledgeVersion.empty"), loadFailed: t("knowledgeVersion.loadFailed"),
        }}
        renderToolbarActions={canPublish ? () => (
          <Button disabled={buildPending} onClick={() => openAction({ kind: "publish" })}>
            <RocketIcon aria-hidden="true" />
            {t("knowledgeVersion.publish")}
          </Button>
        ) : undefined}
        columns={[
          {
            key: "version", label: t("knowledgeVersion.version"),
            render: (item) => <span className="font-medium tabular-nums">v{item.version}</span>,
          },
          {
            key: "status", label: t("knowledgeVersion.status"),
            render: (item) => {
              const active = item.id === base.publishedVersionId
              const failed = item.status === KnowledgeVersionStatus.Failed
              return (
                <div className="space-y-1">
                  <Badge variant={active ? "default" : failed ? "destructive" : "secondary"}>
                    {t(active ? "knowledgeVersion.live" : `knowledgeVersion.${item.status}`)}
                  </Badge>
                  {failed && <p className="min-w-36 max-w-52 whitespace-normal text-xs text-muted-foreground">{t("knowledgeVersion.failedHint")}</p>}
                </div>
              )
            },
          },
          {
            key: "content", label: t("knowledgeVersion.content"),
            render: (item) => t("knowledgeVersion.contentCounts", { documents: item.documentCount, faqs: item.faqCount }),
          },
          {
            key: "note", label: t("knowledgeVersion.note"),
            render: (item) => <span className="block max-w-80 min-w-28 whitespace-pre-wrap break-words">{item.note || "—"}</span>,
          },
          {
            key: "created", label: t("knowledgeVersion.created"),
            render: (item) => <div>{formatDateTime(item.createdAt)}<div className="text-xs text-muted-foreground">{item.createdBy}</div></div>,
          },
          {
            key: "activated", label: t("knowledgeVersion.activated"),
            render: (item) => item.activatedAt
              ? <div>{formatDateTime(item.activatedAt)}<div className="text-xs text-muted-foreground">{item.activatedBy}</div></div>
              : "—",
          },
          ...(canPublish ? [{
            key: "actions", label: t("knowledgeVersion.actions"),
            render: (item: KnowledgeVersion) => item.status === KnowledgeVersionStatus.Ready && item.id !== base.publishedVersionId
              ? <Button variant="outline" size="sm" disabled={buildPending} onClick={() => openAction({ kind: "rollback", version: item })}>
                <RotateCcwIcon aria-hidden="true" />{t("knowledgeVersion.rollback")}
              </Button>
              : null,
          }] : []),
        ]}
      />

      <Dialog open={action !== null} onOpenChange={(open) => { if (!open && !submitting) setAction(null) }}>
        <DialogContent className="rounded-md sm:max-w-md" showCloseButton={false}>
          <DialogHeader>
            <DialogTitle>{t(publishing ? "knowledgeVersion.publish" : "knowledgeVersion.rollback")}</DialogTitle>
            <DialogDescription>
              {action?.kind === "rollback"
                ? t("knowledgeVersion.confirmRollback", { name: base.name, version: action.version.version })
                : t("knowledgeVersion.confirmPublish", { name: base.name })}
            </DialogDescription>
          </DialogHeader>
          {publishing && (
            <div className="space-y-2">
              <label htmlFor="knowledge-release-note" className="block text-sm font-medium">{t("knowledgeVersion.noteOptional")}</label>
              <Textarea id="knowledge-release-note" value={note} rows={3} maxLength={500}
                disabled={submitting} onChange={(event) => setNote(event.target.value)} />
            </div>
          )}
          {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
          <DialogFooter className="rounded-b-md">
            <Button variant="outline" disabled={submitting} onClick={() => setAction(null)}>{t("common.cancel")}</Button>
            <Button disabled={submitting || buildPending} onClick={() => void confirmAction()}>
              {submitting && <LoaderCircleIcon className="motion-safe:animate-spin" aria-hidden="true" />}
              {t(publishing ? "knowledgeVersion.publish" : "knowledgeVersion.rollback")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
