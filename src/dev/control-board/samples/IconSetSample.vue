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
    class="grid grid-cols-[repeat(auto-fit,minmax(124px,1fr))] gap-2 text-center"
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
      <span class="w-full break-words font-mono text-[10px] text-muted-foreground">
        {{ item.name }}
      </span>
    </div>
  </div>
</template>
