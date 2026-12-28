<script setup lang="ts">
import { onMounted, ref } from "vue"
import { AlertCircle, Film, RotateCcw } from "lucide-vue-next"
import { toast } from "vue-sonner"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import { Skeleton } from "@/components/ui/skeleton"
import { Toaster } from "@/components/ui/sonner"

const props = defineProps<{
  interactive?: boolean
  variant?: "default" | "icon"
  kind: "toaster" | "skeleton" | "empty" | "business-error"
}>()

onMounted(() => {
  if (props.kind === "toaster" && !props.interactive) {
    toast.success("示例设置已保存", { duration: Infinity })
  }
})

const retryCount = ref(0)

function fireToast(level: "success" | "info" | "error") {
  if (level === "success") {
    toast.success("演示通知：已保存偏好（未写入真实存储）")
  } else if (level === "error") {
    toast.error("演示通知：同步任务失败（脱敏示例）")
  } else {
    toast.info("演示通知：扫描队列共 3 项")
  }
}
</script>

<template>
  <div
    v-if="kind === 'toaster'"
    class="flex flex-wrap items-center gap-2"
  >
    <Toaster />
    <Button
      size="sm"
      variant="outline"
      @click="fireToast('info')"
    >
      触发信息通知
    </Button>
    <Button
      size="sm"
      variant="secondary"
      @click="fireToast('success')"
    >
      触发成功通知
    </Button>
    <Button
      size="sm"
      variant="destructive"
      @click="fireToast('error')"
    >
      触发错误通知
    </Button>
  </div>

  <div
    v-else-if="kind === 'skeleton'"
    class="flex w-72 items-center gap-3 rounded-xl border border-border bg-card p-3"
  >
    <Skeleton class="size-12 rounded-xl" />
    <div class="flex-1 space-y-2">
      <Skeleton class="h-3.5 w-3/4" />
      <Skeleton class="h-3 w-1/2" />
    </div>
  </div>

  <Empty
    v-else-if="kind === 'empty'"
    class="w-72 rounded-xl border border-dashed border-border py-5"
  >
    <EmptyHeader>
      <EmptyMedia :variant="variant ?? 'icon'">
        <Film />
      </EmptyMedia>
      <EmptyTitle>暂无匹配影片</EmptyTitle>
      <EmptyDescription>尝试清除筛选条件或调整搜索关键词。</EmptyDescription>
    </EmptyHeader>
    <EmptyContent>
      <Button
        size="sm"
        variant="outline"
      >
        清除筛选
      </Button>
    </EmptyContent>
  </Empty>

  <div
    v-else
    class="w-80 space-y-2"
  >
    <Alert variant="destructive">
      <AlertCircle />
      <AlertTitle>业务错误态：无法连接到媒体服务</AlertTitle>
      <AlertDescription>
        此为刻意演示的产品错误 UI（区别于画板虚线琥珀色「工具故障」框）。
      </AlertDescription>
    </Alert>
    <div class="flex items-center justify-between text-[11px] text-muted-foreground">
      <span>演示重试次数：{{ retryCount }}</span>
      <Button
        size="sm"
        variant="outline"
        @click="retryCount += 1"
      >
        <RotateCcw class="size-3.5" />
        重试请求
      </Button>
    </div>
  </div>
</template>
