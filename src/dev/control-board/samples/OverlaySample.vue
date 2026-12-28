<script setup lang="ts">
import { onMounted, ref } from "vue"
import { Button } from "@/components/ui/button"
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from "@/components/ui/context-menu"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogScrollContent,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import MovieDeleteConfirmDialog from "@/components/jav-library/MovieDeleteConfirmDialog.vue"

const props = defineProps<{
  kind:
    | "dialog"
    | "dialog-scroll"
    | "movie-delete-trash"
    | "movie-delete-permanent"
    | "dropdown-menu"
    | "context-menu"
    | "popover"
    | "select"
  interactive: boolean
  resetKey: number
}>()

const open = ref(!props.interactive)
const selectedValue = ref("date-desc")
const demoNotice = ref("")

onMounted(() => {
  // ContextMenuRoot is uncontrolled. Use its real trigger to open the preview.
  if (props.kind === "context-menu" && !props.interactive) {
    document.querySelector('[data-slot="context-menu-trigger"]')?.dispatchEvent(
      new MouseEvent("contextmenu", { bubbles: true, cancelable: true, clientX: 36, clientY: 62 }),
    )
  }
})

function onDemoConfirm(label: string) {
  demoNotice.value = `已模拟确认「${label}」，真实资料库与文件未变化`
}
</script>

<template>
  <div class="flex flex-col gap-2">
    <div
      v-if="demoNotice"
      data-board-demo-notice
      role="status"
      class="rounded-lg border border-success/40 bg-success/10 px-2.5 py-1.5 text-[11px] text-foreground"
    >
      {{ demoNotice }}
    </div>

    <template v-if="kind === 'dialog'">
      <Dialog v-model:open="open">
        <DialogTrigger as-child>
          <Button
            size="sm"
            variant="outline"
          >
            打开 Dialog 示例
          </Button>
        </DialogTrigger>
        <DialogContent class="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>基础对话框</DialogTitle>
            <DialogDescription>
              确定要保存本次修改吗？
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              size="sm"
              variant="outline"
              @click="open = false"
            >
              关闭
            </Button>
            <Button
              size="sm"
              @click="onDemoConfirm('保存设置'); open = false"
            >
              确认
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </template>

    <template v-else-if="kind === 'dialog-scroll'">
      <Dialog v-model:open="open">
        <DialogTrigger as-child>
          <Button
            size="sm"
            variant="outline"
          >
            打开可滚动弹窗
          </Button>
        </DialogTrigger>
        <DialogScrollContent class="max-w-sm">
          <DialogHeader>
            <DialogTitle>长内容滚动弹窗</DialogTitle>
            <DialogDescription>
              使用真实 DialogScrollContent 原语。
            </DialogDescription>
          </DialogHeader>
          <div class="space-y-2 text-xs text-muted-foreground">
            <p
              v-for="idx in 4"
              :key="idx"
            >
              第 {{ idx }} 段脱敏说明文字，用于核对边距、标题对齐和滚动容器表现。
            </p>
          </div>
          <DialogFooter>
            <Button
              size="sm"
              variant="outline"
              @click="open = false"
            >
              关闭
            </Button>
          </DialogFooter>
        </DialogScrollContent>
      </Dialog>
    </template>

    <template v-else-if="kind === 'movie-delete-trash'">
      <div class="flex items-center gap-2">
        <Button
          size="sm"
          variant="outline"
          @click="open = true"
        >
          打开移至回收站弹窗
        </Button>
      </div>
      <MovieDeleteConfirmDialog
        v-model:open="open"
        variant="trash"
        @confirm="onDemoConfirm('移至回收站')"
      />
    </template>

    <template v-else-if="kind === 'movie-delete-permanent'">
      <div class="flex items-center gap-2">
        <Button
          size="sm"
          variant="destructive"
          @click="open = true"
        >
          打开永久删除弹窗
        </Button>
      </div>
      <MovieDeleteConfirmDialog
        v-model:open="open"
        variant="permanent"
        @confirm="onDemoConfirm('永久删除')"
      />
    </template>

    <template v-else-if="kind === 'dropdown-menu'">
      <DropdownMenu v-model:open="open">
        <DropdownMenuTrigger as-child>
          <Button
            size="sm"
            variant="outline"
          >
            更多操作
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          <DropdownMenuItem @select="onDemoConfirm('刷新元数据')">
            刷新元数据
          </DropdownMenuItem>
          <DropdownMenuItem @select="onDemoConfirm('复制引用')">
            复制引用
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            variant="destructive"
            @select="onDemoConfirm('移至回收站')"
          >
            移至回收站
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </template>

    <template v-else-if="kind === 'context-menu'">
      <ContextMenu>
        <ContextMenuTrigger as-child>
          <div class="flex h-16 w-60 items-center justify-center rounded-xl border border-dashed border-border bg-card text-xs text-muted-foreground">
            右键菜单触发区域
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuItem @select="onDemoConfirm('查看详情')">
            查看详情
          </ContextMenuItem>
          <ContextMenuItem @select="onDemoConfirm('添加到收藏')">
            添加到收藏
          </ContextMenuItem>
          <ContextMenuItem
            variant="destructive"
            @select="onDemoConfirm('移除')"
          >
            移除
          </ContextMenuItem>
        </ContextMenuContent>
      </ContextMenu>
    </template>

    <template v-else-if="kind === 'popover'">
      <Popover v-model:open="open">
        <PopoverTrigger as-child>
          <Button
            size="sm"
            variant="outline"
          >
            打开气泡面板
          </Button>
        </PopoverTrigger>
        <PopoverContent
          align="start"
          class="w-60 space-y-1.5 text-xs"
        >
          <div class="font-semibold text-foreground">
            筛选说明
          </div>
          <p class="text-muted-foreground">
            选择一个或多个标签来筛选影片。
          </p>
        </PopoverContent>
      </Popover>
    </template>

    <template v-else>
      <Select
        v-model="selectedValue"
        v-model:open="open"
      >
        <SelectTrigger class="w-48">
          <SelectValue placeholder="排序方式" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="date-desc">
            按发布日期降序
          </SelectItem>
          <SelectItem value="added-desc">
            按最近导入
          </SelectItem>
          <SelectItem value="rating-desc">
            按个人评分
          </SelectItem>
        </SelectContent>
      </Select>
    </template>
  </div>
</template>
