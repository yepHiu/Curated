<script setup lang="ts">
import { computed } from "vue"
import { Settings2 } from "lucide-vue-next"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

/** 阅读器底栏菜单相对整条工具栏的垂直间距，避免遮住 HUD。 */
const READER_TOOLBAR_MENU_SIDE_OFFSET = 8
/** 菜单与视口边缘的碰撞内边距，给上方留出呼吸距离。 */
const READER_TOOLBAR_MENU_COLLISION_PADDING = 8

type ReaderMode = "page" | "scroll"
type ReaderFit = "contain" | "width"
type ReaderDirection = "ltr" | "rtl"

const autoStitch = defineModel<boolean>("autoStitch")
const props = defineProps<{
  kind: "comics" | "photos"
  mode: ReaderMode
  fit: ReaderFit
  direction: ReaderDirection
  anchor?: HTMLElement
}>()

const emit = defineEmits<{
  "update:mode": [value: ReaderMode]
  "update:fit": [value: ReaderFit]
  "update:direction": [value: ReaderDirection]
  menu: [open: boolean]
}>()

const { t } = useI18n()

const modeLabelKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerMode" : "settings.comicReaderMode",
)
const fitLabelKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerFit" : "settings.comicReaderFit",
)
const directionLabelKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerDirection" : "settings.comicReaderDirection",
)
const modePageKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerModePage" : "settings.comicReaderModePage",
)
const modeScrollKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerModeScroll" : "settings.comicReaderModeScroll",
)
const fitContainKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerFitContain" : "settings.comicReaderFitContain",
)
const fitWidthKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerFitWidth" : "settings.comicReaderFitWidth",
)
const directionLtrKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerDirectionLtr" : "settings.comicReaderDirectionLtr",
)
const directionRtlKey = computed(() =>
  props.kind === "photos" ? "settings.photoViewerDirectionRtl" : "settings.comicReaderDirectionRtl",
)


/** 切换翻页或滚动模式。 */
function selectMode(value: unknown) {
  if (value === "page" || value === "scroll") {
    emit("update:mode", value)
  }
}

/** 切换完整页或适应宽度。 */
function selectFit(value: unknown) {
  if (value === "contain" || value === "width") {
    emit("update:fit", value)
  }
}

/** 切换从左到右或从右到左。 */
function selectDirection(value: unknown) {
  if (value === "ltr" || value === "rtl") {
    emit("update:direction", value)
  }
}

</script>

<template>
  <DropdownMenu @update:open="emit('menu', $event)">
    <DropdownMenuTrigger as-child>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        class="size-11 rounded-full hover:bg-white/15 hover:text-white data-[state=open]:bg-white/15"
        data-reader-settings-trigger
        :aria-label="t('bookBrowser.readerSettings')"
        :title="t('bookBrowser.readerSettings')"
      >
        <Settings2 />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent
      side="top"
      align="center"
      :side-offset="READER_TOOLBAR_MENU_SIDE_OFFSET"
      :side-flip="false"
      :collision-padding="READER_TOOLBAR_MENU_COLLISION_PADDING"
      :reference="anchor"
      class="w-56 rounded-2xl border-border/70"
      data-reader-settings-menu
      @click.stop
    >
      <DropdownMenuLabel class="font-normal text-muted-foreground">
        {{ t("bookBrowser.readerSettings") }}
      </DropdownMenuLabel>
      <DropdownMenuSeparator />
      <p class="px-2 pb-1 pt-1.5 text-xs text-muted-foreground">{{ t(modeLabelKey) }}</p>
      <DropdownMenuGroup>
        <DropdownMenuRadioGroup :model-value="mode" @update:model-value="selectMode">
          <DropdownMenuRadioItem class="min-h-11 lg:min-h-8" value="page">{{ t(modePageKey) }}</DropdownMenuRadioItem>
          <DropdownMenuRadioItem class="min-h-11 lg:min-h-8" value="scroll">{{ t(modeScrollKey) }}</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuGroup>
      <DropdownMenuCheckboxItem v-if="kind === 'photos' && mode === 'page'" v-model="autoStitch"
        class="min-h-11 lg:min-h-8" data-reader-auto-stitch>
        {{ t('settings.photoAutoStitch') }}
      </DropdownMenuCheckboxItem>
      <template v-if="mode === 'scroll'">
        <DropdownMenuSeparator />
        <p class="px-2 pb-1 pt-1.5 text-xs text-muted-foreground">{{ t(fitLabelKey) }}</p>
        <DropdownMenuGroup>
          <DropdownMenuRadioGroup :model-value="fit" @update:model-value="selectFit">
            <DropdownMenuRadioItem class="min-h-11 lg:min-h-8" value="contain">{{ t(fitContainKey) }}</DropdownMenuRadioItem>
            <DropdownMenuRadioItem class="min-h-11 lg:min-h-8" value="width">{{ t(fitWidthKey) }}</DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </template>
      <DropdownMenuSeparator />
      <p class="px-2 pb-1 pt-1.5 text-xs text-muted-foreground">{{ t(directionLabelKey) }}</p>
      <DropdownMenuGroup>
        <DropdownMenuRadioGroup :model-value="direction" @update:model-value="selectDirection">
          <DropdownMenuRadioItem class="min-h-11 lg:min-h-8" value="ltr">{{ t(directionLtrKey) }}</DropdownMenuRadioItem>
          <DropdownMenuRadioItem class="min-h-11 lg:min-h-8" value="rtl">{{ t(directionRtlKey) }}</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuGroup>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
