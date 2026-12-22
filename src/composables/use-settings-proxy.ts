import { computed, ref, watch, type Ref } from "vue"
import { HttpClientError } from "@/api/http-client"
import type { ProxyMode, ProxySettingsDTO } from "@/api/types"
import { pushAppToast } from "@/composables/use-app-toast"
import { statusTextClass } from "@/lib/ui/status-tone"
import { cn } from "@/lib/utils"
import type { LibraryService } from "@/services/contracts/library-service"

export type ProxyScheme = "http" | "socks5"
const DEFAULT_PROXY_HOST = "127.0.0.1"

export interface UseSettingsProxyOptions {
  libraryService: Pick<LibraryService, "proxy" | "setProxy" | "pingProxyGoogle" | "pingProxyJavbus">
  t: (key: string, params?: Record<string, unknown>) => string
  withPreservedScroll: <T>(fn: () => Promise<T>) => Promise<T>
  useWebApi: boolean
}

export function useSettingsProxy(options: UseSettingsProxyOptions) {
  const proxyModeDraft = ref<ProxyMode>("direct")
  const proxySchemeDraft = ref<ProxyScheme>("http")
  const proxyHostDraft = ref(DEFAULT_PROXY_HOST)
  const proxyPortDraft = ref("")
  const proxyUsernameDraft = ref("")
  const proxyPasswordDraft = ref("")
  const proxySaving = ref(false)
  const proxyError = ref("")
  const proxyJavbusBusy = ref(false)
  const proxyJavbusResult = ref("")
  const proxyJavbusResultOk = ref<boolean | null>(null)
  const proxyGoogleBusy = ref(false)
  const proxyGoogleResult = ref("")
  const proxyGoogleResultOk = ref<boolean | null>(null)
  const proxyAutoVerifyBusy = ref(false)
  let proxyDraftSyncDepth = 0
  let proxyAutoVerifySeq = 0

  const proxyOutboundPingBusy = computed(
    () => proxyJavbusBusy.value || proxyGoogleBusy.value || proxyAutoVerifyBusy.value,
  )

  /** 测试结果在对应按钮中短暂显示；重试或离开页面时清理旧计时器。 */
  function resetProxyResultAfterDelay(result: Ref<string>, busy: Ref<boolean>, ok: Ref<boolean | null>) {
    watch([result, busy], ([text, pending], _previous, onCleanup) => {
      if (!text || pending) return
      const timer = setTimeout(() => {
        result.value = ""
        ok.value = null
      }, 3000)
      onCleanup(() => clearTimeout(timer))
    })
  }

  resetProxyResultAfterDelay(proxyJavbusResult, proxyJavbusBusy, proxyJavbusResultOk)
  resetProxyResultAfterDelay(
    proxyGoogleResult,
    computed(() => proxyGoogleBusy.value || proxyAutoVerifyBusy.value),
    proxyGoogleResultOk,
  )

  /** 代理用户名/密码折叠；有已保存认证信息时默认展开 */
  const proxyAuthExpanded = ref(false)

  function runWithoutProxyDraftSideEffects<T>(fn: () => T): T {
    proxyDraftSyncDepth += 1
    try {
      return fn()
    } finally {
      proxyDraftSyncDepth = Math.max(0, proxyDraftSyncDepth - 1)
    }
  }

  function parseProxyUrlDraftParts(rawUrl?: string | null): {
    scheme: ProxyScheme
    host: string
    port: string
    username?: string
    password?: string
  } {
    const fallback = {
      scheme: "http" as ProxyScheme,
      host: DEFAULT_PROXY_HOST,
      port: "",
    }
    const trimmed = rawUrl?.trim()
    if (!trimmed) return fallback

    try {
      const parsed = new URL(trimmed)
      const protocol = parsed.protocol.replace(/:$/, "").toLowerCase()
      const scheme: ProxyScheme = protocol.startsWith("socks5") ? "socks5" : "http"
      return {
        scheme,
        host: parsed.hostname || DEFAULT_PROXY_HOST,
        port: parsed.port || "",
        username: parsed.username ? decodeURIComponent(parsed.username) : undefined,
        password: parsed.password ? decodeURIComponent(parsed.password) : undefined,
      }
    } catch {
      const match = /^([a-z0-9+.-]+):\/\/([^:/?#]+)(?::(\d+))?/i.exec(trimmed)
      if (!match) return fallback
      return {
        scheme: match[1].toLowerCase().startsWith("socks5") ? "socks5" : "http",
        host: match[2]?.trim() || DEFAULT_PROXY_HOST,
        port: match[3]?.trim() || "",
      }
    }
  }

  function syncProxyDraftFromService() {
    runWithoutProxyDraftSideEffects(() => {
      const p = options.libraryService.proxy.value
      const parsed = parseProxyUrlDraftParts(p.url)
      proxyModeDraft.value = p.mode ?? (p.enabled ? "manual" : "direct")
      proxySchemeDraft.value = parsed.scheme
      proxyHostDraft.value = parsed.host
      proxyPortDraft.value = parsed.port
      proxyUsernameDraft.value = (p.username ?? parsed.username ?? "").trim()
      proxyPasswordDraft.value = p.password ?? parsed.password ?? ""
      const hasAuth = !!(p.username?.trim() || (p.password ?? "").length > 0)
      if (hasAuth) {
        proxyAuthExpanded.value = true
      }
    })
  }

  function normalizeProxyHostDraft(): string {
    return proxyHostDraft.value.trim() || DEFAULT_PROXY_HOST
  }

  function buildProxySettingsFromDraft(): ProxySettingsDTO | null {
    proxyError.value = ""

    if (proxyModeDraft.value !== "manual") {
      return { mode: proxyModeDraft.value, enabled: proxyModeDraft.value === "system" }
    }

    const host = normalizeProxyHostDraft()
    if (!host) {
      proxyError.value = options.t("settings.proxyHostRequired")
      return null
    }

    const portRaw = proxyPortDraft.value.trim()
    if (!portRaw) {
      proxyError.value = options.t("settings.proxyPortRequired")
      return null
    }
    if (!/^\d+$/.test(portRaw)) {
      proxyError.value = options.t("settings.proxyPortInvalid")
      return null
    }

    const port = Number.parseInt(portRaw, 10)
    if (!Number.isFinite(port) || port <= 0 || port > 65535) {
      proxyError.value = options.t("settings.proxyPortInvalid")
      return null
    }

    return {
      mode: "manual",
      enabled: true,
      url: `${proxySchemeDraft.value}://${host}:${port}`,
      username: proxyUsernameDraft.value.trim() || undefined,
      password: proxyPasswordDraft.value || undefined,
    }
  }

  function clearProxyTestResults() {
    proxyJavbusResult.value = ""
    proxyJavbusResultOk.value = null
    proxyGoogleResult.value = ""
    proxyGoogleResultOk.value = null
  }

  watch(
    () => [
      proxyModeDraft.value,
      proxySchemeDraft.value,
      proxyHostDraft.value,
      proxyPortDraft.value,
      proxyUsernameDraft.value,
      proxyPasswordDraft.value,
    ] as const,
    () => {
      if (proxyDraftSyncDepth > 0) return
      clearProxyTestResults()
    },
  )

  const proxyJavbusStatusMessage = computed(() => {
    if (proxyJavbusResult.value && proxyJavbusResultOk.value !== null) {
      return {
        text: proxyJavbusResult.value,
        className: proxyJavbusResultOk.value ? statusTextClass("success") : statusTextClass("danger"),
      }
    }
    return null
  })

  const proxyGoogleStatusMessage = computed(() => {
    if (proxyGoogleResult.value && proxyGoogleResultOk.value !== null) {
      return {
        text: proxyGoogleResult.value,
        className: proxyGoogleResultOk.value ? statusTextClass("success") : statusTextClass("danger"),
      }
    }
    return null
  })

  const proxyStatusMessage = computed(() => {
    if (proxyError.value) {
      return {
        text: proxyError.value,
        className: cn("text-sm", statusTextClass("danger")),
      }
    }
    return null
  })

  function applySavedProxyGoogleResult(
    seq: number,
    result: { ok: boolean; latencyMs?: number; httpStatus?: number; message?: string },
  ) {
    if (seq !== proxyAutoVerifySeq) return
    if (result.ok) {
      proxyGoogleResultOk.value = true
      proxyGoogleResult.value = options.t("settings.proxyPingGoogleOk", {
        ms: result.latencyMs,
        status: result.httpStatus ?? "—",
      })
      pushAppToast(
        options.t("settings.proxySaveToastVerified", {
          ms: result.latencyMs,
          status: result.httpStatus ?? "—",
        }),
        {
          variant: "success",
          durationMs: 4200,
        },
      )
      return
    }

    const detail = result.message?.trim() || options.t("settings.proxyPingJavbusFailUnknown")
    proxyGoogleResultOk.value = false
    proxyGoogleResult.value = options.t("settings.proxyPingJavbusFail", { message: detail })
    pushAppToast(options.t("settings.proxySaveToastUnverified", { message: detail }), {
      variant: "warning",
      durationMs: 5200,
    })
  }

  async function verifySavedProxyInBackground(seq: number) {
    try {
      const verifyResult = await options.libraryService.pingProxyGoogle()
      applySavedProxyGoogleResult(seq, verifyResult)
    } catch (err) {
      const detail =
        err instanceof HttpClientError && err.apiError?.message
          ? err.apiError.message
          : err instanceof Error && err.message
            ? err.message
            : options.t("settings.proxyPingJavbusFailUnknown")
      applySavedProxyGoogleResult(seq, { ok: false, message: detail })
    } finally {
      if (seq === proxyAutoVerifySeq) {
        proxyAutoVerifyBusy.value = false
      }
    }
  }

  async function saveProxySettings() {
    const body = buildProxySettingsFromDraft()
    if (!body) return
    try {
      await options.withPreservedScroll(async () => {
        proxySaving.value = true
        try {
          await options.libraryService.setProxy(body)
          syncProxyDraftFromService()
        } finally {
          proxySaving.value = false
        }
      })
      if (!options.useWebApi) {
        pushAppToast(options.t("settings.proxySaveToastMock"), {
          variant: "success",
          durationMs: 3200,
        })
        return
      }

      if (!body.enabled) {
        pushAppToast(options.t("settings.proxySaveToastDisabled"), {
          variant: "success",
          durationMs: 3200,
        })
        return
      }

      proxyAutoVerifySeq += 1
      const verifySeq = proxyAutoVerifySeq
      proxyAutoVerifyBusy.value = true
      proxyGoogleResult.value = ""
      proxyGoogleResultOk.value = null
      pushAppToast(options.t("settings.proxySaveToastSaved"), {
        variant: "success",
        durationMs: 2400,
      })
      void verifySavedProxyInBackground(verifySeq)
    } catch (err) {
      console.error("[settings] save proxy failed", err)
      if (err instanceof HttpClientError && err.apiError?.message) {
        proxyError.value = err.apiError.message
      } else if (err instanceof Error && err.message) {
        proxyError.value = err.message
      } else {
        proxyError.value = options.t("settings.errSaveTitle")
      }
      pushAppToast(proxyError.value, {
        variant: "destructive",
        durationMs: 4200,
      })
    }
  }

  async function testProxyJavbus() {
    const draft = buildProxySettingsFromDraft()
    if (!draft) return
    proxyJavbusResult.value = ""
    proxyJavbusResultOk.value = null
    if (!options.useWebApi) {
      return
    }
    await options.withPreservedScroll(async () => {
      proxyJavbusBusy.value = true
      try {
        const res = await options.libraryService.pingProxyJavbus({ proxy: draft })
        if (res.ok) {
          proxyJavbusResultOk.value = true
          proxyJavbusResult.value = options.t("settings.proxyPingJavbusOk", {
            ms: res.latencyMs,
            status: res.httpStatus ?? "—",
          })
        } else {
          proxyJavbusResultOk.value = false
          const detail = res.message?.trim() || options.t("settings.proxyPingJavbusFailUnknown")
          proxyJavbusResult.value = options.t("settings.proxyPingJavbusFail", { message: detail })
        }
      } catch (err) {
        proxyJavbusResultOk.value = false
        if (err instanceof HttpClientError && err.apiError?.message) {
          proxyJavbusResult.value = options.t("settings.proxyPingJavbusFail", {
            message: err.apiError.message,
          })
        } else if (err instanceof Error) {
          proxyJavbusResult.value = options.t("settings.proxyPingJavbusFail", { message: err.message })
        } else {
          proxyJavbusResult.value = options.t("settings.proxyPingJavbusFail", {
            message: options.t("settings.proxyPingJavbusFailUnknown"),
          })
        }
      } finally {
        proxyJavbusBusy.value = false
      }
    })
  }

  async function testProxyGoogle() {
    const draft = buildProxySettingsFromDraft()
    if (!draft) return
    proxyGoogleResult.value = ""
    proxyGoogleResultOk.value = null
    if (!options.useWebApi) {
      return
    }
    await options.withPreservedScroll(async () => {
      proxyGoogleBusy.value = true
      try {
        const res = await options.libraryService.pingProxyGoogle({ proxy: draft })
        if (res.ok) {
          proxyGoogleResultOk.value = true
          proxyGoogleResult.value = options.t("settings.proxyPingGoogleOk", {
            ms: res.latencyMs,
            status: res.httpStatus ?? "—",
          })
        } else {
          proxyGoogleResultOk.value = false
          const detail = res.message?.trim() || options.t("settings.proxyPingJavbusFailUnknown")
          proxyGoogleResult.value = options.t("settings.proxyPingJavbusFail", { message: detail })
        }
      } catch (err) {
        proxyGoogleResultOk.value = false
        if (err instanceof HttpClientError && err.apiError?.message) {
          proxyGoogleResult.value = options.t("settings.proxyPingJavbusFail", {
            message: err.apiError.message,
          })
        } else if (err instanceof Error) {
          proxyGoogleResult.value = options.t("settings.proxyPingJavbusFail", { message: err.message })
        } else {
          proxyGoogleResult.value = options.t("settings.proxyPingJavbusFail", {
            message: options.t("settings.proxyPingJavbusFailUnknown"),
          })
        }
      } finally {
        proxyGoogleBusy.value = false
      }
    })
  }

  return {
    proxyModeDraft,
    proxySchemeDraft,
    proxyHostDraft,
    proxyPortDraft,
    proxyUsernameDraft,
    proxyPasswordDraft,
    proxySaving,
    proxyError,
    proxyJavbusBusy,
    proxyGoogleBusy,
    proxyAutoVerifyBusy,
    proxyOutboundPingBusy,
    proxyAuthExpanded,
    proxyJavbusStatusMessage,
    proxyGoogleStatusMessage,
    proxyStatusMessage,
    syncProxyDraftFromService,
    saveProxySettings,
    testProxyJavbus,
    testProxyGoogle,
  }
}
