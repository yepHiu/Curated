<script setup lang="ts">
import type { PopoverRootEmits, PopoverRootProps } from "reka-ui"
import { computed } from "vue"
import { PopoverRoot, useForwardPropsEmits } from "reka-ui"
import { useOverlayHostContext } from "@/lib/overlay-host-context"

const props = withDefaults(defineProps<PopoverRootProps>(), {
  modal: undefined,
})
const emits = defineEmits<PopoverRootEmits>()
const overlayHost = useOverlayHostContext()

const forwarded = useForwardPropsEmits(props, emits)
const effectiveProps = computed(() =>
  props.modal === undefined && overlayHost?.staticPreview.value
    ? { ...forwarded.value, modal: false }
    : forwarded.value,
)
</script>

<template>
  <PopoverRoot
    v-slot="slotProps"
    data-slot="popover"
    v-bind="effectiveProps"
  >
    <slot v-bind="slotProps" />
  </PopoverRoot>
</template>
