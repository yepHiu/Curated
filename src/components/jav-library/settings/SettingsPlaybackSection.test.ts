import { flushPromises, shallowMount } from "@vue/test-utils"
import { ref } from "vue"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { PatchPlayerSettingsBody, PlayerSettingsDTO } from "@/api/types"
import { setDevRemoteSimulation } from "@/lib/dev-remote-simulation"
import SettingsPlaybackSection from "./SettingsPlaybackSection.vue"

const { health, service, getSettings } = vi.hoisted(() => {
  // 保留真实本机判断，仅替换 HTTP 和资料库服务。
  return { health: vi.fn(), service: vi.fn(), getSettings: vi.fn() }
})
vi.mock("@/api/endpoints", () => ({ api: { health, getSettings } }))
vi.mock("@/services/library-service", () => ({ useLibraryService: service }))
vi.mock("vue-i18n", () => ({
  /** 使用稳定翻译键断言选项可见性。 */
  useI18n: () => ({ t: (key: string) => { /* 无翻译副作用。 */ return key } }),
}))

const playerSettings = ref<PlayerSettingsDTO>({} as PlayerSettingsDTO)
const patchPlayerSettings = vi.fn(async (patch: PatchPlayerSettingsBody) => {
  // 模拟服务端部分更新后的响应，未提交字段保持现值。
  playerSettings.value = { ...playerSettings.value, ...patch }
})
const advancedLabels = [
  "settings.hardwareDecode", "settings.playbackHardwareEncoder",
  "settings.playbackStreamPushEnabled",
  "settings.playbackFfmpegCommand",
  "settings.playbackNativePlayerEnabled", "settings.playbackNativePlayerPreset",
  "settings.playbackPreferNativePlayer", "settings.playbackSeekForwardStep", "settings.playbackSeekBackwardStep",
]
let wrapper: ReturnType<typeof render> | undefined

/** 使用真实保存逻辑与组件模型事件，避免依赖 UI 基元实现。 */
function render() {
  return shallowMount(SettingsPlaybackSection, {
    props: { autoSaveReady: true },
    global: {
      renderStubDefaultSlot: true,
      stubs: { SettingsDesktopPlayback: false, SettingsScopeBadge: false, Card: false, CardContent: false },
    },
  })
}

beforeEach(() => {
  // 每例从同一份已保存配置开始，避免去抖和客户端存储相互污染。
  setDevRemoteSimulation(false)
  vi.useFakeTimers()
  vi.stubEnv("VITE_USE_WEB_API", "true")
  vi.stubEnv("VITE_API_BASE_URL", "http://localhost:8080/api")
  delete window.javLibrary
  localStorage.clear()
  health.mockReset().mockResolvedValue({ canManageLibraryPaths: true })
  patchPlayerSettings.mockClear()
  playerSettings.value = {
    hardwareDecode: true, hardwareEncoder: "nvenc", streamPushEnabled: true,
    forceStreamPush: true, ffmpegCommand: "/server/bin/ffmpeg",
    nativePlayerEnabled: false, nativePlayerPreset: "custom", nativePlayerCommand: "/server/bin/player",
    preferNativePlayer: false, seekForwardStepSec: 10, seekBackwardStepSec: 10,
  }
  service.mockReturnValue({ playerSettings, patchPlayerSettings })
})

afterEach(() => {
  // 卸载组件以取消计时器，再恢复全局运行环境。
  wrapper?.unmount()
  setDevRemoteSimulation(false)
  vi.useRealTimers()
  vi.unstubAllEnvs()
  delete window.javLibrary
})

