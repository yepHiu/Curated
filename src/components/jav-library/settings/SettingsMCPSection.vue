<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Check, ChevronRight, Copy, History, KeyRound, Plug, RefreshCw, ShieldAlert, Trash2 } from "lucide-vue-next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Switch } from "@/components/ui/switch"
import SettingsHint from "./SettingsHint.vue"
import SettingsMCPSnapshotsPanel from "./SettingsMCPSnapshotsPanel.vue"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import { resolveApiBaseUrl } from "@/api/http-client"
import { showRecentSelections } from "@/composables/use-agent-selection"
import { AI_TOOL_I18N_KEYS } from "@/lib/ai-tool-labels"
import { copyTextToClipboard } from "@/lib/clipboard"
import { useMCPService } from "@/services/mcp-service"
import { clampMCPWriteLimit, defaultMCPSettings, MCP_WRITE_LIMIT_MAX, type MCPPrivacyMode, type MCPSettings } from "@/services/contracts/mcp-service"

const props = defineProps<{ connectionOnly?: boolean }>()
const { t, locale } = useI18n()
const service = useMCPService()
const useWebApi = import.meta.env.VITE_USE_WEB_API === "true"

const cfg = ref<MCPSettings>(defaultMCPSettings())
const ready = ref(false)
const busy = ref(false)
const error = ref("")
const issuedToken = ref("")
const suppliedToken = ref("")
const remote = computed(() => props.connectionOnly || !cfg.value.canManage)
const copiedKind = ref<"token" | "config" | null>(null)
let copiedTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false

