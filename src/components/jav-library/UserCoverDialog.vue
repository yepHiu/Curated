<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import UserCoverCollagePreview from './UserCoverCollagePreview.vue'
import { recommendCollages, type CollageFrame } from '@/lib/user-cover-collage'
import { HttpClientError } from "@/api/http-client"
import type { Movie } from "@/domain/movie/types"
import { curatedFrameImageUrl, curatedFrameThumbnailUrl } from "@/lib/curated-frame-image-url"
import { listCuratedFramesPage, type CuratedFrameDbRow } from "@/lib/curated-frames/db"
import {
  USER_COVER_CANVAS_HEIGHT,
  USER_COVER_CANVAS_WIDTH,
  USER_COVER_MAX_FRAMES,
  initialFrameArrangement,
  largestTwoByThreeCrop,
  moveArrangementItem,
  moveNormCrop,
  resizeArrangementItem,
  resizeNormCrop,
  resolveUserCoverPreviewUrl,
  type NormCrop,
  type UserCoverArrangementItem,
} from "@/lib/user-cover"
import { useLibraryService } from "@/services/library-service"

const props = defineProps<{ movie: Movie; open: boolean }>()
const emit = defineEmits<{ "update:open": [open: boolean]; applied: [movie: Movie] }>()

const { t } = useI18n()
const library = useLibraryService()
const frames = ref<CuratedFrameDbRow[]>([])
const loading = ref(false)
const loadError = ref("")
const selected = ref<string[]>([])
const step = ref<"pick" | "collage" | "arrange" | "crop">("pick")
const items = ref<UserCoverArrangementItem[]>([])
const aspects = ref<CollageFrame[]>([])
const detailLayouts = computed(() => recommendCollages(aspects.value, USER_COVER_CANVAS_WIDTH, USER_COVER_CANVAS_HEIGHT))
const wallLayouts = computed(() => recommendCollages(aspects.value, 800, 1200))
const detailIndex = ref(0)
const wallIndex = ref(0)
const detailLayout = computed(() => detailLayouts.value[detailIndex.value])
const wallLayout = computed(() => wallLayouts.value[wallIndex.value])
const crop = ref<NormCrop | null>(null)
const previewUrl = ref("")
const previewToken = ref("")
const busy = ref(false)
const actionError = ref("")
const imageNatural = ref({ width: 0, height: 0 })
const stageSize = ref({ width: 0, height: 0 })
const stageRef = ref<HTMLElement | null>(null)
const boardRef = ref<HTMLElement | null>(null)
const objectUrls = new Map<string, string>()
let stageObserver: ResizeObserver | undefined

const selectedFrames = computed(() => frames.value.filter((frame) => selected.value.includes(frame.id)))
const frameSources = computed(() => Object.fromEntries(selectedFrames.value.map(frame => [frame.id, frameFullUrl(frame)])))
const cropSource = computed(() => {
  if (step.value !== "crop") return ""
  if (previewUrl.value) return previewUrl.value
  const frame = selectedFrames.value[0]
  return frame ? frameFullUrl(frame) : ""
})
const displayedImage = computed(() => {
  const naturalWidth = imageNatural.value.width
  const naturalHeight = imageNatural.value.height
  const boxWidth = stageSize.value.width
  const boxHeight = stageSize.value.height
  if (!naturalWidth || !naturalHeight || !boxWidth || !boxHeight) return null
  const scale = Math.min(boxWidth / naturalWidth, boxHeight / naturalHeight)
  const width = naturalWidth * scale
  const height = naturalHeight * scale
  return { width, height, left: (boxWidth - width) / 2, top: (boxHeight - height) / 2 }
})

watch(() => props.open, (open) => { if (open) void resetAndLoad() }, { immediate: true })
watch(stageRef, (element) => {
  stageObserver?.disconnect()
  if (!element) return
  // 取景区域尺寸变化时重算 2:3 框的屏幕位置。
  stageObserver = new ResizeObserver(() => {
    stageSize.value = { width: element.clientWidth, height: element.clientHeight }
  })
  stageObserver.observe(element)
})
onBeforeUnmount(() => {
  stageObserver?.disconnect()
  releaseObjectUrls()
})

/** 重新打开时清空上一次的选择和预览。 */
async function resetAndLoad() {
  selected.value = []
  step.value = "pick"
  items.value = []
  crop.value = null
  previewUrl.value = ""
  previewToken.value = ""
  actionError.value = ""
  releaseObjectUrls()
  await loadFrames()
}

