<script setup lang="ts">
import { computed } from "vue"
import { Loader2, Plus, Search } from "lucide-vue-next"
import { Button, type ButtonVariants } from "@/components/ui/button"
import type { SpecimenStateId } from "../types"

const props = withDefaults(
  defineProps<{
    variant?: ButtonVariants["variant"]
    size?: ButtonVariants["size"]
    label?: string
    iconOnly?: boolean
    withIcon?: boolean
    state?: SpecimenStateId
  }>(),
  {
    variant: "default",
    size: "default",
    label: "按钮文字",
    iconOnly: false,
    withIcon: false,
    state: "default",
  },
)

const isDisabled = computed(() => props.state === "disabled" || props.state === "loading")
const isLoading = computed(() => props.state === "loading")
const ariaInvalid = computed(() => (props.state === "error" ? true : undefined))
const focusClass = computed(() =>
  props.state === "focus" ? "ring-[3px] ring-ring/50 border-ring" : "",
)
</script>

<template>
  <Button
    :variant="variant"
    :size="size"
    :disabled="isDisabled"
    :aria-invalid="ariaInvalid"
    :aria-label="iconOnly ? label : undefined"
    :class="focusClass"
  >
    <Loader2
      v-if="isLoading"
      class="animate-spin"
    />
    <Search v-else-if="iconOnly" />
    <Plus v-else-if="withIcon" />
    <span v-if="!iconOnly">{{ isLoading ? "处理中…" : label }}</span>
  </Button>
</template>
