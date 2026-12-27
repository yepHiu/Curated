import { DOMWrapper, flushPromises, mount } from "@vue/test-utils"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { ref } from "vue"
import {
  defaultMCPSettings,
  type MCPSettings,
  type MCPSnapshotBatchDetail,
} from "@/services/contracts/mcp-service"
import SettingsMCPSection from "./SettingsMCPSection.vue"
import { Select } from "@/components/ui/select"

const mocks = vi.hoisted(() => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  rotateToken: vi.fn(),
  revokeToken: vi.fn(),
  listSnapshots: vi.fn(),
  getSnapshotDetail: vi.fn(),
  revertSnapshotBatch: vi.fn(),
  revertSnapshotEntry: vi.fn(),
}))

vi.mock("@/services/mcp-service", () => ({ useMCPService: () => mocks }))
vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    locale: ref("en"),
    // 本套测试仅比较翻译键，真实文案由面板测试覆盖。
    te: () => false,
    t: (key: string, params?: Record<string, unknown>) =>
      params?.count !== undefined ? `${key}:${params.count}` : key,
  }),
}))

function baseSettings(overrides: Partial<MCPSettings> = {}): MCPSettings {
  return {
    ...defaultMCPSettings(),
    tools: [
      { name: "get_library_overview", description: "Overview", permission: "read" },
      { name: "search_movies", description: "Search movies", permission: "read" },
    ],
    ...overrides,
  }
}

const snapshotBatch = {
  id: "snap_1",
  title: "Cursor curation",
  source: "mcp",
  status: "closed",
  changeCount: 1,
  revertedCount: 0,
  createdAt: "2026-11-29T00:00:00Z",
  updatedAt: "2026-11-29T00:00:00Z",
} satisfies MCPSnapshotBatchDetail["batch"]

let currentState: MCPSettings

/** 确认框通过 Portal 挂在历史面板外，单独定位以免点到父弹窗。 */
function revertDialog() {
  return new DOMWrapper(document.querySelector<HTMLElement>("[data-ai-mcp-revert-dialog]")!)
}

/** 用键盘打开批次菜单，确认操作仅来自菜单项。 */
async function requestBatchRevert(history: DOMWrapper<HTMLElement>, action: string) {
  await history.get('[data-ai-mcp-batch-menu="snap_1"]').trigger("keydown", { key: "Enter" })
  await flushPromises()
  const menu = new DOMWrapper(document.querySelector<HTMLElement>('[role="menu"]')!)
  await menu.get('[data-ai-mcp-revert-' + action + '="snap_1"]').trigger("click")
  await flushPromises()
}

afterEach(() => {
  // 恢复菜单定位所需的环境桩。
  vi.unstubAllGlobals()
})

