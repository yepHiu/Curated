<script setup lang="ts">
import { computed } from "vue"
import type { ControlSpecimen } from "./types"

const props = defineProps<{
  specimen: ControlSpecimen
  selected: boolean
  highlighted: boolean
  failed: boolean
}>()

const emit = defineEmits<{
  select: [specimen: ControlSpecimen]
}>()

const scopeLabel = computed(() =>
  props.specimen.reuseScope === "local-exception" ? "局部例外" : "通用",
)

const isPendingEnv = computed(() => props.specimen.verificationStatus === "pending-env")
</script>

<template>
  <article
    :data-specimen-frame="specimen.id"
    :data-selected="selected ? 'true' : undefined"
    class="group flex flex-col gap-2 rounded-2xl p-2 transition-shadow"
    :class="[
      selected
        ? 'ring-2 ring-primary bg-primary/5'
        : highlighted
          ? 'ring-2 ring-amber-500 bg-amber-500/5'
          : 'hover:ring-1 hover:ring-border-strong',
    ]"
  >
    <header
      class="flex items-start justify-between gap-2 px-1"
      @pointerdown.stop
    >
      <button
        type="button"
        class="min-w-0 flex-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-md px-1 py-0.5 -mx-1 -my-0.5"
        @click="emit('select', specimen)"
      >
        <div class="flex flex-wrap items-center gap-1.5">
          <span class="text-xs font-semibold text-foreground leading-snug">
            {{ specimen.title }}
          </span>
          <span
            class="rounded-full border px-1.5 py-0 text-[10px] font-medium leading-4"
            :class="
              specimen.reuseScope === 'local-exception'
                ? 'border-warning/40 bg-warning/10 text-warning-foreground dark:text-warning'
                : 'border-border bg-muted/70 text-muted-foreground'
            "
          >
            {{ scopeLabel }}
          </span>
          <span
            v-if="isPendingEnv"
            class="rounded-full border border-info/40 bg-info/10 px-1.5 py-0 text-[10px] font-medium leading-4 text-info"
          >
            待实测
          </span>
          <span
            v-if="failed"
            class="rounded-full border border-amber-500/50 bg-amber-500/15 px-1.5 py-0 text-[10px] font-medium leading-4 text-amber-800 dark:text-amber-300"
          >
            工具故障
          </span>
        </div>
        <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-muted-foreground">
          <span>{{ specimen.subtitle }}</span>
          <span class="font-mono text-[10px] opacity-75">{{ specimen.id }}</span>
        </div>
      </button>
    </header>

    <div class="min-w-0">
      <slot />
    </div>
  </article>
</template>
