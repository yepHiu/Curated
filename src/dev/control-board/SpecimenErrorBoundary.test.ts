import { defineComponent, h, nextTick, ref } from "vue"
import { mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import SpecimenErrorBoundary from "./SpecimenErrorBoundary.vue"

describe("SpecimenErrorBoundary", () => {
  it("isolates a render failure, emits status, exposes copy/retry, and recovers on retry", async () => {
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {})
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {})
    try {
      const shouldThrow = ref(true)
      const Flaky = defineComponent({
        setup() {
          return () => {
            if (shouldThrow.value) throw new Error("boom in specimen")
            return h("span", { "data-recovered": "true" }, "Recovered")
          }
        },
      })

      const wrapper = mount(SpecimenErrorBoundary, {
        props: {
          specimenId: "ui.flaky.test",
          title: "故障测试样例",
          sourceFile: "src/components/ui/button/Button.vue",
        },
        slots: {
          default: () => h(Flaky),
        },
      })

      await nextTick()
      expect(wrapper.find("[data-specimen-render-error]").exists()).toBe(true)
      expect(wrapper.text()).toContain("样例渲染失败（工具故障）")
      expect(wrapper.text()).toContain("ui.flaky.test")
      expect(wrapper.text()).toContain("boom in specimen")
      expect(wrapper.emitted("failureChange")?.[0]).toEqual(["ui.flaky.test", true, "boom in specimen"])

      const copyBtn = wrapper.findAll("button").find((b) => b.text().includes("复制引用"))!
      await copyBtn.trigger("click")
      expect(wrapper.emitted("copyRef")).toHaveLength(1)

      shouldThrow.value = false
      const retryBtn = wrapper.findAll("button").find((b) => b.text().includes("重试"))!
      await retryBtn.trigger("click")
      await nextTick()
      expect(wrapper.find("[data-specimen-render-error]").exists()).toBe(false)
      expect(wrapper.find("[data-recovered]").exists()).toBe(true)
      expect(wrapper.emitted("failureChange")?.at(-1)).toEqual(["ui.flaky.test", false])
    } finally {
      warnSpy.mockRestore()
      errorSpy.mockRestore()
    }
  })
})
