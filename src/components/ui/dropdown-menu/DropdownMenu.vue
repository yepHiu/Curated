<script setup lang="ts">
import type { DropdownMenuRootEmits, DropdownMenuRootProps } from "reka-ui"
import { computed } from "vue"
import { DropdownMenuRoot, useForwardPropsEmits } from "reka-ui"
import { useOverlayHostContext } from "@/lib/overlay-host-context"

const props = withDefaults(defineProps<DropdownMenuRootProps>(), {
  modal: undefined,
})
const emits = defineEmits<DropdownMenuRootEmits>()
const overlayHost = useOverlayHostContext()

const forwarded = useForwardPropsEmits(props, emits)
const effectiveProps = computed(() =>
  props.modal === undefined && overlayHost?.staticPreview.value
    ? { ...forwarded.value, modal: false }
    : forwarded.value,
)
</script>

<template>
  <DropdownMenuRoot
    v-slot="slotProps"
    data-slot="dropdown-menu"
    v-bind="effectiveProps"
  >
    <slot v-bind="slotProps" />
  </DropdownMenuRoot>
</template>
