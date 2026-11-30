"use client"

import { useI18n } from "@/i18n/provider"

type KnowledgeSource = { title: string; section?: string }

function readKnowledgeSources(payload?: string): KnowledgeSource[] {
  if (!payload) return []

  try {
    const sources = JSON.parse(payload)?.knowledgeSources
    if (!Array.isArray(sources)) return []
    return sources.flatMap((source: unknown): KnowledgeSource[] => {
      if (!source || typeof source !== "object" || !("title" in source) ||
        typeof source.title !== "string" || !source.title.trim()) {
        return []
      }
      return [{
        title: source.title.trim(),
        section: "section" in source && typeof source.section === "string"
          ? source.section.trim()
          : undefined,
      }]
    })
  } catch {
    return []
  }
}

export function SupportChatKnowledgeSources({ payload }: { payload?: string }) {
  const t = useI18n()
  const sources = readKnowledgeSources(payload)
  if (sources.length === 0) return null

  return (
    <div className="mt-2 border-t border-border pt-2 text-xs leading-5">
      <p className="font-medium text-card-foreground">{t("supportChat.knowledgeSources")}</p>
      <ul role="list" className="list-disc space-y-0.5 ps-4 text-muted-foreground">
        {sources.map(({ title, section }) => (
          <li key={JSON.stringify([title, section])} className="wrap-anywhere">
            {section && section !== title
              ? t("supportChat.knowledgeSourceSection", { title, section })
              : title}
          </li>
        ))}
      </ul>
    </div>
  )
}
