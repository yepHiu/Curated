<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { ArrowRight, CircleAlert, History, LoaderCircle, Moon, Network, RefreshCw, Server, Settings, Sun } from "lucide-vue-next"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { useTheme } from "@/composables/use-theme"
import ConnectionRow from "./ConnectionRow.vue"
import DesktopSettingsDialog from "./DesktopSettingsDialog.vue"
import DesktopReloadMenu from "@/components/jav-library/DesktopReloadMenu.vue"
import DesktopDebugDialog from "./DesktopDebugDialog.vue"
import type { DesktopDebugAPI } from "./debug-contract"
import type { DesktopSettingsAPI } from "./settings-contract"

interface Connection { url: string; name: string; serverId: string }
interface Discovered { serverId: string; name: string; version: string; urls: string[]; expiresAt: number }
interface ConnectionAPI extends DesktopSettingsAPI, DesktopDebugAPI {
  onServersChanged?(callback: () => void): () => void
  onError?(callback: (message: string) => void): () => void
  platform?: string
  updateTitleBar?(colors: { background: string; foreground: string }): Promise<void>
  checkUpdate(): Promise<string>
  discover(): Promise<Discovered[]>
  list(): Promise<{ connections: Connection[]; lastUrl?: string; activeUrl?: string; suggestedUrl?: string; desktopVersion: string; development?: boolean; error?: string }>
  connect(url: string): Promise<{ ok: boolean; error?: string }>
  cancel(): Promise<void>
  forget(url: string): Promise<void>
}
const api = (window as unknown as { curatedConnection?: ConnectionAPI }).curatedConnection
const { t } = useI18n()
const { resolvedMode, setThemePreference } = useTheme()
const content = ref<HTMLElement>()
const address = ref("")
const activeUrl = ref("")
const connections = ref<Connection[]>([])
const busy = ref(false)
const error = ref("")
const version = ref("")
const development = ref(false)
const updateMessage = ref("")
const updating = ref(false)
const settingsOpen = ref(false)
const debugOpen = ref(false)
const found = ref<Discovered[]>([])
const scanning = ref(false)
const discoveryError = ref("")
let expiry: ReturnType<typeof setTimeout> | undefined
let hintTimer: ReturnType<typeof setTimeout> | undefined
let hintAttempts = 0
let disposed = false
const removeErrorListener = api?.onError?.(message => { error.value = message })
const integratedWindowControls = api?.platform === "darwin" || api?.platform === "win32"
let titleBarObserver: MutationObserver | undefined

/** 原生 Windows 按钮使用页面的实际主题令牌，含系统主题切换。 */
function syncTitleBar() {
  if (api?.platform !== "win32" || !api.updateTitleBar) return
  const theme = getComputedStyle(document.documentElement)
  void api.updateTitleBar({
    background: theme.getPropertyValue("--background").trim(),
    foreground: theme.getPropertyValue("--foreground").trim(),
  }).catch(reason => console.warn("Could not synchronize window controls", reason))
}

/** 更新结果留在客户端页脚，不干扰服务器连接表单。 */
async function checkUpdate() {
  if (!api || updating.value) return
  updating.value = true
  updateMessage.value = ""
  try { updateMessage.value = await api.checkUpdate() }
  catch (reason) { updateMessage.value = String(reason) }
  finally { updating.value = false }
}

/** 首次启动短暂等待本机安装提示，不覆盖用户输入。 */
async function waitForLocalHint() {
  if (!api || disposed || address.value || hintAttempts++ >= 15) return
  try {
    const state = await api.list()
    if (state.suggestedUrl && !address.value) address.value = state.suggestedUrl
  } catch { /* 主表单承载连接错误，本机候选提示可缺省。 */ }
  if (!disposed && !address.value) hintTimer = setTimeout(waitForLocalHint, 1000)
}

/** 移除过期发现结果，保留最近连接记录。 */
function expireDiscovered() {
  found.value = found.value.filter(item => item.expiresAt > Date.now())
  if (found.value.length) {
    expiry = setTimeout(expireDiscovered, Math.max(1, Math.min(...found.value.map(item => item.expiresAt)) - Date.now()))
  }
}

/** 搜索失败在发现区展示，不把 HTTP 手动连接标为失败。 */
async function discover() {
  if (!api || scanning.value) return
  scanning.value = true
  discoveryError.value = ""
  found.value = []
  clearTimeout(expiry)
  try { found.value = await api.discover(); expireDiscovered() }
  catch (reason) { discoveryError.value = String(reason) }
  finally { scanning.value = false }
}

/** 同步主进程中已成功连接的档案与当前目标。 */
async function refresh() {
  if (!api) throw new Error(t("unavailable"))
  const state = await api.list()
  connections.value = state.connections
  activeUrl.value = state.activeUrl ?? ""
  version.value = state.desktopVersion
  development.value = state.development === true
  return state
}

const removeServersListener = api?.onServersChanged?.(() => {
  void refresh().catch(reason => { error.value = String(reason) })
})
onUnmounted(() => removeServersListener?.())

