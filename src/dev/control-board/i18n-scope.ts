import { createI18n, type LocaleMessages, type VueMessageType } from "vue-i18n"
import { ensureLocaleMessages, i18n as globalI18n } from "@/i18n"
import { connectionMessages } from "@/desktop-connection/messages"
import type { BoardLocale } from "./types"

type PreviewMessageDict = LocaleMessages<VueMessageType>

function readGlobalMessages(locale: BoardLocale): PreviewMessageDict {
  return (globalI18n.global.getLocaleMessage(locale) ?? {}) as PreviewMessageDict
}

/**
 * 为画板预览创建独立的 vue-i18n 实例。
 * 词典按需复用主应用加载好的 JSON，但绝不修改全局 `i18n.global.locale`、`document.documentElement.lang` 或本地存储。
 */
export function createPreviewI18n(initialLocale: BoardLocale, connection = false) {
  return createI18n({
    legacy: false,
    locale: initialLocale,
    fallbackLocale: "zh-CN",
    missingWarn: false,
    fallbackWarn: false,
    messages: connection ? connectionMessages : {
      "zh-CN": readGlobalMessages("zh-CN"),
      en: readGlobalMessages("en"),
      ja: readGlobalMessages("ja"),
    },
  })
}

const loading = new Map<BoardLocale, Promise<void>>()

export async function syncPreviewI18nLocale(
  previewI18n: ReturnType<typeof createPreviewI18n>,
  locale: BoardLocale,
): Promise<void> {
  previewI18n.global.locale.value = locale
  if (locale !== "zh-CN") {
    const existing = previewI18n.global.getLocaleMessage(locale)
    if (!existing || Object.keys(existing).length === 0) {
      if (!loading.has(locale)) {
        loading.set(locale, ensureLocaleMessages(locale).finally(() => { loading.delete(locale) }))
      }
      await loading.get(locale)
      previewI18n.global.setLocaleMessage(locale, readGlobalMessages(locale))
    }
  }
}
