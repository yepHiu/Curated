<script setup lang="ts">
import {
  Check,
  Download,
  FolderOpen,
  FolderInput,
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

type LibraryPathActionTarget = {
  id: string
  title: string
  path: string
}

defineProps<{
  path: LibraryPathActionTarget
  revealBusy?: boolean
  scanBusy?: boolean
  scanDisabled?: boolean
  isDefault?: boolean
  defaultImportPathSaving?: boolean
  canRebind?: boolean
  canTransfer?: boolean
  rebindBusy?: boolean
}>()

const emit = defineEmits<{
  reveal: [path: LibraryPathActionTarget]
  edit: [path: LibraryPathActionTarget]
  rescan: [path: LibraryPathActionTarget]
  transfer: [id: string]
  remove: [path: LibraryPathActionTarget]
  setDefault: [id: string]
  rebindStorage: [path: LibraryPathActionTarget]
}>()

const { t } = useI18n()
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button
        type="button"
        data-overflow-menu-trigger
        variant="ghost"
        size="icon"
        :aria-label="t('settings.moreActions')"
        class="border-0 bg-transparent text-muted-foreground shadow-none ring-0 transition-colors hover:bg-muted/50 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/45 data-[state=open]:bg-muted/55 data-[state=open]:text-foreground"
      >
        <MoreVertical aria-hidden="true" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="min-w-[11rem]">
      <DropdownMenuGroup>
        <DropdownMenuItem
          :disabled="isDefault || defaultImportPathSaving"
          data-set-default-import-path
          @click="emit('setDefault', path.id)"
        >
          <Check v-if="isDefault" aria-hidden="true" />
          <Download v-else aria-hidden="true" />
          {{ isDefault ? t('settings.defaultImportPathLabel') : t('settings.setDefaultImportPath') }}
        </DropdownMenuItem>
        <DropdownMenuItem
          :disabled="revealBusy"
          @click="emit('reveal', path)"
        >
          <FolderOpen
            class="size-4 shrink-0"
            :class="revealBusy ? 'animate-pulse' : ''"
            aria-hidden="true"
          />
          {{ t("settings.openPath") }}
        </DropdownMenuItem>
        <DropdownMenuItem @click="emit('edit', path)">
          <Pencil class="size-4 shrink-0" aria-hidden="true" />
          {{ t("settings.editTitle") }}
        </DropdownMenuItem>
        <DropdownMenuItem
          :disabled="scanBusy || scanDisabled"
          @click="emit('rescan', path)"
        >
          <RefreshCw
            class="size-4 shrink-0"
            :class="scanBusy ? 'animate-spin' : ''"
            aria-hidden="true"
          />
          {{ t("settings.rescan") }}
        </DropdownMenuItem>
        <DropdownMenuItem v-if="canTransfer" :disabled="scanBusy || scanDisabled" @click="emit('transfer', path.id)">
          <FolderInput aria-hidden="true" />
          {{ t('transfer.title') }}
        </DropdownMenuItem>
        <DropdownMenuItem
          v-if="canRebind"
          :disabled="rebindBusy"
          :data-rebind-storage="path.id"
          @click="emit('rebindStorage', path)"
        >
          <RefreshCw :class="rebindBusy ? 'animate-spin' : ''" aria-hidden="true" />
          {{ rebindBusy ? t('settings.storageStatusRebinding') : t('settings.storageStatusRebind') }}
        </DropdownMenuItem>
      </DropdownMenuGroup>
      <DropdownMenuGroup>
        <DropdownMenuItem
          variant="destructive"
          @click="emit('remove', path)"
        >
          <Trash2 class="size-4 shrink-0" aria-hidden="true" />
          {{ t("settings.removePathConfirmAction") }}
        </DropdownMenuItem>
      </DropdownMenuGroup>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