beforeEach(() => {
  // jsdom 无布局计算，用空观察器挂载实际的菜单。
  vi.stubGlobal("ResizeObserver", class {
    /** 无需追踪测试节点大小。 */
    observe() {}
    /** 节点尺寸没有变化。 */
    unobserve() {}
    /** 不持有被观察的元素。 */
    disconnect() {}
  })
  vi.clearAllMocks()
  currentState = baseSettings()
  mocks.getSettings.mockImplementation(async () => ({ ...currentState }))
  mocks.updateSettings.mockImplementation(async (patch) => {
    const nextEnabled = patch.enabled ?? currentState.enabled
    const nextWriteEnabled = patch.writeEnabled ?? currentState.writeEnabled
    const nextActionsEnabled = patch.actionsEnabled ?? currentState.actionsEnabled
    const nextPacks = patch.enabledPacks ?? currentState.enabledPacks
    const mint = nextEnabled && !currentState.hasToken
    currentState = {
      ...currentState,
      enabled: nextEnabled,
      writeEnabled: nextWriteEnabled,
      actionsEnabled: nextActionsEnabled,
      enabledPacks: nextPacks,
      readOnly: !nextWriteEnabled,
      maxWritesPerMinute: patch.maxWritesPerMinute ?? currentState.maxWritesPerMinute,
      maxWritesPerBatch: patch.maxWritesPerBatch ?? currentState.maxWritesPerBatch,
      privacy: patch.privacy ?? currentState.privacy,
      hasToken: currentState.hasToken || mint,
      tokenHint: mint ? "cmcp_••••abcd" : currentState.tokenHint,
      issuedToken: mint ? "cmcp_secret_token_abcd" : undefined,
    }
    return { ...currentState }
  })
  mocks.rotateToken.mockImplementation(async () => {
    currentState = {
      ...currentState,
      hasToken: true,
      tokenHint: "cmcp_••••9999",
      issuedToken: "cmcp_rotated_9999",
    }
    return { ...currentState }
  })
  mocks.revokeToken.mockImplementation(async () => {
    currentState = {
      ...currentState,
      enabled: false,
      hasToken: false,
      tokenHint: undefined,
      issuedToken: undefined,
    }
    return { ...currentState }
  })
  mocks.listSnapshots.mockResolvedValue({ items: [], total: 0, limit: 20, offset: 0 })
  mocks.getSnapshotDetail.mockResolvedValue({
    batch: snapshotBatch,
    entries: [],
  } satisfies MCPSnapshotBatchDetail)
  mocks.revertSnapshotBatch.mockResolvedValue({ mode: "batch", revertedCount: 1, skippedCount: 0, conflicts: [] })
  mocks.revertSnapshotEntry.mockResolvedValue({ mode: "entry", revertedCount: 1, skippedCount: 0, conflicts: [] })
})