/** 读取这部作品的全部萃取帧，不包含其它作品。 */
async function loadFrames() {
  loading.value = true
  loadError.value = ""
  try {
    const collected: CuratedFrameDbRow[] = []
    let offset = 0
    let total = 0
    do {
      const page = await listCuratedFramesPage({ movieId: props.movie.id, limit: 100, offset })
      collected.push(...page.items)
      total = page.total
      offset += page.items.length
      if (page.items.length === 0) break
    } while (collected.length < total)
    frames.value = collected
  } catch {
    frames.value = []
    loadError.value = t("userCover.loadFailed")
  } finally {
    loading.value = false
  }
}

/** 切换一张帧的选中状态，最多八张。 */
function toggleFrame(id: string) {
  actionError.value = ""
  if (selected.value.includes(id)) {
    selected.value = selected.value.filter((item) => item !== id)
    return
  }
  if (selected.value.length >= USER_COVER_MAX_FRAMES) {
    actionError.value = t("userCover.tooMany")
    return
  }
  selected.value = [...selected.value, id]
}

/** 一张帧进入取景，多张帧进入自由排版。 */
async function continueFromPick() {
  actionError.value = ""
  if (selected.value.length === 1) {
    crop.value = null
    previewUrl.value = ""
    step.value = "crop"
    return
  }
  if (selected.value.length > 1) {
    busy.value = true
    try {
      aspects.value = await Promise.all(selected.value.map(async id => ({ id, aspect: await readImageAspect(frameSources.value[id]) })))
      detailIndex.value = 0
      wallIndex.value = 0
      step.value = "collage"
    } catch {
      actionError.value = t("userCover.imageFailed")
    } finally {
      busy.value = false
    }
  }
}

function startManualArrangement() {
  items.value = initialFrameArrangement(aspects.value)
  step.value = "arrange"
  actionError.value = ""
}

/** 同一次预览合成详情图和墙卡，保存后同时更新两张图片。 */
async function saveCollage() {
  if (!detailLayout.value || !wallLayout.value || busy.value) return
  busy.value = true
  actionError.value = ""
  try {
    const preview = await library.previewMovieUserCover(props.movie.id, { ...detailLayout.value, wallItems: wallLayout.value.items })
    const movie = await library.setMovieUserCover(props.movie.id, {
      sourceKind: "composition", previewToken: preview.previewToken, crop: { x: 0, y: 0, width: 1, height: 1 },
    })
    emit("applied", movie)
    emit("update:open", false)
  } catch (error) {
    actionError.value = messageFor(error)
  } finally {
    busy.value = false
  }
}

/** 把当前排版交给服务端或 Mock 合成，再进入 2:3 取景。 */
async function continueFromArrange() {
  busy.value = true
  actionError.value = ""
  try {
    const preview = await library.previewMovieUserCover(props.movie.id, {
      canvasWidth: USER_COVER_CANVAS_WIDTH,
      canvasHeight: USER_COVER_CANVAS_HEIGHT,
      items: items.value,
    })
    previewToken.value = preview.previewToken
    previewUrl.value = resolveUserCoverPreviewUrl(preview.imagePath)
    crop.value = null
    step.value = "crop"
  } catch (error) {
    actionError.value = messageFor(error)
  } finally {
    busy.value = false
  }
}

/** 保存单帧裁切或合成图裁切。 */
async function saveCover() {
  if (!crop.value) return
  busy.value = true
  actionError.value = ""
  try {
    const movie = previewToken.value
      ? await library.setMovieUserCover(props.movie.id, {
          sourceKind: "composition",
          previewToken: previewToken.value,
          crop: crop.value,
        })
      : await library.setMovieUserCover(props.movie.id, {
          sourceKind: "single_frame",
          frameId: selected.value[0],
          crop: crop.value,
        })
    emit("applied", movie)
    emit("update:open", false)
  } catch (error) {
    actionError.value = messageFor(error)
  } finally {
    busy.value = false
  }
}

/** 返回上一步，已生成的预览在重新排版后失效。 */
function goBack() {
  actionError.value = ""
  if (step.value === "crop" && previewToken.value) {
    previewToken.value = ""
    previewUrl.value = ""
    step.value = "arrange"
    return
  }
  step.value = step.value === "arrange" ? "collage" : "pick"
}

