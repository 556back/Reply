import { AIModelType, AIProvider } from "@/lib/generated/enums"

type Translate = (key: string) => string

export function getAIProviderOptions(t: Translate, includeLegacy = false) {
  const options = [
    { value: AIProvider.DeepSeek, label: t("aiConfig.providerDeepSeek") },
    { value: AIProvider.Qwen, label: t("aiConfig.providerQwen") },
    { value: AIProvider.Custom, label: t("aiConfig.providerCustom") },
  ]
  return includeLegacy
    ? [...options, { value: AIProvider.OpenAI, label: t("aiConfig.providerOpenAI") }]
    : options
}

const qwenBase = "https://dashscope.aliyuncs.com"
const qwenCompatibleBase = qwenBase + "/compatible-mode/v1"

export function getAIProviderPreset(provider: string, modelType: string) {
  if (provider === AIProvider.DeepSeek) {
    return { baseUrl: "https://api.deepseek.com", modelName: "deepseek-flash", dimension: "0" }
  }
  if (provider === AIProvider.Qwen) {
    switch (modelType) {
      case AIModelType.Embedding:
        return { baseUrl: qwenCompatibleBase, modelName: "text-embedding-v4", dimension: "1024" }
      case AIModelType.Rerank:
        return {
          baseUrl: qwenBase + "/api/v1/services/rerank/text-rerank/text-rerank",
          modelName: "qwen3-rerank",
          dimension: "0",
        }
      default:
        return { baseUrl: qwenCompatibleBase, modelName: "qwen-plus", dimension: "0" }
    }
  }
  return { baseUrl: "", modelName: "", dimension: "0" }
}
