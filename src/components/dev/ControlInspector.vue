<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue"
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import { copyTextToClipboard } from "@/lib/clipboard"
import { controlAt, controlSelector, cssPixels, elementName, innerAt } from "./control-measurement"

const props = defineProps<{ page: string; showTrigger: boolean }>()
const active = defineModel<boolean>("active", { required: true })
const emit = defineEmits<{ start: [] }>()
const { t } = useI18n()
const pinned = ref(false)
const target = shallowRef<Element | null>(null)
const inner = shallowRef<Element | null>(null)
const box = shallowRef<DOMRect | null>(null)
const name = ref("")
const padding = ref("")
const border = ref("")
const font = ref("")
const feedback = ref("")
const panelAtTop = ref(false)
const size = computed(() => box.value ? `${cssPixels(box.value.width)} × ${cssPixels(box.value.height)} CSS px` : "")
const parent = computed(() => {
  const el = target.value?.parentElement
  return el && el !== document.documentElement ? el : null
})

let pointer: { x: number; y: number } | null = null
let frame = 0
const ownUI = "[data-control-inspector]"
function belongsToInspector(element: EventTarget | null) {
  return element instanceof Element && !!element.closest(ownUI)
}

function resume() {
  pinned.value = false
  target.value = null
  inner.value = null
  box.value = null
  feedback.value = ""
}

function measure() {
  const element = target.value
  if (!element?.isConnected || !element.getClientRects().length) {
    resume()
    return
  }
  const rect = element.getBoundingClientRect()
  const prev = box.value
  if (!prev || rect.x !== prev.x || rect.y !== prev.y || rect.width !== prev.width || rect.height !== prev.height) {
    box.value = rect
  }
  name.value = elementName(element)
  if (pinned.value) {
    const style = getComputedStyle(element)
    padding.value = style.padding
    border.value = style.borderWidth
    font.value = style.fontSize
    panelAtTop.value = rect.y + rect.height / 2 > window.innerHeight / 2
  }
}

function update() {
  if (!pinned.value && pointer) {
    const hit = document.elementFromPoint(pointer.x, pointer.y)
    target.value = hit && !belongsToInspector(hit) ? controlAt(hit) : null
  }
  if (target.value) measure()
  else box.value = null
  frame = requestAnimationFrame(update)
}

function move(event: PointerEvent) {
  pointer = { x: event.clientX, y: event.clientY }
}

function leave(event: PointerEvent) {
  if (event.relatedTarget === null) pointer = null
  if (!pointer && !pinned.value) target.value = null
}

function capture(event: MouseEvent) {
  if (belongsToInspector(event.target)) return
  event.preventDefault()
  event.stopImmediatePropagation()
  if (event.type !== "click" || event.button !== 0 || pinned.value) return
  const hit = event.target
  if (!(hit instanceof Element)) return
  target.value = controlAt(hit)
  inner.value = innerAt(hit, event.clientX, event.clientY)
  pinned.value = true
  measure()
}

function select(element: Element | null) {
  if (!element?.isConnected) return
  target.value = element
  feedback.value = ""
  measure()
}

async function copy() {
  measure()
  const selected = target.value
  if (!selected) return
  try {
    const attributes = ["id", "name"].flatMap(key => {
      const value = selected.getAttribute(key)
      return value === null ? [] : [key + "=" + JSON.stringify(value)]
    })
    const text = [
      name.value + " · " + size.value,
      "<" + [selected.localName, ...attributes].join(" ") + ">",
      "CSS: " + controlSelector(selected),
      t("inspector.padding") + " " + padding.value,
      t("inspector.border") + " " + border.value,
      t("inspector.font") + " " + font.value,
    ].join("\n")
    await copyTextToClipboard(text)
    if (selected === target.value) feedback.value = t("inspector.copied")
  } catch {
    if (selected === target.value) feedback.value = t("inspector.copyFailed")
  }
}

function keydown(event: KeyboardEvent) {
  const toggle = event.altKey && event.shiftKey && !event.metaKey && !event.ctrlKey && event.code === "KeyM"
  if (!toggle && !(active.value && event.key === "Escape")) return
  event.preventDefault()
  event.stopImmediatePropagation()
  if (!event.repeat) active.value = toggle ? !active.value : false
}

