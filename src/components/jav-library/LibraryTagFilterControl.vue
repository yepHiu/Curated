<script setup lang="ts">
import { computed } from "vue"
import { useI18n } from "vue-i18n"
import LibraryFacetPickerPanel, {
  type FacetPickerGroup,
} from "@/components/jav-library/LibraryFacetPickerPanel.vue"
import type { TagCountEntry } from "@/lib/library-stats"

const props = defineProps<{
  metadataTags: readonly TagCountEntry[]
  userTags: readonly TagCountEntry[]
  selectedTags: readonly string[]
  ltxCount?: number
  ltxSelected?: boolean
}>()

const emit = defineEmits<{
  clear: []
  toggleTag: [tag: string]
  toggleLtx: []
}>()

const { t } = useI18n()

// 仅在选择器内区分来源，普通标签仍按原文写入路由。
const ltxKey = "system:ltx"
const tagPrefix = "tag:"
const selected = computed(/* 系统标签可以和同名用户标签同时选中。 */ () => {
  const values = props.selectedTags.map(/* 普通标签保留原始大小写。 */ tag => tagPrefix + tag)
  if (props.ltxSelected) values.unshift(ltxKey)
  return values
})

/** 选中项使用来源名称，便于单独撤销。 */
function selectedLabel(value: string) {
  return value === ltxKey ? t("ltx.systemTag") : value.slice(tagPrefix.length)
}

/** 系统筛选保留既有链接和已保存视图的字段。 */
function toggle(value: string) {
  if (value === ltxKey) emit("toggleLtx")
  else emit("toggleTag", value.slice(tagPrefix.length))
}

/** 元数据和个人标签沿用按名称匹配的语义。 */
function tagRow(row: TagCountEntry) {
  return { name: row.tag, count: row.count, value: tagPrefix + row.tag }
}

const groups = computed((): FacetPickerGroup[] => {
  const next: FacetPickerGroup[] = []
  if (props.ltxCount || props.ltxSelected) {
    next.push({
      id: "system",
      label: t("library.savedViewTagSystem"),
      ariaKey: "library.ariaFilterSystemTag",
      rows: [{ name: "LTX", count: props.ltxCount ?? 0, value: ltxKey }],
    })
  }
  if (props.userTags.length > 0) {
    next.push({
      id: "user",
      label: t("library.savedViewTagUser"),
      ariaKey: "library.ariaFilterUserTag",
      rows: props.userTags.map(tagRow),
    })
  }
  if (props.metadataTags.length > 0) {
    next.push({
      id: "metadata",
      label: t("library.savedViewTagMetadata"),
      ariaKey: "library.ariaFilterTag",
      rows: props.metadataTags.map(tagRow),
    })
  }
  return next
})
</script>

<template>
  <LibraryFacetPickerPanel
    test-id="library-tag-filter"
    :title="t('library.savedViewTag')"
    :search-label="t('library.savedViewTagSearch')"
    :empty-label="t('library.savedViewTagEmpty')"
    :selected="selected"
    :selected-label="selectedLabel"
    :groups="groups"
    @clear="emit('clear')"
    @toggle="toggle"
  />
</template>
