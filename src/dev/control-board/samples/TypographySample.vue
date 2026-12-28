<script setup lang="ts">
import {
  Bell,
  Bookmark,
  Check,
  ChevronRight,
  Download,
  Film,
  FolderOpen,
  Heart,
  Menu,
  Search,
  Settings,
  SlidersHorizontal,
  Sparkles,
  Trash2,
} from "lucide-vue-next"

defineProps<{
  kind:
    | "scale"
    | "brand"
    | "mixed-cjk"
    | "numeric-kbd"
    | "truncation"
    | "icons"
}>()

const iconItems = [
  { name: "Search", component: Search },
  { name: "Film", component: Film },
  { name: "Heart", component: Heart },
  { name: "Bookmark", component: Bookmark },
  { name: "Settings", component: Settings },
  { name: "SlidersHorizontal", component: SlidersHorizontal },
  { name: "FolderOpen", component: FolderOpen },
  { name: "Download", component: Download },
  { name: "Bell", component: Bell },
  { name: "Sparkles", component: Sparkles },
  { name: "Trash2", component: Trash2 },
  { name: "Check", component: Check },
  { name: "Menu", component: Menu },
  { name: "ChevronRight", component: ChevronRight },
]
</script>

<template>
  <div
    v-if="kind === 'scale'"
    class="space-y-3 font-sans"
  >
    <div class="space-y-0.5">
      <div class="text-2xl font-bold tracking-tight">
        页面主标题 · text-2xl / 700
      </div>
      <div class="text-lg font-semibold">
        区块标题 · text-lg / 600
      </div>
      <div class="text-sm font-medium">
        控件与按钮文字 · text-sm / 500
      </div>
      <div class="text-sm text-foreground">
        正文内容 · text-sm / 400 · 使用全局 --app-font-stack
      </div>
      <div class="text-xs text-muted-foreground">
        辅助说明与元数据 · text-xs / 400 · text-muted-foreground
      </div>
    </div>
  </div>

  <div
    v-else-if="kind === 'brand'"
    class="space-y-2"
  >
    <div class="font-curated text-3xl font-bold tracking-tight text-foreground">
      Curated
    </div>
    <div class="font-curated text-lg font-semibold text-primary">
      Curated Library · Outfit Variable
    </div>
    <p class="text-xs text-muted-foreground">
      品牌字标采用本地打包 Outfit 可变字体（font-curated）。
    </p>
  </div>

  <div
    v-else-if="kind === 'mixed-cjk'"
    class="space-y-2 text-sm leading-relaxed font-sans"
  >
    <p>中文：本地优先媒体库 · 2026年12月28日（4K / 60fps）</p>
    <p>English: Local-first media library — 1,284 titles &amp; 96% synced.</p>
    <p>日本語：ローカル優先メディアライブラリ「お気に入り」・全角/半角 123</p>
    <p class="text-xs text-muted-foreground">
      标点与缺省符号：· — / 「」 【】 () [] … -
    </p>
  </div>

  <div
    v-else-if="kind === 'numeric-kbd'"
    class="space-y-3 text-sm"
  >
    <div class="flex flex-wrap items-baseline gap-4 font-mono tabular-nums">
      <span class="text-lg font-semibold">01:42:08</span>
      <span class="text-base">12,345 / 99,999</span>
      <span class="text-xs text-muted-foreground">3840 × 2160 · 14.8 GB</span>
    </div>
    <div class="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      <kbd class="rounded-md border border-border bg-muted px-1.5 py-0.5 font-mono text-[11px] text-foreground">⌘K</kbd>
      <span>打开搜索</span>
      <kbd class="rounded-md border border-border bg-muted px-1.5 py-0.5 font-mono text-[11px] text-foreground">Alt ⇧ M</kbd>
      <span>测量控件</span>
      <kbd class="rounded-md border border-border bg-muted px-1.5 py-0.5 font-mono text-[11px] text-foreground">Esc</kbd>
      <span>关闭当前层</span>
    </div>
  </div>

  <div
    v-else-if="kind === 'truncation'"
    class="max-w-xs space-y-2 text-sm"
  >
    <div class="truncate font-medium">
      超长单行截断示例：这是一个非常长非常长的作品标题用于核对省略号与行高 ABCDEFGHIJKLMNOPQRSTUVWXYZ 1234567890
    </div>
    <div class="line-clamp-2 text-xs text-muted-foreground">
      超长双行截断示例：支持中英日混排与连续英文编号 ABC-12345-DIRECTOR-CUT-EXTENDED-VERSION 的自然换行与溢出裁切检查，确保容器缩放时不撑破卡片。
    </div>
  </div>

  <div
    v-else
    class="grid grid-cols-7 gap-2.5 text-center"
  >
    <div
      v-for="item in iconItems"
      :key="item.name"
      class="flex flex-col items-center gap-1 rounded-lg border border-border/60 bg-card/60 p-2"
    >
      <component
        :is="item.component"
        class="size-4 text-foreground"
      />
      <span class="w-full truncate font-mono text-[10px] text-muted-foreground">
        {{ item.name }}
      </span>
    </div>
  </div>
</template>
