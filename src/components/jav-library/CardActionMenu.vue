<script setup lang="ts">
import { onClickOutside, useElementSize, useEventListener, useMediaQuery } from "@vueuse/core"
import { ref, watchPostEffect } from "vue"
import { useI18n } from "vue-i18n"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { Button } from "@/components/ui/button"
import { X } from "lucide-vue-next"

const props = defineProps<{ x: number; y: number; title: string; closeOnLeave?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const touch = useMediaQuery("(max-width: 767px), (pointer: coarse)")
const menu = ref<HTMLElement | null>(null)
const { width, height } = useElementSize(menu, { width: 0, height: 0 }, { box: "border-box" })

/** 触控菜单由 Dialog 处理关闭与焦点，滚动菜单内容时不得关闭。 */
function closeDesktop() {
  if (!touch.value) emit("close")
}

onClickOutside(menu, closeDesktop)
useEventListener(window, "scroll", closeDesktop, true)
// 桌面菜单支持键盘关闭。
useEventListener("keydown", (event: KeyboardEvent) => {
  if (event.key === "Escape") closeDesktop()
})
// 桌面右键菜单挂载后接收焦点，不改变列表滚动位置。
watchPostEffect(() => menu.value?.focus({ preventScroll: true }))
</script>

<template>
  <Dialog v-if="touch" open @update:open="!$event && emit('close')">
    <DialogContent data-mobile-sheet data-card-actions :show-close-button="false" :aria-describedby="undefined" class="max-h-[90dvh] gap-1 overflow-y-auto p-3">
      <div class="flex min-w-0 items-center gap-2 pl-2">
        <DialogTitle class="min-w-0 flex-1 truncate text-base">{{ title }}</DialogTitle>
        <Button variant="ghost" size="icon" class="size-11 rounded-full" :aria-label="t('common.close')" @click="emit('close')">
          <X aria-hidden="true" />
        </Button>
      </div>
      <div role="menu" :aria-label="title" class="min-w-0 [&_button]:min-h-11" @contextmenu.prevent>
        <slot :touch="true" />
      </div>
    </DialogContent>
  </Dialog>
  <Teleport v-else to="body">
    <div
      ref="menu"
      role="menu"
      tabindex="-1"
      :aria-label="title"
      class="glass-panel text-popover-foreground fixed z-[100] w-max max-w-[calc(100vw-1rem)] min-w-[11rem] rounded-2xl border p-1 outline-none"
      :style="{
        left: 'clamp(8px, ' + x + 'px, 100vw - ' + (width + 8) + 'px)',
        top: 'clamp(8px, ' + y + 'px, 100dvh - ' + (height + 8) + 'px)',
      }"
      @contextmenu.prevent
      @mouseleave="props.closeOnLeave && closeDesktop()"
    >
      <slot :touch="false" />
    </div>
  </Teleport>
</template>
