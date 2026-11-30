"use client"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { useI18n } from "@/i18n/provider"
import { exportKnowledgeFAQs, fetchKnowledgeBase, type KnowledgeBase } from "@/lib/api/admin"
import { KnowledgeBaseType } from "@/lib/generated/enums"
import {
  ArrowLeftIcon,
  BugIcon,
  DownloadIcon,
  FileTextIcon,
  FolderIcon,
  LayoutGridIcon,
  LayoutListIcon,
  PlusIcon,
  RefreshCwIcon,
  UploadIcon,
} from "lucide-react"
import { useRouter, useSearchParams } from "next/navigation"
import { useCallback, useEffect, useState } from "react"
import { toast } from "sonner"
import { DebugPanel } from "../_components/debug-panel"
import { DocumentList, type DocumentListActionState } from "../_components/document-list"
import { FAQList, type FAQListActionState } from "../_components/faq-list"
import { KnowledgeDirectoryPanel } from "../_components/knowledge-directory-panel"
import { RetrieveLogList } from "../_components/retrieve-log-list"
import { KnowledgeVersionPanel } from "../_components/knowledge-version-panel"

export default function KnowledgeBaseDetailPage() {
  const t = useI18n()
  const router = useRouter()
  const searchParams = useSearchParams()
  const knowledgeBaseId = Number(searchParams.get("id"))
  const [knowledgeBase, setKnowledgeBase] = useState<KnowledgeBase | null>(null)
  const [loading, setLoading] = useState(true)
  const [activeTab, setActiveTab] = useState("documents")
  const [selectedDirectoryId, setSelectedDirectoryId] = useState<number | null>(null)
  const [showDirectories, setShowDirectories] = useState(false)
  const [debugPanelOpen, setDebugPanelOpen] = useState(false)
  const [documentActionState, setDocumentActionState] = useState<DocumentListActionState | null>(null)
  const [faqActionState, setFAQActionState] = useState<FAQListActionState | null>(null)
  const [exportingFAQ, setExportingFAQ] = useState(false)

  const loadKnowledgeBase = useCallback(async () => {
    if (!Number.isInteger(knowledgeBaseId) || knowledgeBaseId <= 0) {
      setKnowledgeBase(null)
      setLoading(false)
      return
    }
    setLoading(true)
    try {
      const item = await fetchKnowledgeBase(knowledgeBaseId)
      setKnowledgeBase(item)
      setSelectedDirectoryId(null)
      setActiveTab(item.knowledgeType === KnowledgeBaseType.FAQ && item.documentCount === 0 ? "faq" : "documents")
    } catch (error) {
      setKnowledgeBase(null)
      toast.error(error instanceof Error ? error.message : t("knowledge.loadBaseFailed"))
    } finally {
      setLoading(false)
    }
  }, [knowledgeBaseId, t])

  useEffect(() => {
    void loadKnowledgeBase()
  }, [loadKnowledgeBase])

  const refreshVersionState = useCallback(async () => {
    if (!(knowledgeBaseId > 0)) return
    try {
      const item = await fetchKnowledgeBase(knowledgeBaseId)
      setKnowledgeBase((current) => current?.id === item.id ? item : current)
    } catch {
      // Keep the last version state available during a transient refresh failure.
    }
  }, [knowledgeBaseId])

  useEffect(() => {
    if (activeTab !== "versions" && !knowledgeBase?.pendingVersionId) return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout>
    async function poll() {
      await refreshVersionState()
      if (!cancelled) timer = setTimeout(poll, knowledgeBase?.pendingVersionId ? 2500 : 12000)
    }
    void poll()
    return () => {
      cancelled = true
      clearTimeout(timer)
    }
  }, [activeTab, knowledgeBase?.pendingVersionId, refreshVersionState])

  async function handleExportFAQ() {
    if (!knowledgeBase || exportingFAQ) {
      return
    }
    setExportingFAQ(true)
    try {
      await exportKnowledgeFAQs(knowledgeBase.id)
      toast.success(t("knowledge.exportFAQSuccess"))
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("knowledge.exportFAQFailed"))
    } finally {
      setExportingFAQ(false)
    }
  }

  if (!loading && !knowledgeBase) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-4 p-6 text-center">
        <FileTextIcon className="size-10 text-muted-foreground" />
        <p className="text-sm text-muted-foreground">{t("knowledge.baseNotFound")}</p>
        <Button variant="outline" onClick={() => router.push("/dashboard/knowledge")}>
          <ArrowLeftIcon className="size-4" />
          {t("knowledge.backToList")}
        </Button>
      </div>
    )
  }

  const isContentTab = activeTab === "documents" || activeTab === "faq"

  return (
    <div className="flex h-full min-h-0 flex-col overflow-hidden">
      <Tabs value={activeTab} onValueChange={setActiveTab} className="min-h-0 flex-1 gap-0">
        <div className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-2 border-b bg-background px-4 py-2">
          <Button
            variant="ghost"
            size="icon"
            className="size-8"
            onClick={() => router.push("/dashboard/knowledge")}
            aria-label={t("knowledge.backToList")}
          >
            <ArrowLeftIcon className="size-4" />
          </Button>
          <div className="flex min-w-0 flex-1 basis-[70%] items-center gap-2 lg:basis-auto">
            <h1 className="truncate text-sm font-semibold">{knowledgeBase?.name ?? t("knowledge.title")}</h1>
            {isContentTab && knowledgeBase?.versioned && <Badge variant="outline">{t("knowledgeVersion.draft")}</Badge>}
            {knowledgeBase?.description ? (
              <>
                <span className="h-3 w-px shrink-0 bg-border" aria-hidden="true" />
                <p className="min-w-0 truncate text-xs text-muted-foreground">{knowledgeBase.description}</p>
              </>
            ) : null}
          </div>
          <TabsList className="max-w-full overflow-x-auto">
            <TabsTrigger value="documents">{t("knowledge.document")}</TabsTrigger>
            <TabsTrigger value="faq">{t("knowledge.faq")}</TabsTrigger>
            <TabsTrigger value="retrieveLogs">{t("knowledge.retrieveLogs")}</TabsTrigger>
            <TabsTrigger value="versions" disabled={!knowledgeBase}>{t("knowledgeVersion.tab")}</TabsTrigger>
          </TabsList>
          {isContentTab && knowledgeBase && (
            <Button variant={showDirectories ? "secondary" : "ghost"} size="icon" className="size-7 md:hidden"
              aria-label={t("knowledge.directory")} aria-expanded={showDirectories}
              onClick={() => setShowDirectories((visible) => !visible)}>
              <FolderIcon className="size-4" />
            </Button>
          )}
          {activeTab === "documents" && documentActionState ? (
            <div className="flex shrink-0 items-center gap-1">
              <Button variant="ghost" size="icon" className="size-7" onClick={documentActionState.onRefresh} disabled={documentActionState.loading} aria-label={t("knowledge.refreshDocuments")}>
                <RefreshCwIcon className={documentActionState.loading ? "size-4 animate-spin" : "size-4"} />
              </Button>
              <Button variant={documentActionState.viewMode === "list" ? "secondary" : "ghost"} size="icon" className="size-7" onClick={() => documentActionState.onChangeViewMode("list")} aria-label={t("knowledge.listLayout")}><LayoutListIcon className="size-4" /></Button>
              <Button variant={documentActionState.viewMode === "grid" ? "secondary" : "ghost"} size="icon" className="size-7" onClick={() => documentActionState.onChangeViewMode("grid")} aria-label={t("knowledge.gridLayout")}><LayoutGridIcon className="size-4" /></Button>
              <Button variant="ghost" size="icon" className="size-7" onClick={() => setDebugPanelOpen(true)} aria-label={t("knowledge.openDebugPanel")}><BugIcon className="size-4" /></Button>
              <Button variant="outline" size="icon" className="size-7" onClick={documentActionState.onCreate} aria-label={t("knowledge.newDocument")} title={t("knowledge.newDocument")}>
                <PlusIcon className="size-3.5" />
              </Button>
              <Button size="sm" className="h-7 gap-1.5 px-2.5 text-xs" onClick={documentActionState.onUpload}>
                <UploadIcon className="size-3.5" />
                {t("knowledge.upload.title")}
              </Button>
            </div>
          ) : null}
          {activeTab === "faq" && faqActionState ? (
            <div className="flex shrink-0 items-center gap-1">
              <Button variant="ghost" size="icon" className="size-7" onClick={faqActionState.onRefresh} disabled={faqActionState.loading} aria-label={t("knowledge.refreshFAQ")}><RefreshCwIcon className={faqActionState.loading ? "size-4 animate-spin" : "size-4"} /></Button>
              <Button variant="ghost" size="icon" className="size-7" onClick={faqActionState.onImport} disabled={faqActionState.importing} aria-label={t("knowledge.importFAQ")}><UploadIcon className="size-4" /></Button>
              <Button variant="ghost" size="icon" className="size-7" onClick={() => void handleExportFAQ()} disabled={exportingFAQ} aria-label={t("knowledge.exportFAQ")}><DownloadIcon className={exportingFAQ ? "size-4 animate-pulse" : "size-4"} /></Button>
              <Button variant="ghost" size="icon" className="size-7" onClick={() => setDebugPanelOpen(true)} aria-label={t("knowledge.openDebugPanel")}><BugIcon className="size-4" /></Button>
              <Button size="sm" className="h-7 gap-1.5 px-2.5 text-xs" onClick={faqActionState.onCreate}>
                <PlusIcon className="size-3.5" />
                {t("knowledge.newFAQ")}
              </Button>
            </div>
          ) : null}
        </div>
        <div className="relative flex min-h-0 flex-1">
          {isContentTab && knowledgeBase && (
            <div className={showDirectories
              ? "absolute inset-y-0 left-0 z-20 bg-background md:static"
              : "hidden md:block"}>
              <KnowledgeDirectoryPanel
                key={knowledgeBase.id}
                knowledgeBaseId={knowledgeBase.id}
                selectedDirectoryId={selectedDirectoryId}
                onSelectDirectory={(directoryId) => { setSelectedDirectoryId(directoryId); setShowDirectories(false) }}
                onChanged={activeTab === "faq" ? faqActionState?.onRefresh : documentActionState?.onRefresh}
              />
            </div>
          )}
          <TabsContent value="documents" className="min-h-0 min-w-0 flex-1">
            <DocumentList knowledgeBaseId={knowledgeBase?.id ?? null} selectedDirectoryId={selectedDirectoryId} onActionStateChange={setDocumentActionState} />
          </TabsContent>
          <TabsContent value="faq" className="min-h-0 min-w-0 flex-1">
            <FAQList knowledgeBaseId={knowledgeBase?.id ?? null} selectedDirectoryId={selectedDirectoryId} onActionStateChange={setFAQActionState} />
          </TabsContent>
          <TabsContent value="retrieveLogs" className="min-h-0 min-w-0 flex-1">
            <RetrieveLogList knowledgeBaseId={knowledgeBase?.id ?? null} />
          </TabsContent>
          <TabsContent value="versions" className="min-h-0 min-w-0 flex-1">
            {knowledgeBase && (
              <KnowledgeVersionPanel
                key={knowledgeBase.id}
                base={knowledgeBase}
                onRefresh={refreshVersionState}
                onVersionChange={(patch) => setKnowledgeBase((current) => current ? { ...current, ...patch } : current)}
              />
            )}
          </TabsContent>
        </div>
      </Tabs>
      <Sheet open={debugPanelOpen} onOpenChange={setDebugPanelOpen}>
        <SheetContent side="right" className="min-w-170">
          <SheetHeader>
            <SheetTitle className="flex flex-wrap items-center gap-2">
              {t("knowledge.ragDebug")}
              {knowledgeBase?.versioned && <Badge variant="outline">{t("knowledgeVersion.draft")}</Badge>}
            </SheetTitle>
          </SheetHeader>
          <DebugPanel knowledgeBaseId={knowledgeBase?.id ?? null} />
        </SheetContent>
      </Sheet>
    </div>
  )
}
