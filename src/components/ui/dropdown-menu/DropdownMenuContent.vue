<script setup lang="ts">
import type { DropdownMenuContentEmits, DropdownMenuContentProps } from "reka-ui"
import type { HTMLAttributes } from "vue"
import { computed } from "vue"
import { reactiveOmit } from "@vueuse/core"
import {
  DropdownMenuContent,
  DropdownMenuPortal,
  useForwardPropsEmits,
} from "reka-ui"
import { useOverlayHostContext } from "@/lib/overlay-host-context"
import { cn } from "@/lib/utils"

defineOptions({
  inheritAttrs: false,
})

const props = withDefaults(
  defineProps<DropdownMenuContentProps & { class?: HTMLAttributes["class"]; portalTo?: HTMLElement | string }>(),
  {
    sideOffset: 4,
  },
)
const emits = defineEmits<DropdownMenuContentEmits>()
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
  <DropdownMenuPortal :to="effectivePortalTo">
    <DropdownMenuContent
      data-slot="dropdown-menu-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="cn('glass-panel text-popover-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 data-[state=closed]:zoom-out-95 data-[state=open]:zoom-in-95 data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 z-50 max-h-(--reka-dropdown-menu-content-available-height) min-w-[8rem] origin-(--reka-dropdown-menu-content-transform-origin) overflow-x-hidden overflow-y-auto rounded-2xl border p-1', props.class)"
      @pointer-down-outside="handleStaticOutside"
      @interact-outside="handleStaticOutside"
      @escape-key-down="handleStaticOutside"
    >
      <slot />
    </DropdownMenuContent>
  </DropdownMenuPortal>
</template>
