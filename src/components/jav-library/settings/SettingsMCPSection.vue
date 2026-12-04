<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Check, ChevronRight, Copy, KeyRound, Plug, RefreshCw, ShieldAlert, Trash2 } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import SettingsHint from "./SettingsHint.vue"
import SettingsMCPSnapshotsPanel from "./SettingsMCPSnapshotsPanel.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { resolveApiBaseUrl } from "@/api/http-client"
import { AGENT_TOOL_I18N_KEYS } from "@/lib/agent-tool-labels"
import { useMCPService } from "@/services/mcp-service"
import { defaultMCPSettings, type MCPPrivacyMode, type MCPSettings } from "@/services/contracts/mcp-service"

const props = defineProps<{ connectionOnly?: boolean }>()
const { t, locale } = useI18n()
const service = useMCPService()

const cfg = ref<MCPSettings>(defaultMCPSettings())
const ready = ref(false)
const busy = ref(false)
const error = ref("")
const issuedToken = ref("")
const suppliedToken = ref("")
const remote = computed(() => props.connectionOnly || !cfg.value.canManage)
const toolsOpen = ref(false)
const copiedKind = ref<"token" | "config" | null>(null)
const draftWritesPerMinute = ref("60")
const draftWritesPerBatch = ref("200")
let copiedTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false

function clearCopiedTimer() {
  if (copiedTimer !== undefined) clearTimeout(copiedTimer)
  copiedTimer = undefined
}

function syncDrafts(next: MCPSettings) {
  draftWritesPerMinute.value = String(next.maxWritesPerMinute || 60)
  draftWritesPerBatch.value = String(next.maxWritesPerBatch || 200)
}

const endpointUrl = computed(() => {
  if (remote.value) return cfg.value.lanEndpointUrl ?? ""
  const origin = typeof window !== "undefined" ? window.location.origin : "http://127.0.0.1:8081"
  const apiBase = resolveApiBaseUrl(import.meta.env, origin)
  const suffix = cfg.value.endpointPath.replace(/^\/api/, "")
  if (apiBase.startsWith("http://") || apiBase.startsWith("https://")) {
    return `${apiBase.replace(/\/+$/, "")}${suffix}`
  }
  return `${origin.replace(/\/+$/, "")}${apiBase.replace(/\/+$/, "")}${suffix}`
})

function configSnippet(tokenValue: string) {
  return JSON.stringify(
    {
      mcpServers: {
        curated: {
          url: endpointUrl.value,
          headers: {
            Authorization: `Bearer ${tokenValue}`,
          },
        },
      },
    },
    null,
    2,
  )
}

const previewConfig = computed(() => configSnippet(issuedToken.value || "<YOUR_CURATED_MCP_TOKEN>"))

function formatTimestamp(value?: string) {
  if (!value) return ""
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return value
  return parsed.toLocaleString(locale.value)
}

function toolLabel(name: string) {
  const key = AGENT_TOOL_I18N_KEYS[name]
  return key ? t(key) : name
}

async function initialize() {
  error.value = ""
  try {
    const next = await service.getSettings()
    if (disposed) return
    cfg.value = next
    syncDrafts(next)
    ready.value = true
  } catch (err) {
    if (!disposed) error.value = err instanceof Error ? err.message : String(err)
  }
}

async function runMutation(action: () => Promise<MCPSettings>) {
  if (busy.value || !cfg.value.canManage) return
  busy.value = true
  error.value = ""
  try {
    const next = await action()
    if (disposed) return
    cfg.value = next
    syncDrafts(next)
    if (next.issuedToken) {
      issuedToken.value = next.issuedToken
    } else if (!next.hasToken) {
      issuedToken.value = ""
    }
  } catch (err) {
    if (!disposed) error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (!disposed) busy.value = false
  }
}

function toggleEnabled(nextEnabled: boolean) {
  void runMutation(() => service.updateSettings({ enabled: nextEnabled }))
}

function toggleWriteEnabled(nextWriteEnabled: boolean) {
  void runMutation(() => service.updateSettings({ writeEnabled: nextWriteEnabled }))
}

function commitWritesPerMinute() {
  const parsed = Number.parseInt(draftWritesPerMinute.value, 10)
  if (!Number.isFinite(parsed) || parsed < 1 || parsed > 600) {
    draftWritesPerMinute.value = String(cfg.value.maxWritesPerMinute)
    return
  }
  if (parsed === cfg.value.maxWritesPerMinute) return
  void runMutation(() => service.updateSettings({ maxWritesPerMinute: parsed }))
}

