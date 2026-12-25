import type { AIProviderProfile } from "@/api/types"
import { DEFAULT_AI_CONTEXT_WINDOW } from "./ai-context-presets"

export const AI_SERVICES = [
  { name: "OpenAI", baseUrl: "https://api.openai.com/v1", models: ["gpt-4.1-mini", "gpt-4o-mini"] },
  { name: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", models: ["deepseek-v4-flash", "deepseek-v4-pro"] },
  { name: "DashScope", baseUrl: "https://dashscope.aliyuncs.com/compatible-mode/v1", models: ["qwen-plus", "qwen-flash"] },
  { name: "Gemini", baseUrl: "https://generativelanguage.googleapis.com/v1beta/openai", models: ["gemini-2.5-flash"] },
  { name: "OpenRouter", baseUrl: "https://openrouter.ai/api/v1", models: ["openai/gpt-4.1-mini"] },
  { name: "SiliconFlow", baseUrl: "https://api.siliconflow.cn/v1", models: [] },
  { name: "Ollama", baseUrl: "http://127.0.0.1:11434/v1", models: [], local: true },
  { name: "LM Studio", baseUrl: "http://127.0.0.1:1234/v1", models: [], local: true },
]

// Accept the full request URL as well as an API root, including gateway prefixes.
export function aiBaseUrl(input: string) {
  return input.trim().replace(/\/+$/, "").replace(/\/chat\/completions$/, "").replace(/\/+$/, "")
}

export function aiOrigin(baseUrl: string) {
  try {
    const url = new URL(baseUrl)
    if (!/^https?:\/\//i.test(baseUrl) || /[?#\\\s]/.test(baseUrl) || url.username || url.password) return ""
    return url.origin
  } catch { return "" }
}

export function aiProfile(profile?: AIProviderProfile) {
  return {
    name: profile?.name ?? "",
    kind: "openai-compatible",
    baseUrl: profile?.baseUrl ?? "",
    apiKey: profile?.apiKey ?? "",
    model: profile?.model ?? "",
    contextWindow: profile?.contextWindow || DEFAULT_AI_CONTEXT_WINDOW,
  }
}

export type AIProfile = ReturnType<typeof aiProfile>
