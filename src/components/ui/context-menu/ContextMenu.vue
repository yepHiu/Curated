<script setup lang="ts">
import type { ContextMenuRootEmits, ContextMenuRootProps } from "reka-ui"
import { computed } from "vue"
import { ContextMenuRoot, useForwardPropsEmits } from "reka-ui"
import { useOverlayHostContext } from "@/lib/overlay-host-context"

const props = withDefaults(defineProps<ContextMenuRootProps>(), {
  modal: undefined,
})
const emits = defineEmits<ContextMenuRootEmits>()
const overlayHost = useOverlayHostContext()

const forwarded = useForwardPropsEmits(props, emits)
const effectiveProps = computed(() =>
  props.modal === undefined && overlayHost?.staticPreview.value
    ? { ...forwarded.value, modal: false }
    : forwarded.value,
)
</script>

<template>
  <ContextMenuRoot
    data-slot="context-menu"
    v-bind="effectiveProps"
  >
    <slot />
  </ContextMenuRoot>
</template>
