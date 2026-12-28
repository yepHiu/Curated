import { defineComponent, h, nextTick } from "vue"
import { mount } from "@vue/test-utils"
import { useI18n } from "vue-i18n"
import { describe, expect, it, vi } from "vitest"
import { i18n as globalI18n } from "@/i18n"
import PreviewSandbox from "./PreviewSandbox.vue"

vi.mock("@/i18n", async () => {
  const actual = await vi.importActual<typeof import("@/i18n")>("@/i18n")
  return {
    ...actual,
    ensureLocaleMessages: vi.fn(async (locale: string) => {
      actual.i18n.global.setLocaleMessage(locale, { common: { cancel: locale === "en" ? "Cancel" : "キャンセル" } })
    }),
  }
})

const LocaleProbe = defineComponent({
  setup() {
    const { locale } = useI18n()
    return () => h("span", { "data-probe-locale": locale.value }, locale.value)
  },
})

describe("PreviewSandbox", () => {
  it("isolates theme, locale, and container width without mutating global preferences", async () => {
    const initialGlobalLocale = globalI18n.global.locale.value
    const initialDark = document.documentElement.classList.contains("dark")
    const initialLang = document.documentElement.lang

    const wrapper = mount(PreviewSandbox, {
      props: {
        theme: "light",
        locale: "en",
        containerWidth: 448,
      },
      global: {
        plugins: [globalI18n],
      },
      slots: {
        default: () => h(LocaleProbe),
      },
    })

    await nextTick()
    await nextTick()

    expect(wrapper.attributes("data-board-theme")).toBe("light")
    expect(wrapper.classes()).toContain("board-theme-light")
    expect(wrapper.attributes("lang")).toBe("en")
    expect((wrapper.element as HTMLElement).style.width).toBe("448px")
    expect(wrapper.find("[data-probe-locale]").text()).toBe("en")

    await wrapper.setProps({ theme: "dark", locale: "zh-CN", containerWidth: 320 })
    await nextTick()
    expect(wrapper.classes()).toContain("board-theme-dark")
    expect(wrapper.classes()).toContain("dark")
    expect(wrapper.attributes("lang")).toBe("zh-CN")
    expect((wrapper.element as HTMLElement).style.width).toBe("320px")
    expect(wrapper.find("[data-probe-locale]").text()).toBe("zh-CN")

    expect(globalI18n.global.locale.value).toBe(initialGlobalLocale)
    expect(document.documentElement.classList.contains("dark")).toBe(initialDark)
    expect(document.documentElement.lang).toBe(initialLang)
  })
})
