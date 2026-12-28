<script setup lang="ts">
import type { DialogRootEmits, DialogRootProps } from "reka-ui"
import { computed } from "vue"
import { DialogRoot, useForwardPropsEmits } from "reka-ui"
import { useOverlayHostContext } from "@/lib/overlay-host-context"

const props = withDefaults(defineProps<DialogRootProps>(), {
  modal: undefined,
})
const emits = defineEmits<DialogRootEmits>()
const overlayHost = useOverlayHostContext()

const forwarded = useForwardPropsEmits(props, emits)
const effectiveProps = computed(() =>
  props.modal === undefined && overlayHost?.staticPreview.value
    ? { ...forwarded.value, modal: false }
    : forwarded.value,
)
</script>

<template>
  <DialogRoot
    v-slot="slotProps"
    data-slot="dialog"
    v-bind="effectiveProps"
  >
    <slot v-bind="slotProps" />
  </DialogRoot>
</template>
