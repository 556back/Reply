"use client"

import { useRef, useState } from "react"
import { LoaderCircleIcon } from "lucide-react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import { useI18n } from "@/i18n/provider"
import { testAIConfig } from "@/lib/api/admin"

export function TestAIModelButton({ id, name }: { id: number; name: string }) {
  const t = useI18n()
  const [testing, setTesting] = useState(false)
  const locked = useRef(false)

  async function testModel() {
    if (locked.current) return
    locked.current = true
    setTesting(true)
    try {
      const result = await testAIConfig(id)
      toast.success(t("aiConfig.testPassed", { name, latency: result.latencyMs }), {
        description: result.dimension
          ? t("aiConfig.testEmbeddingDimension", { dimension: result.dimension })
          : undefined,
      })
    } catch (error) {
      toast.error(t("aiConfig.testFailed", { name }), {
        description: error instanceof Error ? error.message : undefined,
      })
    } finally {
      locked.current = false
      setTesting(false)
    }
  }

  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      disabled={testing}
      aria-busy={testing}
      aria-label={t(testing ? "aiConfig.testingModel" : "aiConfig.testModelLabel", { name })}
      onClick={() => void testModel()}
    >
      {testing && <LoaderCircleIcon aria-hidden="true" className="motion-safe:animate-spin" />}
      {t(testing ? "aiConfig.testing" : "aiConfig.testModel")}
    </Button>
  )
}
