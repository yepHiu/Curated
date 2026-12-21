<script setup lang="ts">
import { computed, onMounted, ref } from "vue"
import { useI18n } from "vue-i18n"
import { FileWarning, Link2, LoaderCircle, RefreshCw, XCircle } from "lucide-vue-next"
import type { FileRecoverySnapshotDTO, MovieFileRecoveryCandidateDTO } from "@/api/types"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { useLibraryService } from "@/services/library-service"

const props = defineProps<{
  supported: boolean
}>()

const { t } = useI18n()
const libraryService = useLibraryService()

const snapshot = ref<FileRecoverySnapshotDTO>({ vanishedFiles: [], candidates: [] })
const loading = ref(false)
const busyId = ref("")
const error = ref("")

const pendingCandidates = computed<MovieFileRecoveryCandidateDTO[]>(() => (
  snapshot.value.candidates.filter((c) => c.status === "pending")
))

function formatBytes(size: number): string {
  if (!size || size <= 0) return "-"
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`
  if (size < 1024 * 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MiB`
  return `${(size / (1024 * 1024 * 1024)).toFixed(2)} GiB`
}

function matchKindLabel(kind: string): string {
  return t(`fileRecovery.match_${kind}`, kind)
}

async function load() {
  if (!props.supported || loading.value) return
  loading.value = true
  error.value = ""
  try {
    snapshot.value = await libraryService.listFileRecoveryCandidates()
  } catch (err) {
    error.value = err instanceof Error && err.message.trim() ? err.message : t("fileRecovery.loadFailed")
  } finally {
    loading.value = false
  }
}

async function confirm(candidateId: string) {
  if (!props.supported || busyId.value) return
  busyId.value = candidateId
  error.value = ""
  try {
    await libraryService.confirmFileRecoveryCandidate(candidateId)
    await load()
  } catch (err) {
    error.value = err instanceof Error && err.message.trim() ? err.message : t("fileRecovery.confirmFailed")
  } finally {
    busyId.value = ""
  }
}

async function reject(candidateId: string) {
  if (!props.supported || busyId.value) return
  busyId.value = candidateId
  error.value = ""
  try {
    await libraryService.rejectFileRecoveryCandidate(candidateId)
    await load()
  } catch (err) {
    error.value = err instanceof Error && err.message.trim() ? err.message : t("fileRecovery.rejectFailed")
  } finally {
    busyId.value = ""
  }
}

onMounted(() => {
  if (props.supported) {
    void load()
  }
})
</script>

<template>
  <section class="rounded-2xl border border-border/60 bg-card/60 p-5" data-file-recovery-card>
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="space-y-1">
        <div class="flex items-center gap-2">
          <FileWarning class="size-4 text-muted-foreground" aria-hidden="true" />
          <h3 class="text-sm font-semibold text-foreground">{{ t("fileRecovery.title") }}</h3>
          <Badge v-if="snapshot.vanishedFiles.length > 0" variant="warning">
            {{ t("fileRecovery.vanishedCount", { count: snapshot.vanishedFiles.length }) }}
          </Badge>
        </div>
        <p class="text-xs leading-relaxed text-muted-foreground">
          {{ t("fileRecovery.description") }}
        </p>
      </div>
      <Button
        type="button"
        variant="outline"
        size="sm"
        class="min-h-9 rounded-full"
        :disabled="!supported || loading"
        @click="load"
      >
        <LoaderCircle v-if="loading" data-icon="inline-start" class="animate-spin" />
        <RefreshCw v-else data-icon="inline-start" />
        {{ t("fileRecovery.refresh") }}
      </Button>
    </div>

    <p
      v-if="error"
      class="mt-3 rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive"
    >
      {{ error }}
    </p>

    <p v-if="!loading && snapshot.vanishedFiles.length === 0 && pendingCandidates.length === 0" class="mt-4 text-xs text-muted-foreground">
      {{ t("fileRecovery.empty") }}
    </p>

    <div v-if="pendingCandidates.length > 0" class="mt-4 space-y-3">
      <h4 class="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
        {{ t("fileRecovery.pendingHeading") }}
      </h4>
      <article
        v-for="cand in pendingCandidates"
        :key="cand.id"
        class="rounded-xl border border-border/60 bg-background/60 p-4"
        :data-recovery-candidate="cand.id"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <strong class="text-sm font-medium text-foreground">{{ cand.movieCode || cand.movieId }}</strong>
            <Badge variant="outline">{{ matchKindLabel(cand.matchKind) }}</Badge>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              class="min-h-8 rounded-full text-xs"
              :disabled="busyId !== ''"
              @click="confirm(cand.id)"
            >
              <Link2 data-icon="inline-start" class="size-3.5" />
              {{ t("fileRecovery.confirm") }}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              class="min-h-8 rounded-full text-xs"
              :disabled="busyId !== ''"
              @click="reject(cand.id)"
            >
              <XCircle data-icon="inline-start" class="size-3.5" />
              {{ t("fileRecovery.reject") }}
            </Button>
          </div>
        </div>
        <div class="mt-3 grid gap-3 text-xs sm:grid-cols-2">
          <div class="rounded-lg border border-border/50 bg-muted/20 p-3">
            <div class="font-medium text-muted-foreground">{{ t("fileRecovery.oldFile") }}</div>
            <div class="mt-1 break-all font-mono text-foreground">{{ cand.vanishedPath }}</div>
            <div class="mt-1 text-muted-foreground">{{ formatBytes(cand.vanishedSize) }}</div>
          </div>
          <div class="rounded-lg border border-border/50 bg-muted/20 p-3">
            <div class="font-medium text-muted-foreground">{{ t("fileRecovery.candidateFile") }}</div>
            <div class="mt-1 break-all font-mono text-foreground">{{ cand.candidatePath }}</div>
            <div class="mt-1 text-muted-foreground">{{ formatBytes(cand.candidateSize) }}</div>
          </div>
        </div>
      </article>
    </div>

    <div v-if="snapshot.vanishedFiles.length > 0" class="mt-4 space-y-2">
      <h4 class="text-xs font-semibold uppercase tracking-wide text-muted-foreground">
        {{ t("fileRecovery.vanishedListHeading") }}
      </h4>
      <ul class="space-y-1.5 text-xs">
        <li
          v-for="vf in snapshot.vanishedFiles"
          :key="vf.id"
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border/50 bg-muted/10 px-3 py-2"
        >
          <span class="min-w-0 break-all font-mono text-foreground">{{ vf.location }}</span>
          <Badge variant="warning">{{ t("fileRecovery.vanishedBadge") }}</Badge>
        </li>
      </ul>
    </div>
  </section>
</template>
