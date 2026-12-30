<script setup lang="ts">
import { useAppUpdate } from "@/composables/use-app-update"
import SettingsAutoUpdateCard from "./SettingsAutoUpdateCard.vue"

const props = defineProps<{
  enabled: boolean
  saving: boolean
  error: string
}>()

const emit = defineEmits<{
  change: [value: boolean]
}>()

const { localUpdateAllowed } = useAppUpdate()

function changePreference(value: boolean) {
  if (localUpdateAllowed.value) emit("change", value)
}
</script>

<template>
  <SettingsAutoUpdateCard v-if="localUpdateAllowed" v-bind="props" @change="changePreference" />
</template>
