import { DOMWrapper, flushPromises, mount } from "@vue/test-utils"
import { createI18n } from "vue-i18n"
import { expect, it, vi } from "vitest"
import { Select } from "@/components/ui/select"
import zh from "@/locales/zh-CN.json"
import { useMCPService } from "@/services/mcp-service"
import type { MCPSnapshotBatch, MCPSnapshotEntry } from "@/services/contracts/mcp-service"
import SettingsMCPSnapshotsPanel from "./SettingsMCPSnapshotsPanel.vue"

const batch: MCPSnapshotBatch = {
  id: "mixed", title: "整理片单与视图", source: "mcp", status: "closed", changeCount: 48, revertedCount: 0,
  createdAt: "2026-12-01T10:00:00Z", updatedAt: "2026-12-01T10:00:00Z",
}

/** 视图操作分布在首尾两页，中间包括不同类型和同一对象的多次更改。 */
function makeEntry(seq: number): MCPSnapshotEntry {
  const view = seq === 1 || seq === 48
  return {
    seq, id: seq + 100, batchId: batch.id, action: "update", status: "applied", createdAt: batch.createdAt,
    entityType: view ? "saved_view" : seq === 2 ? "topic" : "movie_user_prefs",
    toolName: view ? "views_update" : seq === 2 ? "topics_upsert" : "movies_update",
    entityLabel: view ? "周末片单" : seq === 2 ? "轻喜剧" : "样片 " + seq,
    entityId: view ? "same-view" : String(seq), summary: "",
    before: view ? { filters: { userRating: 2, playState: "unwatched", q: "unchanged" } } : {},
    after: view ? { filters: { userRating: 4, playState: "completed", q: "unchanged" } } : { name: "DEMO-" + seq },
  }
}

it("browses a mixed batch by change, filters across pages and restores both list positions", async () => {
  // 通过真实组件和中文翻译验证摘要、差异字段和上下条导航。
  const service = useMCPService()
  const entries: MCPSnapshotEntry[] = []
  for (let seq = 1; seq <= 48; seq++) entries.push(makeEntry(seq))
  const pages = vi.spyOn(service, "listSnapshots").mockImplementation(async (limit = 6, offset = 0) => {
    // 待检查批次位于第二页，第一批次只有一条视图变更。
    const items: MCPSnapshotBatch[] = []
    for (let i = 0; i < 6; i++) items.push({ ...batch, id: "recent-" + i, changeCount: 1 })
    items.push(batch)
    return { items: items.slice(offset, offset + limit), total: items.length, limit, offset }
  })
  const details = vi.spyOn(service, "getSnapshotDetail").mockResolvedValue({ batch, entries })
  const wrapper = mount(SettingsMCPSnapshotsPanel, {
    props: { canManage: false }, attachTo: document.body,
    global: { plugins: [createI18n({ legacy: false, locale: "zh-CN", messages: { "zh-CN": zh } })] },
  })
  try {
    await flushPromises()
    await wrapper.get("[data-ai-mcp-snapshots-toggle]").trigger("click")
    await flushPromises()
    const dialog = new DOMWrapper(document.querySelector<HTMLElement>("[data-ai-mcp-snapshots]")!)
    expect(dialog.find("[data-ai-mcp-batch-menu]").exists()).toBe(false)
    expect(details).not.toHaveBeenCalled()
    await dialog.get("[data-ai-mcp-batches-next]").trigger("click")
    await flushPromises()
    expect(pages).toHaveBeenLastCalledWith(6, 6)
    await dialog.get('[data-ai-mcp-snapshot-expand="mixed"]').trigger("click")
    await flushPromises()
    expect(dialog.findAll("[data-ai-mcp-snapshot-entry]")).toHaveLength(6)
    expect(dialog.text()).toContain("视图 2 · 题材 1 · 影片 45")
    expect(dialog.find("[data-ai-mcp-change-detail]").exists()).toBe(false)
    await dialog.get("[data-ai-mcp-change-next]").trigger("click")
    const search = dialog.get<HTMLInputElement>("[data-ai-mcp-change-search]")
    await search.setValue("demo-37")
    await flushPromises()
    expect(dialog.get("[data-ai-mcp-snapshot-entry]").text()).toContain("样片 37")
    await search.setValue("unchanged")
    await flushPromises()
    expect(dialog.text()).toContain("没有匹配")
    await search.setValue("")
    await flushPromises()
    expect(dialog.get("[data-ai-mcp-snapshot-entry]").text()).toContain("样片 7")
    wrapper.findComponent(Select).vm.$emit("update:modelValue", "saved_view")
    await search.setValue("未看")
    await flushPromises()
    expect(dialog.findAll("[data-ai-mcp-snapshot-entry]")).toHaveLength(2)
    await dialog.get('[data-ai-mcp-snapshot-entry="101"]').trigger("click")
    const detail = dialog.get("[data-ai-mcp-change-detail]")
    expect(detail.text()).toContain("最低评分")
    expect(detail.text()).toContain("已看完")
    expect(detail.text()).not.toContain("unchanged")
    expect(dialog.find("[data-ai-mcp-revert-entry]").exists()).toBe(false)
    await dialog.get("[data-ai-mcp-change-next]").trigger("click")
    expect(dialog.text()).toContain("第 48 条变更")
    await dialog.get("[data-ai-mcp-back]").trigger("click")
    await flushPromises()
    expect(document.activeElement).toBe(dialog.get('[data-ai-mcp-snapshot-entry="148"]').element)
    expect(dialog.get<HTMLInputElement>("[data-ai-mcp-change-search]").element.value).toBe("未看")
    expect(wrapper.findComponent(Select).props("modelValue")).toBe("saved_view")
    await dialog.get("[data-ai-mcp-back]").trigger("click")
    await flushPromises()
    expect(document.activeElement).toBe(dialog.get('[data-ai-mcp-snapshot-expand="mixed"]').element)
    expect(details).toHaveBeenCalledExactlyOnceWith("mixed")
  } finally {
    wrapper.unmount()
    vi.restoreAllMocks()
  }
})