/** 记录取景图的原始尺寸，并给出初始 2:3 框。 */
function onCropImageLoad(event: Event) {
  const image = event.target
  if (!(image instanceof HTMLImageElement) || image.naturalWidth < 1 || image.naturalHeight < 1) return
  imageNatural.value = { width: image.naturalWidth, height: image.naturalHeight }
  crop.value = largestTwoByThreeCrop(image.naturalWidth, image.naturalHeight)
}

/** 拖动 2:3 取景框。 */
function startCropDrag(event: PointerEvent) {
  const current = crop.value
  const displayed = displayedImage.value
  if (!current || !displayed) return
  event.preventDefault()
  const startX = event.clientX
  const startY = event.clientY
  const origin = { ...current }
  const move = (pointer: PointerEvent) => {
    crop.value = moveNormCrop(origin, (pointer.clientX - startX) / displayed.width, (pointer.clientY - startY) / displayed.height)
  }
  const stop = () => {
    window.removeEventListener("pointermove", move)
    window.removeEventListener("pointerup", stop)
  }
  window.addEventListener("pointermove", move)
  window.addEventListener("pointerup", stop)
}

/** 从右下角缩放 2:3 取景框。 */
function startCropResize(event: PointerEvent) {
  const current = crop.value
  const displayed = displayedImage.value
  if (!current || !displayed) return
  event.preventDefault()
  event.stopPropagation()
  const startX = event.clientX
  const origin = current.width
  const move = (pointer: PointerEvent) => {
    crop.value = resizeNormCrop(imageNatural.value.width, imageNatural.value.height, current, origin + (pointer.clientX - startX) / displayed.width)
  }
  const stop = () => {
    window.removeEventListener("pointermove", move)
    window.removeEventListener("pointerup", stop)
  }
  window.addEventListener("pointermove", move)
  window.addEventListener("pointerup", stop)
}

/** 拖动排版中的一帧，并把它放到最上层。 */
function startItemDrag(event: PointerEvent, frameId: string) {
  const board = boardRef.value
  const item = items.value.find((entry) => entry.frameId === frameId)
  if (!board || !item) return
  event.preventDefault()
  items.value = bringToFront(items.value, frameId)
  const scale = boardScale(board)
  const startX = event.clientX
  const startY = event.clientY
  const origin = item
  const move = (pointer: PointerEvent) => {
    const front = items.value.find((entry) => entry.frameId === frameId)
    items.value = items.value.map((entry) => entry.frameId === frameId
      ? moveArrangementItem({ ...origin, z: front?.z ?? origin.z }, (pointer.clientX - startX) * scale.x, (pointer.clientY - startY) * scale.y)
      : entry)
  }
  const stop = () => {
    window.removeEventListener("pointermove", move)
    window.removeEventListener("pointerup", stop)
  }
  window.addEventListener("pointermove", move)
  window.addEventListener("pointerup", stop)
}

/** 缩放排版中的一帧，保持它自己的宽高比。 */
function startItemResize(event: PointerEvent, frameId: string) {
  const board = boardRef.value
  const item = items.value.find((entry) => entry.frameId === frameId)
  if (!board || !item) return
  event.preventDefault()
  event.stopPropagation()
  const scale = boardScale(board)
  const startX = event.clientX
  const origin = item.width
  const move = (pointer: PointerEvent) => {
    items.value = items.value.map((entry) => entry.frameId === frameId
      ? resizeArrangementItem(item, origin + (pointer.clientX - startX) * scale.x)
      : entry)
  }
  const stop = () => {
    window.removeEventListener("pointermove", move)
    window.removeEventListener("pointerup", stop)
  }
  window.addEventListener("pointermove", move)
  window.addEventListener("pointerup", stop)
}

/** 把指定帧移到最前。 */
function bringToFront(source: UserCoverArrangementItem[], frameId: string): UserCoverArrangementItem[] {
  const maxZ = source.reduce((max, item) => Math.max(max, item.z), 0)
  return source.map((item) => item.frameId === frameId ? { ...item, z: maxZ + 1 } : item)
}

/** 把屏幕位移换算成画布像素。 */
function boardScale(board: HTMLElement) {
  const rect = board.getBoundingClientRect()
  return {
    x: USER_COVER_CANVAS_WIDTH / Math.max(1, rect.width),
    y: USER_COVER_CANVAS_HEIGHT / Math.max(1, rect.height),
  }
}