describe("playback settings visibility and saving", () => {
  it("shows Intel encoders from the Server and saves VA-API without writing probe data", async () => {
    playerSettings.value.hardwareEncoder = "auto"
    playerSettings.value.encoderStatus = { platform: "linux", state: "checking" }
    getSettings.mockResolvedValueOnce({ player: { encoderStatus: {
      platform: "linux", state: "ready", available: ["qsv", "vaapi"],
    } } })
    wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain("settings.encoderChecking")
    expect(wrapper.text()).toContain("Intel VA-API")
    expect(wrapper.text()).not.toContain("settings.playbackHardwareEncoderNvenc")
    await vi.advanceTimersByTimeAsync(900)
    expect(wrapper.text()).toContain("settings.encoderReady")
    expect(patchPlayerSettings).not.toHaveBeenCalled()
    wrapper.findAllComponents({ name: "Select" })[0]!.vm.$emit("update:modelValue", "vaapi")
    await vi.advanceTimersByTimeAsync(600)
    expect(patchPlayerSettings.mock.calls[0]![0]).toMatchObject({ hardwareEncoder: "vaapi" })
    expect(patchPlayerSettings.mock.calls[0]![0]).not.toHaveProperty("encoderStatus")
  })

  it("reports a missing render node and hides the result for remote users", async () => {
    playerSettings.value.encoderStatus = { platform: "linux", state: "no_device" }
    wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain("settings.encoderNoDevice")
    setDevRemoteSimulation(true)
    await flushPromises()
    expect(wrapper.text()).not.toContain("settings.encoderNoDevice")
  })

  it("keeps the Desktop switch inside playback preferences and saves locally with a remote server", async () => {
    const capability = { protocol: 1, available: true, preferences: { preferNative: false, volume: 1, speed: 1 } }
    const setPreferences = vi.fn().mockResolvedValue({
      ...capability, preferences: { ...capability.preferences, preferNative: true },
    })
    window.javLibrary = {
      getDesktopInfo: vi.fn().mockResolvedValue({ serverOrigin: "http://192.168.1.20:8081" }),
      playback: {
        capabilities: vi.fn().mockResolvedValue(capability), setPreferences,
        open: vi.fn(), snapshot: vi.fn(), command: vi.fn(), subscribe: vi.fn(), onWebFallback: vi.fn(),
      },
    }
    wrapper = render()
    await flushPromises()
    expect(wrapper.findAll('[data-slot="card"]')).toHaveLength(1)
    const card = wrapper.get('[data-slot="card"]')
    expect(card.text()).toContain("settings.playbackCardTitle")
    const content = card.get('[data-slot="card-content"]')
    expect(content.get('[data-scope="desktop"]').text()).toBe("settings.scope.desktop")
    expect(content.get('label[for="prefer-desktop-native"]').text()).toBe("desktopPlayback.preferNative")
    expect(content.text()).not.toContain("settings.hardwareDecode")
    wrapper.getComponent({ name: "Switch" }).vm.$emit("update:modelValue", true)
    await vi.advanceTimersByTimeAsync(600)
    expect(setPreferences).toHaveBeenCalledWith({ preferNative: true })
    expect(patchPlayerSettings).not.toHaveBeenCalled()
  })

  it("immediately hides infrastructure in simulated remote mode and omits it from saves", async () => {
    wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain("settings.hardwareDecode")
    expect(wrapper.find("#prefer-desktop-native").exists()).toBe(false)
    setDevRemoteSimulation(true)
    await flushPromises()
    expect(wrapper.text()).not.toContain("settings.hardwareDecode")
    wrapper.findAllComponents({ name: "Input" })[0]!.vm.$emit("update:modelValue", "mpv://play/{url}")
    await vi.advanceTimersByTimeAsync(600)
    expect(patchPlayerSettings).not.toHaveBeenCalled()
    setDevRemoteSimulation(false)
    await flushPromises()
    expect(wrapper.text()).toContain("settings.hardwareDecode")
  })

  // 覆盖共享页面的两种本机入口，确认探测前不会闪现高级选项。
  it.each(["web", "desktop"])("shows server controls only after verifying local %s", async (client) => {
    if (client === "desktop") window.javLibrary = { getDesktopInfo: vi.fn().mockResolvedValue({ serverOrigin: "http://localhost:8080" }) }
    wrapper = render()
    for (const label of advancedLabels) expect(wrapper.text()).not.toContain(label)
    await flushPromises()
    for (const label of advancedLabels) expect(wrapper.text()).toContain(label)
    expect(wrapper.text()).not.toContain("settings.playbackForceStreamPush")
    playerSettings.value.forceStreamPush = false
    const inputs = wrapper.findAllComponents({ name: "Input" })
    inputs[0]!.vm.$emit("update:modelValue", "/new/ffmpeg")
    await vi.advanceTimersByTimeAsync(600)
    expect(patchPlayerSettings).toHaveBeenCalledWith(expect.objectContaining({ ffmpegCommand: "/new/ffmpeg" }))
    expect(patchPlayerSettings.mock.calls[0]![0]).not.toHaveProperty("forceStreamPush")
    expect(playerSettings.value.forceStreamPush).toBe(false)
  })

  // 远端、旧服务端和不可确认状态均采用同一精简界面与保存边界。
  it.each(["web", "desktop", "old-server", "offline"])("hides infrastructure and omits it from %s saves", async (client) => {
    if (client === "web") vi.stubEnv("VITE_API_BASE_URL", "http://192.168.1.20:8081/api")
    if (client === "desktop") window.javLibrary = { getDesktopInfo: vi.fn().mockResolvedValue({ serverOrigin: "http://192.168.1.20:8081" }) }
    if (client === "old-server") health.mockResolvedValue({})
    if (client === "offline") health.mockRejectedValue(new Error("offline"))
    wrapper = render()
    await flushPromises()
    for (const label of advancedLabels) expect(wrapper.text()).not.toContain(label)
    expect(wrapper.text()).toContain("settings.playbackNativePlayerCommand")
    playerSettings.value = { ...playerSettings.value, hardwareEncoder: "amf", ffmpegCommand: "/updated/ffmpeg" }
    const inputs = wrapper.findAllComponents({ name: "Input" })
    expect(inputs).toHaveLength(1)
    inputs[0]!.vm.$emit("update:modelValue", "mpv://play/{url}")
    await vi.advanceTimersByTimeAsync(600)
    expect(patchPlayerSettings).not.toHaveBeenCalled()
    expect(localStorage.getItem("curated-native-player-browser-template-v1")).toBe("mpv://play/{url}")
    expect(playerSettings.value.ffmpegCommand).toBe("/updated/ffmpeg")
    expect(playerSettings.value.hardwareEncoder).toBe("amf")
    expect(playerSettings.value.nativePlayerCommand).toBe("/server/bin/player")
  })

  it("clears forced HLS when streaming is explicitly disabled", async () => {
    wrapper = render()
    await flushPromises()
    const switches = wrapper.findAllComponents({ name: "Switch" })
    switches[1]!.vm.$emit("update:modelValue", false)
    await vi.advanceTimersByTimeAsync(600)
    expect(patchPlayerSettings).toHaveBeenCalledWith(expect.objectContaining({
      streamPushEnabled: false, forceStreamPush: false,
    }))
  })

  it("does not autosave normalized hidden fields when opening remote settings", async () => {
    // 历史配置可能保留互相冲突的推流字段，远端打开页面不应顺带纠正它们。
    health.mockResolvedValue({ canManageLibraryPaths: false })
    playerSettings.value.streamPushEnabled = false
    wrapper = render()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(600)
    expect(patchPlayerSettings).not.toHaveBeenCalled()
    expect(playerSettings.value.forceStreamPush).toBe(true)
  })
})