describe("SettingsMCPSection", () => {
  it.each([
    ["minute", "maxWritesPerMinute"],
    ["batch", "maxWritesPerBatch"],
  ] as const)("clamps the %s limit on Enter or blur", async (selector, field) => {
    currentState = baseSettings({ enabled: true, writeEnabled: true })
    const wrapper = mount(SettingsMCPSection)
    await flushPromises()
    const input = wrapper.get<HTMLInputElement>(`[data-ai-mcp-max-writes-${selector}]`)

    await input.setValue("1000")
    await input.trigger("keydown.enter")
    await flushPromises()
    expect(input.element.value).toBe("999")
    expect(mocks.updateSettings).toHaveBeenLastCalledWith({ [field]: 999 })

    await input.setValue("-5")
    await input.trigger("blur")
    await flushPromises()
    expect(input.element.value).toBe("1")
    expect(mocks.updateSettings).toHaveBeenLastCalledWith({ [field]: 1 })

    await input.setValue("812.7")
    await input.trigger("blur")
    await flushPromises()
    expect(input.element.value).toBe("812")
    expect(mocks.updateSettings).toHaveBeenLastCalledWith({ [field]: 812 })
    await input.setValue("")
    await input.trigger("blur")
    expect(input.element.value).toBe("812")
    expect(mocks.updateSettings).toHaveBeenCalledTimes(3)
    wrapper.unmount()
  })

  it("toggles Tier 2 actions and capability packs while keeping core.catalog locked", async () => {
    currentState = baseSettings({ enabled: true, actionsEnabled: false })
    const wrapper = mount(SettingsMCPSection)
    await flushPromises()

    const actionsSwitch = wrapper.get("[data-ai-mcp-actions-enabled]")
    await actionsSwitch.trigger("click")
    await flushPromises()
    expect(mocks.updateSettings).toHaveBeenLastCalledWith({ actionsEnabled: true })

    expect(wrapper.find('[data-ai-mcp-pack="core.catalog"]').exists()).toBe(false)
    const subsSwitch = wrapper.get('[data-ai-mcp-pack="media.subtitles"]')
    await subsSwitch.trigger("click")
    await flushPromises()
    const lastCall = mocks.updateSettings.mock.lastCall?.[0]
    expect(lastCall.enabledPacks).toContain("core.catalog")
    expect(lastCall.enabledPacks).not.toContain("media.subtitles")
    wrapper.unmount()
  })

  it("opens the tool list in a dialog and returns to settings when closed", async () => {
    const wrapper = mount(SettingsMCPSection, { attachTo: document.body })
    try {
      await flushPromises()
      const trigger = wrapper.get("[data-ai-mcp-tools]")
      expect(trigger.text()).toContain("aiSettings.mcp.toolsCount:2")
      expect(wrapper.text()).not.toContain("get_library_overview")

      await trigger.trigger("click")
      await flushPromises()
      const dialog = document.querySelector('[role="dialog"]')
      expect(dialog?.textContent).toContain("get_library_overview")
      expect(dialog?.textContent).toContain("search_movies")
      dialog?.querySelector<HTMLButtonElement>('[data-slot="dialog-close"]')?.click()
      await flushPromises()
      await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeNull())
      expect(trigger.attributes("aria-expanded")).toBe("false")
    } finally {
      wrapper.unmount()
    }
  })

  it("enables MCP, toggles snapshot-backed write mode, and injects one-time token into config", async () => {
    const wrapper = mount(SettingsMCPSection)
    await flushPromises()

    expect(wrapper.find("[data-ai-mcp-readonly-badge]").exists()).toBe(false)
    expect(wrapper.find("[data-ai-mcp-config]").exists()).toBe(false)

    await wrapper.get("[data-ai-mcp-enabled]").trigger("click")
    await flushPromises()

    expect(mocks.updateSettings).toHaveBeenCalledWith({ enabled: true })
    expect(wrapper.get("[data-ai-mcp-issued-token]").text()).toContain("cmcp_secret_token_abcd")
    expect(wrapper.get("[data-ai-mcp-config]").text()).toContain("Bearer cmcp_secret_token_abcd")

    expect(wrapper.get("[data-ai-mcp-readonly-badge]").text()).toBe("aiSettings.mcp.writeSnapshotBadge")
    expect(wrapper.find("[data-ai-mcp-write-guardrails]").exists()).toBe(true)
    await wrapper.get("[data-ai-mcp-write-enabled]").trigger("click")
    await flushPromises()
    expect(mocks.updateSettings).toHaveBeenLastCalledWith({ writeEnabled: false })
    expect(wrapper.get("[data-ai-mcp-readonly-badge]").text()).toBe("aiSettings.mcp.readOnlyBadge")
    expect(wrapper.find("[data-ai-mcp-write-guardrails]").exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([
    ["curated-dev-mcp", "curated-dev-mcp"],
    ["Curated-mcp", "Curated-mcp"],
    [undefined, "curated"],
  ])("uses the connected server name %s in client configuration", async (serverName, expectedKey) => {
    currentState = baseSettings({ enabled: true, hasToken: true, serverName })
    const wrapper = mount(SettingsMCPSection)
    await flushPromises()
    const config = JSON.parse(wrapper.get("[data-ai-mcp-config] code").text())
    expect(Object.keys(config.mcpServers)).toEqual([expectedKey])
    wrapper.unmount()
  })

  it("rotates and revokes token and updates privacy redaction mode", async () => {
    currentState = baseSettings({ enabled: true, hasToken: true, tokenHint: "cmcp_••••1111" })
    const wrapper = mount(SettingsMCPSection)
    await flushPromises()

    expect(wrapper.get("[data-ai-mcp-config]").text()).toContain("<YOUR_CURATED_MCP_TOKEN>")

    await wrapper.get("[data-ai-mcp-rotate]").trigger("click")
    await flushPromises()
    expect(mocks.rotateToken).toHaveBeenCalledOnce()
    expect(wrapper.get("[data-ai-mcp-issued-token]").text()).toContain("cmcp_rotated_9999")

    const privacySelect = wrapper.findComponent(Select)
    privacySelect.vm.$emit("update:modelValue", "minimal")
    await flushPromises()
    expect(mocks.updateSettings).toHaveBeenLastCalledWith({ privacy: "minimal" })

    await wrapper.get("[data-ai-mcp-revoke]").trigger("click")
    await flushPromises()
    expect(mocks.revokeToken).toHaveBeenCalledOnce()
    expect(wrapper.find("[data-ai-mcp-issued-token]").exists()).toBe(false)
    expect(wrapper.find("[data-ai-mcp-config]").exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([
    ["batch", "batch", "revertBatchHint"],
    ["before", "to_before", "revertToBeforeHint"],
  ])("requires confirmation before reverting a snapshot in %s mode", async (button, mode, hint) => {
    // 使用较早的批次验证两种范围，取消和关闭都应保留历史面板。
    mocks.listSnapshots.mockResolvedValue({ items: [{ ...snapshotBatch, id: "snap_2" }, snapshotBatch], total: 2 })
    const wrapper = mount(SettingsMCPSection, { attachTo: document.body })
    try {
      await flushPromises()
      await wrapper.get("[data-ai-mcp-snapshots-toggle]").trigger("click")
      await flushPromises()
      const history = new DOMWrapper(document.querySelector<HTMLElement>("[data-ai-mcp-snapshots]")!)
      expect(history.find("[data-ai-mcp-revert-batch]").exists()).toBe(false)
      for (const dismiss of ["[data-ai-mcp-revert-cancel]", '[data-slot="dialog-close"]']) {
        await requestBatchRevert(history, button)
        const dialog = revertDialog()
        expect(dialog.text()).toContain(`aiSettings.mcp.snapshots.${hint}`)
        expect(document.activeElement).toBe(dialog.get("[data-ai-mcp-revert-cancel]").element)
        await dialog.get(dismiss).trigger("click")
        await flushPromises()
        expect(document.querySelector("[data-ai-mcp-revert-dialog]")).toBeNull()
        expect(mocks.revertSnapshotBatch).not.toHaveBeenCalled()
      }

      await requestBatchRevert(history, button)
      await revertDialog().trigger("keydown", { key: "Escape" })
      await flushPromises()
      expect(document.querySelector("[data-ai-mcp-revert-dialog]")).toBeNull()
      expect(history.element.isConnected).toBe(true)

      await requestBatchRevert(history, button)
      expect(mocks.revertSnapshotBatch).not.toHaveBeenCalled()
      const confirm = revertDialog().get<HTMLButtonElement>("[data-ai-mcp-revert-confirm]").element
      confirm.click()
      confirm.click()
      await flushPromises()
      expect(mocks.revertSnapshotBatch).toHaveBeenCalledExactlyOnceWith("snap_1", { mode, force: false })
      expect(mocks.revertSnapshotEntry).not.toHaveBeenCalled()
    } finally {
      wrapper.unmount()
    }
  })

  it("expands snapshot batch diffs, handles manual-edit conflict, and forces rollback when confirmed", async () => {
    // 单条、整批和冲突后的强制覆盖必须分别确认。
    currentState = baseSettings({ enabled: true, writeEnabled: true, readOnly: false, hasToken: true })
    mocks.listSnapshots.mockResolvedValue({
      items: [
        {
          id: "snap_1",
          title: "Tag cleanup",
          source: "mcp",
          status: "closed",
          changeCount: 1,
          revertedCount: 0,
          createdAt: "2026-11-29T00:00:00Z",
          updatedAt: "2026-11-29T00:00:00Z",
        },
      ],
      total: 1,
      limit: 20,
      offset: 0,
    })
    mocks.getSnapshotDetail.mockResolvedValue({
      batch: {
        id: "snap_1",
        title: "Tag cleanup",
        source: "mcp",
        status: "closed",
        changeCount: 1,
        revertedCount: 0,
        createdAt: "2026-11-29T00:00:00Z",
        updatedAt: "2026-11-29T00:00:00Z",
      },
      entries: [
        {
          id: 42,
          batchId: "snap_1",
          seq: 1,
          toolName: "mcp_set_movie_comment",
          entityType: "movie_comment",
          entityId: "m-1",
          entityLabel: "ABC-001 · Sample",
          action: "update",
          summary: "added movie comment",
          before: { exists: false, body: "" },
          after: { exists: true, body: "Great film" },
          status: "applied",
          createdAt: "2026-11-29T00:00:00Z",
        },
      ],
    })
    mocks.revertSnapshotBatch
      .mockResolvedValueOnce({
        mode: "batch",
        revertedCount: 0,
        skippedCount: 1,
        conflicts: [
          {
            entryId: 42,
            batchId: "snap_1",
            entityType: "movie_comment",
            entityId: "m-1",
            entityLabel: "ABC-001 · Sample",
            reason: "modified_after_snapshot",
          },
        ],
      })
      .mockResolvedValueOnce({ mode: "batch", revertedCount: 1, skippedCount: 0, conflicts: [] })

    const wrapper = mount(SettingsMCPSection, { attachTo: document.body })
    try {
      await flushPromises()
      const trigger = wrapper.get("[data-ai-mcp-snapshots-toggle]")
      expect(wrapper.text()).not.toContain("Tag cleanup")
      await trigger.trigger("click")
      await flushPromises()
      const dialog = new DOMWrapper(document.querySelector<HTMLElement>('[role="dialog"][data-ai-mcp-snapshots]')!)
      await dialog.get('[data-ai-mcp-snapshot-expand="snap_1"]').trigger("click")
      await flushPromises()
      expect(dialog.text()).not.toContain("Great film")
      await dialog.get('[data-ai-mcp-snapshot-entry="42"]').trigger("click")
      expect(dialog.get("[data-ai-mcp-change-detail]").text()).toContain("Great film")

      await dialog.get('[data-ai-mcp-revert-entry="42"]').trigger("click")
      await flushPromises()
      expect(mocks.revertSnapshotEntry).not.toHaveBeenCalled()
      expect(revertDialog().text()).toContain("aiSettings.mcp.snapshots.revertEntryHint")
      await revertDialog().get("[data-ai-mcp-revert-confirm]").trigger("click")
      await flushPromises()
      expect(mocks.revertSnapshotEntry).toHaveBeenCalledExactlyOnceWith(42, false)

      await dialog.get("[data-ai-mcp-back]").trigger("click")
      await dialog.get("[data-ai-mcp-back]").trigger("click")
      await requestBatchRevert(dialog, "batch")
      expect(mocks.revertSnapshotBatch).not.toHaveBeenCalled()
      await revertDialog().get("[data-ai-mcp-revert-confirm]").trigger("click")
      await flushPromises()
      expect(mocks.revertSnapshotBatch).toHaveBeenCalledWith("snap_1", { mode: "batch", force: false })
      expect(dialog.find("[data-ai-mcp-snapshot-conflicts]").exists()).toBe(true)

      await dialog.get("[data-ai-mcp-snapshot-force-revert]").trigger("click")
      await flushPromises()
      expect(mocks.revertSnapshotBatch).toHaveBeenCalledOnce()
      expect(revertDialog().text()).toContain("aiSettings.mcp.snapshots.forceRevertHint")
      await revertDialog().get("[data-ai-mcp-revert-confirm]").trigger("click")
      await flushPromises()
      expect(mocks.revertSnapshotBatch).toHaveBeenLastCalledWith("snap_1", { mode: "batch", force: true })
      await dialog.get('[data-slot="dialog-close"]').trigger("click")
      await vi.waitFor(() => expect(document.querySelector("[data-ai-mcp-snapshots]")).toBeNull())
      expect(trigger.attributes("aria-expanded")).toBe("false")
    } finally {
      wrapper.unmount()
    }
  })

  it("copies the issued token when writeText is denied and reports a failed retry without exposing the browser error", async () => {
    const clipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard")
    const command = Object.getOwnPropertyDescriptor(document, "execCommand")
    const writeText = vi.fn().mockRejectedValue(new DOMException("Write permission denied.", "NotAllowedError"))
    let copied = ""
    const execCommand = vi.fn().mockImplementationOnce((action: string) => {
      const field = document.activeElement
      if (action !== "copy" || !(field instanceof HTMLTextAreaElement)) return false
      copied = field.value.slice(field.selectionStart, field.selectionEnd)
      return true
    }).mockReturnValue(false)
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } })
    Object.defineProperty(document, "execCommand", { configurable: true, value: execCommand })
    const wrapper = mount(SettingsMCPSection, { attachTo: document.body })
    try {
      await flushPromises()
      await wrapper.get("[data-ai-mcp-enabled]").trigger("click")
      await flushPromises()
      const button = wrapper.get<HTMLButtonElement>("[data-ai-mcp-copy-token]")
      button.element.focus()
      await button.trigger("click")
      await flushPromises()
      expect(writeText).toHaveBeenCalledWith("cmcp_secret_token_abcd")
      expect(copied).toBe("cmcp_secret_token_abcd")
      expect(button.text()).toContain("aiSettings.mcp.copied")
      expect(document.activeElement).toBe(button.element)
      expect(document.querySelector("textarea")).toBeNull()

      await button.trigger("click")
      await flushPromises()
      expect(wrapper.get("[data-ai-mcp-error]").text()).toBe("aiSettings.mcp.copyFailed")
      expect(button.text()).toContain("aiSettings.mcp.copyToken")
      expect(document.querySelector("textarea")).toBeNull()
    } finally {
      wrapper.unmount()
      if (clipboard) Object.defineProperty(navigator, "clipboard", clipboard)
      else Reflect.deleteProperty(navigator, "clipboard")
      if (command) Object.defineProperty(document, "execCommand", command)
      else Reflect.deleteProperty(document, "execCommand")
    }
  })

  it("copies a remote connection with the Server socket address on an HTTP LAN page", async () => {
    const url = "http://192.168.10.20:9123/api/mcp"
    currentState = baseSettings({ enabled: true, hasToken: true, canManage: false, lanEndpointUrl: url, serverName: "Curated-mcp" })
    let copied = ""
    const original = Object.getOwnPropertyDescriptor(document, "execCommand")
    Object.defineProperty(document, "execCommand", { configurable: true, value: () => {
      copied = document.querySelector("textarea")?.value ?? ""
      return true
    } })
    const wrapper = mount(SettingsMCPSection)
    try {
      await flushPromises()
      const button = wrapper.get("[data-ai-mcp-copy-config]")
      expect(button.attributes("disabled")).toBeDefined()
      await wrapper.get("#mcp-connection-token").setValue("cmcp_example")
      await button.trigger("click")
      await flushPromises()
      expect(JSON.parse(copied).mcpServers["Curated-mcp"]).toEqual({ url, headers: { Authorization: "Bearer cmcp_example" } })
      expect(wrapper.text()).not.toContain("cmcp_example")
      expect(document.querySelector("textarea")).toBeNull()
    } finally {
      wrapper.unmount()
      if (original) Object.defineProperty(document, "execCommand", original)
      else Reflect.deleteProperty(document, "execCommand")
    }
  })

  it("renders read-only state and hides token management for remote clients", async () => {
    currentState = baseSettings({ enabled: true, hasToken: true, canManage: false })
    const wrapper = mount(SettingsMCPSection)
    await flushPromises()

    expect(wrapper.find("[data-ai-mcp-remote-readonly]").exists()).toBe(true)
    expect(wrapper.find("[data-ai-mcp-token-row]").exists()).toBe(false)
    expect(wrapper.find("[data-ai-mcp-copy-config]").exists()).toBe(false)
    wrapper.unmount()
  })
})
