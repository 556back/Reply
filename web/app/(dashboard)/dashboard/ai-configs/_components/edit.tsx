"use client"

import { useEffect, useMemo, useRef, useState } from "react"
import { ChevronRightIcon } from "lucide-react"
import { zodResolver } from "@hookform/resolvers/zod"
import { Controller, Resolver, useForm } from "react-hook-form"
import { z } from "zod/v4"

import { ProjectDialog } from "@/components/project-dialog"
import { Button } from "@/components/ui/button"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { type AIConfig, type CreateAIConfigPayload, fetchAIConfig } from "@/lib/api/admin"
import {
  AIModelType,
  AIProvider,
} from "@/lib/generated/enums"
import { useI18n } from "@/i18n/provider"
import { OptionCombobox } from "@/components/option-combobox"
import { getAIProviderOptions, getAIProviderPreset } from "./provider-options"

type AIConfigEditDialogProps = {
  open: boolean
  saving: boolean
  itemId: number | null
  onOpenChange: (open: boolean) => void
  onSubmit: (payload: CreateAIConfigPayload) => Promise<void>
}

type TFunction = (key: string, values?: Record<string, string | number>) => string

function getModelTypeOptions(t: TFunction) {
  return [
    { value: String(AIModelType.LLM), label: t("aiConfig.modelTypeLlm") },
    { value: String(AIModelType.Embedding), label: t("aiConfig.modelTypeEmbedding") },
    { value: String(AIModelType.Rerank), label: t("aiConfig.modelTypeRerank") },
  ]
}

const emptyForm: EditForm = {
  name: "",
  provider: "",
  baseUrl: "",
  apiKey: "",
  modelType: AIModelType.LLM,
  modelName: "",
  dimension: "0",
  maxContextTokens: "0",
  maxOutputTokens: "0",
  timeoutMs: "30000",
  maxRetryCount: "0",
  rpmLimit: "0",
  tpmLimit: "0",
  remark: "",
}

const advancedFields = [
  ["dimension", "aiConfig.dimensionLabel"],
  ["maxContextTokens", "aiConfig.maxContextTokens"],
  ["maxOutputTokens", "aiConfig.maxOutputTokens"],
  ["timeoutMs", "aiConfig.timeoutMs"],
  ["maxRetryCount", "aiConfig.maxRetryCount"],
  ["rpmLimit", "aiConfig.rpmLimit"],
  ["tpmLimit", "aiConfig.tpmLimit"],
] as const

type EditForm = {
  name: string
  provider: string
  baseUrl: string
  apiKey: string
  modelType: string
  modelName: string
  dimension: string
  maxContextTokens: string
  maxOutputTokens: string
  timeoutMs: string
  maxRetryCount: string
  rpmLimit: string
  tpmLimit: string
  remark: string
}

function buildForm(item: AIConfig | null): EditForm {
  if (!item) {
    return emptyForm
  }

  return {
    name: item.name,
    provider: item.provider,
    baseUrl: item.baseUrl,
    apiKey: "",
    modelType: item.modelType,
    modelName: item.modelName,
    dimension: String(item.dimension),
    maxContextTokens: String(item.maxContextTokens),
    maxOutputTokens: String(item.maxOutputTokens),
    timeoutMs: String(item.timeoutMs),
    maxRetryCount: String(item.maxRetryCount),
    rpmLimit: String(item.rpmLimit),
    tpmLimit: String(item.tpmLimit),
    remark: item.remark ?? "",
  }
}

function buildPayload(form: EditForm): CreateAIConfigPayload {
  return {
    name: form.name.trim(),
    provider: form.provider,
    baseUrl: form.baseUrl.trim(),
    apiKey: form.apiKey.trim(),
    modelType: form.modelType,
    modelName: form.modelName.trim(),
    dimension: form.modelType === AIModelType.Embedding ? Number(form.dimension) : 0,
    maxContextTokens: Number(form.maxContextTokens),
    maxOutputTokens: Number(form.maxOutputTokens),
    timeoutMs: Number(form.timeoutMs),
    maxRetryCount: Number(form.maxRetryCount),
    rpmLimit: Number(form.rpmLimit),
    tpmLimit: Number(form.tpmLimit),
    remark: form.remark.trim(),
  }
}

