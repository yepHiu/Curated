<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from "vue"
import { useI18n } from "vue-i18n"
import { FileVideo, Play, RotateCcw, Trash2 } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { HttpClientError } from "@/api/http-client"
import { usePlaybackHost } from "@/composables/use-playback-host"
import { useLibraryService } from "@/services/library-service"
import type { Movie, MovieFile, TrashedMovieFile } from "@/domain/movie/types"

const props = defineProps<{ movie?: Movie }>()
const emit = defineEmits<{ updated: [movie: Movie]; play: [id: string] }>()
const service = useLibraryService()
const host = usePlaybackHost()
const { t, locale } = useI18n()
const recycled = shallowRef<TrashedMovieFile[]>([])
const files = computed(/* 传入影片时显示该片文件，否则展示独立回收列表。 */ () => props.movie ? props.movie.files ?? [] : recycled.value)
const selected = shallowRef<MovieFile>()
const remaining = computed(/* 始终使用文件身份区分同名视频。 */ () => files.value.filter(/* 保留其他路径。 */ f => f.id !== selected.value?.id))
const unavailable = computed(/* 只剩失联文件时额外提醒。 */ () => remaining.value.every(/* 失联仍保留文件记录。 */ f => f.status === "vanished" || offline(f)))
const loading = ref(false)
const busy = ref(false)
const hasMore = ref(false)
const error = ref("")

/** 区分文件回收记录与影片详情中的文件。 */
function inBin(file: MovieFile): file is TrashedMovieFile {
  return !props.movie && "trashedAt" in file
}

/** 详情弹窗也可能在画中画或桌面播放期间打开。 */
function playing(file: MovieFile) {
  if (!props.movie || !host?.hasMovie(props.movie.id)) return false
  const id = host.nativeActive.value ? host.nativeSession.value?.state?.fileId : host.target.value?.fileId
  return !id || id === file.id
}

/** 优先读取已加载的最具体目录状态，未探测时交给服务端实际校验。 */
function offline(file: MovieFile) {
  const path = file.location.replaceAll("\\", "/")
  let length = -1
  let unavailable = false
  for (const root of service.libraryPathStorageStatuses.value) {
    const prefix = root.path.replaceAll("\\", "/").replace(/\/$/, "") + "/"
    if (prefix.length > length && path.startsWith(prefix)) {
      length = prefix.length
      unavailable = root.status !== "online" && root.status !== "unknown"
    }
  }
  return unavailable
}

/** 兼容标记来源尚未上线的旧服务。 */
function hasLtx(file: MovieFile) {
  return file.ltxManual || (file.ltxAuto ?? /ltx/i.test(file.fileName))
}

/** 使用已知属性，不在打开弹窗时探测磁盘。 */
function metadata(file: MovieFile) {
  const size = file.fileSize ?? 0
  const unit = size >= 1024 ** 3 ? "GB" : "MB"
  const amount = (size / (unit === "GB" ? 1024 ** 3 : 1024 ** 2)).toLocaleString(locale.value, { maximumFractionDigits: 2 })
  const seconds = Math.floor(file.durationSec ?? 0)
  const duration = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map(/* 补齐时分秒。 */ n => String(n).padStart(2, "0")).join(":")
  return [file.resolution || t("movieFiles.resolution"), size ? amount + " " + unit : t("movieFiles.size"), seconds ? duration : t("movieFiles.time")].join(" · ")
}

/** 回收站独立分页，变更后从首页重新读取以免跳过项目。 */
async function load(append = false) {
  if (loading.value || props.movie?.files) return
  loading.value = true
  error.value = ""
  try {
    // 单文件可能只有卡片摘要，必须获取实际文件 ID 后才能标记。
    if (props.movie) {
      const detail = await service.loadMovieDetail(props.movie.id)
      if (!detail?.files) error.value = t("movieFiles.failed")
      else emit("updated", detail)
      return
    }
    const page = await service.listTrashedMovieFiles(append ? recycled.value.length : 0)
    recycled.value = append ? recycled.value.concat(page.items) : page.items
    hasMore.value = page.hasMore
  } catch {
    error.value = t("movieFiles.failed")
  } finally {
    loading.value = false
  }
}
onMounted(/* 回收站和缺少文件的轻量摘要才发起请求。 */ () => void load())

