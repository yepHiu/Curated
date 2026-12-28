<script setup lang="ts">
import { Button } from "@/components/ui/button"

defineProps<{
  kind: "palette" | "radii-shadow" | "glass" | "focus-ring"
}>()

const swatches = [
  { name: "--background", bg: "bg-background", fg: "text-foreground" },
  { name: "--card", bg: "bg-card", fg: "text-card-foreground" },
  { name: "--surface-elevated", bg: "bg-surface-elevated", fg: "text-foreground" },
  { name: "--surface-muted", bg: "bg-surface-muted", fg: "text-foreground" },
  { name: "--primary", bg: "bg-primary", fg: "text-primary-foreground" },
  { name: "--secondary", bg: "bg-secondary", fg: "text-secondary-foreground" },
  { name: "--accent", bg: "bg-accent", fg: "text-accent-foreground" },
  { name: "--muted", bg: "bg-muted", fg: "text-muted-foreground" },
  { name: "--success", bg: "bg-success", fg: "text-success-foreground" },
  { name: "--warning", bg: "bg-warning", fg: "text-warning-foreground" },
  { name: "--danger", bg: "bg-danger", fg: "text-danger-foreground" },
  { name: "--info", bg: "bg-info", fg: "text-info-foreground" },
]
</script>

<template>
  <div
    v-if="kind === 'palette'"
    class="grid grid-cols-3 gap-2 sm:grid-cols-4"
  >
    <div
      v-for="swatch in swatches"
      :key="swatch.name"
      class="flex flex-col gap-1"
    >
      <div
        :class="[swatch.bg, swatch.fg]"
        class="flex h-12 items-end rounded-xl border border-border px-2 py-1 font-mono text-[10px]"
      >
        Aa
      </div>
      <span class="font-mono text-[10px] text-muted-foreground">{{ swatch.name }}</span>
    </div>
  </div>

  <div
    v-else-if="kind === 'radii-shadow'"
    class="flex flex-wrap items-center gap-3 text-xs"
  >
    <div class="rounded-sm border border-border bg-card px-3 py-2">
      rounded-sm
    </div>
    <div class="rounded-md border border-border bg-card px-3 py-2">
      rounded-md
    </div>
    <div class="rounded-lg border border-border bg-card px-3 py-2 shadow-card">
      rounded-lg · shadow-card
    </div>
    <div class="rounded-2xl border border-border-strong bg-card px-3 py-2 shadow-control">
      rounded-2xl · shadow-control
    </div>
    <div class="rounded-3xl border border-border-strong bg-popover px-3 py-2 shadow-float">
      rounded-3xl · shadow-float
    </div>
  </div>

  <div
    v-else-if="kind === 'glass'"
    class="relative grid grid-cols-2 gap-3 overflow-hidden rounded-2xl p-4"
    style="background: repeating-linear-gradient(135deg, color-mix(in srgb, var(--primary) 26%, var(--background)) 0 18px, color-mix(in srgb, var(--info) 24%, var(--background)) 18px 36px);"
  >
    <div class="glass-panel rounded-2xl border border-border p-3 text-xs font-medium">
      .glass-panel（浮层/菜单）
    </div>
    <div class="glass-card rounded-2xl border border-border p-3 text-xs font-medium">
      .glass-card（卡片）
    </div>
    <div class="glass-control rounded-full border border-border px-3 py-2 text-xs font-medium">
      .glass-control（按钮/输入）
    </div>
    <div class="glass-media rounded-full border border-white/15 px-3 py-2 text-xs font-medium text-white">
      .glass-media（画面控件）
    </div>
    <div class="glass-selected col-span-2 rounded-xl border border-border px-3 py-2 text-xs font-medium">
      .glass-selected（导航选中态）
    </div>
  </div>

  <div
    v-else
    class="flex flex-wrap items-center gap-3"
  >
    <Button
      variant="outline"
      class="ring-[3px] ring-ring/50 border-ring"
    >
      键盘焦点环（模拟 focus-visible）
    </Button>
    <Button
      variant="destructive"
      class="ring-[3px] ring-destructive/30"
    >
      危险焦点环
    </Button>
  </div>
</template>
