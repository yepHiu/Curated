<script setup lang="ts">
import { computed, onErrorCaptured, ref, watch } from "vue"
import { AlertTriangle, Copy, RotateCcw } from "lucide-vue-next"
import { Button } from "@/components/ui/button"

const props = defineProps<{
  specimenId: string
  title: string
  sourceFile: string
}>()

const emit = defineEmits<{
  failureChange: [specimenId: string, failed: boolean, message?: string]
  copyRef: []
}>()

const errorMessage = ref<string | null>(null)
const retrySeed = ref(0)

watch(
  () => props.specimenId,
  () => {
    if (errorMessage.value !== null) {
      errorMessage.value = null
      emit("failureChange", props.specimenId, false)
    }
  },
)

onErrorCaptured((error) => {
  const message = error instanceof Error ? error.message : String(error)
  errorMessage.value = message
  emit("failureChange", props.specimenId, true, message)
  return false
})

function retry() {
  errorMessage.value = null
  retrySeed.value += 1
  emit("failureChange", props.specimenId, false)
}

const hasError = computed(() => errorMessage.value !== null)
</script>

<template>
  <div
    v-if="hasError"
    role="alert"
    data-specimen-render-error
    :data-specimen-id="specimenId"
    class="flex flex-col gap-2.5 rounded-xl border-2 border-dashed border-amber-500/70 bg-amber-500/10 p-3 text-left text-xs text-foreground"
    @pointerdown.stop
  >
    <div class="flex items-start gap-2">
      <AlertTriangle class="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400" />
      <div class="min-w-0 flex-1 space-y-0.5">
        <div class="font-semibold text-amber-900 dark:text-amber-200">
          样例渲染失败（工具故障）
        </div>
        <div class="truncate text-foreground/90">
          {{ title }}
        </div>
        <div class="font-mono text-[11px] text-muted-foreground break-all">
          {{ specimenId }}
        </div>
      </div>
    </div>
    <p class="rounded-md bg-background/80 px-2 py-1.5 font-sans text-[11px] text-amber-900 dark:text-amber-200 break-words">
      {{ errorMessage }}
    </p>
    <div class="font-mono text-[11px] text-muted-foreground break-all">
      {{ sourceFile }}
    </div>
    <div class="flex flex-wrap gap-1.5">
      <Button
        size="sm"
        variant="outline"
        @click="retry"
      >
        <RotateCcw class="size-3.5" />
        重试
      </Button>
      <Button
        size="sm"
        variant="secondary"
        @click="emit('copyRef')"
      >
        <Copy class="size-3.5" />
        复制引用
      </Button>
    </div>
  </div>
  <div
    v-else
    :key="retrySeed"
    data-specimen-boundary-content
  >
    <slot />
  </div>
</template>
