import { setDevRemoteSimulation } from "@/lib/dev-remote-simulation"
import { flushPromises, mount } from "@vue/test-utils"
import { afterEach, describe, expect, it, vi } from "vitest"
import SettingsGeneralSection from "./SettingsGeneralSection.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

vi.mock("lucide-vue-next", () => ({
  Languages: { name: "Languages", template: "<span />" },
  Power: { name: "Power", template: "<span />" },
}))

vi.mock("@/components/ui/card", () => ({
  Card: { name: "Card", template: "<section data-card><slot /></section>" },
  CardContent: { name: "CardContent", template: "<div data-card-content><slot /></div>" },
  CardDescription: { name: "CardDescription", template: "<p data-card-description><slot /></p>" },
  CardHeader: { name: "CardHeader", template: "<header data-card-header><slot /></header>" },
  CardTitle: { name: "CardTitle", template: "<h3 data-card-title><slot /></h3>" },
}))

vi.mock("@/components/ui/select", () => {
  const Select = {
    name: "Select",
    props: ["modelValue"],
    emits: ["update:modelValue"],
    template: "<div class=\"select-stub\" :data-model-value=\"modelValue\"><slot /></div>",
  }
  return {
    Select,
    SelectContent: { name: "SelectContent", template: "<div><slot /></div>" },
    SelectItem: { name: "SelectItem", props: ["value"], template: "<div><slot /></div>" },
    SelectTrigger: { name: "SelectTrigger", template: "<div><slot /></div>" },
    SelectValue: { name: "SelectValue", template: "<div><slot /></div>" },
  }
})

vi.mock("@/components/ui/switch", () => ({
  Switch: {
    name: "Switch",
    props: ["modelValue", "disabled"],
    emits: ["update:modelValue"],
    template:
      "<button class=\"switch-stub\" :aria-checked=\"modelValue\" :disabled=\"disabled\" @click=\"$emit('update:modelValue', !modelValue)\"><slot /></button>",
  },
}))

const baseProps = {
  locale: "zh-CN",
  themePreference: "system" as const,
  launchAtLogin: false,
  launchAtLoginSaving: false,
  launchAtLoginDisabled: false,
  launchAtLoginError: "",
}