/** 读取原帧尺寸以匹配拼图格。 */
function readImageAspect(url: string): Promise<number> {
  return new Promise((resolve, reject) => {
    const image = new Image()
    image.onload = () => resolve(image.naturalWidth > 0 && image.naturalHeight > 0 ? image.naturalWidth / image.naturalHeight : 16 / 9)
    image.onerror = () => reject(new Error("image unavailable"))
    image.src = url
  })
}

/** 按 ID 找回已加载的萃取帧。 */
function frameById(id: string): CuratedFrameDbRow {
  return frames.value.find((frame) => frame.id === id) ?? frames.value[0] ?? {
    id, movieId: props.movie.id, title: "", code: "", actors: [], positionSec: 0, capturedAt: "", tags: [],
  }
}

/** 列表用缩略图，取景和排版用原图。 */
function frameThumbUrl(frame: CuratedFrameDbRow): string {
  return frame.imageBlob ? frameObjectUrl(frame) : curatedFrameThumbnailUrl(frame.id)
}

/** 原图地址优先使用 Mock 里的本地字节。 */
function frameFullUrl(frame: CuratedFrameDbRow): string {
  return frame.imageBlob ? frameObjectUrl(frame) : curatedFrameImageUrl(frame.id)
}

/** 同一张本地帧只创建一次对象地址。 */
function frameObjectUrl(frame: CuratedFrameDbRow): string {
  const existing = objectUrls.get(frame.id)
  if (existing) return existing
  const url = URL.createObjectURL(frame.imageBlob ?? new Blob())
  objectUrls.set(frame.id, url)
  return url
}

/** 关闭时释放本地对象地址。 */
function releaseObjectUrls() {
  for (const url of objectUrls.values()) URL.revokeObjectURL(url)
  objectUrls.clear()
}

/** 把接口错误码换成界面语言。 */
function messageFor(error: unknown): string {
  const code = error instanceof HttpClientError ? error.apiError?.code : ""
  if (code === "USER_COVER_FRAME_NOT_FOUND") return t("userCover.frameMissing")
  if (code === "USER_COVER_PREVIEW_EXPIRED") return t("userCover.previewExpired")
  if (code === "USER_COVER_INVALID") return t("userCover.invalid")
  return t("userCover.saveFailed")
}

/** 忙碌时不关闭，避免保存中丢掉取景。 */
function onOpenChange(open: boolean) {
  if (busy.value) return
  emit("update:open", open)
}
</script>