watch(() => props.page, () => { active.value = false })
watch(active, (enabled, _, onCleanup) => {
  if (!enabled) return
  emit("start")
  const events = new AbortController()
  const options = { capture: true, signal: events.signal }
  window.addEventListener("pointermove", move, options)
  window.addEventListener("pointerout", leave, options)
  for (const type of ["pointerdown", "pointerup", "mousedown", "mouseup", "click", "auxclick", "dblclick", "contextmenu", "dragstart"] as const) {
    window.addEventListener(type, capture, options)
  }
  const hovered = document.querySelectorAll(":hover")
  const last = hovered.item(hovered.length - 1)
  if (last && !belongsToInspector(last)) target.value = controlAt(last)
  frame = requestAnimationFrame(update)
  onCleanup(() => {
    events.abort()
    cancelAnimationFrame(frame)
    pointer = null
    resume()
  })
}, { immediate: true })

onMounted(() => window.addEventListener("keydown", keydown, true))
onBeforeUnmount(() => window.removeEventListener("keydown", keydown, true))
</script>

<template>
  <Teleport to="body">
    <Button v-if="showTrigger && !active" data-control-inspector class="fixed right-3 bottom-3 z-50 shadow" size="sm" variant="secondary"
      aria-keyshortcuts="Alt+Shift+M" :title="t('inspector.measure') + ' · Alt ⇧ M'" @click="active = true">
      {{ t("inspector.measure") }}
    </Button>
    <div v-if="active" data-control-inspector class="pointer-events-none fixed inset-0 z-[2147483647] overflow-hidden">
      <template v-if="box">
        <div aria-hidden="true" data-measure-outline class="absolute outline-2 outline-primary"
          :style="{ left: box.x + 'px', top: box.y + 'px', width: box.width + 'px', height: box.height + 'px' }" />
        <div class="measure-label absolute max-w-[calc(100%-1rem)] truncate rounded bg-primary px-2 py-1 text-xs font-medium text-primary-foreground shadow"
          :style="{ '--x': box.x + 'px', left: 'var(--x)', top: 'clamp(4px, ' + (box.top >= 32 ? box.top - 28 : box.bottom + 4) + 'px, calc(100% - 28px))' }">
          {{ name }} · {{ size }}
        </div>
      </template>
      <div v-if="!pinned" class="absolute bottom-3 left-1/2 max-w-[calc(100%-1rem)] -translate-x-1/2 rounded-lg border bg-popover px-3 py-2 text-center text-xs text-popover-foreground shadow">
        {{ t("inspector.hint") }}
      </div>
      <section v-else class="pointer-events-auto absolute right-2 max-h-[48dvh] w-80 max-w-[calc(100%-1rem)] space-y-2 overflow-y-auto rounded-xl border bg-popover p-3 text-xs text-popover-foreground shadow-lg"
        :class="panelAtTop ? 'top-2' : 'bottom-2'" :aria-label="t('inspector.measure')" @pointerdown.stop @click.stop>
        <div class="break-words font-semibold">{{ name }} · {{ size }}</div>
        <dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 tabular-nums">
          <dt>{{ t("inspector.padding") }}</dt><dd>{{ padding }}</dd>
          <dt>{{ t("inspector.border") }}</dt><dd>{{ border }}</dd>
          <dt>{{ t("inspector.font") }}</dt><dd>{{ font }}</dd>
        </dl>
        <div class="flex flex-wrap gap-1">
          <Button size="sm" variant="outline" :disabled="!inner?.isConnected || inner === target" @click="select(inner)">{{ t("inspector.inner") }}</Button>
          <Button size="sm" variant="outline" :disabled="!parent" @click="select(parent)">{{ t("inspector.parent") }}</Button>
          <Button size="sm" variant="secondary" @click="copy">{{ t("inspector.copy") }}</Button>
          <Button size="sm" variant="ghost" @click="resume">{{ t("inspector.resume") }}</Button>
          <Button size="sm" variant="ghost" @click="active = false">{{ t("inspector.exit") }}</Button>
        </div>
        <p v-if="feedback" role="status">{{ feedback }}</p>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.measure-label {
  transform: translateX(clamp(calc(8px - var(--x)), 0px, calc(100vw - var(--x) - 100% - 8px)));
}
</style>
