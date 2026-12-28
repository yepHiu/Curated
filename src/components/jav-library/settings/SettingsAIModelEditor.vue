<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { ChevronRight, Eye, EyeOff, Loader2, RefreshCw, Unplug } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from "@/components/ui/select"
import { useLibraryService } from "@/services/library-service"
import { AI_SERVICES, aiBaseUrl, aiOrigin, type AIProfile } from "@/lib/ai-provider-profiles"
import { AI_CONTEXT_PRESETS, DEFAULT_AI_CONTEXT_WINDOW, MIN_AI_CONTEXT_WINDOW, MAX_AI_CONTEXT_WINDOW, validAIContextWindow } from "@/lib/ai-context-presets"

const props = defineProps<{
  initial: AIProfile
  canActivate: boolean
  saving: boolean
  saveError?: string
  useWebApi: boolean
}>()
const emit = defineEmits<{ cancel: []; save: [profile: AIProfile, activate: boolean]; tested: []; busyChange: [busy: boolean] }>()
const library = useLibraryService()
const { t, locale } = useI18n()
const draft = ref({ ...props.initial })
const base = computed(() => aiBaseUrl(draft.value.baseUrl))
const origin = computed(() => aiOrigin(base.value))
const service = computed(() => AI_SERVICES.find(option => option.baseUrl === base.value))
const showKey = ref(false)
const keyCleared = ref(false)
const contextPreset = ref("custom")
const reference = computed(() => AI_CONTEXT_PRESETS.find(item => item.id === contextPreset.value))
const validContext = computed(() => validAIContextWindow(Number(draft.value.contextWindow)))
const ready = computed(() => !!origin.value && !!draft.value.model.trim() && validContext.value)
const testing = ref(false)
const fetching = ref(false)
const localBusy = computed(() => testing.value || fetching.value)
const busy = computed(() => props.saving || localBusy.value)
watch(localBusy, value => emit("busyChange", value))
const probe = ref<{ ok: boolean; text: string } | null>(null)
const models = ref<string[]>([])
const filter = ref("")
const catalogOpen = ref(false)
const catalogError = ref("")
const matches = computed(() => models.value.filter(id => id.toLowerCase().includes(filter.value.trim().toLowerCase())))
const profile = computed(() => ({ ...draft.value, name: draft.value.name.trim(), baseUrl: base.value,
  model: draft.value.model.trim(), apiKey: draft.value.apiKey.trim(), contextWindow: Number(draft.value.contextWindow) }))

function chooseService(value: unknown) {
  const option = AI_SERVICES.find(item => item.name === value)
  if (option === service.value) return
  draft.value.baseUrl = option?.baseUrl ?? ""
  draft.value.model = ""
  draft.value.contextWindow = DEFAULT_AI_CONTEXT_WINDOW
  contextPreset.value = "custom"
  showKey.value = false
}
// Never carry an existing credential over to another origin, including a pasted URL.
watch(origin, (next, old) => {
  if (next !== old && draft.value.apiKey) {
    draft.value.apiKey = ""
    showKey.value = false
    keyCleared.value = true
  }
}, { flush: "sync" })
watch([base, () => draft.value.apiKey], () => {
  if (draft.value.apiKey) keyCleared.value = false
  models.value = []
  catalogOpen.value = false
  catalogError.value = ""
})
watch(profile, () => { probe.value = null })
watch(() => draft.value.contextWindow, value => {
  if (reference.value?.tokens !== Number(value)) contextPreset.value = "custom"
})
function setCapacity(value: unknown) {
  contextPreset.value = String(value)
  if (reference.value) draft.value.contextWindow = reference.value.tokens
}
async function discover() {
  if (!origin.value || busy.value) return
  fetching.value = true
  catalogError.value = ""
  filter.value = ""
  try {
    const result = await library.listAIModels({ baseUrl: base.value, apiKey: profile.value.apiKey })
    models.value = result.models ?? []
    catalogOpen.value = models.value.length > 0
    if (!catalogOpen.value) {
      const code = result.errorCode
      catalogError.value = code && ["network", "authentication", "rate_limit"].includes(code)
        ? t('aiSettings.runErrors.' + code) : t('aiModels.manual')
    }
  } catch { catalogError.value = t('aiModels.manual') }
  finally { fetching.value = false }
}
async function test() {
  if (!ready.value || busy.value) return
  testing.value = true
  probe.value = null
  try {
    const result = await library.testAIProvider(profile.value)
    probe.value = { ok: result.ok, text: result.ok ? t('settings.experimentalTestOk', { ms: result.latencyMs })
      : t('settings.experimentalTestFail', { message: result.message ?? '' }) }
    emit('tested')
  } catch (err) {
    probe.value = { ok: false, text: t('settings.experimentalTestFail', { message: (err as Error).message }) }
  } finally { testing.value = false }
}
</script>

