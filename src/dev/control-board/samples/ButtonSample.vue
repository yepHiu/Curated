<script setup lang="ts">
import { useI18n } from "vue-i18n"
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

const { t } = useI18n()
const caption = computed(() => {
  if (props.state === "loading") return t("common.loading")
  if (props.withIcon) return t("common.add")
  const key = { default: "save", secondary: "reload", outline: "cancel", destructive: "remove", ghost: "close", link: "addTag" }
  return t("common." + key[props.variant ?? "default"])
})
const isDisabled = computed(() => props.state === "disabled" || props.state === "loading")
const isLoading = computed(() => props.state === "loading")
const ariaInvalid = computed(() => (props.state === "error" ? true : undefined))
</script>

<template>
  <Button
    :variant="variant"
    :size="size"
    :disabled="isDisabled"
    :aria-invalid="ariaInvalid"
    :aria-label="iconOnly ? label : undefined"
  >
    <Loader2
      v-if="isLoading"
      class="animate-spin"
    />
    <Search v-else-if="iconOnly" />
    <Plus v-else-if="withIcon" />
    <span v-if="!iconOnly">{{ caption }}</span>
  </Button>
</template>
