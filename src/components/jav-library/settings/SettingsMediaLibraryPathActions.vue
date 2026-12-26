<script setup lang="ts">
import {
  Check,
  Download,
  MoreVertical,
  Pencil,
  RefreshCw,
  Trash2,
} from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

type MediaLibraryPathActionTarget = {
  id: string
  title: string
  path: string
}

const props = defineProps<{
  kind: "comic" | "photo"
  path: MediaLibraryPathActionTarget
  scanBusy?: boolean
  scanDisabled?: boolean
  isDefault?: boolean
  defaultImportPathSaving?: boolean
  scanLabel: string
  removeLabel: string
}>()

const emit = defineEmits<{
  edit: [path: MediaLibraryPathActionTarget]
  scan: [path: MediaLibraryPathActionTarget]
  remove: [id: string]
  setDefault: [id: string]
}>()

const { t } = useI18n()

function triggerAttrs() {
  return props.kind === "comic"
    ? { "data-comic-path-actions-trigger": "" }
    : { "data-photo-path-actions-trigger": "" }
}

function editAttrs() {
  return props.kind === "comic"
    ? { "data-edit-comic-path": props.path.id }
    : { "data-edit-photo-path": props.path.id }
}

function scanAttrs() {
  return props.kind === "comic"
    ? { "data-scan-comic-path": props.path.id }
    : { "data-scan-photo-path": props.path.id }
}

function removeAttrs() {
  return props.kind === "comic"
    ? { "data-remove-comic-path": props.path.id }
    : { "data-remove-photo-path": props.path.id }
}
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button
        type="button"
        data-overflow-menu-trigger
        v-bind="triggerAttrs()"
        variant="ghost"
        size="icon"
        :aria-label="t('settings.moreActions')"
        class="shrink-0 border-0 bg-transparent text-muted-foreground shadow-none ring-0 transition-colors hover:bg-muted/50 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/45 data-[state=open]:bg-muted/55 data-[state=open]:text-foreground"
      >
        <MoreVertical aria-hidden="true" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="min-w-[11rem]">
      <DropdownMenuGroup>
        <DropdownMenuItem
          :disabled="props.isDefault || props.defaultImportPathSaving"
          data-set-default-import-path
          @click="emit('setDefault', props.path.id)"
        >
          <Check v-if="props.isDefault" aria-hidden="true" />
          <Download v-else aria-hidden="true" />
          {{ props.isDefault ? t("settings.defaultImportPathLabel") : t("settings.setDefaultImportPath") }}
        </DropdownMenuItem>
        <DropdownMenuItem
          v-bind="editAttrs()"
          @click="emit('edit', props.path)"
        >
          <Pencil class="size-4 shrink-0" aria-hidden="true" />
          {{ t("settings.editTitle") }}
        </DropdownMenuItem>
        <DropdownMenuItem
          :disabled="props.scanBusy || props.scanDisabled"
          v-bind="scanAttrs()"
          @click="emit('scan', props.path)"
        >
          <RefreshCw
            class="size-4 shrink-0"
            :class="props.scanBusy ? 'animate-spin' : ''"
            aria-hidden="true"
          />
          {{ props.scanLabel }}
        </DropdownMenuItem>
      </DropdownMenuGroup>
      <DropdownMenuGroup>
        <DropdownMenuItem
          variant="destructive"
          v-bind="removeAttrs()"
          @click="emit('remove', props.path.id)"
        >
          <Trash2 class="size-4 shrink-0" aria-hidden="true" />
          {{ props.removeLabel }}
        </DropdownMenuItem>
      </DropdownMenuGroup>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