/** 串行提交，失败时保留原来源，不影响播放器。 */
async function toggleLtx(file: MovieFile) {
  if (!props.movie || busy.value || loading.value) return
  busy.value = true
  error.value = ""
  try {
    const updated = await service.setMovieFileLtx(props.movie.id, file.id, !file.ltxManual)
    if (updated) emit("updated", updated)
    else error.value = t("movieFiles.refresh")
  } catch {
    error.value = t("ltx.failed")
  } finally {
    busy.value = false
  }
}

/** 仅在确认成功后刷新列表，失败保留原始文件与错误提示。 */
async function apply(file: MovieFile, restore = false) {
  if (busy.value || loading.value) return
  if (playing(file)) {
    error.value = t("movieFiles.busy")
    return
  }
  busy.value = true
  error.value = ""
  try {
    if (inBin(file)) {
      await service.changeMovieFile({ action: restore ? "restore" : "purge", movieId: file.movieId, fileId: file.id, trashedAt: file.trashedAt })
      selected.value = undefined
      await load()
    } else if (props.movie) {
      const movie = await service.changeMovieFile({ action: "trash", movieId: props.movie.id, fileId: file.id })
      selected.value = undefined
      if (movie) emit("updated", movie)
      else error.value = t("movieFiles.refresh")
    }
  } catch (cause) {
    const code = cause instanceof HttpClientError ? cause.apiError?.code : undefined
    const messages: Record<string, string> = { MOVIE_FILE_BUSY: "busy", MOVIE_FILE_CHANGED: "changed", MOVIE_FILE_LAST: "single", MOVIE_FILE_CONFLICT: "conflict" }
    error.value = t("movieFiles." + (messages[code ?? ""] ?? "failed"))
  } finally {
    busy.value = false
  }
}

/** 关闭确认框不改变业务状态。 */
function closeConfirm() {
  if (!busy.value) {
    selected.value = undefined
    error.value = ""
  }
}
</script>

