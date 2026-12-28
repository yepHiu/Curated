<script setup lang="ts">
import AgentSelectionButton from "@/components/jav-library/AgentSelectionButton.vue"
import { useFocusWithin } from "@vueuse/core"
import { computed, nextTick, ref, useId, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Copy, Heart, HeartOff, RefreshCw, RotateCcw, Sparkles, Tag, Trash2 } from "lucide-vue-next"
import type { LibraryMode } from "@/domain/library/types"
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
import { useUserTagSuggestKeyboard } from "@/composables/use-user-tag-suggest-keyboard"
import { filterUserTagSuggestions } from "@/lib/user-tag-suggestions"
import { useAIPermissions } from "@/lib/ai-permissions"
import { useTagOrganization } from "@/composables/use-tag-organization"

const props = withDefaults(
  defineProps<{
    mode: LibraryMode
    selectedCount: number
    useWebApi: boolean
    scrapeProgress: { current: number; total: number } | null
    scrapeBusy: boolean
    operationBusy: boolean
    userTagSuggestions?: readonly string[]
  }>(),
  {
    userTagSuggestions: () => [],
  },
)

const emit = defineEmits<{
  copyAgent: []
  clearSelection: []
  copyCodes: []
  addFavorite: []
  removeFavorite: []
  addUserTag: [tag: string]
  refreshMetadata: []
  organizeTags: []
  moveToTrash: []
  restore: []
  permanentDelete: []
}>()

const { t } = useI18n()
const { writeEnabled: aiEnabled } = useAIPermissions()
const tagOrganization = useTagOrganization()

const disabled = computed(() => props.selectedCount === 0 || props.operationBusy || props.scrapeBusy)

const refreshConfirmOpen = ref(false)
const trashConfirmOpen = ref(false)
const permanentConfirmOpen = ref(false)
const restoreConfirmOpen = ref(false)
const tagDialogOpen = ref(false)
const tagDraft = ref("")
const tagError = ref("")
const tagInputRef = ref<{ focus?: () => void; $el?: { focus?: () => void } } | null>(null)
const tagSuggestRootRef = ref<HTMLElement | null>(null)
const tagSuggestListRef = ref<HTMLElement | null>(null)
const tagSuggestDomId = useId()
const { focused: tagSuggestFocused } = useFocusWithin(tagSuggestRootRef)

const filteredTagSuggestions = computed(() =>
  filterUserTagSuggestions(props.userTagSuggestions, tagDraft.value, [], { limit: 10 }),
)

const showTagSuggestions = computed(
  () =>
    tagDialogOpen.value &&
    tagSuggestFocused.value &&
    tagDraft.value.trim() !== "" &&
    filteredTagSuggestions.value.length > 0,
)

function focusTagInput() {
  const target = tagInputRef.value
  if (typeof target?.focus === "function") {
    target.focus()
    return
  }
  if (typeof target?.$el?.focus === "function") {
    target.$el.focus()
  }
}

watch(tagDialogOpen, (open) => {
  if (!open) {
    tagDraft.value = ""
    tagError.value = ""
    return
  }
  void nextTick(() => focusTagInput())
})

function openTagDialog() {
  tagError.value = ""
  tagDraft.value = ""
  tagDialogOpen.value = true
}

function submitTagDialog(raw?: unknown) {
  const tag = typeof raw === "string" ? raw.trim() : tagDraft.value.trim()
  if (!tag) {
    tagError.value = t("library.batchTagRequired")
    return
  }
  tagDialogOpen.value = false
  emit("addUserTag", tag)
}

function pickTagSuggestion(tag: string) {
  submitTagDialog(tag)
}

const { highlightIndex, onTagSuggestKeydown } = useUserTagSuggestKeyboard({
  showSuggestions: showTagSuggestions,
  suggestions: filteredTagSuggestions,
  listRootRef: tagSuggestListRef,
  commitTag: (tag) => submitTagDialog(tag),
  commitDraft: () => submitTagDialog(),
})
</script>