<template>
  <Dialog :open="open" @update:open="onOpenChange">
    <DialogContent class="max-h-[min(44rem,calc(100%-2rem))] overflow-y-auto sm:max-w-4xl">
      <DialogHeader>
        <DialogTitle>{{ t("userCover.title") }}</DialogTitle>
        <DialogDescription class="sr-only">{{ t("userCover.description") }}</DialogDescription>
      </DialogHeader>

      <p v-if="loading" class="text-sm text-muted-foreground">{{ t("userCover.loading") }}</p>
      <div v-else-if="loadError" class="flex flex-col gap-3">
        <p class="text-sm text-destructive">{{ loadError }}</p>
        <Button type="button" variant="outline" class="w-fit rounded-full" @click="loadFrames">{{ t("userCover.retry") }}</Button>
      </div>
      <p v-else-if="frames.length === 0" data-user-cover-empty class="text-sm text-muted-foreground">{{ t("userCover.empty") }}</p>

      <div v-else-if="step === 'pick'" data-user-cover-step="pick" class="grid grid-cols-3 gap-2 sm:grid-cols-4">
        <button
          v-for="frame in frames"
          :key="frame.id"
          type="button"
          class="relative aspect-video overflow-hidden rounded-xl border border-border/70 focus-visible:ring-2 focus-visible:ring-ring"
          :class="selected.includes(frame.id) ? 'ring-2 ring-primary' : ''"
          :aria-pressed="selected.includes(frame.id)"
          :disabled="busy"
          :aria-label="`${frame.code} · ${frame.positionSec}s`"
          :data-user-cover-frame="frame.id"
          @click="toggleFrame(frame.id)"
        >
          <span v-if="selected.includes(frame.id)" class="absolute top-1 right-1 grid size-6 place-items-center rounded-full bg-primary text-xs font-medium text-primary-foreground">{{ selected.indexOf(frame.id) + 1 }}</span>
          <img loading="lazy" :src="frameThumbUrl(frame)" alt="" class="size-full object-cover" />
        </button>
      </div>

      <div v-else-if="step === 'collage' && detailLayout && wallLayout" data-user-cover-step="collage" class="grid items-start gap-4 sm:grid-cols-[2fr_1fr]">
        <UserCoverCollagePreview :label="t('userCover.detailLayout')" v-model:index="detailIndex" :layouts="detailLayouts" :sources="frameSources" :disabled="busy" />
        <UserCoverCollagePreview class="w-full max-w-48 sm:max-w-none" :label="t('userCover.wallLayout')" v-model:index="wallIndex" :layouts="wallLayouts" :sources="frameSources" :disabled="busy" />
      </div>

      <div
        v-else-if="step === 'arrange'"
        ref="boardRef"
        data-user-cover-step="arrange"
        class="relative w-full overflow-hidden rounded-2xl bg-[#141826]"
        :style="{ aspectRatio: `${USER_COVER_CANVAS_WIDTH} / ${USER_COVER_CANVAS_HEIGHT}` }"
      >
        <div
          v-for="item in items"
          :key="item.frameId"
          class="absolute touch-none"
          :style="{ left: `${(item.x / USER_COVER_CANVAS_WIDTH) * 100}%`, top: `${(item.y / USER_COVER_CANVAS_HEIGHT) * 100}%`, width: `${(item.width / USER_COVER_CANVAS_WIDTH) * 100}%`, height: `${(item.height / USER_COVER_CANVAS_HEIGHT) * 100}%`, zIndex: item.z }"
          @pointerdown="startItemDrag($event, item.frameId)"
        >
          <img :src="frameFullUrl(frameById(item.frameId))" alt="" class="size-full object-fill" />
          <button type="button" class="absolute right-0 bottom-0 size-11 cursor-nwse-resize rounded-tl-xl bg-background/80" :aria-label="t('userCover.resizeFrame')" @pointerdown="startItemResize($event, item.frameId)" />
        </div>
      </div>

      <div v-else ref="stageRef" data-user-cover-step="crop" class="relative h-80 w-full overflow-hidden rounded-2xl bg-zinc-950 sm:h-96">
        <img v-if="cropSource" :src="cropSource" alt="" class="size-full object-contain" @load="onCropImageLoad" @error="actionError = t('userCover.imageFailed')" />
        <div
          v-if="crop && displayedImage"
          class="absolute touch-none border-2 border-primary shadow-[0_0_0_9999px_rgba(0,0,0,0.45)]"
          tabindex="0"
          role="application"
          :aria-label="t('userCover.cropAria')"
          :style="{ left: `${displayedImage.left + crop.x * displayedImage.width}px`, top: `${displayedImage.top + crop.y * displayedImage.height}px`, width: `${crop.width * displayedImage.width}px`, height: `${crop.height * displayedImage.height}px` }"
          @pointerdown="startCropDrag"
        >
          <button type="button" class="absolute right-0 bottom-0 size-11 cursor-nwse-resize" :aria-label="t('userCover.resizeCrop')" @pointerdown="startCropResize" />
        </div>
      </div>

      <p v-if="actionError" class="text-sm text-destructive">{{ actionError }}</p>
      <DialogFooter class="gap-2 sm:justify-between">
        <Button v-if="step !== 'pick'" type="button" variant="outline" class="rounded-full" :disabled="busy" @click="goBack">{{ t("userCover.back") }}</Button>
        <div class="flex flex-wrap gap-2 sm:ml-auto">
          <Button v-if="step === 'pick'" type="button" class="rounded-full" :disabled="selected.length === 0 || busy" @click="continueFromPick">
            {{ busy ? t("userCover.loading") : selected.length > 1 ? t("userCover.collage") : t("userCover.crop") }}
          </Button>
          <template v-else-if="step === 'collage'">
            <Button type="button" variant="outline" class="rounded-full" :disabled="busy" @click="startManualArrangement">{{ t("userCover.manual") }}</Button>
            <Button type="button" class="rounded-full" :disabled="busy" @click="saveCollage">{{ busy ? t("userCover.saving") : t("userCover.save") }}</Button>
          </template>
          <Button v-else-if="step === 'arrange'" type="button" class="rounded-full" :disabled="busy" @click="continueFromArrange">{{ t("userCover.crop") }}</Button>
          <Button v-else type="button" class="rounded-full" :disabled="busy || !crop" @click="saveCover">{{ busy ? t("userCover.saving") : t("userCover.save") }}</Button>
        </div>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
