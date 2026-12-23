<script setup lang="ts">
import { computed, ref } from "vue"
import { useI18n } from "vue-i18n"
import { Lock, LockOpen, Trash2 } from "lucide-vue-next"
import type { MovieFieldProvenanceDTO, MovieTrackedMetadataField } from "@/api/types"
import type { Movie } from "@/domain/movie/types"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { useLibraryService } from "@/services/library-service"

const TRACKED_FIELDS: MovieTrackedMetadataField[] = [
  "title",
  "studio",
  "summary",
  "release_date",
  "runtime_minutes",
  "director",
  "rating",
  "metadata_tags",
  "actors",
]

const props = defineProps<{
  movie: Movie
}>()

const emit = defineEmits<{
  updated: [movie: Movie]
}>()

const open = defineModel<boolean>("open", { required: true })

const { t, locale } = useI18n()
const libraryService = useLibraryService()
const busyField = ref<string>("")
const errorMessage = ref("")

const rows = computed<MovieFieldProvenanceDTO[]>(() => {
  const byName = new Map<string, MovieFieldProvenanceDTO>()
  for (const item of props.movie.fieldProvenance ?? []) {
    byName.set(item.fieldName, item)
  }
  return TRACKED_FIELDS.map((fieldName) => byName.get(fieldName) ?? {
    fieldName,
    sourceKind: "unknown",
    protected: false,
    valueCleared: false,
    revision: 0,
  })
})

function fieldLabel(field: MovieTrackedMetadataField): string {
  return t(`metadataProtection.field_${field}`)
}

function sourceLabel(row: MovieFieldProvenanceDTO): string {
  const base = t(`metadataProtection.source_${row.sourceKind}`, row.sourceKind)
  return row.sourceDetail ? `${base} · ${row.sourceDetail}` : base
}

function formatTime(value?: string): string {
  if (!value) return ""
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(locale.value, { dateStyle: "medium", timeStyle: "short" }).format(date)
}

async function runAction(fieldName: MovieTrackedMetadataField, action: "confirm" | "unlock" | "clear") {
  if (busyField.value) return
  busyField.value = `${fieldName}:${action}`
  errorMessage.value = ""
  try {
    const updated = await libraryService.setMovieFieldProtection(props.movie.id, { fieldName, action })
    if (updated) {
      emit("updated", updated)
    }
  } catch (err) {
    errorMessage.value = err instanceof Error && err.message.trim()
      ? err.message
      : t("metadataProtection.actionFailed")
  } finally {
    busyField.value = ""
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[min(90vh,44rem)] overflow-y-auto rounded-2xl border-border/70 sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{{ t("metadataProtection.dialogTitle") }}</DialogTitle>
        <DialogDescription class="text-pretty">
          {{ t("metadataProtection.dialogDescription") }}
        </DialogDescription>
      </DialogHeader>

      <p
        v-if="errorMessage"
        class="rounded-xl border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive"
      >
        {{ errorMessage }}
      </p>

      <ul class="divide-y divide-border/50 rounded-xl border border-border/60">
        <li
          v-for="row in rows"
          :key="row.fieldName"
          class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between"
          :data-provenance-field="row.fieldName"
        >
          <div class="min-w-0 space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-sm font-medium text-foreground">{{ fieldLabel(row.fieldName) }}</span>
              <Badge v-if="row.valueCleared" variant="warning">{{ t("metadataProtection.clearedProtected") }}</Badge>
              <Badge v-else-if="row.protected" variant="success">{{ t("metadataProtection.protected") }}</Badge>
              <Badge v-else variant="outline">{{ t("metadataProtection.followingSource") }}</Badge>
            </div>
            <p class="text-xs text-muted-foreground">
              {{ sourceLabel(row) }}
              <span v-if="row.updatedAt"> · {{ formatTime(row.updatedAt) }}</span>
              <span v-if="row.revision > 0"> · v{{ row.revision }}</span>
            </p>
          </div>
          <div class="flex shrink-0 flex-wrap items-center gap-1.5">
            <Button
              v-if="!row.protected"
              type="button"
              variant="outline"
              size="sm"
              class="min-h-8 rounded-full text-xs"
              :disabled="busyField !== ''"
              @click="runAction(row.fieldName, 'confirm')"
            >
              <Lock data-icon="inline-start" class="size-3.5" />
              {{ t("metadataProtection.actionConfirm") }}
            </Button>
            <Button
              v-else
              type="button"
              variant="outline"
              size="sm"
              class="min-h-8 rounded-full text-xs"
              :disabled="busyField !== ''"
              @click="runAction(row.fieldName, 'unlock')"
            >
              <LockOpen data-icon="inline-start" class="size-3.5" />
              {{ t("metadataProtection.actionUnlock") }}
            </Button>
            <Button
              v-if="!row.valueCleared"
              type="button"
              variant="ghost"
              size="sm"
              class="min-h-8 rounded-full text-xs text-muted-foreground hover:text-destructive"
              :disabled="busyField !== ''"
              @click="runAction(row.fieldName, 'clear')"
            >
              <Trash2 data-icon="inline-start" class="size-3.5" />
              {{ t("metadataProtection.actionClear") }}
            </Button>
          </div>
        </li>
      </ul>
    </DialogContent>
  </Dialog>
</template>
