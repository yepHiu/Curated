<script setup lang="ts">
import { ref, watch } from "vue"
import { AlertCircle, ChevronDown, Info } from "lucide-vue-next"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Badge, type BadgeVariants } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Carousel,
  CarouselContent,
  CarouselItem,
  CarouselNext,
  CarouselPrevious,
} from "@/components/ui/carousel"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { Progress } from "@/components/ui/progress"
import { ScrollArea } from "@/components/ui/scroll-area"
import { Separator } from "@/components/ui/separator"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import type { SpecimenStateId } from "../types"

const props = defineProps<{
  kind:
    | "badge"
    | "tabs"
    | "card"
    | "avatar"
    | "alert"
    | "progress"
    | "separator"
    | "collapsible"
    | "carousel"
    | "scroll-area"
  variant?: BadgeVariants["variant"]
  state: SpecimenStateId
  resetKey: number
}>()

const activeTab = ref("overview")
const collapsibleOpen = ref(true)

watch(
  () => props.resetKey,
  () => {
    activeTab.value = "overview"
    collapsibleOpen.value = true
  },
)
</script>

<template>
  <Badge v-if="kind === 'badge' && variant" :variant="variant">{{ variant }}</Badge>
  <div
    v-else-if="kind === 'badge'"
    class="flex max-w-md flex-wrap gap-1.5"
  >
    <Badge variant="default">
      default
    </Badge>
    <Badge variant="secondary">
      secondary
    </Badge>
    <Badge variant="destructive">
      destructive
    </Badge>
    <Badge variant="success">
      success
    </Badge>
    <Badge variant="warning">
      warning
    </Badge>
    <Badge variant="danger">
      danger
    </Badge>
    <Badge variant="info">
      info
    </Badge>
    <Badge variant="outline">
      outline
    </Badge>
  </div>

  <Tabs
    v-else-if="kind === 'tabs'"
    v-model="activeTab"
    class="w-72"
  >
    <TabsList>
      <TabsTrigger value="overview">
        概览
      </TabsTrigger>
      <TabsTrigger value="files">
        文件
      </TabsTrigger>
      <TabsTrigger
        value="locked"
        :disabled="state === 'disabled'"
      >
        元数据
      </TabsTrigger>
    </TabsList>
    <TabsContent
      value="overview"
      class="rounded-xl border border-border bg-card p-3 text-xs"
    >
      概览选项卡演示内容。
    </TabsContent>
    <TabsContent
      value="files"
      class="rounded-xl border border-border bg-card p-3 text-xs"
    >
      共 2 个脱敏示例文件。
    </TabsContent>
    <TabsContent
      value="locked"
      class="rounded-xl border border-border bg-card p-3 text-xs"
    >
      元数据选项卡内容。
    </TabsContent>
  </Tabs>

  <Card
    v-else-if="kind === 'card'"
    class="w-72"
  >
    <CardHeader>
      <CardTitle>卡片标题</CardTitle>
      <CardDescription>使用真实 Card 原语与玻璃表面。</CardDescription>
    </CardHeader>
    <CardContent class="text-xs text-muted-foreground">
      卡片正文内容区域。
    </CardContent>
    <CardFooter class="justify-end gap-2">
      <Button
        size="sm"
        variant="outline"
      >
        取消
      </Button>
      <Button size="sm">
        确认
      </Button>
    </CardFooter>
  </Card>

  <div
    v-else-if="kind === 'avatar'"
    class="flex items-center gap-3"
  >
    <Avatar class="size-8">
      <AvatarFallback>CU</AvatarFallback>
    </Avatar>
    <Avatar class="size-10">
      <AvatarFallback>演</AvatarFallback>
    </Avatar>
    <Avatar class="size-12">
      <AvatarFallback>JP</AvatarFallback>
    </Avatar>
  </div>

  <div
    v-else-if="kind === 'alert'"
    class="w-80 max-w-full space-y-2"
  >
    <Alert :variant="state === 'error' ? 'destructive' : 'default'">
      <AlertCircle v-if="state === 'error'" />
      <Info v-else />
      <AlertTitle>{{ state === "error" ? "同步失败" : "提示信息" }}</AlertTitle>
      <AlertDescription>
        {{ state === "error" ? "演示错误状态：请检查本地存储连接。" : "演示常规提示状态。" }}
      </AlertDescription>
    </Alert>
  </div>

  <div
    v-else-if="kind === 'progress'"
    class="w-64 space-y-1.5"
  >
    <Progress :model-value="state === 'empty' ? 0 : state === 'loading' ? 68 : 42" />
    <div class="text-right font-mono text-[11px] text-muted-foreground tabular-nums">
      {{ state === "empty" ? "0%" : state === "loading" ? "68%" : "42%" }}
    </div>
  </div>

  <div
    v-else-if="kind === 'separator'"
    class="w-64 space-y-2 text-xs"
  >
    <div>水平分割线上方</div>
    <Separator />
    <div class="flex h-5 items-center gap-2">
      <span>左侧</span>
      <Separator orientation="vertical" />
      <span>右侧</span>
    </div>
  </div>

  <Collapsible
    v-else-if="kind === 'collapsible'"
    v-model:open="collapsibleOpen"
    class="w-64 space-y-2"
  >
    <CollapsibleTrigger as-child>
      <Button
        variant="outline"
        size="sm"
        class="w-full justify-between"
      >
        <span>高级筛选选项</span>
        <ChevronDown
          class="size-3.5 transition-transform"
          :class="collapsibleOpen ? 'rotate-180' : ''"
        />
      </Button>
    </CollapsibleTrigger>
    <CollapsibleContent class="rounded-xl border border-border bg-card p-3 text-xs text-muted-foreground">
      可折叠区域正文，重置样例会恢复默认展开状态。
    </CollapsibleContent>
  </Collapsible>

  <div
    v-else-if="kind === 'carousel'"
    class="w-72 px-10"
  >
    <Carousel>
      <CarouselContent>
        <CarouselItem
          v-for="idx in 3"
          :key="idx"
        >
          <div class="flex h-20 items-center justify-center rounded-xl border border-border bg-card text-xs font-medium">
            轮播项 {{ idx }}
          </div>
        </CarouselItem>
      </CarouselContent>
      <CarouselPrevious />
      <CarouselNext />
    </Carousel>
  </div>

  <ScrollArea
    v-else
    data-board-scroll-inner
    class="h-28 w-64 rounded-xl border border-border bg-card p-3"
  >
    <div class="space-y-2 text-xs">
      <div
        v-for="idx in 8"
        :key="idx"
        class="rounded-md bg-muted/60 px-2 py-1"
      >
        滚动项 #{{ idx }} · 独立 ScrollArea
      </div>
    </div>
  </ScrollArea>
</template>
