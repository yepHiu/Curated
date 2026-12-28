<script setup lang="ts">
import { copyForAgent } from "@/composables/use-agent-selection"
import CardMoreButton from "../CardMoreButton.vue"
import { ref } from "vue"
import { useI18n } from "vue-i18n"
import { Info, Send, Sparkles } from "lucide-vue-next"
import { ContextMenu, ContextMenuTrigger, ContextMenuContent, ContextMenuGroup, ContextMenuItem } from "@/components/ui/context-menu"

defineProps<{ kind?: "comic" | "photo"; bookId?: string; title?: string; canOrganize?: boolean; disabled?: boolean }>()
const emit = defineEmits<{ organize: []; openDetails: [] }>()
const { t } = useI18n()
const openingDialog = ref(false)
/** 点击显式入口时复用同一个 Reka 右键/长按菜单，避免重复挂载两套操作。 */
function openActions(event: MouseEvent) {
  if (!(event.currentTarget instanceof HTMLElement)) return
  event.currentTarget.dispatchEvent(new MouseEvent("contextmenu", {
    bubbles: true, cancelable: true, clientX: event.clientX, clientY: event.clientY,
  }))
}

/** 交给整理对话框接管焦点。 */
function organize() { openingDialog.value = true; emit("organize") }
</script>

<template>
  <ContextMenu @update:open="$event && (openingDialog = false)">
    <ContextMenuTrigger as-child :disabled="disabled">
      <div class="relative">
        <slot />
        <CardMoreButton v-if="!disabled" :title="title" @open="openActions" />
      </div>
    </ContextMenuTrigger>
    <ContextMenuContent data-mobile-sheet data-book-card-actions class="min-w-[11rem]" @close-auto-focus="openingDialog && $event.preventDefault()">
      <ContextMenuGroup>
        <ContextMenuItem v-if="canOrganize" data-book-context-organize @select="organize"><Sparkles aria-hidden="true" />{{ t('topics.action') }}</ContextMenuItem>
        <ContextMenuItem @select="emit('openDetails')"><Info aria-hidden="true" />{{ t('bookBrowser.viewDetails') }}</ContextMenuItem>
        <ContextMenuItem v-if="kind && bookId" data-copy-for-agent @select="copyForAgent(kind, [bookId])"><Send aria-hidden="true" />{{ t('references.copy') }}</ContextMenuItem>
      </ContextMenuGroup>
    </ContextMenuContent>
  </ContextMenu>
</template>
