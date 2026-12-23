<script setup lang="ts">
import { defineAsyncComponent } from "vue"
import {
  Dialog,
  DialogContent,
} from "@/components/ui/dialog"
import { cn } from "@/lib/utils"

const PreviewImageViewerInner = defineAsyncComponent(
  () => import("@/components/jav-library/PreviewImageViewerInner.vue"),
)

defineProps<{
  open: boolean
  images: readonly string[]
  initialIndex?: number
  movieCode?: string
}>()

const emit = defineEmits<{
  "update:open": [value: boolean]
}>()

function setOpen(v: boolean) {
  emit("update:open", v)
}
</script>

<template>
  <Dialog :open="open" @update:open="setOpen">
    <DialogContent
      :show-close-button="false"
      minimal-motion
      :class="
        cn(
          '!flex fixed top-[50%] left-[50%] z-50 h-[100dvh] max-h-[100dvh] w-screen max-w-none translate-x-[-50%] translate-y-[-50%] flex-col gap-0 overflow-hidden rounded-none border-0 bg-zinc-950 p-0 shadow-2xl sm:h-[min(90dvh,940px)] sm:max-h-[min(90dvh,940px)] sm:w-[min(94vw,1600px)] sm:max-w-[min(94vw,1600px)] sm:rounded-2xl sm:border sm:border-zinc-800 sm:ring-1 sm:ring-zinc-800/60',
        )
      "
    >
      <PreviewImageViewerInner
        :images="images"
        :initial-index="initialIndex"
        :movie-code="movieCode"
        @close="setOpen(false)"
      />
    </DialogContent>
  </Dialog>
</template>