function clearCopiedTimer() {
  if (copiedTimer !== undefined) clearTimeout(copiedTimer)
  copiedTimer = undefined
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
        [cfg.value.serverName ?? "curated"]: {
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
  const key = AI_TOOL_I18N_KEYS[name]
  return key ? t(key) : name
}

async function initialize() {
  error.value = ""
  try {
    const next = await service.getSettings()
    if (disposed) return
    cfg.value = next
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

function toggleActionsEnabled(nextActionsEnabled: boolean) {
  void runMutation(() => service.updateSettings({ actionsEnabled: nextActionsEnabled }))
}

const availablePacks = computed(() => cfg.value.availablePacks ?? [])
const enabledPackSet = computed(() => new Set(cfg.value.enabledPacks ?? []))

function packLabel(pack: string) {
  // Pack IDs contain dots but each ID is a single translation key.
  return t(`aiSettings.mcp.packs["${pack}"]`)
}

function togglePack(pack: string, enabled: boolean) {
  if (pack === "core.catalog") return
  const next = new Set(enabledPackSet.value)
  next.add("core.catalog")
  if (enabled) next.add(pack)
  else next.delete(pack)
  void runMutation(() => service.updateSettings({ enabledPacks: [...next] }))
}

async function commitWriteLimit(field: "maxWritesPerMinute" | "maxWritesPerBatch", event: Event) {
  const input = event.currentTarget as HTMLInputElement
  const saved = cfg.value[field]
  const value = Number.isFinite(input.valueAsNumber) ? clampMCPWriteLimit(input.valueAsNumber) : saved
  input.value = String(value)
  if (value === saved || busy.value) return
  await runMutation(() => service.updateSettings({ [field]: value }))
  input.value = String(cfg.value[field])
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
  clearCopiedTimer()
  copiedKind.value = null
  try {
    await copyTextToClipboard(text)
    if (disposed) return
    error.value = ""
    copiedKind.value = kind
    copiedTimer = setTimeout(() => {
      copiedKind.value = null
    }, 2500)
  } catch {
    if (!disposed) error.value = t("aiSettings.mcp.copyFailed")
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
  <Card class="gap-2" data-ai-mcp-card>
    <CardHeader class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 pb-0">
      <span class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary" aria-hidden="true">
        <Plug class="size-4" />
      </span>
      <CardTitle class="flex min-w-0 flex-wrap items-center gap-2 text-lg tracking-tight">
        <span>{{ t('aiSettings.mcp.title') }}</span>
        <SettingsScopeBadge scope="server" />
        <Badge
          v-if="cfg.enabled"
          :variant="cfg.writeEnabled ? 'default' : 'secondary'"
          data-ai-mcp-readonly-badge
        >
          {{ cfg.writeEnabled ? t('aiSettings.mcp.writeSnapshotBadge') : t('aiSettings.mcp.readOnlyBadge') }}
        </Badge>
      </CardTitle>
      <Button
        v-if="useWebApi"
        type="button"
        variant="outline"
        size="sm"
        class="h-11 justify-self-start @max-[36rem]/card-header:col-span-2 @min-[36rem]/card-header:col-start-3 @min-[36rem]/card-header:row-start-1 lg:h-8"
        data-recent-references
        @click="showRecentSelections"
      >
        <History aria-hidden="true" />
        {{ t('references.recent') }}
      </Button>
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

          <Field
            orientation="horizontal"
            class="min-w-0 justify-between rounded-lg border border-border/50 bg-muted/5 p-4"
          >
            <SettingsHint :text="t('aiSettings.mcp.actionsEnabledHint')">
              <FieldLabel for="ai-mcp-actions-enabled">{{ t('aiSettings.mcp.actionsEnabled') }}</FieldLabel>
            </SettingsHint>
            <Switch
              id="ai-mcp-actions-enabled"
              :model-value="cfg.actionsEnabled"
              :disabled="busy || !cfg.canManage"
              data-ai-mcp-actions-enabled
              @update:model-value="toggleActionsEnabled"
            />
          </Field>

          <section
            v-if="availablePacks.length > 0"
            class="flex min-w-0 flex-col gap-2.5 rounded-lg border border-border/50 bg-muted/5 p-4"
            data-ai-mcp-packs
          >
            <SettingsHint :text="t('aiSettings.mcp.packsHint')">
              <span class="text-sm font-medium text-foreground">{{ t('aiSettings.mcp.packsTitle') }}</span>
            </SettingsHint>
            <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <div
                v-for="pack in availablePacks"
                :key="pack"
                class="flex min-w-0 items-center justify-between gap-2 rounded-lg border border-border/40 bg-background/60 px-3 py-2"
              >
                <div class="flex min-w-0 flex-col">
                  <span class="truncate text-xs font-medium text-foreground">{{ packLabel(pack) }}</span>
                  <code class="truncate font-mono text-[10px] text-muted-foreground">{{ pack }}</code>
                </div>
                <Badge v-if="pack === 'core.catalog'" variant="secondary" class="shrink-0 text-[10px]">
                  {{ t('aiSettings.mcp.packLocked') }}
                </Badge>
                <Switch
                  v-else
                  :model-value="enabledPackSet.has(pack)"
                  :disabled="busy || !cfg.canManage"
                  :data-ai-mcp-pack="pack"
                  @update:model-value="togglePack(pack, $event)"
                />
              </div>
            </div>
          </section>

          <div
            v-if="cfg.enabled && cfg.writeEnabled"
            class="grid grid-cols-1 gap-3 sm:grid-cols-2"
            data-ai-mcp-write-guardrails
          >
            <Field orientation="horizontal" class="min-h-12 min-w-0 justify-between gap-3 rounded-lg border border-border/50 bg-muted/5 px-4 py-1.5">
              <SettingsHint :text="t('aiSettings.mcp.maxWritesPerMinuteHint')">
                <FieldLabel for="ai-mcp-max-writes-minute">{{ t('aiSettings.mcp.maxWritesPerMinute') }}</FieldLabel>
              </SettingsHint>
              <Input
                id="ai-mcp-max-writes-minute"
                :model-value="cfg.maxWritesPerMinute"
                type="number"
                min="1"
                :max="MCP_WRITE_LIMIT_MAX"
                class="write-limit-input h-8 min-h-8 w-24 py-1 text-right"
                :disabled="busy || !cfg.canManage"
                data-ai-mcp-max-writes-minute
                @blur="commitWriteLimit('maxWritesPerMinute', $event)"
                @keydown.enter.prevent="commitWriteLimit('maxWritesPerMinute', $event)"
              />
            </Field>
            <Field orientation="horizontal" class="min-h-12 min-w-0 justify-between gap-3 rounded-lg border border-border/50 bg-muted/5 px-4 py-1.5">
              <SettingsHint :text="t('aiSettings.mcp.maxWritesPerBatchHint')">
                <FieldLabel for="ai-mcp-max-writes-batch">{{ t('aiSettings.mcp.maxWritesPerBatch') }}</FieldLabel>
              </SettingsHint>
              <Input
                id="ai-mcp-max-writes-batch"
                :model-value="cfg.maxWritesPerBatch"
                type="number"
                min="1"
                :max="MCP_WRITE_LIMIT_MAX"
                class="write-limit-input h-8 min-h-8 w-24 py-1 text-right"
                :disabled="busy || !cfg.canManage"
                data-ai-mcp-max-writes-batch
                @blur="commitWriteLimit('maxWritesPerBatch', $event)"
                @keydown.enter.prevent="commitWriteLimit('maxWritesPerBatch', $event)"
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

        <Dialog v-if="cfg.tools.length > 0">
          <DialogTrigger as-child>
            <button
              type="button"
              data-ai-mcp-tools
              data-settings-comfortable-control
              class="flex min-h-12 w-full items-center justify-between rounded-lg border border-border/50 bg-muted/5 px-4 py-2 text-left text-sm font-medium text-foreground hover:bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <span>{{ t('aiSettings.mcp.toolsCount', { count: cfg.tools.length }) }}</span>
              <ChevronRight class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            </button>
          </DialogTrigger>
          <DialogContent class="flex min-h-[min(28rem,85dvh)] max-h-[85dvh] flex-col sm:max-w-2xl" :aria-describedby="undefined">
            <DialogHeader class="pr-6">
              <DialogTitle>{{ t('aiSettings.mcp.toolsCount', { count: cfg.tools.length }) }}</DialogTitle>
            </DialogHeader>
            <ul class="grid min-h-0 grid-cols-1 gap-1.5 overflow-y-auto sm:grid-cols-2">
              <li
                v-for="tool in cfg.tools"
                :key="tool.name"
                class="flex min-w-0 flex-col gap-0.5 rounded-lg border border-border/40 bg-muted/10 px-3 py-2"
              >
                <div class="flex items-center justify-between gap-2">
                  <span class="min-w-0 break-words text-xs font-medium text-foreground">{{ toolLabel(tool.name) }}</span>
                  <Badge
                    v-if="tool.permission === 'snapshot-write'"
                    variant="outline"
                    class="shrink-0 text-[10px]"
                  >
                    {{ t('aiSettings.mcp.toolWriteTag') }}
                  </Badge>
                  <Badge
                    v-else-if="tool.permission === 'action'"
                    variant="destructive"
                    class="shrink-0 text-[10px]"
                  >
                    {{ t('aiSettings.mcp.toolActionTag') }}
                  </Badge>
                </div>
                <div class="flex items-center justify-between gap-2">
                  <code class="break-all font-mono text-[11px] text-muted-foreground">{{ tool.name }}</code>
                  <span v-if="tool.pack" class="shrink-0 font-mono text-[10px] text-muted-foreground/80">{{ tool.pack }}</span>
                </div>
              </li>
            </ul>
          </DialogContent>
        </Dialog>

        <SettingsMCPSnapshotsPanel v-if="!remote" :can-manage="cfg.canManage" />
      </template>
    </CardContent>
  </Card>
</template>

<style scoped>
.write-limit-input {
  appearance: textfield;
}

.write-limit-input::-webkit-inner-spin-button,
.write-limit-input::-webkit-outer-spin-button {
  appearance: none;
  margin: 0;
}
</style>
