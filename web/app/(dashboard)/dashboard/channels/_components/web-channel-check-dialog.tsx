"use client"

import { CheckCircle2Icon, LoaderCircleIcon } from "lucide-react"
import { useRef, useState, type FormEvent } from "react"

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Button } from "@/components/ui/button"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { useI18n } from "@/i18n/provider"
import { testWebChannel, type AdminChannel } from "@/lib/api/admin"

type CheckResult = { status: "passed" } | { status: "failed"; message: string }

export function WebChannelCheckDialog({
  channel,
  onClose,
}: {
  channel: AdminChannel
  onClose: () => void
}) {
  const t = useI18n()
  const [token, setToken] = useState("")
  const [agentProfileId, setAgentProfileId] = useState("")
  const [running, setRunning] = useState(false)
  const [result, setResult] = useState<CheckResult | null>(null)
  const activeCheck = useRef<AbortController | null>(null)

  function close() {
    activeCheck.current?.abort()
    onClose()
  }

  async function runCheck(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (activeCheck.current) return
    const userToken = token.trim()
    if (channel.requireUserToken && !userToken) {
      setResult({ status: "failed", message: t("channel.webCheckTokenRequired") })
      return
    }

    const controller = new AbortController()
    activeCheck.current = controller
    setRunning(true)
    setResult(null)
    try {
      await testWebChannel(channel.id, userToken, AbortSignal.any([
        controller.signal,
        AbortSignal.timeout(10000),
      ]), agentProfileId ? Number(agentProfileId) : undefined)
      if (!controller.signal.aborted) {
        setToken("")
        setResult({ status: "passed" })
      }
    } catch (error) {
      if (!controller.signal.aborted) {
        setResult({
          status: "failed",
          message: error instanceof Error ? error.message : t("channel.webCheckFailed"),
        })
      }
    } finally {
      activeCheck.current = null
      if (!controller.signal.aborted) setRunning(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => { if (!open) close() }}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto rounded-md sm:max-w-md" showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{t("channel.webCheckAction")}</DialogTitle>
          <DialogDescription className="wrap-anywhere">
            {t("channel.webCheckDescription", { name: channel.name })}
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={runCheck}>
          {channel.requireUserToken ? (
            <Field>
              <FieldLabel htmlFor="web-check-token">{t("channel.webCheckToken")}</FieldLabel>
              <Input
                id="web-check-token"
                aria-describedby="web-check-token-help"
                type="password"
                autoComplete="off"
                maxLength={8192}
                disabled={running}
                value={token}
                onChange={(event) => {
                  setToken(event.target.value)
                  setResult(null)
                }}
              />
              <FieldDescription id="web-check-token-help">{t("channel.webCheckTokenHelp")}</FieldDescription>
            </Field>
          ) : null}
          <Field>
            <FieldLabel htmlFor="web-check-agent">{t("channel.webCheckStaff")}</FieldLabel>
            <Input id="web-check-agent" type="number" min={1} step={1} value={agentProfileId}
              aria-describedby="web-check-agent-help" disabled={running}
              onChange={(event) => { setAgentProfileId(event.target.value); setResult(null) }} />
            <FieldDescription id="web-check-agent-help">{t("channel.webCheckStaffHelp")}</FieldDescription>
          </Field>
          {result?.status === "passed" ? (
            <p className="flex gap-2 rounded-md bg-muted p-3 text-sm" role="status">
              <CheckCircle2Icon className="size-4 shrink-0" aria-hidden />
              {t(channel.requireUserToken ? "channel.webCheckSignedPassed" : "channel.webCheckPassed")}
            </p>
          ) : null}
          {result?.status === "failed" ? (
            <p className="wrap-anywhere text-sm text-destructive" role="alert">{result.message}</p>
          ) : null}
          <DialogFooter className="rounded-b-md">
            <Button type="button" variant="outline" onClick={close}>
              {t("channel.webCheckClose")}
            </Button>
            <Button type="submit" disabled={running}>
              {running ? <LoaderCircleIcon className="animate-spin motion-reduce:animate-none" aria-hidden /> : null}
              {t(running ? "channel.webCheckRunning" : "channel.webCheckRun")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
