<script setup lang="ts">
import { computed, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Copy, Pencil, Plus, Server, Trash2 } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { useLibraryService } from "@/services/library-service"
import { aiProfile, type AIProfile } from "@/lib/ai-provider-profiles"
import SettingsScopeBadge from "./SettingsScopeBadge.vue"
import SettingsAIModelEditor from "./SettingsAIModelEditor.vue"

defineProps<{ useWebApi: boolean }>()
const emit = defineEmits<{ tested: [] }>()
const { t, locale } = useI18n()
const library = useLibraryService()
const profiles = computed(() => {
  const active = library.aiProvider.value
  if (!active.baseUrl && !active.model && !active.apiKey && !active.alternatives?.length) return []
  return [aiProfile(active), ...(active.alternatives ?? []).map(aiProfile)]
})
// A legacy setup may contain just a URL or a key. Complete it before offering switches.
const incomplete = computed(() => profiles.value.some(item => !item.model || !item.baseUrl))
const editor = ref<{ index: number; initial: AIProfile } | null>(null)
const removing = ref<number | null>(null)
const saving = ref(false)
const error = ref("")
function edit(index: number, copy = false) {
  removing.value = null
  error.value = ""
  const initial = aiProfile(profiles.value[index] ?? (profiles.value.length ? undefined : library.aiProvider.value))
  if (copy) initial.name = ""
  editor.value = { index: copy ? -1 : index, initial }
}
function reset() {
  removing.value = null
  editor.value = null
  error.value = ""
  if (!profiles.value.length) edit(-1)
}
watch(profiles, (next, previous) => {
  if (!saving.value && JSON.stringify(next) !== JSON.stringify(previous)) reset()
}, { immediate: true })

async function persist(next: AIProfile[]) {
  if (saving.value) return
  saving.value = true
  error.value = ""
  const [active = aiProfile(), ...alternatives] = next
  try {
    await library.setAIProvider({ name: active.name, baseUrl: active.baseUrl, apiKey: active.apiKey,
      model: active.model, contextWindow: active.contextWindow, alternatives })
    reset()
  } catch (err) {
    error.value = (err as Error).message
  } finally { saving.value = false }
}
function save(profile: AIProfile, activate: boolean) {
  if (!editor.value) return
  const index = editor.value.index
  const next = profiles.value.filter((_, i) => i !== index)
  if (activate) next.unshift(profile)
  else if (index < 0) next.push(profile)
  else next.splice(index, 0, profile)
  void persist(next)
}
function activate(profile: AIProfile) {
  void persist([profile, ...profiles.value.filter(item => item !== profile)])
}
</script>

<template>
  <Card class="min-w-0 gap-4" data-ai-provider-card>
    <CardHeader class="flex flex-row flex-wrap items-center gap-2.5 pb-0">
      <span class="flex size-9 items-center justify-center rounded-lg border border-primary/25 bg-primary/10 text-primary"><Server class="size-4" /></span>
      <CardTitle class="flex flex-1 flex-wrap items-center gap-2 text-lg tracking-tight">
        {{ t('aiSettings.provider') }} <SettingsScopeBadge scope="server" />
      </CardTitle>
      <Button v-if="!editor && !incomplete" size="sm" variant="outline" :disabled="saving" data-ai-add @click="edit(-1)"><Plus />{{ t('aiModels.add') }}</Button>
    </CardHeader>
    <CardContent class="flex min-w-0 flex-col gap-3">
      <SettingsAIModelEditor v-if="editor" :initial="editor.initial" :editing="editor.index >= 0" :can-activate="editor.index !== 0 && profiles.length > 0 && !incomplete"
        :can-cancel="profiles.length > 0" :saving="saving" :use-web-api="useWebApi" @cancel="reset" @save="save" @tested="emit('tested')" />
      <template v-else>
        <p class="text-sm text-muted-foreground">{{ t('aiModels.scope') }}</p>
        <ul class="flex flex-col gap-2">
          <li v-for="(profile, index) in profiles" :key="index" class="flex min-w-0 flex-wrap items-center gap-3 rounded-xl border p-3.5" :class="index === 0 ? 'border-primary/35 bg-primary/5' : 'border-border/60'" :data-ai-profile="index">
            <div class="min-w-0 flex-1 basis-52">
              <div class="flex items-center gap-2">
                <span class="truncate text-sm font-semibold" :title="profile.name || profile.model">{{ profile.name || profile.model || t('aiModels.incomplete') }}</span>
                <Badge v-if="index === 0" :variant="profile.model && profile.baseUrl ? 'success' : 'warning'">{{ t(profile.model && profile.baseUrl ? 'aiModels.active' : 'aiModels.incomplete') }}</Badge>
              </div>
              <p class="mt-1 truncate text-xs text-muted-foreground" :title="profile.baseUrl">
                <template v-if="profile.name">{{ profile.model }} · </template>{{ profile.baseUrl }} · {{ profile.contextWindow.toLocaleString(locale) }} tokens
              </p>
            </div>
            <div v-if="removing === index" class="ml-auto flex flex-wrap items-center gap-2 text-sm">
              {{ t('aiModels.confirmRemove') }}
              <Button size="sm" variant="ghost" :disabled="saving" @click="removing = null">{{ t('common.cancel') }}</Button>
              <Button size="sm" variant="destructive" :disabled="saving" data-ai-remove-confirm @click="persist(profiles.filter((_, i) => i !== index))">{{ t('common.remove') }}</Button>
            </div>
            <div v-else class="ml-auto flex items-center gap-1">
              <Button v-if="index > 0 && !incomplete" size="sm" variant="outline" :disabled="saving" data-ai-activate @click="activate(profile)">{{ t('aiModels.activate') }}</Button>
              <Button size="icon-sm" variant="ghost" :disabled="saving" :title="t('aiModels.edit')" :aria-label="t('aiModels.edit')" data-ai-edit @click="edit(index)"><Pencil /></Button>
              <Button v-if="!incomplete" size="icon-sm" variant="ghost" :disabled="saving" :title="t('aiModels.duplicate')" :aria-label="t('aiModels.duplicate')" data-ai-copy @click="edit(index, true)"><Copy /></Button>
              <Button v-if="index || profiles.length === 1" size="icon-sm" variant="ghost" :disabled="saving" :title="t('common.remove')" :aria-label="t('common.remove')" data-ai-remove @click="removing = index"><Trash2 /></Button>
            </div>
          </li>
        </ul>
      </template>
      <p v-if="error" role="alert" class="text-sm break-words text-destructive" data-ai-provider-save-status>{{ t('aiModels.saveFailed', { message: error }) }}</p>
    </CardContent>
  </Card>
</template>