function commitWritesPerBatch() {
  const parsed = Number.parseInt(draftWritesPerBatch.value, 10)
  if (!Number.isFinite(parsed) || parsed < 1 || parsed > 2000) {
    draftWritesPerBatch.value = String(cfg.value.maxWritesPerBatch)
    return
  }
  if (parsed === cfg.value.maxWritesPerBatch) return
  void runMutation(() => service.updateSettings({ maxWritesPerBatch: parsed }))
}

function updatePrivacy(nextValue: unknown) {
  if (nextValue !== "sanitized" && nextValue !== "minimal") return
  const privacy: MCPPrivacyMode = nextValue
  if (privacy === cfg.value.privacy) return
  void runMutation(() => service.updateSettings({ privacy }))
}

function rotateToken() {
  void runMutation(() => service.rotateToken())
}

function revokeToken() {
  void runMutation(() => service.revokeToken())
}

async function copyText(kind: "token" | "config", text: string) {
  if (!text) return
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      // The Clipboard API is unavailable on ordinary HTTP LAN pages.
      const field = document.createElement("textarea")
      const previousFocus = document.activeElement
      field.value = text
      field.style.position = "fixed"
      field.style.opacity = "0"
      document.body.appendChild(field)
      try {
        field.select()
        if (!document.execCommand?.("copy")) throw new Error(t("aiSettings.mcp.copyFailed"))
      } finally {
        field.remove()
        if (previousFocus instanceof HTMLElement) previousFocus.focus({ preventScroll: true })
      }
    }
    error.value = ""
    copiedKind.value = kind
    clearCopiedTimer()
    copiedTimer = setTimeout(() => {
      copiedKind.value = null
    }, 2500)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

onMounted(() => {
  void initialize()
})

onBeforeUnmount(() => {
  disposed = true
  clearCopiedTimer()
})
</script>