export function EditDialog({
  open,
  saving,
  itemId,
  onOpenChange,
  onSubmit,
}: AIConfigEditDialogProps) {
  if (!open) {
    return null
  }

  return (
    <AIConfigEditDialogBody
      key={itemId ? `edit-${itemId}` : "create"}
      open={open}
      saving={saving}
      itemId={itemId}
      onOpenChange={onOpenChange}
      onSubmit={onSubmit}
    />
  )
}

type AIConfigEditDialogBodyProps = AIConfigEditDialogProps

function AIConfigEditDialogBody({
  open,
  saving,
  itemId,
  onOpenChange,
  onSubmit,
}: AIConfigEditDialogBodyProps) {
  const formId = "ai-config-edit-form"
  const t = useI18n()
  const [loading, setLoading] = useState(Boolean(itemId))
  const [loadError, setLoadError] = useState(false)
  const [legacyProvider, setLegacyProvider] = useState(false)
  const [hasSavedKey, setHasSavedKey] = useState(false)
  const savedProvider = useRef<string>("")
  const advancedRef = useRef<HTMLDetailsElement>(null)
  const providerOptions = useMemo(() => getAIProviderOptions(t, legacyProvider), [t, legacyProvider])
  const aiConfigFormSchema = useMemo(
    () =>
      z.object({
        name: z.string().trim().min(1, t("aiConfig.nameRequired")),
        provider: z.string().trim().min(1, t("aiConfig.providerRequired")),
        baseUrl: z.string().trim().min(1, t("aiConfig.baseUrlRequired")).refine(
          (address) => {
            try {
              const url = new URL(address)
              return ["http:", "https:"].includes(url.protocol) && !!url.hostname &&
                !url.username && !url.password && !url.hash
            } catch {
              return false
            }
          },
          t("aiConfig.baseUrlInvalid"),
        ),
        apiKey: z.string().trim(),
        modelType: z.string().trim().min(1, t("aiConfig.modelTypeRequired")),
        modelName: z.string().trim().min(1, t("aiConfig.modelNameRequired")),
        dimension: z.string().trim().regex(/^\d+$/, t("aiConfig.dimensionInvalid")),
        maxContextTokens: z.string().trim().regex(/^\d+$/, t("aiConfig.maxContextInvalid")),
        maxOutputTokens: z.string().trim().regex(/^\d+$/, t("aiConfig.maxOutputInvalid")),
        timeoutMs: z.string().trim().regex(/^\d+$/, t("aiConfig.timeoutInvalid")),
        maxRetryCount: z.string().trim().regex(/^\d+$/, t("aiConfig.retryInvalid")),
        rpmLimit: z.string().trim().regex(/^\d+$/, t("aiConfig.rpmInvalid")),
        tpmLimit: z.string().trim().regex(/^\d+$/, t("aiConfig.tpmInvalid")),
        remark: z.string().trim(),
      }),
    [t],
  )
  const editFormResolver = useMemo(
    () => zodResolver(aiConfigFormSchema as never) as Resolver<EditForm>,
    [aiConfigFormSchema],
  )
  const form = useForm<EditForm>({
    resolver: editFormResolver,
    defaultValues: emptyForm,
  })
  const {
    control,
    handleSubmit,
    reset,
    register,
    setValue,
    watch,
    formState: { errors },
  } = form

  const modelType = watch("modelType")
  const provider = watch("provider")
  const modelTypeOptions = getModelTypeOptions(t).filter(
    (option) => provider !== AIProvider.DeepSeek || option.value === AIModelType.LLM,
  )

  function applyPreset(nextProvider: string, nextModelType: string) {
    const preset = getAIProviderPreset(nextProvider, nextModelType)
    setValue("baseUrl", preset.baseUrl, { shouldDirty: true })
    setValue("modelName", preset.modelName, { shouldDirty: true })
    setValue("dimension", preset.dimension, { shouldDirty: true })
  }

  function changeProvider(value: string) {
    if (provider === value) return
    const nextModelType = value === AIProvider.DeepSeek ? AIModelType.LLM : modelType
    setValue("provider", value, { shouldDirty: true })
    setValue("modelType", nextModelType, { shouldDirty: true })
    setValue("apiKey", "", { shouldDirty: true })
    applyPreset(value, nextModelType)
  }

  function changeModelType(value: string) {
    if (value === modelType) return
    setValue("modelType", value, { shouldDirty: true })
    if (provider === AIProvider.Qwen) applyPreset(provider, value)
  }

  useEffect(() => {
    async function loadDetail() {
      if (!itemId) {
        reset(emptyForm)
        return
      }
      setLoading(true)
      try {
        const data = await fetchAIConfig(itemId)
        setLegacyProvider(data.provider === AIProvider.OpenAI)
        setHasSavedKey(data.hasApiKey)
        savedProvider.current = data.provider
        reset(buildForm(data))
      } catch {
        setLoadError(true)
      } finally {
        setLoading(false)
      }
    }
    void loadDetail()
  }, [itemId, reset])

  async function onFormSubmit(values: EditForm) {
    await onSubmit(buildPayload(values))
  }

  return (
    <ProjectDialog
      open={open}
      onOpenChange={onOpenChange}
      title={itemId ? t("aiConfig.editTitle") : t("aiConfig.createTitle")}
      size="xl"
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            disabled={saving}
          >
            {t("aiConfig.cancel")}
          </Button>
          <Button type="submit" form={formId} disabled={saving || loading || loadError}>
            {saving ? t("aiConfig.saving") : itemId ? t("aiConfig.save") : t("aiConfig.create")}
          </Button>
        </>
      }
    >
      {loading ? (
        <div className="flex items-center justify-center py-12">
          <div className="text-muted-foreground">{t("aiConfig.loading")}</div>
        </div>
      ) : loadError ? (
        <p role="alert" className="text-sm text-destructive">{t("aiConfig.loadFailed")}</p>
      ) : (
        <form id={formId} onSubmit={handleSubmit(onFormSubmit, (issues) => {
          if (advancedFields.some(([name]) => issues[name]) && advancedRef.current) {
            advancedRef.current.open = true
          }
        })} className="space-y-4">
          <Field data-invalid={!!errors.name}>
            <FieldLabel htmlFor="ai-config-name">{t("aiConfig.name")}</FieldLabel>
            <FieldContent>
              <Input
                id="ai-config-name"
                placeholder={t("aiConfig.namePlaceholder")}
                aria-invalid={!!errors.name}
                {...register("name")}
              />
              <FieldError errors={[errors.name]} />
            </FieldContent>
          </Field>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field data-invalid={!!errors.provider}>
              <FieldLabel>{t("aiConfig.provider")}</FieldLabel>
              <FieldContent>
                <Controller
                  control={control}
                  name="provider"
                  render={({ field }) => (
                    <OptionCombobox
                      value={field.value}
                      options={providerOptions}
                      placeholder={t("aiConfig.selectProvider")}
                      searchPlaceholder={t("aiConfig.searchProvider")}
                      emptyText={t("aiConfig.emptyProvider")}
                      onChange={changeProvider}
                    />
                  )}
                />
                <FieldError errors={[errors.provider]} />
              </FieldContent>
            </Field>

            <Field data-invalid={!!errors.modelType}>
              <FieldLabel>{t("aiConfig.modelType")}</FieldLabel>
              <FieldContent>
                <Controller
                  control={control}
                  name="modelType"
                  render={({ field }) => (
                    <OptionCombobox
                      value={field.value}
                      options={modelTypeOptions}
                      placeholder={t("aiConfig.selectModelType")}
                      searchPlaceholder={t("aiConfig.searchModelType")}
                      emptyText={t("aiConfig.emptyModelType")}
                      onChange={changeModelType}
                    />
                  )}
                />
                <FieldError errors={[errors.modelType]} />
              </FieldContent>
            </Field>
          </div>

          <Field data-invalid={!!errors.baseUrl}>
            <FieldLabel htmlFor="ai-config-base-url">{t("aiConfig.baseUrl")}</FieldLabel>
            <FieldContent>
              <Input
                id="ai-config-base-url"
                placeholder={t("aiConfig.baseUrlPlaceholder")}
                aria-invalid={!!errors.baseUrl}
                {...register("baseUrl")}
              />
              <FieldError errors={[errors.baseUrl]} />
              <FieldDescription>{t("aiConfig.baseUrlHelp")}</FieldDescription>
            </FieldContent>
          </Field>

          <Field data-invalid={!!errors.apiKey}>
            <FieldLabel htmlFor="ai-config-api-key">API Key</FieldLabel>
            <FieldContent>
              <Input
                id="ai-config-api-key"
                type="password"
                autoComplete="new-password"
                placeholder={t(hasSavedKey && savedProvider.current === provider
                  ? "aiConfig.apiKeyKeep"
                  : "aiConfig.apiKeyPlaceholder")}
                aria-invalid={!!errors.apiKey}
                {...register("apiKey")}
              />
              <FieldError errors={[errors.apiKey]} />
            </FieldContent>
          </Field>

          <Field data-invalid={!!errors.modelName}>
            <FieldLabel htmlFor="ai-config-model-name">{t("aiConfig.modelName")}</FieldLabel>
            <FieldContent>
              <Input
                id="ai-config-model-name"
                placeholder={t("aiConfig.modelNamePlaceholder")}
                aria-invalid={!!errors.modelName}
                {...register("modelName")}
              />
              <FieldError errors={[errors.modelName]} />
            </FieldContent>
          </Field>

          <details ref={advancedRef} className="group rounded-md border">
            <summary className="flex min-h-10 cursor-pointer list-none items-center gap-2 rounded-md px-3 text-sm font-medium focus-visible:outline-2 focus-visible:outline-ring">
              <ChevronRightIcon className="size-4 transition-transform group-open:rotate-90 motion-reduce:transition-none" aria-hidden="true" />
              {t("aiConfig.advanced")}
            </summary>
            <div className="grid grid-cols-1 gap-4 border-t p-3 sm:grid-cols-2">
              {advancedFields.map(([name, label]) => (name !== "dimension" || modelType === AIModelType.Embedding) && (
                <Field key={name} data-invalid={!!errors[name]}>
                  <FieldLabel htmlFor={`ai-config-${name}`}>{t(label)}</FieldLabel>
                  <FieldContent>
                    <Input
                      id={`ai-config-${name}`}
                      type="number"
                      min={0}
                      step={1}
                      aria-invalid={!!errors[name]}
                      {...register(name)}
                    />
                    <FieldError errors={[errors[name]]} />
                  </FieldContent>
                </Field>
              ))}
            </div>
          </details>

          <Field data-invalid={!!errors.remark}>
            <FieldLabel htmlFor="ai-config-remark">{t("aiConfig.remark")}</FieldLabel>
            <FieldContent>
              <Textarea
                id="ai-config-remark"
                placeholder={t("aiConfig.remarkPlaceholder")}
                rows={3}
                aria-invalid={!!errors.remark}
                {...register("remark")}
              />
              <FieldError errors={[errors.remark]} />
            </FieldContent>
          </Field>
        </form>
      )}
    </ProjectDialog>
  )
}
