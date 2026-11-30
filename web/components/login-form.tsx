"use client"

import Image from "next/image"
import Link from "next/link"
import { useRouter, useSearchParams } from "next/navigation"
import { useEffect, useState, type FormEvent } from "react"
import {
  ArrowRightIcon,
  CheckIcon,
  EyeIcon,
  EyeOffIcon,
  KeyRoundIcon,
  Loader2Icon,
  TriangleAlertIcon,
} from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/components/auth-provider"
import { LoginMascots, type LoginMascotMood } from "@/components/login-mascots"
import { Button } from "@/components/ui/button"
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldSeparator } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { useI18n } from "@/i18n/provider"
import { loginWithPassword } from "@/lib/api/auth"
import { fetchPublicConfig, type PublicConfig } from "@/lib/api/config"
import { tenantHref } from "@/lib/tenant"

import styles from "./login-mascots.module.css"

export function LoginForm() {
  const t = useI18n()
  const router = useRouter()
  const searchParams = useSearchParams()
  const { session, ready } = useAuth()
  const [loginState, setLoginState] = useState<"idle" | "pending" | "success">("idle")
  const [loginError, setLoginError] = useState<string | null>(null)
  const [usernameFocused, setUsernameFocused] = useState(false)
  const [hasPassword, setHasPassword] = useState(false)
  const [passwordVisible, setPasswordVisible] = useState(false)
  const [publicConfig, setPublicConfig] = useState<PublicConfig | null>(null)
  const [publicConfigError, setPublicConfigError] = useState<string | null>(null)
  const [configAttempt, setConfigAttempt] = useState(0)
  const nextPath = searchParams.get("next")
  const wxworkError = searchParams.get("wxworkError")
  const oidcError = searchParams.get("oidcError")
  const redirectPath = nextPath?.startsWith("/") && !nextPath.startsWith("//") ? nextPath : "/dashboard"
  const oidcLogin = `/api/auth/oidc_login?next=${encodeURIComponent(redirectPath)}`
  const passwordEnabled = publicConfig?.passwordLoginEnabled !== false
  const hasProvider = publicConfig?.wxworkEnabled || publicConfig?.oidcEnabled
  const submitting = loginState !== "idle"
  const brand = t("app.brand")

  // A provider error leaves the form available instead of restarting the redirect.
  const shouldRedirectToOIDC = Boolean(
    ready && !session && publicConfig?.oidcEnabled && !passwordEnabled &&
      !publicConfig.wxworkEnabled && !oidcError,
  )

  useEffect(() => {
    if (shouldRedirectToOIDC) window.location.href = oidcLogin
  }, [shouldRedirectToOIDC, oidcLogin])

  useEffect(() => {
    if (session && publicConfig?.passwordLoginEnabled === false) router.replace(redirectPath)
  }, [publicConfig?.passwordLoginEnabled, redirectPath, router, session])

  useEffect(() => {
    if (wxworkError) toast.error(wxworkError)
  }, [wxworkError])

  useEffect(() => {
    if (oidcError) toast.error(oidcError)
  }, [oidcError])

  useEffect(() => {
    let cancelled = false
    void fetchPublicConfig()
      .then((options) => {
        if (!cancelled) setPublicConfig(options)
      })
      .catch((error) => {
        if (!cancelled) setPublicConfigError(error instanceof Error ? error.message : "")
      })
    return () => { cancelled = true }
  }, [configAttempt])

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!ready || !passwordEnabled || submitting) return

    const formData = new FormData(event.currentTarget)
    const username = formData.get("username")?.toString().trim() ?? ""
    const password = formData.get("password")?.toString() ?? ""
    const tenantName = formData.get("tenantName")?.toString().trim() || undefined

    setLoginError(null)
    setLoginState("pending")
    try {
      const { organizationId } = await loginWithPassword({ username, password, tenantName })
      setPasswordVisible(false)
      setLoginState("success")
      toast.success(t("auth.loginSuccess"))
      window.location.replace(organizationId ? tenantHref(redirectPath, organizationId) : redirectPath)
    } catch (error) {
      setLoginError(error instanceof Error && error.message ? error.message : t("auth.loginFailed"))
      setLoginState("idle")
    }
  }

  function retryPublicConfig() {
    setPublicConfigError(null)
    setConfigAttempt((attempt) => attempt + 1)
  }

  function openWxWorkLogin() {
    const isWxWork = navigator.userAgent.toLowerCase().includes("wxwork")
    const path = isWxWork ? "/api/auth/wxwork_login" : "/api/auth/wxwork_qr_login"
    window.location.href = `${path}?next=${encodeURIComponent(redirectPath)}`
  }

  let mood: LoginMascotMood = "idle"
  if (hasPassword) mood = passwordVisible ? "revealed" : "password"
  if (usernameFocused && mood !== "revealed") mood = "username"
  const expression = loginState === "success" ? "success" : loginError ? "error" : "idle"

  return (
    <div className={styles.page}>
      <div className={styles.panel}>
        <div className={styles.wordmark}>{brand}</div>
        <div className={styles.stage}>
          <LoginMascots mood={mood} expression={expression} />
        </div>
        <div className={styles.links}>
          <Link className="hover:underline" href="/legal/privacy" target="_blank" rel="noreferrer">{t("auth.privacyPolicy")}</Link>
          <Link className="hover:underline" href="/legal/terms" target="_blank" rel="noreferrer">{t("auth.termsOfService")}</Link>
        </div>
      </div>

      <div className={styles.right}>
        <div className={styles.formLayout}>
          <header className="mb-10 text-center">
            <h1 className="text-3xl leading-tight font-bold tracking-tight">
              {t("auth.welcome")}
            </h1>
            <p className="mt-2 text-sm leading-relaxed text-[#6b7280] [overflow-wrap:anywhere]">
              {publicConfig?.companyName && publicConfig.companyName !== brand
                ? t("auth.loginDescription", { brand: publicConfig.companyName })
                : t("app.productName")}
            </p>
          </header>

          {publicConfigError !== null ? (
            <div className="flex flex-col items-start gap-3 rounded-md border border-border p-4">
              <div className="flex items-center gap-2 text-sm font-medium" role="alert">
                <TriangleAlertIcon className="size-4 text-destructive" aria-hidden="true" />
                {t("auth.optionsLoadFailed")}
              </div>
              <p className="text-sm text-muted-foreground">{publicConfigError || t("api.requestFailed")}</p>
              <Button variant="outline" className="rounded-md" onClick={retryPublicConfig}>
                {t("auth.retryOptions")}
              </Button>
            </div>
          ) : !publicConfig || shouldRedirectToOIDC ? (
            <div className="flex min-h-36 items-center gap-2.5 text-sm text-muted-foreground" role="status">
              <Loader2Icon className="size-4 motion-safe:animate-spin" aria-hidden="true" />
              {t(shouldRedirectToOIDC ? "auth.redirectingToOidc" : "auth.loadingOptions")}
            </div>
          ) : (
            <form onSubmit={handleSubmit} aria-busy={loginState === "pending"}>
              <FieldGroup className="gap-5">
                {passwordEnabled && (
                  <>
                    <Field className="gap-2">
                      <FieldLabel htmlFor="username" className="text-[#374151]">{t("auth.username")}</FieldLabel>
                      <Input
                        className={`${styles.input} px-4`}
                        id="username"
                        name="username"
                        placeholder={t("auth.usernamePlaceholder")}
                        autoComplete="username"
                        autoCapitalize="none"
                        spellCheck={false}
                        required
                        readOnly={submitting}
                        onFocus={() => setUsernameFocused(true)}
                        onBlur={() => setUsernameFocused(false)}
                        onChange={() => setLoginError(null)}
                      />
                    </Field>
                    <Field className="gap-2">
                      <FieldLabel htmlFor="password" className="text-[#374151]">{t("auth.password")}</FieldLabel>
                      <div className="relative">
                        <Input
                          className={`${styles.input} pr-11 pl-4`}
                          id="password"
                          name="password"
                          type={passwordVisible ? "text" : "password"}
                          placeholder={t("auth.passwordPlaceholder")}
                          autoComplete="current-password"
                          required
                          readOnly={submitting}
                          spellCheck={false}
                          onChange={(event) => {
                            setHasPassword(event.currentTarget.value.length > 0)
                            setLoginError(null)
                          }}
                        />
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          className="absolute inset-y-0 right-2 my-auto size-8 rounded-md text-[#6b7280] hover:bg-[#f3f4f6] hover:text-[#111827]"
                          aria-label={t(passwordVisible ? "auth.hidePassword" : "auth.showPassword")}
                          aria-controls="password"
                          disabled={submitting}
                          onClick={() => setPasswordVisible((visible) => !visible)}
                        >
                          {passwordVisible ? <EyeIcon className="size-5" aria-hidden="true" /> : <EyeOffIcon className="size-5" aria-hidden="true" />}
                        </Button>
                      </div>
                    </Field>
                    <Field className="gap-2">
                      <FieldLabel htmlFor="tenantName" className="text-[#374151]">{t("auth.tenantName")}</FieldLabel>
                      <Input
                        className={`${styles.input} px-4`}
                        id="tenantName"
                        name="tenantName"
                        placeholder={t("auth.tenantNamePlaceholder")}
                        autoComplete="off"
                        maxLength={200}
                        readOnly={submitting}
                        onChange={() => setLoginError(null)}
                      />
                    </Field>
                    {loginError && (
                      <p role="alert" className="flex items-start gap-2 rounded-md border border-destructive/25 bg-destructive/5 px-3 py-2.5 text-sm text-destructive">
                        <TriangleAlertIcon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                        {loginError}
                      </p>
                    )}
                    <Button type="submit" className={`${styles.submit} w-full gap-2`} disabled={!ready || submitting}>
                      {loginState === "success" ? (
                        <><CheckIcon aria-hidden="true" />{t("auth.loginSuccess")}</>
                      ) : loginState === "pending" ? (
                        <><Loader2Icon className="motion-safe:animate-spin" aria-hidden="true" />{t("auth.signingIn")}</>
                      ) : (
                        <>{t("auth.signIn")}<ArrowRightIcon data-icon="inline-end" aria-hidden="true" /></>
                      )}
                    </Button>
                  </>
                )}

                {hasProvider && (
                  <>
                    {passwordEnabled && <FieldSeparator>{t("auth.continueWith")}</FieldSeparator>}
                    <div className="grid gap-3">
                      {publicConfig.wxworkEnabled && (
                        <Button type="button" variant="outline" className={styles.provider} disabled={submitting} onClick={openWxWorkLogin}>
                          <Image src="/images/wxwork.svg" alt="" width={16} height={16} />
                          {t("auth.wxworkSignIn")}
                        </Button>
                      )}
                      {publicConfig.oidcEnabled && (
                        <Button type="button" variant="outline" className={styles.provider} disabled={submitting} onClick={() => { window.location.href = oidcLogin }}>
                          <KeyRoundIcon aria-hidden="true" />
                          {t("auth.oidcSignIn")}
                        </Button>
                      )}
                    </div>
                  </>
                )}

                {!passwordEnabled && !hasProvider && (
                  <p role="status" className="rounded-md border border-border p-4 text-sm text-muted-foreground">
                    {t("auth.noLoginOptions")}
                  </p>
                )}
              </FieldGroup>
            </form>
          )}
          <FieldDescription className={`${styles.consent} text-center text-xs leading-relaxed text-[#6b7280]`}>
            {t("auth.termsPrefix")}{" "}
            <Link href="/legal/terms" target="_blank" rel="noreferrer">{t("auth.termsOfService")}</Link>{" "}
            {t("auth.termsJoiner")}{" "}
            <Link href="/legal/privacy" target="_blank" rel="noreferrer">{t("auth.privacyPolicy")}</Link>.
          </FieldDescription>
        </div>
      </div>
    </div>
  )
}
