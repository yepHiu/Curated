<script setup lang="ts">
import type { PopoverContentEmits, PopoverContentProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { computed } from "vue"
import { reactiveOmit } from "@vueuse/core"
import {
  PopoverContent,
  PopoverPortal,
  useForwardPropsEmits,
} from "reka-ui"
import { useOverlayHostContext } from "@/lib/overlay-host-context"
import { cn } from "@/lib/utils"

defineOptions({
  inheritAttrs: false,
})

const props = withDefaults(
  defineProps<PopoverContentProps & { class?: HTMLAttributes["class"]; portalTo?: HTMLElement | string }>(),
  {
    align: "center",
    sideOffset: 4,
  },
)
const emits = defineEmits<PopoverContentEmits>()
const overlayHost = useOverlayHostContext()

const delegatedProps = reactiveOmit(props, "class", "portalTo")

const forwarded = useForwardPropsEmits(delegatedProps, emits)
const effectivePortalTo = computed(() => props.portalTo ?? overlayHost?.portalTo.value)
const isStaticPreview = computed(() => Boolean(overlayHost?.staticPreview.value))

function handleStaticOutside(event: Event) {
  if (isStaticPreview.value) event.preventDefault()
}
</script>

<template>
  <PopoverPortal :to="effectivePortalTo">
    <PopoverContent
      data-slot="popover-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'glass-panel text-popover-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 z-50 w-72 rounded-2xl border p-4 origin-(--reka-popover-content-transform-origin) outline-hidden',
          props.class,
        )
      "
      @pointer-down-outside="handleStaticOutside"
      @interact-outside="handleStaticOutside"
      @escape-key-down="handleStaticOutside"
    >
      <slot />
    </PopoverContent>
  </PopoverPortal>
</template>
