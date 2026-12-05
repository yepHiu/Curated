import { flushPromises, mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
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

let currentState: MCPSettings

beforeEach(() => {
  vi.clearAllMocks()
  currentState = baseSettings()
  mocks.getSettings.mockImplementation(async () => ({ ...currentState }))
  mocks.updateSettings.mockImplementation(async (patch) => {
    const nextEnabled = patch.enabled ?? currentState.enabled
    const nextWriteEnabled = patch.writeEnabled ?? currentState.writeEnabled
    const mint = nextEnabled && !currentState.hasToken
    currentState = {
      ...currentState,
      enabled: nextEnabled,
      writeEnabled: nextWriteEnabled,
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
    batch: {
      id: "snap_1",
      title: "Cursor curation",
      source: "mcp",
      status: "closed",
      changeCount: 1,
      revertedCount: 0,
      createdAt: "2026-11-29T00:00:00Z",
      updatedAt: "2026-11-29T00:00:00Z",
    },
    entries: [],
  } satisfies MCPSnapshotBatchDetail)
  mocks.revertSnapshotBatch.mockResolvedValue({ mode: "batch", revertedCount: 1, skippedCount: 0, conflicts: [] })
  mocks.revertSnapshotEntry.mockResolvedValue({ mode: "entry", revertedCount: 1, skippedCount: 0, conflicts: [] })
})

describe("SettingsMCPSection", () => {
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

  it("expands snapshot batch diffs, handles manual-edit conflict, and forces rollback when confirmed", async () => {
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

    const wrapper = mount(SettingsMCPSection)
    await flushPromises()

    await wrapper.get("[data-ai-mcp-snapshots-toggle]").trigger("click")
    await flushPromises()
    await wrapper.get('[data-ai-mcp-snapshot-expand="snap_1"]').trigger("click")
    await flushPromises()

    expect(wrapper.get('[data-ai-mcp-snapshot-entry="42"]').text()).toContain("Great film")

    await wrapper.get('[data-ai-mcp-revert-batch="snap_1"]').trigger("click")
    await flushPromises()
    expect(mocks.revertSnapshotBatch).toHaveBeenCalledWith("snap_1", { mode: "batch", force: false })
    expect(wrapper.find("[data-ai-mcp-snapshot-conflicts]").exists()).toBe(true)

    await wrapper.get("[data-ai-mcp-snapshot-force-revert]").trigger("click")
    await flushPromises()
    expect(mocks.revertSnapshotBatch).toHaveBeenLastCalledWith("snap_1", { mode: "batch", force: true })
    wrapper.unmount()
  })

  it("copies a remote connection with the Server socket address on an HTTP LAN page", async () => {
    const url = "http://192.168.10.20:9123/api/mcp"
    currentState = baseSettings({ enabled: true, hasToken: true, canManage: false, lanEndpointUrl: url })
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
      expect(JSON.parse(copied).mcpServers.curated).toEqual({ url, headers: { Authorization: "Bearer cmcp_example" } })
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