<template>
  <div class="min-h-0 min-w-0 overflow-y-auto overscroll-contain" :class="movie ? 'space-y-1.5' : 'space-y-3'" data-movie-files>
    <p v-if="error && !selected" role="alert" class="text-sm text-destructive">
      {{ error }}
      <Button v-if="!movie?.files" variant="outline" @click="load()">{{ t('movieFiles.retry') }}</Button>
    </p>
    <p v-if="!files.length && !loading && !error" class="py-10 text-center text-sm text-muted-foreground">
      {{ t(movie ? 'movieFiles.emptyDetail' : 'movieFiles.empty') }}
    </p>
    <article
      v-for="file in files"
      :key="file.id"
      class="mx-auto max-w-4xl border border-border/70 bg-muted/25"
      :class="movie ? 'grid gap-1 rounded-xl px-3 py-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center sm:gap-2' : 'space-y-3 rounded-2xl p-4'"
      data-movie-file
    >
      <div class="flex min-w-0 items-start" :class="movie ? 'gap-2' : 'gap-3'">
        <FileVideo class="mt-0.5 shrink-0 text-muted-foreground" :class="movie ? 'size-4' : 'size-5'" />
        <div class="min-w-0 flex-1" :class="movie ? 'space-y-0.5' : 'space-y-1'">
          <div class="flex flex-wrap items-center" :class="movie ? 'gap-x-1.5 gap-y-0.5' : 'gap-2'">
            <Badge v-if="inBin(file)" variant="outline">{{ file.code }}</Badge>
            <span class="break-all text-sm font-semibold">{{ file.fileName }}</span>
            <Badge v-if="file.partIndex > 0" variant="secondary">{{ t('player.partLabel', { number: file.partIndex }) }}</Badge>
            <Badge v-if="hasLtx(file)" variant="secondary">LTX</Badge>
            <span v-if="hasLtx(file)" class="text-xs text-muted-foreground">
              {{ t(file.ltxManual ? (file.ltxAuto ? 'ltx.both' : 'ltx.manual') : 'ltx.auto') }}
            </span>
            <Badge v-if="file.status === 'vanished'" variant="destructive">{{ t('movieFiles.unlinked') }}</Badge>
            <Badge v-else-if="offline(file)" variant="outline">{{ t('settings.storageStatusOffline') }}</Badge>
          </div>
          <p class="text-xs text-muted-foreground tabular-nums">{{ metadata(file) }}</p>
          <p class="select-text break-all text-xs" :class="{ 'leading-relaxed': !movie }" dir="auto">{{ file.location }}</p>
          <p v-if="inBin(file)" class="text-xs text-muted-foreground">{{ t('movieFiles.recycled', { date: new Date(file.trashedAt).toLocaleString(locale) }) }}</p>
        </div>
      </div>
      <div class="flex flex-wrap items-center justify-end" :class="movie ? 'gap-1' : 'gap-2'">
        <template v-if="inBin(file)">
          <p v-if="file.movieTrashed || file.purgePending" class="mr-auto text-xs">{{ t(file.movieTrashed ? 'movieFiles.parent' : 'movieFiles.pending') }}</p>
          <Button variant="outline" class="min-h-11 sm:min-h-9" :disabled="loading || busy || file.movieTrashed || file.purgePending" @click="apply(file, true)"><RotateCcw />{{ t('movieFiles.restore') }}</Button>
          <Button variant="ghost" class="min-h-11 text-destructive sm:min-h-9" :disabled="loading || busy || file.movieTrashed || offline(file) || file.status === 'vanished'" @click="selected = file"><Trash2 />{{ t('movieFiles.purge') }}</Button>
        </template>
        <template v-else>
          <Button v-if="file.ltxManual !== undefined && (!file.ltxAuto || file.ltxManual)" data-toggle-ltx
            variant="outline" size="sm" class="text-xs max-sm:min-h-11" :disabled="busy" @click="toggleLtx(file)">
            {{ t(file.ltxManual ? 'ltx.unmark' : 'ltx.mark') }}
          </Button>
          <Button
            variant="outline" size="icon-sm" class="max-sm:size-11"
            :aria-label="t('movieFiles.play')" :title="t('movieFiles.play')"
            :disabled="busy || offline(file) || file.status === 'vanished'"
            @click="emit('play', file.id)"
          >
            <Play />
          </Button>
          <Button
            variant="ghost" size="icon-sm" class="text-destructive max-sm:size-11"
            :aria-label="t('movieFiles.trash')" :title="t('movieFiles.trash')"
            :disabled="busy || files.length < 2 || playing(file) || offline(file)"
            @click="selected = file"
          >
            <Trash2 />
          </Button>
        </template>
      </div>
      <p v-if="movie && playing(file)" class="text-xs text-muted-foreground sm:col-span-2">{{ t('movieFiles.busy') }}</p>
    </article>
    <p v-if="movie && files.length === 1" class="text-xs leading-relaxed text-muted-foreground">{{ t('movieFiles.single') }}</p>
    <p v-if="loading" role="status" class="text-center text-sm">{{ t('movieFiles.loading') }}</p>
    <Button v-else-if="hasMore" variant="outline" class="mx-auto flex" @click="load(true)">{{ t('movieFiles.more') }}</Button>
    <Dialog :open="!!selected" @update:open="closeConfirm">
      <DialogContent v-if="selected" class="max-h-[85dvh] overflow-y-auto sm:max-w-md" :show-close-button="!busy">
        <DialogHeader>
          <DialogTitle>{{ t(movie ? 'movieFiles.confirm' : 'movieFiles.forever') }}</DialogTitle>
          <DialogDescription>{{ t(movie ? 'movieFiles.warning' : 'movieFiles.irreversible') }}</DialogDescription>
        </DialogHeader>
        <p class="min-w-0 select-text break-all rounded-xl bg-muted p-3 text-sm">{{ selected.location }}</p>
        <div v-if="movie" class="min-w-0 space-y-1 text-sm">
          <p class="font-medium">{{ t('movieFiles.remaining') }}</p>
          <p v-for="item in remaining" :key="item.id" class="break-all text-xs text-muted-foreground">{{ item.location }}</p>
          <p v-if="selected.partIndex" class="text-destructive">{{ t('movieFiles.part') }}</p>
          <p v-if="unavailable" class="text-destructive">{{ t('movieFiles.unavailable') }}</p>
        </div>
        <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
        <DialogFooter class="gap-2">
          <Button variant="outline" :disabled="busy" @click="closeConfirm">{{ t('common.cancel') }}</Button>
          <Button variant="destructive" :disabled="busy" @click="apply(selected)">{{ t(movie ? 'movieFiles.trash' : 'movieFiles.purge') }}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
