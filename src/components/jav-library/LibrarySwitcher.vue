<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import { useRouter } from "vue-router"
import { Check, ChevronsUpDown, LibraryBig, Settings2 } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu"
import { useLibraryViews } from "@/composables/use-library-views"
import { activeLibraryView } from "@/services/library-views"

defineProps<{ compact: boolean, portal?: string }>()
const emit = defineEmits<{ navigate: [] }>()
const { t } = useI18n()
const router = useRouter()
const { catalog, enabled, failed, refresh, select } = useLibraryViews()
const label = computed(() => activeLibraryView.value?.name ?? "All library")
function switchLibrary(id: string) {
  emit("navigate")
  void select(id)
}
function manage() {
  emit("navigate")
  void router.push({ name: "settings", query: { section: "libraries" } })
}
</script>

<template>
  <template v-if="enabled">
    <DropdownMenu @update:open="value => { if (value) refresh() }">
      <DropdownMenuTrigger as-child>
        <Button data-library-switcher variant="outline" class="mb-2 min-h-10 w-full min-w-0 rounded-xl max-sm:min-h-11"
          :class="compact ? 'px-0' : 'justify-start px-3'" :title="label" :aria-label="t('libraryView.switch', { name: label })">
          <LibraryBig class="shrink-0 text-primary" />
          <span v-if="!compact" class="flex-1 truncate text-left">{{ label }}</span>
          <ChevronsUpDown v-if="!compact" class="shrink-0 text-muted-foreground" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent :portal-to="portal" align="start" class="w-60 max-w-[90vw] [&_[role=menuitem]]:min-h-10 max-sm:[&_[role=menuitem]]:min-h-11">
        <div class="flex items-center gap-1">
          <DropdownMenuItem class="flex-1" @select="switchLibrary('')"><Check :class="{ invisible: activeLibraryView }" />All library</DropdownMenuItem>
          <DropdownMenuItem class="size-10 justify-center rounded-xl max-sm:size-11" :aria-label="t('libraryView.manage')" :title="t('libraryView.manage')" @select="manage">
            <Settings2 aria-hidden="true" />
          </DropdownMenuItem>
        </div>
        <DropdownMenuItem v-for="item in catalog.items" :key="item.id" @select="switchLibrary(item.id)">
          <Check :class="{ invisible: activeLibraryView?.id !== item.id }" /><span class="truncate" :title="item.name">{{ item.name }}</span>
        </DropdownMenuItem>
        <DropdownMenuItem v-if="failed" @select.prevent="refresh()">{{ t('libraryView.retry') }}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  </template>
</template>