/** 连接中保留地址和取消入口，失败不清空表单。 */
async function connect(url = address.value) {
  if (!api || busy.value) return
  // 从长列表发起连接时，让取消入口和错误反馈回到视口内。
  if (content.value) content.value.scrollTop = 0
  busy.value = true
  error.value = ""
  address.value = url
  try {
    const result = await api.connect(url)
    if (!result.ok) error.value = result.error ?? t("failed")
    else await refresh()
  } catch (reason) { error.value = String(reason) }
  finally { busy.value = false }
}

/** 取消请求的错误也回到当前表单，避免未处理 Promise。 */
async function cancel() {
  try { await api?.cancel() } catch (reason) { error.value = String(reason) }
}

/** 当前连接不可删除；忘记其它档案后刷新列表。 */
async function forget(url: string) {
  if (!api || url === activeUrl.value) return
  try { await api.forget(url); await refresh() } catch (reason) { error.value = String(reason) }
}

/** 只修改客户端本地主题，不修改远端 Server 偏好。 */
function toggleTheme() {
  setThemePreference(resolvedMode.value === "dark" ? "light" : "dark")
}

// 卸载时停止本地提示轮询与发现过期计时。
onUnmounted(() => { removeErrorListener?.(); titleBarObserver?.disconnect(); disposed = true; clearTimeout(expiry); clearTimeout(hintTimer) })
// 首屏加载记录与发现；已存目标保持自动重连行为。
onMounted(async () => {
  if (api?.platform === "win32") {
    syncTitleBar()
    titleBarObserver = new MutationObserver(syncTitleBar)
    titleBarObserver.observe(document.documentElement, { attributes: true, attributeFilter: ["class", "style"] })
  }
  try {
    const state = await refresh()
    address.value = state.lastUrl ?? state.suggestedUrl ?? ""
    void discover()
    if (!address.value) void waitForLocalHint()
    if (state.error) error.value = state.error
  } catch (reason) { error.value = String(reason) }
})
</script>

