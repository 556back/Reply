"use client"

import { FileTextIcon, LoaderCircleIcon, UploadIcon, XIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import { useConfirm } from "@/components/confirm-provider"
import { OptionCombobox } from "@/components/option-combobox"
import { ProjectDialog } from "@/components/project-dialog"
import { Button } from "@/components/ui/button"
import { Field, FieldLabel } from "@/components/ui/field"
import { useI18n } from "@/i18n/provider"
import { fetchKnowledgeDirectories, uploadKnowledgeDocument } from "@/lib/api/admin"
import { KnowledgeDocumentIndexStatus } from "@/lib/generated/enums"
import { cn } from "@/lib/utils"
import { flattenDirectoryOptions } from "./knowledge-bulk-move-dialog"

const MAX_FILES = 20
const MAX_FILE_BYTES = 5 * 1024 * 1024
const EXTENSIONS = [".pdf", ".docx", ".pptx", ".xlsx", ".txt", ".md", ".markdown", ".csv", ".tsv", ".htm", ".html"]

type UploadEntry = {
  id: number
  file: File
  state: "ready" | "uploading" | "saved" | "failed"
  message?: string
}

type Props = {
  knowledgeBaseId: number
  initialDirectoryId: number
  onClose: () => void
  onImported: () => void
}

export function DocumentUploadDialog({ knowledgeBaseId, initialDirectoryId, onClose, onImported }: Props) {
  const t = useI18n()
  const confirm = useConfirm()
  const input = useRef<HTMLInputElement>(null)
  const nextId = useRef(0)
  const submitLock = useRef(false)
  const [entries, setEntries] = useState<UploadEntry[]>([])
  const [directoryId, setDirectoryId] = useState(String(initialDirectoryId))
  const [directories, setDirectories] = useState<ReturnType<typeof flattenDirectoryOptions> | null>(null)
  const [directoryLoadFailed, setDirectoryLoadFailed] = useState(false)
  const [loadAttempt, setLoadAttempt] = useState(0)
  const [selectionError, setSelectionError] = useState("")
  const [dragging, setDragging] = useState(false)
  const [uploading, setUploading] = useState(false)

  useEffect(() => {
    let active = true
    fetchKnowledgeDirectories(knowledgeBaseId).then((result) => {
      if (active) setDirectories(flattenDirectoryOptions(result))
    }).catch(() => {
      if (active) setDirectoryLoadFailed(true)
    })
    return () => { active = false }
  }, [knowledgeBaseId, loadAttempt])

  const folderOptions = [{ value: "0", label: t("knowledge.rootContent") }, ...(directories ?? [])]
  const validDirectory = directories !== null && folderOptions.some((option) => option.value === directoryId)
  const pending = entries.filter((entry) => entry.state === "ready" || entry.state === "failed")

  function addFiles(files: FileList | null) {
    if (!files || submitLock.current) return
    const queue = [...entries]
    let rejected = 0
    let overflow = false
    for (const file of Array.from(files)) {
      const extension = file.name.slice(file.name.lastIndexOf(".")).toLowerCase()
      if (!EXTENSIONS.includes(extension) || file.size === 0 || file.size > MAX_FILE_BYTES) {
        rejected++
        continue
      }
      if (queue.length >= MAX_FILES) {
        overflow = true
        break
      }
      queue.push({ id: nextId.current++, file, state: "ready" })
    }
    setEntries(queue)
    setSelectionError(overflow ? t("knowledge.upload.tooMany", { count: MAX_FILES })
      : rejected ? t("knowledge.upload.rejected", { count: rejected }) : "")
  }

  function updateEntry(id: number, state: UploadEntry["state"], message?: string) {
    setEntries((current) => current.map((entry) => entry.id === id ? { ...entry, state, message } : entry))
  }

  async function handleImport() {
    if (submitLock.current || !pending.length || !validDirectory) return
    submitLock.current = true
    setUploading(true)
    let saved = false
    try {
      for (const entry of pending) {
        updateEntry(entry.id, "uploading")
        try {
          const { document, existing } = await uploadKnowledgeDocument(knowledgeBaseId, Number(directoryId), entry.file)
          const message = existing
            ? t("knowledge.upload.existing", { folder: document.directoryPath || t("knowledge.rootContent") })
            : document.indexStatus === KnowledgeDocumentIndexStatus.Indexed
              ? t("knowledge.upload.indexed")
              : t("knowledge.upload.savedWithoutIndex")
          updateEntry(entry.id, "saved", message)
          saved = true
        } catch (error) {
          updateEntry(entry.id, "failed", error instanceof Error ? error.message : t("knowledge.upload.failed"))
        }
      }
    } finally {
      submitLock.current = false
      setUploading(false)
      if (saved) onImported()
    }
  }

  async function requestClose() {
    if (submitLock.current) return
    if (pending.length && !(await confirm({
      title: t("knowledge.upload.discardTitle"),
      description: t("knowledge.upload.discardDescription"),
      confirmText: t("knowledge.upload.discard"),
    }))) return
    onClose()
  }

  return (
    <ProjectDialog
      open
      onOpenChange={(open) => { if (!open) void requestClose() }}
      title={t("knowledge.upload.title")}
      showCloseButton={!uploading}
      closeOnEsc={!uploading}
      footer={<>
        <Button variant="outline" disabled={uploading} onClick={() => void requestClose()}>
          {t("common.close")}
        </Button>
        {(uploading || pending.length > 0 || entries.length === 0) && <Button
          disabled={uploading || !pending.length || !validDirectory} onClick={() => void handleImport()}
        >
          {uploading ? <LoaderCircleIcon className="animate-spin" /> : <UploadIcon />}
          {uploading ? t("knowledge.upload.importing") : pending.some((entry) => entry.state === "failed")
            ? t("knowledge.upload.retry", { count: pending.length })
            : pending.length ? t("knowledge.upload.submit", { count: pending.length }) : t("knowledge.upload.title")}
        </Button>}
      </>}
    >
      <div className="space-y-4">
        <Field role="group" aria-labelledby="knowledge-upload-folder-label">
          <FieldLabel id="knowledge-upload-folder-label">{t("knowledge.targetDirectory")}</FieldLabel>
          {directories ? (
            <OptionCombobox
              value={directoryId}
              options={folderOptions}
              onChange={(value) => setDirectoryId(value ?? "0")}
              placeholder={t("knowledge.targetDirectory")}
              disabled={uploading}
            />
          ) : directoryLoadFailed ? (
            <div className="flex flex-wrap items-center gap-2 text-sm">
              <span role="alert">{t("knowledge.upload.folderFailed")}</span>
              <Button variant="outline" size="sm" onClick={() => {
                setDirectoryLoadFailed(false)
                setLoadAttempt((attempt) => attempt + 1)
              }}>{t("knowledge.upload.reloadFolders")}</Button>
            </div>
          ) : <p role="status" className="text-sm text-muted-foreground">{t("knowledge.loading")}</p>}
          {directories && !validDirectory && <p role="alert" className="text-sm text-destructive">{t("knowledge.upload.folderMissing")}</p>}
        </Field>
        <div
          className={cn("flex flex-col items-center gap-2 rounded-md border border-dashed px-4 py-5 text-center", dragging && "border-primary bg-muted")}
          onDragOver={(event) => { event.preventDefault(); if (!uploading) setDragging(true) }}
          onDragLeave={(event) => { if (!(event.relatedTarget instanceof Node) || !event.currentTarget.contains(event.relatedTarget)) setDragging(false) }}
          onDrop={(event) => { event.preventDefault(); setDragging(false); addFiles(event.dataTransfer.files) }}
        >
          <input ref={input} hidden type="file" multiple accept={EXTENSIONS.join(",")} onChange={(event) => {
            addFiles(event.currentTarget.files)
            event.currentTarget.value = ""
          }} />
          <Button variant="outline" size="sm" disabled={uploading} onClick={() => input.current?.click()}>
            <UploadIcon />
            {t("knowledge.upload.choose")}
          </Button>
          <p className="text-sm text-muted-foreground">{t("knowledge.upload.drop")}</p>
          <p className="text-xs text-muted-foreground">{t("knowledge.upload.formats")}</p>
        </div>
        {selectionError && <p role="alert" className="text-sm text-destructive">{selectionError}</p>}
        {entries.length > 0 && <ul aria-live="polite" className="divide-y rounded-md border">
          {entries.map((entry) => (
            <li key={entry.id} className="flex items-center gap-3 px-3 py-2">
              <FileTextIcon className="size-4 shrink-0 text-muted-foreground" />
              <div className="min-w-0 flex-1">
                <p className="break-all text-sm font-medium">{entry.file.name}</p>
                <p className={cn("text-xs text-muted-foreground", entry.state === "failed" && "text-destructive")}>
                  {entry.message ?? t(entry.state === "uploading" ? "knowledge.upload.importing" : "knowledge.upload.ready")}
                </p>
              </div>
              {!uploading && <Button variant="ghost" size="icon-sm"
                aria-label={t("knowledge.upload.remove", { name: entry.file.name })}
                onClick={() => setEntries((current) => current.filter((item) => item.id !== entry.id))}
              ><XIcon /></Button>}
            </li>
          ))}
        </ul>}
      </div>
    </ProjectDialog>
  )
}
