<script setup lang="ts">
import AgentSelectionButton from "@/components/jav-library/AgentSelectionButton.vue"
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Heart, HeartOff, Sparkles, Tag, Trash2 } from "lucide-vue-next"
import BatchActionToolbar from "@/components/jav-library/BatchActionToolbar.vue"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"

const props = defineProps<{
  kind: "photos" | "comics"
  canOrganize?: boolean
  selectedCount: number
  totalCount: number
  operationBusy: boolean
}>()

const emit = defineEmits<{
  copyAgent: []
  organize: []
  clearSelection: []
  addFavorite: []
  removeFavorite: []
  addTag: [tag: string]
  deleteSelection: []
}>()

const { t } = useI18n()

const disabled = computed(() => props.selectedCount === 0 || props.operationBusy)

function label(key: string, values?: Record<string, number>) {
  return values ? t(`${props.kind}.${key}`, values) : t(`${props.kind}.${key}`)
}

function testId(action: string) {
  return { [`data-${props.kind === "photos" ? "photo" : "comic"}-batch-${action}`]: "" }
}

const actions = [
  { id: "add-favorite", key: "batchAddFavorite", icon: Heart, run: () => emit("addFavorite") },
  { id: "remove-favorite", key: "batchRemoveFavorite", icon: HeartOff, run: () => emit("removeFavorite") },
  { id: "open-tag", key: "batchAddTag", icon: Tag, run: () => openTagDialog() },
  { id: "open-delete", key: "batchDelete", icon: Trash2, run: () => { dialog.value = "delete" } },
]

const dialog = ref<"tag" | "delete" | null>(null)
const tagDraft = ref("")
const tagError = ref("")

/** 打开批量追加标签对话框并清空上次草稿。 */
function openTagDialog() {
  tagDraft.value = ""
  tagError.value = ""
  dialog.value = "tag"
}

/** 校验标签后交给父级写入所选写真集。 */
function submitTagDialog() {
  const tag = tagDraft.value.trim()
  if (!tag) {
    tagError.value = label("batchTagRequired")
    return
  }
  dialog.value = null
  emit("addTag", tag)
}

/** 确认后删除所选写真集索引。 */
function confirmDelete() {
  dialog.value = null
  emit("deleteSelection")
}
</script>

<template>
  <BatchActionToolbar
    compact-actions
    :label="label('batchToolbarAria')"
    :selection="t('bookBrowser.selectedCount', { selected: selectedCount, total: totalCount })"
    :clear-label="label('batchClearSelection')"
    :disabled="disabled"
    @clear-selection="emit('clearSelection')"
  >
    <AgentSelectionButton :disabled="disabled" @click="emit('copyAgent')" />
    <Button
      v-if="canOrganize"
      variant="ghost"
      size="sm"
      v-bind="testId('organize')"
      :disabled="disabled"
      @click="emit('organize')"
    >
      <Sparkles aria-hidden="true" />
      {{ t('topics.action') }}
    </Button>
    <Button
      v-for="action in actions"
      :key="action.id"
      type="button"
      variant="ghost"
      size="sm"
      :class="action.id === 'open-delete' && 'text-destructive hover:bg-destructive/10 hover:text-destructive'"
      v-bind="testId(action.id)"
      :disabled="disabled"
      @click="action.run"
    >
      <component :is="action.icon" aria-hidden="true" />
      {{ label(action.key) }}
    </Button>
  </BatchActionToolbar>

  <Dialog :open="dialog !== null" @update:open="dialog = $event ? dialog : null">
    <DialogContent :class="['rounded-3xl border-border/70', dialog === 'tag' ? 'sm:max-w-lg' : 'sm:max-w-md']">
      <DialogHeader>
        <DialogTitle>{{ label(dialog === "tag" ? "batchTagDialogTitle" : "batchDeleteConfirmTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ label(dialog === "tag" ? "batchTagDialogDesc" : "batchDeleteConfirmDesc", { n: selectedCount }) }}
        </DialogDescription>
      </DialogHeader>
      <div v-if="dialog === 'tag'" class="grid gap-2 py-2">
        <p
          v-if="tagError"
          class="text-sm text-destructive"
        >
          {{ tagError }}
        </p>
        <Input
          v-model="tagDraft"
          class="rounded-xl"
          v-bind="testId('tag-input')"
          :placeholder="label('batchTagPlaceholder')"
          autocomplete="off"
        />
      </div>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" class="rounded-2xl">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button
          type="button"
          :variant="dialog === 'tag' ? 'default' : 'destructive'"
          class="rounded-2xl"
          v-bind="testId(dialog === 'tag' ? 'submit-tag' : 'confirm-delete')"
          @click="dialog === 'tag' ? submitTagDialog() : confirmDelete()"
        >
          {{ label(dialog === "tag" ? "batchTagSubmit" : "batchDeleteConfirmAction") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
