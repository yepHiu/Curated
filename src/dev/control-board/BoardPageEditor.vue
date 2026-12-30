<script setup lang="ts">
import { computed, ref } from "vue"
import { Check, Search, Trash2 } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { BOARD_SPECIMENS } from "./registry"
import { BOARD_SECTIONS } from "./types"
import type { CustomPage } from "./board-pages"

const props = defineProps<{ page: CustomPage; existing: boolean; reserved: string[] }>()
const emit = defineEmits<{ save: [page: CustomPage]; remove: []; close: [] }>()
const title = ref(props.page.title)
const selected = ref(new Set(props.page.ids))
const filter = ref("")
const onlySelected = ref(false)
const deleting = ref(false)
const duplicate = computed(() => props.reserved.includes(title.value.trim()))
const sections = new Map(BOARD_SECTIONS.map(section => [section.id, section.title]))
const matches = computed(() => {
  const q = filter.value.trim().toLowerCase()
  return BOARD_SPECIMENS.filter(item => (!onlySelected.value || selected.value.has(item.id)) &&
    [item.id, item.title, item.symbolName, item.group, sections.get(item.section)].join(" ").toLowerCase().includes(q))
})
function toggle(id: string) {
  if (selected.value.has(id)) selected.value.delete(id)
  else selected.value.add(id)
}
function save() {
  if (!title.value.trim() || duplicate.value) return
  emit("save", { id: props.page.id, title: title.value.trim(), ids: [...selected.value] })
}
</script>

<template>
  <Dialog :open="true" @update:open="!$event && emit('close')">
    <DialogContent lang="zh-CN" class="max-h-[90dvh] overflow-y-auto sm:max-w-xl">
      <DialogHeader>
        <DialogTitle>{{ deleting ? '删除页面？' : existing ? '编辑页面' : '新建页面' }}</DialogTitle>
        <DialogDescription>{{ deleting ? '删除「' + page.title + '」只会移除本机的这个页面，原控件仍会保留。' : '选择想放在一起查看的控件。页面保存在本机，可随时编辑。' }}</DialogDescription>
      </DialogHeader>
      <DialogFooter v-if="deleting">
        <Button variant="outline" @click="deleting = false">取消</Button>
        <Button variant="destructive" @click="emit('remove')">确认删除</Button>
      </DialogFooter>
      <form v-else class="grid min-w-0 gap-3" @submit.prevent="save">
        <Input v-model="title" maxlength="48" aria-label="页面名称" placeholder="页面名称，例如：删除操作对照" />
        <p v-if="duplicate" role="alert" class="text-xs text-destructive">该名称已被使用</p>
        <div class="flex items-center gap-2">
          <div class="relative min-w-0 flex-1">
            <Search class="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input v-model="filter" aria-label="筛选样例" placeholder="筛选名称、分组或 ID" class="pl-9" @keydown.enter.prevent />
          </div>
          <Button type="button" size="sm" :variant="onlySelected ? 'secondary' : 'ghost'" :aria-pressed="onlySelected" @click="onlySelected = !onlySelected">只看已选 {{ selected.size }}</Button>
        </div>
        <div class="h-[min(38dvh,22rem)] overflow-y-auto overscroll-contain rounded-xl border p-1">
          <button v-for="item in matches" :key="item.id" type="button" :aria-pressed="selected.has(item.id)" :data-page-item="item.id"
            class="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-xs hover:bg-accent aria-pressed:bg-primary/10" @click="toggle(item.id)">
            <Check class="size-4 shrink-0 text-primary" :class="{ invisible: !selected.has(item.id) }" />
            <span class="min-w-0 flex-1"><span class="block truncate font-medium">{{ item.title }}</span><span class="block truncate font-mono text-[11px] text-muted-foreground">{{ item.id }}</span></span>
            <span class="text-muted-foreground max-sm:hidden">{{ sections.get(item.section) }}</span>
          </button>
          <p v-if="!matches.length" class="p-5 text-center text-sm text-muted-foreground">{{ onlySelected && !selected.size ? '尚未选择控件' : '没有匹配的控件' }}</p>
        </div>
        <DialogFooter>
          <Button v-if="existing" type="button" variant="ghost" class="text-destructive sm:mr-auto" @click="deleting = true"><Trash2 />删除页面</Button>
          <Button type="button" variant="outline" @click="emit('close')">取消</Button>
          <Button type="submit" :disabled="!title.trim() || duplicate">{{ existing ? '保存' : '创建页面' }}</Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