<template>
  <Card class="gap-2 rounded-xl border border-border bg-card shadow-sm" data-ai-mcp-card>
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 pb-0">
      <span class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary" aria-hidden="true">
        <Plug class="size-4" />
      </span>
      <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
        <span>{{ t('aiSettings.mcp.title') }}</span>
        <SettingsScopeBadge scope="server" />
        <Badge
          :variant="cfg.writeEnabled ? 'default' : 'secondary'"
          data-ai-mcp-readonly-badge
        >
          {{ cfg.writeEnabled ? t('aiSettings.mcp.writeSnapshotBadge') : t('aiSettings.mcp.readOnlyBadge') }}
        </Badge>
      </CardTitle>
    </CardHeader>
    <CardContent class="flex min-w-0 flex-col gap-3 pt-0">
      <p class="text-xs text-muted-foreground">{{ t('aiSettings.mcp.description') }}</p>
      <p v-if="error" role="alert" class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive" data-ai-mcp-error>{{ error }}</p>
      <div v-if="!ready" class="flex justify-end">
        <Button variant="outline" size="sm" @click="initialize">{{ t('aiSettings.retry') }}</Button>
      </div>
      <template v-else>
        <p v-if="remote" class="flex items-center gap-2 rounded-lg border border-border/60 bg-muted/30 px-3 py-2 text-xs text-muted-foreground" data-ai-mcp-remote-readonly>
          <ShieldAlert class="size-4 shrink-0" aria-hidden="true" />
          <span>{{ t('aiSettings.mcp.remoteReadOnly') }}</span>
        </p>
        <p v-if="remote && (!cfg.enabled || !endpointUrl)" class="text-xs text-muted-foreground">{{ t('aiSettings.mcp.lanUnavailable') }}</p>

        <FieldGroup v-if="!remote" class="gap-3">
          <Field orientation="horizontal" class="min-w-0 justify-between rounded-lg border border-border/50 bg-muted/5 p-4">
            <SettingsHint :text="t('aiSettings.mcp.enabledHint')">
              <FieldLabel for="ai-mcp-enabled">{{ t('aiSettings.mcp.enabled') }}</FieldLabel>
            </SettingsHint>
            <Switch
              id="ai-mcp-enabled"
              :model-value="cfg.enabled"
              :disabled="busy || !cfg.canManage"
              data-ai-mcp-enabled
              @update:model-value="toggleEnabled"
            />
          </Field>

          <Field
            v-if="cfg.enabled || cfg.hasToken"
            orientation="horizontal"
            class="min-w-0 justify-between rounded-lg border border-border/50 bg-muted/5 p-4"
          >
            <SettingsHint :text="t('aiSettings.mcp.writeEnabledHint')">
              <FieldLabel for="ai-mcp-write-enabled">{{ t('aiSettings.mcp.writeEnabled') }}</FieldLabel>
            </SettingsHint>
            <Switch
              id="ai-mcp-write-enabled"
              :model-value="cfg.writeEnabled"
              :disabled="busy || !cfg.canManage"
              data-ai-mcp-write-enabled
              @update:model-value="toggleWriteEnabled"
            />
          </Field>

          <div
            v-if="cfg.writeEnabled"
            class="grid grid-cols-1 gap-3 sm:grid-cols-2"
            data-ai-mcp-write-guardrails
          >
            <Field orientation="horizontal" class="min-w-0 justify-between gap-3 rounded-lg border border-border/50 bg-muted/5 p-4">
              <SettingsHint :text="t('aiSettings.mcp.maxWritesPerMinuteHint')">
                <FieldLabel for="ai-mcp-max-writes-minute">{{ t('aiSettings.mcp.maxWritesPerMinute') }}</FieldLabel>
              </SettingsHint>
              <Input
                id="ai-mcp-max-writes-minute"
                v-model="draftWritesPerMinute"
                type="number"
                min="1"
                max="600"
                class="w-24 text-right"
                :disabled="busy || !cfg.canManage"
                data-ai-mcp-max-writes-minute
                @blur="commitWritesPerMinute"
                @keydown.enter.prevent="commitWritesPerMinute"
              />
            </Field>
            <Field orientation="horizontal" class="min-w-0 justify-between gap-3 rounded-lg border border-border/50 bg-muted/5 p-4">
              <SettingsHint :text="t('aiSettings.mcp.maxWritesPerBatchHint')">
                <FieldLabel for="ai-mcp-max-writes-batch">{{ t('aiSettings.mcp.maxWritesPerBatch') }}</FieldLabel>
              </SettingsHint>
              <Input
                id="ai-mcp-max-writes-batch"
                v-model="draftWritesPerBatch"
                type="number"
                min="1"
                max="2000"
                class="w-24 text-right"
                :disabled="busy || !cfg.canManage"
                data-ai-mcp-max-writes-batch
                @blur="commitWritesPerBatch"
                @keydown.enter.prevent="commitWritesPerBatch"
              />
            </Field>
          </div>

          <Field
            v-if="cfg.enabled || cfg.hasToken"
            orientation="horizontal"
            class="flex min-w-0 flex-col items-stretch gap-3 rounded-lg border border-border/50 bg-muted/5 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-4"
          >
            <SettingsHint :text="t('aiSettings.mcp.privacyHint')">
              <FieldLabel for="ai-mcp-privacy">{{ t('aiSettings.mcp.privacy') }}</FieldLabel>
            </SettingsHint>
            <Select
              :model-value="cfg.privacy"
              :disabled="busy || !cfg.canManage"
              @update:model-value="updatePrivacy"
            >
              <SelectTrigger id="ai-mcp-privacy" class="w-full min-w-0 sm:w-52 sm:shrink-0" data-ai-mcp-privacy>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="sanitized">{{ t('aiSettings.mcp.privacySanitized') }}</SelectItem>
                  <SelectItem value="minimal">{{ t('aiSettings.mcp.privacyMinimal') }}</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
        </FieldGroup>

        <section
          v-if="!remote && (cfg.enabled || cfg.hasToken)"
          class="flex min-w-0 flex-col gap-3 rounded-lg border border-border/50 bg-muted/5 p-4"
          data-ai-mcp-token-row
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex min-w-0 flex-col gap-0.5">
              <span class="flex items-center gap-1.5 text-sm font-medium text-foreground">
                <KeyRound class="size-3.5 text-muted-foreground" aria-hidden="true" />
                <span>{{ t('aiSettings.mcp.tokenLabel') }}</span>
              </span>
              <span class="text-xs text-muted-foreground">
                <template v-if="cfg.hasToken">
                  <code class="font-mono">{{ cfg.tokenHint || 'cmcp_••••' }}</code>
                  <template v-if="cfg.tokenSetAt"> · {{ formatTimestamp(cfg.tokenSetAt) }}</template>
                </template>
                <template v-else>{{ t('aiSettings.mcp.tokenMissing') }}</template>
              </span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <Button variant="outline" size="sm" class="min-h-9 rounded-full" :disabled="busy" data-ai-mcp-rotate @click="rotateToken">
                <RefreshCw data-icon="inline-start" aria-hidden="true" />
                {{ cfg.hasToken ? t('aiSettings.mcp.rotateToken') : t('aiSettings.mcp.generateToken') }}
              </Button>
              <Button
                v-if="cfg.hasToken"
                variant="outline"
                size="sm"
                class="min-h-9 rounded-full text-destructive hover:text-destructive"
                :disabled="busy"
                data-ai-mcp-revoke
                @click="revokeToken"
              >
                <Trash2 data-icon="inline-start" aria-hidden="true" />
                {{ t('aiSettings.mcp.revokeToken') }}
              </Button>
            </div>
          </div>

          <div
            v-if="issuedToken"
            class="flex min-w-0 flex-col gap-2 rounded-lg border border-primary/30 bg-primary/5 p-3"
            data-ai-mcp-issued-token
          >
            <p class="text-xs font-medium text-foreground">{{ t('aiSettings.mcp.tokenOnceWarning') }}</p>
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <code class="min-w-0 flex-1 break-all rounded bg-background/80 px-2.5 py-1.5 font-mono text-xs text-foreground">{{ issuedToken }}</code>
              <Button variant="outline" size="sm" class="min-h-9 shrink-0 rounded-full" data-ai-mcp-copy-token @click="copyText('token', issuedToken)">
                <Check v-if="copiedKind === 'token'" data-icon="inline-start" aria-hidden="true" />
                <Copy v-else data-icon="inline-start" aria-hidden="true" />
                {{ copiedKind === 'token' ? t('aiSettings.mcp.copied') : t('aiSettings.mcp.copyToken') }}
              </Button>
            </div>
          </div>
        </section>

        <section
          v-if="cfg.enabled && endpointUrl"
          class="flex min-w-0 flex-col gap-2 rounded-lg border border-border/50 bg-muted/5 p-4"
          data-ai-mcp-config
        >
          <Field v-if="remote">
            <FieldLabel for="mcp-connection-token">{{ t('aiSettings.mcp.connectionToken') }}</FieldLabel>
            <Input id="mcp-connection-token" v-model="suppliedToken" type="password" autocomplete="off" spellcheck="false" />
          </Field>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex min-w-0 flex-col gap-0.5">
              <span class="text-sm font-medium text-foreground">{{ t('aiSettings.mcp.clientConfigTitle') }}</span>
              <span class="break-all font-mono text-xs text-muted-foreground" data-ai-mcp-endpoint>{{ endpointUrl }}</span>
            </div>
            <Button variant="outline" size="sm" class="min-h-9 shrink-0 rounded-full" data-ai-mcp-copy-config :disabled="remote && !suppliedToken.trim()" @click="copyText('config', remote ? configSnippet(suppliedToken.trim()) : previewConfig)">
              <Check v-if="copiedKind === 'config'" data-icon="inline-start" aria-hidden="true" />
              <Copy v-else data-icon="inline-start" aria-hidden="true" />
              {{ copiedKind === 'config' ? t('aiSettings.mcp.copied') : t('aiSettings.mcp.copyConfig') }}
            </Button>
          </div>
          <pre class="max-w-full overflow-x-auto rounded-lg border border-border/50 bg-background/80 p-3 font-mono text-xs leading-relaxed text-foreground"><code>{{ previewConfig }}</code></pre>
        </section>

        <Collapsible v-if="cfg.tools.length > 0" v-model:open="toolsOpen" data-ai-mcp-tools>
          <CollapsibleTrigger as-child>
            <button
              type="button"
              class="group flex min-h-11 w-full items-center justify-between rounded-lg border border-border/50 bg-muted/5 px-4 py-2 text-left text-sm font-medium text-foreground hover:bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <span>{{ t('aiSettings.mcp.toolsCount', { count: cfg.tools.length }) }}</span>
              <ChevronRight class="size-4 shrink-0 text-muted-foreground transition-transform group-data-[state=open]:rotate-90" aria-hidden="true" />
            </button>
          </CollapsibleTrigger>
          <CollapsibleContent>
            <ul class="mt-2 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
              <li
                v-for="tool in cfg.tools"
                :key="tool.name"
                class="flex min-w-0 flex-col gap-0.5 rounded-lg border border-border/40 bg-muted/10 px-3 py-2"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="truncate text-xs font-medium text-foreground">{{ toolLabel(tool.name) }}</span>
                  <Badge
                    v-if="tool.permission === 'snapshot-write'"
                    variant="outline"
                    class="shrink-0 text-[10px]"
                  >
                    {{ t('aiSettings.mcp.toolWriteTag') }}
                  </Badge>
                </div>
                <code class="truncate font-mono text-[11px] text-muted-foreground">{{ tool.name }}</code>
              </li>
            </ul>
          </CollapsibleContent>
        </Collapsible>

        <SettingsMCPSnapshotsPanel v-if="!remote" :can-manage="cfg.canManage" />
      </template>
    </CardContent>
  </Card>
</template>