describe("SettingsGeneralSection", () => {
  // 桌面能力和远程模拟仅在本例有效。
  afterEach(() => {
    delete window.javLibrary
    setDevRemoteSimulation(false)
  })

  // 本机两种启动项独立保存，连接窗口的通知只更新 Desktop。
  it("keeps Desktop startup independent of Server and reflects launcher changes", async () => {
    const stop = vi.fn()
    const onChanged = vi.fn<(callback: (enabled: boolean) => void) => () => void>().mockReturnValue(stop)
    const set = vi.fn().mockResolvedValue(true)
    window.javLibrary = { desktopLaunchAtLogin: { get: vi.fn().mockResolvedValue(false), set, onChanged } }
    const wrapper = mount(SettingsGeneralSection, { props: baseProps })
    const desktop = wrapper.get('[aria-label="settings.desktopLaunchAtLoginSwitch"]')
    expect(desktop.attributes("disabled")).toBeDefined()
    await flushPromises()
    await desktop.trigger("click")
    await flushPromises()
    expect(set).toHaveBeenCalledWith(true)
    expect(desktop.attributes("aria-checked")).toBe("true")
    expect(wrapper.emitted("changeLaunchAtLogin")).toBeUndefined()
    expect(wrapper.get('[aria-label="settings.launchAtLoginSwitch"]').attributes("aria-checked")).toBe("false")
    onChanged.mock.calls[0]![0](false)
    await flushPromises()
    expect(desktop.attributes("aria-checked")).toBe("false")
    wrapper.unmount()
    expect(stop).toHaveBeenCalledOnce()
  })

  // 远程连接保留本机开关，读取失败可以重试，取消和保存失败均不显示错误状态值。
  it("keeps the last confirmed Desktop state on remote cancellation or failure", async () => {
    setDevRemoteSimulation(true)
    const get = vi.fn().mockRejectedValueOnce(new Error()).mockResolvedValue(true)
    const set = vi.fn().mockResolvedValueOnce(true).mockRejectedValueOnce(new Error())
    window.javLibrary = { desktopLaunchAtLogin: { get, set, onChanged: vi.fn() } }
    const wrapper = mount(SettingsGeneralSection, { props: baseProps })
    await flushPromises()
    expect(wrapper.find('[aria-label="settings.launchAtLoginSwitch"]').exists()).toBe(false)
    expect(wrapper.get('[role="alert"]').text()).toBe("settings.desktopLaunchAtLoginLoadError")
    await wrapper.getComponent({ name: "Button" }).trigger("click")
    await flushPromises()
    const desktop = wrapper.get('[aria-label="settings.desktopLaunchAtLoginSwitch"]')
    await desktop.trigger("click")
    await flushPromises()
    expect(set).toHaveBeenCalledWith(false)
    expect(desktop.attributes("aria-checked")).toBe("true")
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    await desktop.trigger("click")
    await flushPromises()
    expect(desktop.attributes("aria-checked")).toBe("true")
    expect(wrapper.get('[role="alert"]').text()).toBe("settings.desktopLaunchAtLoginSaveError")
    wrapper.unmount()
  })

  it("keeps remote client controls without server administration", async () => {
    setDevRemoteSimulation(true)
    try {
      const wrapper = mount(SettingsGeneralSection, { props: baseProps })
      expect(wrapper.text()).toContain("settings.appearance")
      expect(wrapper.get('[aria-label="settings.collapseSidebarByDefault"]').attributes("disabled")).toBeUndefined()
      expect(wrapper.find('[aria-label="settings.launchAtLoginSwitch"]').exists()).toBe(false)
      wrapper.unmount()
    } finally { setDevRemoteSimulation(false) }
  })

  it("uses the settings card title and hint layout contract", () => {
    const wrapper = mount(SettingsGeneralSection, {
      props: baseProps,
    })

    const firstCard = wrapper.get("[data-card]")
    const firstHeader = wrapper.get("[data-card-header]")
    const firstTitle = wrapper.get("[data-card-title]")
    const firstContent = wrapper.get("[data-card-content]")

    expect(firstCard.classes()).toContain("gap-2")
    expect(firstHeader.classes()).toContain("pb-0")
    expect(firstHeader.classes()).toContain("gap-y-1")
    expect(firstHeader.classes()).toContain("grid-cols-[auto_minmax(0,1fr)]")
    expect(firstTitle.classes()).toEqual(
      expect.arrayContaining(["min-w-0", "text-lg", "tracking-tight"]),
    )
    expect(firstContent.classes()).toEqual(
      expect.arrayContaining(["flex", "flex-col", "gap-3", "pt-0"]),
    )
  })

  it("renders locale, appearance and launch-at-login controls", () => {
    const wrapper = mount(SettingsGeneralSection, {
      props: baseProps,
    })

    expect(wrapper.text()).toContain("settings.generalSubsectionLocaleAppearance")
    expect(wrapper.text()).toContain("settings.language")
    expect(wrapper.text()).toContain("settings.appearance")
    expect(wrapper.text()).toContain("settings.launchAtLoginTitle")
    expect(wrapper.find('[aria-label="settings.desktopLaunchAtLoginSwitch"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain("settings.languageHint")
    expect(wrapper.text()).not.toContain("settings.appearanceHint")
    expect(wrapper.text()).not.toContain("settings.launchAtLoginDesc")
    expect(wrapper.text()).not.toContain("settings.launchAtLoginHint")
    const selectedValues = wrapper.findAllComponents({ name: "SelectValue" })
    expect(selectedValues[0]?.text()).toBe("settings.langZh")
    expect(selectedValues[1]?.text()).toBe("settings.themeSystem")
  })

  it("updates translated selected-value labels when locale and theme props change", async () => {
    const wrapper = mount(SettingsGeneralSection, { props: baseProps })

    await wrapper.setProps({ locale: "en", themePreference: "dark" })

    const selectedValues = wrapper.findAllComponents({ name: "SelectValue" })
    expect(selectedValues[0]?.text()).toBe("settings.langEn")
    expect(selectedValues[1]?.text()).toBe("settings.themeDark")
  })

  it("emits setting changes from controls", async () => {
    const wrapper = mount(SettingsGeneralSection, {
      props: baseProps,
    })

    const selects = wrapper.findAllComponents({ name: "Select" })
    selects[0]?.vm.$emit("update:modelValue", "en")
    selects[1]?.vm.$emit("update:modelValue", "dark")
    await wrapper.get('[aria-label="settings.launchAtLoginSwitch"]').trigger("click")

    expect(wrapper.emitted("update:locale")).toEqual([["en"]])
    expect(wrapper.emitted("changeTheme")).toEqual([["dark"]])
    expect(wrapper.emitted("changeLaunchAtLogin")).toEqual([[true]])
  })

  it("renders launch-at-login transient states", () => {
    const wrapper = mount(SettingsGeneralSection, {
      props: {
        ...baseProps,
        launchAtLoginSaving: true,
        launchAtLoginDisabled: true,
        launchAtLoginError: "save failed",
      },
    })

    expect(wrapper.text()).toContain("settings.launchAtLoginSyncing")
    expect(wrapper.text()).toContain("save failed")
    expect(wrapper.get('[aria-label="settings.launchAtLoginSwitch"]').attributes("disabled")).toBeDefined()
  })
})