<template>
  <div class="flex min-h-0 min-w-0 flex-1 flex-col gap-4" data-ai-model-editor>
    <div class="-mx-1 flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-1 py-0.5">
      <FieldGroup class="gap-4">
        <div class="grid min-w-0 gap-4 @lg/field-group:grid-cols-2">
          <Field class="min-w-0 gap-2">
            <FieldLabel for="ai-service">{{ t('aiModels.service') }}</FieldLabel>
            <Select :model-value="service?.name ?? 'custom'" :disabled="busy" @update:model-value="chooseService">
              <SelectTrigger id="ai-service" class="w-full rounded-xl data-[size=default]:h-10"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectGroup><SelectItem value="custom">{{ t('aiModels.custom') }}</SelectItem></SelectGroup>
                <SelectGroup v-for="local in [false, true]" :key="String(local)">
                  <SelectLabel>{{ t(local ? 'aiModels.local' : 'aiModels.cloud') }}</SelectLabel>
                  <SelectItem v-for="option in AI_SERVICES.filter(item => !!item.local === local)" :key="option.name" :value="option.name">{{ option.name }}</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <Field class="min-w-0 gap-2">
            <FieldLabel for="ai-name">{{ t('aiModels.name') }}</FieldLabel>
            <Input id="ai-name" v-model="draft.name" :placeholder="t('aiModels.nameHint')" autocomplete="off" :disabled="busy" />
          </Field>
        </div>
        <Field class="min-w-0 gap-2">
          <FieldLabel for="ai-base">{{ t('settings.experimentalBaseUrl') }}</FieldLabel>
          <Input id="ai-base" v-model="draft.baseUrl" :placeholder="t('settings.experimentalBaseUrlPlaceholder')" :aria-invalid="!!base && !origin" autocomplete="off" autocapitalize="off" spellcheck="false" :disabled="busy" />
          <p v-if="base && !origin" role="alert" class="text-xs text-destructive">{{ t('aiModels.invalidUrl') }}</p>
          <p v-else-if="origin" class="break-all font-mono text-xs text-muted-foreground">POST {{ base }}/chat/completions</p>
        </Field>
        <Field class="gap-2">
          <FieldLabel for="ai-key">{{ t('settings.experimentalApiKey') }}</FieldLabel>
          <div class="relative">
            <Input id="ai-key" v-model="draft.apiKey" class="pr-12" :type="showKey ? 'text' : 'password'" :placeholder="t('settings.experimentalApiKeyPlaceholder')" autocomplete="new-password" spellcheck="false" :disabled="busy" />
            <Button type="button" class="absolute top-1/2 right-1 -translate-y-1/2" size="icon-sm" variant="ghost" :disabled="busy" :aria-label="t(showKey ? 'subtitles.hideKey' : 'subtitles.showKey')" :aria-pressed="showKey" @click="showKey = !showKey"><EyeOff v-if="showKey" /><Eye v-else /></Button>
          </div>
          <p v-if="keyCleared" role="status" class="text-xs text-muted-foreground">{{ t('aiModels.keyCleared') }}</p>
        </Field>
        <Field class="min-w-0 gap-2">
          <FieldLabel for="ai-model">{{ t('aiModels.model') }}</FieldLabel>
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <Input id="ai-model" v-model="draft.model" class="flex-1 basis-32" :placeholder="t('settings.experimentalModelPlaceholder')" autocomplete="off" spellcheck="false" :disabled="busy" />
            <Button type="button" size="sm" variant="outline" :disabled="busy || !origin" data-ai-discover @click="discover"><RefreshCw :class="{ 'motion-safe:animate-spin': fetching }" />{{ t('aiModels.fetch') }}</Button>
          </div>
          <div v-if="service?.models.length && !models.length" class="flex flex-wrap gap-2">
            <Button v-for="id in service.models" :key="id" type="button" variant="secondary" class="h-7 text-xs" size="sm" :disabled="busy" @click="draft.model = id">{{ id }}</Button>
          </div>
          <p v-if="catalogError" role="status" class="text-xs text-muted-foreground">{{ catalogError }}</p>
          <Button v-if="models.length" type="button" variant="link" size="sm" class="justify-start px-0" :aria-expanded="catalogOpen" @click="catalogOpen = !catalogOpen">{{ t('aiModels.available', { count: models.length }) }}<ChevronRight :class="{ 'rotate-90': catalogOpen }" /></Button>
          <div v-if="catalogOpen" class="flex min-w-0 flex-col gap-1 rounded-xl border p-2">
            <Input v-model="filter" type="search" :placeholder="t('aiModels.search')" :aria-label="t('aiModels.search')" data-ai-filter />
            <ul class="min-w-0 max-h-44 overflow-y-auto overscroll-contain">
              <li v-for="id in matches" :key="id"><Button type="button" variant="ghost" class="w-full justify-start rounded-md" :disabled="busy" data-ai-option @click="draft.model = id; catalogOpen = false"><span class="truncate" :title="id">{{ id }}</span></Button></li>
            </ul>
            <p v-if="!matches.length" class="px-2 text-sm text-muted-foreground">{{ t('aiModels.noMatches') }}</p>
          </div>
        </Field>
        <details class="group/capacity rounded-xl border border-border/60 p-3">
          <summary class="flex cursor-pointer list-none items-center gap-2 text-sm font-medium"><ChevronRight class="size-4 group-open/capacity:rotate-90" />{{ t('aiSettings.contextWindow') }}<span class="ml-auto text-muted-foreground">{{ Number(draft.contextWindow).toLocaleString(locale) }}</span></summary>
          <p class="mt-3 text-xs text-muted-foreground">{{ t('aiSettings.contextHint') }}</p>
          <div class="mt-3 grid min-w-0 gap-3 @lg/field-group:grid-cols-2">
            <Field class="min-w-0 gap-2">
              <FieldLabel for="ai-context-preset">{{ t('aiSettings.contextPreset') }}</FieldLabel>
              <Select :model-value="contextPreset" :disabled="busy" @update:model-value="setCapacity">
                <SelectTrigger id="ai-context-preset" class="w-full rounded-xl data-[size=default]:h-10"><SelectValue /></SelectTrigger>
                <SelectContent><SelectGroup>
                  <SelectItem value="custom">{{ t('aiSettings.contextCustom') }}</SelectItem>
                  <SelectItem v-for="item in AI_CONTEXT_PRESETS" :key="item.id" :value="item.id">{{ item.label }} · {{ item.tokens.toLocaleString(locale) }}</SelectItem>
                </SelectGroup></SelectContent>
              </Select>
              <a v-if="reference" :href="reference.source" target="_blank" rel="noopener noreferrer" class="text-xs underline underline-offset-4">{{ t('aiSettings.contextSource') }}</a>
            </Field>
            <Field class="min-w-0 gap-2">
              <FieldLabel for="ai-context-window">{{ t('aiSettings.contextWindow') }}</FieldLabel>
              <Input id="ai-context-window" v-model="draft.contextWindow" type="number" :min="MIN_AI_CONTEXT_WINDOW" :max="MAX_AI_CONTEXT_WINDOW" :step="1" :disabled="busy" :aria-invalid="!validContext" />
            </Field>
          </div>
        </details>
        <p v-if="!validContext" role="alert" class="text-sm text-destructive">{{ t('aiSettings.contextInvalid', { min: MIN_AI_CONTEXT_WINDOW.toLocaleString(locale), max: MAX_AI_CONTEXT_WINDOW.toLocaleString(locale) }) }}</p>
      </FieldGroup>
      <p class="text-xs leading-relaxed text-muted-foreground">{{ t(useWebApi ? 'aiSettings.providerHint' : 'aiModels.mock') }}</p>
      <p v-if="probe" :role="probe.ok ? 'status' : 'alert'" data-ai-provider-test-result class="break-words text-sm" :class="probe.ok ? 'text-success' : 'text-destructive'">{{ probe.text }}</p>
      <p v-if="saveError" role="alert" class="break-words text-sm text-destructive" data-ai-provider-save-status>{{ t('aiModels.saveFailed', { message: saveError }) }}</p>
    </div>
    <div class="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-border/50 pt-4">
      <Button type="button" variant="outline" size="sm" class="mr-auto" :disabled="busy || !ready" data-ai-provider-test @click="test"><Loader2 v-if="testing" class="motion-safe:animate-spin" /><Unplug v-else />{{ t(testing ? 'settings.experimentalTestTesting' : 'settings.experimentalTest') }}</Button>
      <Button type="button" variant="ghost" size="sm" :disabled="busy" data-ai-cancel @click="emit('cancel')">{{ t('common.cancel') }}</Button>
      <Button type="button" :variant="canActivate ? 'outline' : 'default'" size="sm" :disabled="busy || !ready" data-ai-save @click="emit('save', profile, false)">{{ t(canActivate ? 'common.save' : 'aiModels.saveActive') }}</Button>
      <Button v-if="canActivate" type="button" size="sm" :disabled="busy || !ready" data-ai-save-active @click="emit('save', profile, true)">{{ t('aiModels.saveActive') }}</Button>
    </div>
  </div>
</template>