<template>
  <DesktopReloadMenu v-if="api" :label="t('reload')" />
  <div class="flex h-dvh flex-col overflow-hidden text-foreground">
    <div v-if="integratedWindowControls" class="desktop-window-controls h-11 shrink-0" aria-hidden="true" />
    <header class="desktop-window-heading mx-auto flex w-full max-w-xl shrink-0 items-center justify-between gap-3 px-5 sm:px-6" :class="integratedWindowControls ? 'pt-2' : 'pt-6'">
      <span class="font-curated text-xl font-semibold tracking-wide text-primary">Curated Desktop</span>
      <div class="glass-control flex items-center rounded-full p-1">
        <Button
          variant="ghost" size="icon" class="size-11 pointer-fine:size-9"
          :aria-label="resolvedMode === 'dark' ? t('light') : t('dark')"
          :title="resolvedMode === 'dark' ? t('light') : t('dark')" @click="toggleTheme"
        >
          <Sun v-if="resolvedMode === 'dark'" aria-hidden="true" />
          <Moon v-else aria-hidden="true" />
        </Button>
        <Button
          variant="ghost" size="icon" class="size-11 pointer-fine:size-9"
          :aria-label="t('openSettings')" :title="t('openSettings')" aria-haspopup="dialog"
          :disabled="!api" @click="settingsOpen = true"
        >
          <Settings aria-hidden="true" />
        </Button>
      </div>
    </header>
    <main ref="content" class="page-scroll min-h-0 flex-1 overflow-y-auto overscroll-contain">
      <div class="mx-auto flex w-full max-w-xl flex-col gap-4 px-5 py-5 sm:px-6">
        <Card class="glass-panel gap-4 border-0 py-5">
          <CardHeader class="flex flex-row items-center gap-2.5 px-5">
            <span class="glass-selected flex size-9 items-center justify-center rounded-full" aria-hidden="true">
              <Server class="size-5" />
            </span>
            <h1 class="text-lg font-semibold tracking-tight">{{ t('title') }}</h1>
            <Button v-if="busy" variant="outline" size="sm" class="ml-auto min-h-11 pointer-fine:min-h-8" @click="cancel">
              {{ t('cancel') }}
            </Button>
          </CardHeader>
          <CardContent class="px-5">
            <form class="flex flex-col gap-3" :aria-busy="busy" @submit.prevent="connect()">
              <Field orientation="horizontal" class="gap-2.5">
                <FieldLabel for="server-address" class="sr-only">{{ t('address') }}</FieldLabel>
                <Input
                  id="server-address" v-model="address" class="h-11 flex-1 rounded-full px-4 text-sm"
                  placeholder="http://localhost:8081" autocomplete="url" autocapitalize="off" :spellcheck="false"
                  :disabled="busy || !api" :aria-describedby="error ? 'connection-error' : undefined" required
                />
                <Button type="submit" size="lg" class="h-11 min-w-24" :disabled="busy || !api || !address.trim()">
                  <template v-if="busy">
                    <LoaderCircle class="motion-safe:animate-spin" aria-hidden="true" />
                    <span role="status">{{ t('connecting') }}</span>
                  </template>
                  <template v-else>{{ t('connect') }}<ArrowRight aria-hidden="true" /></template>
                </Button>
              </Field>
              <Alert v-if="error" id="connection-error" variant="destructive" class="border-destructive/30 bg-destructive/10">
                <CircleAlert aria-hidden="true" /><AlertTitle>{{ t('failed') }}</AlertTitle>
                <AlertDescription class="wrap-anywhere">{{ error }}</AlertDescription>
              </Alert>
            </form>
          </CardContent>
        </Card>

        <section v-if="connections.length" aria-labelledby="recent-title">
          <Card class="gap-0 border-0 pt-3 pb-1">
            <CardHeader class="flex min-h-8 flex-row items-center gap-2 px-5">
              <History class="size-4 text-muted-foreground" aria-hidden="true" />
              <h2 id="recent-title" class="text-base font-semibold">{{ t('recent') }}</h2>
            </CardHeader>
            <CardContent class="px-5">
              <ul class="divide-y divide-border/60">
                <ConnectionRow
                  v-for="item in connections" :key="item.url" saved
                  :name="item.name" :url="item.url" :current="item.url === activeUrl" :disabled="busy"
                  @connect="connect" @forget="forget"
                />
              </ul>
            </CardContent>
          </Card>
        </section>

        <section aria-labelledby="discovery-title">
          <Card class="gap-0 border-0 pt-3 pb-1">
            <CardHeader class="flex min-h-8 flex-row items-center gap-2 px-5">
              <Network class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
              <h2 id="discovery-title" class="text-base font-semibold">{{ t('discovery') }}</h2>
              <Button
                variant="ghost" size="sm" class="-mr-2 ml-auto min-h-11 text-muted-foreground pointer-fine:min-h-8"
                :disabled="scanning || !api" @click="discover"
              >
                <RefreshCw :class="{ 'motion-safe:animate-spin': scanning }" aria-hidden="true" />{{ t('refresh') }}
              </Button>
            </CardHeader>
            <CardContent class="px-5">
              <div v-if="scanning" role="status" class="flex min-h-24 items-center justify-center gap-2 text-sm text-muted-foreground">
                <LoaderCircle class="size-4 motion-safe:animate-spin" aria-hidden="true" />{{ t('searching') }}
              </div>
              <Alert v-else-if="discoveryError" variant="destructive" class="mt-2 mb-3 border-destructive/30 bg-destructive/10">
                <CircleAlert aria-hidden="true" /><AlertTitle>{{ t('discoveryFailed') }}</AlertTitle>
                <AlertDescription class="wrap-anywhere">{{ discoveryError }}</AlertDescription>
              </Alert>
              <Empty v-else-if="!found.length" role="status" class="min-h-24 p-4 md:p-4">
                <EmptyHeader class="gap-1">
                  <EmptyTitle class="text-sm">{{ t('empty') }}</EmptyTitle>
                  <EmptyDescription>{{ t('emptyHint') }}</EmptyDescription>
                </EmptyHeader>
              </Empty>
              <ul v-else class="divide-y divide-border/60">
                <template v-for="item in found" :key="item.serverId">
                  <ConnectionRow
                    v-for="url in item.urls" :key="url" :name="item.name" :version="item.version" :url="url"
                    :current="url === activeUrl" :disabled="busy || item.expiresAt <= Date.now()" @connect="connect"
                  />
                </template>
              </ul>
            </CardContent>
          </Card>
        </section>
      </div>
    </main>
    <footer class="mx-auto w-full max-w-xl shrink-0 px-5 pb-3 sm:px-6">
      <div class="flex flex-wrap items-center gap-x-2 border-t border-border/60 pt-2 text-muted-foreground">
        <span class="truncate text-xs">Desktop {{ version }}</span>
        <Button variant="ghost" size="sm" class="min-h-11 text-xs pointer-fine:min-h-8" :disabled="updating || !api" @click="checkUpdate">
          <RefreshCw v-if="updating" class="motion-safe:animate-spin" aria-hidden="true" />{{ updating ? t('updating') : t('update') }}
        </Button>
        <Button
          v-if="development" size="sm" variant="outline" class="ml-auto font-mono text-xs tracking-widest"
          data-connection-debug-trigger :aria-label="t('debugOpen')" aria-haspopup="dialog" @click="debugOpen = true"
        >DEBUG</Button>
      </div>
      <p v-if="updateMessage" role="status" class="max-h-16 overflow-y-auto text-xs wrap-anywhere text-muted-foreground">{{ updateMessage }}</p>
    </footer>
    <DesktopSettingsDialog v-if="api" v-model:open="settingsOpen" :api="api" />
    <DesktopDebugDialog v-if="api && development" v-model:open="debugOpen" :api="api" :initial-address="address" />
  </div>
</template>
