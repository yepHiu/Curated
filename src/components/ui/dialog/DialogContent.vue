<script setup lang="ts">
import type { DialogContentEmits, DialogContentProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { computed } from "vue"
import { reactiveOmit } from "@vueuse/core"
import { X } from "lucide-vue-next"
import {
  DialogClose,
  DialogContent,
  DialogPortal,
  useForwardPropsEmits,
} from "reka-ui"
import { useOverlayHostContext } from "@/lib/overlay-host-context"
import { cn } from "@/lib/utils"
import DialogOverlay from "./DialogOverlay.vue"

defineOptions({
  inheritAttrs: false,
})

const props = withDefaults(
  defineProps<
    DialogContentProps & {
      class?: HTMLAttributes["class"]
      showCloseButton?: boolean
      /** 仅短淡入淡出、无缩放，适合大图等重绘制场景 */
      minimalMotion?: boolean
      portalTo?: HTMLElement | string
    }
  >(),
  {
    showCloseButton: true,
    minimalMotion: false,
  },
)
const emits = defineEmits<DialogContentEmits>()
const overlayHost = useOverlayHostContext()

const delegatedProps = reactiveOmit(props, "class", "minimalMotion", "showCloseButton", "portalTo")

const forwarded = useForwardPropsEmits(delegatedProps, emits)
const effectivePortalTo = computed(() => props.portalTo ?? overlayHost?.portalTo.value)
const isStaticPreview = computed(() => Boolean(overlayHost?.staticPreview.value))

function handleStaticOutside(event: Event) {
  if (isStaticPreview.value) event.preventDefault()
}
</script>

<template>
  <DialogPortal :to="effectivePortalTo">
    <DialogOverlay :minimal-motion="props.minimalMotion" />
    <DialogContent
      data-slot="dialog-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          props.minimalMotion ? 'bg-background' : 'glass-panel',
          'fixed top-[50%] left-[50%] z-50 grid w-full max-w-[calc(100%-2rem)] translate-x-[-50%] translate-y-[-50%] gap-4 rounded-3xl border p-6 sm:max-w-lg',
          props.minimalMotion
            ? 'duration-0 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=open]:fade-in-0 data-[state=closed]:fade-out-0'
            : 'duration-200 data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95',
          props.class,
        )
      "
      @pointer-down-outside="handleStaticOutside"
      @interact-outside="handleStaticOutside"
      @escape-key-down="handleStaticOutside"
    >
      <slot />

      <DialogClose
        v-if="showCloseButton"
        data-slot="dialog-close"
        class="ring-offset-background focus:ring-ring data-[state=open]:bg-accent data-[state=open]:text-muted-foreground absolute top-4 right-4 rounded-xs opacity-70 transition-opacity hover:opacity-100 focus:ring-2 focus:ring-offset-2 focus:outline-hidden disabled:pointer-events-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4"
      >
        <X />
        <span class="sr-only">Close</span>
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