<template>
  <BatchActionToolbar
    :compact-actions="mode !== 'trash'"
    class="mr-16 @min-[40rem]/movies:mx-17 @min-[70rem]/movies:mx-38 @min-[70rem]/movies:gap-x-1"
    :label="t('library.batchToolbarAria')"
    :selection="t('library.batchSelected', { n: selectedCount })"
    :clear-label="t('library.batchClearSelection')"
    :disabled="disabled"
    @clear-selection="emit('clearSelection')"
  >
    <AgentSelectionButton :disabled="disabled" @click="emit('copyAgent')" />
    <Button
      type="button"
      variant="ghost"
      size="sm"
      :disabled="disabled"
      @click="emit('copyCodes')"
    >
      <Copy aria-hidden="true" />
      {{ t("library.batchCopyCodes") }}
    </Button>
    <template v-if="mode === 'trash'">
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="disabled"
        @click="restoreConfirmOpen = true"
      >
        <RotateCcw aria-hidden="true" />
        {{ t("library.batchRestore") }}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="disabled"
        class="text-destructive hover:bg-destructive/10 hover:text-destructive"
        @click="permanentConfirmOpen = true"
      >
        <Trash2 aria-hidden="true" />
        {{ t("library.batchDeletePermanently") }}
      </Button>
    </template>
    <template v-else>
      <Button
        v-if="aiEnabled"
        variant="ghost"
        size="sm"
        data-ai-organize-selected
        :disabled="disabled || selectedCount > 600 || tagOrganization.busy.value || Boolean(tagOrganization.active.value)"
        :title="selectedCount > 600 ? t('topics.selectionLimit') : undefined"
        @click="emit('organizeTags')"
      >
        <Sparkles aria-hidden="true" />
        {{ t("topics.action") }}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="disabled"
        @click="emit('addFavorite')"
      >
        <Heart aria-hidden="true" />
        {{ t("library.batchAddFavorite") }}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="disabled"
        @click="emit('removeFavorite')"
      >
        <HeartOff aria-hidden="true" />
        {{ t("library.batchRemoveFavorite") }}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="disabled"
        @click="openTagDialog"
      >
        <Tag aria-hidden="true" />
        {{ t("library.batchAddTag") }}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        :disabled="disabled || !useWebApi"
        :title="!useWebApi ? t('detail.refreshMockMode') : undefined"
        @click="refreshConfirmOpen = true"
      >
        <RefreshCw
          aria-hidden="true"
          :class="scrapeBusy ? 'animate-spin' : ''"
        />
        {{
          scrapeBusy && scrapeProgress
            ? t("library.batchScrapeProgress", {
                current: scrapeProgress.current,
                total: scrapeProgress.total,
              })
            : t("library.batchRefreshMetadata")
        }}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        class="text-destructive hover:bg-destructive/10 hover:text-destructive"
        :disabled="disabled"
        @click="trashConfirmOpen = true"
      >
        <Trash2 aria-hidden="true" />
        {{ t("library.batchMoveToTrash") }}
      </Button>
    </template>
  </BatchActionToolbar>

  <Dialog v-model:open="refreshConfirmOpen">
    <DialogContent class="rounded-3xl border-border/70 sm:max-w-md">
      <DialogHeader>
        <DialogTitle v-once>{{ t("library.batchRefreshConfirmTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("library.batchRefreshConfirmDesc", { n: selectedCount }) }}
        </DialogDescription>
      </DialogHeader>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" class="rounded-2xl">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button
          type="button"
          class="rounded-2xl"
          @click="
            refreshConfirmOpen = false;
            emit('refreshMetadata');
          "
        >
          {{ t("library.batchRefreshConfirmAction") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <Dialog v-model:open="trashConfirmOpen">
    <DialogContent class="rounded-3xl border-border/70 sm:max-w-md">
      <DialogHeader>
        <DialogTitle v-once>{{ t("library.batchTrashConfirmTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("library.batchTrashConfirmDesc", { n: selectedCount }) }}
        </DialogDescription>
      </DialogHeader>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" class="rounded-2xl">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button
          type="button"
          variant="destructive"
          class="rounded-2xl"
          @click="
            trashConfirmOpen = false;
            emit('moveToTrash');
          "
        >
          {{ t("library.batchTrashConfirmAction") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <Dialog v-model:open="permanentConfirmOpen">
    <DialogContent class="rounded-3xl border-border/70 sm:max-w-md">
      <DialogHeader>
        <DialogTitle v-once>{{ t("library.batchPermanentConfirmTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("library.batchPermanentConfirmDesc", { n: selectedCount }) }}
        </DialogDescription>
      </DialogHeader>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" class="rounded-2xl">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button
          type="button"
          variant="destructive"
          class="rounded-2xl"
          @click="
            permanentConfirmOpen = false;
            emit('permanentDelete');
          "
        >
          {{ t("library.batchPermanentConfirmAction") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <Dialog v-model:open="restoreConfirmOpen">
    <DialogContent class="rounded-3xl border-border/70 sm:max-w-md">
      <DialogHeader>
        <DialogTitle v-once>{{ t("library.batchRestoreConfirmTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("library.batchRestoreConfirmDesc", { n: selectedCount }) }}
        </DialogDescription>
      </DialogHeader>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" class="rounded-2xl">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button
          type="button"
          class="rounded-2xl"
          @click="
            restoreConfirmOpen = false;
            emit('restore');
          "
        >
          {{ t("library.batchRestoreConfirmAction") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <Dialog v-model:open="tagDialogOpen">
    <DialogContent class="rounded-3xl border-border/70 sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>{{ t("library.batchTagDialogTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("library.batchTagDialogDesc", { n: selectedCount }) }}
        </DialogDescription>
      </DialogHeader>
      <div class="grid gap-2 py-2">
        <p
          v-if="tagError"
          class="text-sm text-destructive"
        >
          {{ tagError }}
        </p>
        <div ref="tagSuggestRootRef" class="relative">
          <Input
            :id="`${tagSuggestDomId}-input`"
            ref="tagInputRef"
            v-model="tagDraft"
            class="rounded-xl"
            :placeholder="t('library.batchTagPlaceholder')"
            autocomplete="off"
            role="combobox"
            :aria-expanded="showTagSuggestions"
            :aria-activedescendant="
              highlightIndex >= 0 ? `${tagSuggestDomId}-opt-${highlightIndex}` : undefined
            "
            aria-autocomplete="list"
            :aria-controls="showTagSuggestions ? `${tagSuggestDomId}-list` : undefined"
            @keydown="onTagSuggestKeydown"
          />
          <ul
            v-if="showTagSuggestions"
            :id="`${tagSuggestDomId}-list`"
            ref="tagSuggestListRef"
            class="absolute top-full left-0 z-50 mt-1 max-h-60 w-full overflow-y-auto rounded-2xl border border-border/80 glass-panel py-1 text-popover-foreground"
            role="listbox"
            :aria-label="t('detailPanel.tagSuggestAria')"
          >
            <li v-for="(tag, index) in filteredTagSuggestions" :key="tag">
              <button
                :id="`${tagSuggestDomId}-opt-${index}`"
                type="button"
                role="option"
                :data-tag-suggest-idx="index"
                class="w-full truncate px-3 py-2 text-left text-sm transition-colors hover:bg-accent hover:text-accent-foreground"
                :class="highlightIndex === index ? 'bg-muted' : ''"
                :aria-selected="highlightIndex === index"
                @mousedown.prevent="pickTagSuggestion(tag)"
              >
                {{ tag }}
              </button>
            </li>
          </ul>
        </div>
      </div>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button type="button" variant="outline" class="rounded-2xl">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button type="button" class="rounded-2xl" @click="submitTagDialog()">
          {{ t("library.batchTagSubmit") }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
