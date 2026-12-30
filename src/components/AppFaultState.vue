<script setup lang="ts">
import { useI18n } from "vue-i18n"

const { t } = useI18n()
const emit = defineEmits<{ reload: [] }>()
</script>

<template>
  <main
    data-app-fault
    class="flex min-h-screen items-center justify-center px-6 py-10 text-foreground"
  >
    <section
      role="alert"
      class="w-full max-w-md rounded-3xl border border-border glass-panel p-6 text-card-foreground"
    >
      <p class="text-sm font-medium text-muted-foreground">Curated</p>
      <h1 class="mt-2 text-xl font-semibold leading-tight">
        {{ t("app.faultTitle") }}
      </h1>
      <p class="mt-3 text-sm leading-6 text-muted-foreground">
        {{ t("app.faultDescription") }}
      </p>
      <button
        type="button"
        class="mt-6 inline-flex h-10 items-center justify-center rounded-full bg-primary px-4 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        @click="emit('reload')"
      >
        {{ t("app.reload") }}
      </button>
    </section>
  </main>
</template>
