<script setup lang="ts">
import { ref, watch } from "vue"
import { Bold } from "lucide-vue-next"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { Checkbox } from "@/components/ui/checkbox"
import { Switch } from "@/components/ui/switch"
import { Slider } from "@/components/ui/slider"
import { Toggle } from "@/components/ui/toggle"
import type { SpecimenStateId } from "../types"

const props = defineProps<{
  kind: "input" | "label" | "field" | "checkbox" | "switch" | "slider" | "toggle"
  state: SpecimenStateId
  resetKey: number
}>()

const textValue = ref(props.state === "empty" ? "" : "Curated 示例输入")
const checked = ref(true)
const switched = ref(true)
const sliderValue = ref([40])
const togglePressed = ref(false)

watch(
  () => props.resetKey,
  () => {
    textValue.value = "Curated 示例输入"
    checked.value = true
    switched.value = true
    sliderValue.value = [40]
    togglePressed.value = false
  },
)
</script>

<template>
  <div
    v-if="kind === 'input'"
    class="w-64 space-y-2"
  >
    <Input
      v-model="textValue"
      :disabled="state === 'disabled'"
      :aria-invalid="state === 'error' ? true : undefined"
      :placeholder="state === 'empty' ? '请输入关键词…' : '媒体库名称'"
    />
  </div>

  <div
    v-else-if="kind === 'label'"
    class="flex flex-col gap-2"
  >
    <Label for="board-demo-label">媒体库路径标签</Label>
    <Input
      id="board-demo-label"
      placeholder="示例输入框"
      class="w-56"
    />
  </div>

  <div
    v-else-if="kind === 'field'"
    class="w-72 space-y-3"
  >
    <Field :orientation="state === 'selected' ? 'horizontal' : 'vertical'">
      <FieldLabel for="board-field-input">
        资料库显示名
      </FieldLabel>
      <FieldContent>
        <Input
          id="board-field-input"
          v-model="textValue"
          :disabled="state === 'disabled'"
          :aria-invalid="state === 'error' ? true : undefined"
        />
        <FieldDescription>仅影响本地界面显示，不改动磁盘目录。</FieldDescription>
        <FieldError v-if="state === 'error'">
          名称不能为空且长度不超过 64 字符。
        </FieldError>
      </FieldContent>
    </Field>
  </div>

  <div
    v-else-if="kind === 'checkbox'"
    class="flex items-center gap-4"
  >
    <label class="flex items-center gap-2 text-xs">
      <Checkbox
        v-model="checked"
        :disabled="state === 'disabled'"
      />
      <span>已选中项（可切换）</span>
    </label>
  </div>

  <div
    v-else-if="kind === 'switch'"
    class="flex items-center gap-3 text-xs"
  >
    <Switch
      v-model="switched"
      :disabled="state === 'disabled'"
    />
    <span>{{ switched ? "已开启" : "已关闭" }}</span>
  </div>

  <div
    v-else-if="kind === 'slider'"
    class="w-60 space-y-1.5"
    data-board-no-pan
  >
    <Slider
      v-model="sliderValue"
      :max="100"
      :step="1"
      :disabled="state === 'disabled'"
    />
    <div class="text-right font-mono text-[11px] text-muted-foreground tabular-nums">
      {{ sliderValue[0] }}%
    </div>
  </div>

  <div
    v-else
    class="flex flex-wrap items-center gap-2"
  >
    <Toggle
      v-model="togglePressed"
      variant="default"
      size="sm"
      :disabled="state === 'disabled'"
      aria-label="加粗（默认 sm）"
    >
      <Bold />
    </Toggle>
    <Toggle
      v-model="togglePressed"
      variant="outline"
      size="default"
      :disabled="state === 'disabled'"
      aria-label="加粗（轮廓 default）"
    >
      <Bold />
      <span>切换</span>
    </Toggle>
    <Toggle
      v-model="togglePressed"
      variant="outline"
      size="lg"
      :disabled="state === 'disabled'"
      aria-label="加粗（轮廓 lg）"
    >
      <Bold />
      <span>大号</span>
    </Toggle>
  </div>
</template>
