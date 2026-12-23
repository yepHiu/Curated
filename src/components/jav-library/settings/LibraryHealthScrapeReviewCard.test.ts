import { flushPromises, mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import { createI18n } from "vue-i18n"
import zhCN from "@/locales/zh-CN.json"
import LibraryHealthScrapeReviewCard from "./LibraryHealthScrapeReviewCard.vue"

const listMetadataScrapeBatches = vi.fn()
const getMetadataScrapeBatch = vi.fn()
const revertMetadataScrapeBatch = vi.fn()

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    listMetadataScrapeBatches,
    getMetadataScrapeBatch,
    revertMetadataScrapeBatch,
  }),
}))

const i18n = createI18n({
  legacy: false,
  locale: "zh-CN",
  messages: { "zh-CN": zhCN },
})

describe("LibraryHealthScrapeReviewCard", () => {
  beforeEach(() => {
    listMetadataScrapeBatches.mockReset()
    getMetadataScrapeBatch.mockReset()
    revertMetadataScrapeBatch.mockReset()
  })

  it("loads scrape batches, expands diffs, and reverts batch changes", async () => {
    listMetadataScrapeBatches.mockResolvedValue({
      items: [
        {
          id: "batch-1",
          triggerKind: "scan",
          provider: "mocksrc",
          movieCount: 1,
          appliedCount: 1,
          skippedCount: 1,
          revertedCount: 0,
          createdAt: "2026-12-21T10:00:00Z",
        },
      ],
      total: 1,
    })
    getMetadataScrapeBatch.mockResolvedValue({
      batch: {
        id: "batch-1",
        triggerKind: "scan",
        movieCount: 1,
        appliedCount: 1,
        skippedCount: 1,
        revertedCount: 0,
        createdAt: "2026-12-21T10:00:00Z",
      },
      changes: [
        {
          id: "c-1",
          batchId: "batch-1",
          movieId: "m-1",
          movieCode: "ABC-001",
          fieldName: "summary",
          action: "applied",
          beforeValue: "Old",
          afterValue: "New",
          beforeSourceKind: "unknown",
          beforeProtected: false,
          beforeCleared: false,
          beforeRevision: 0,
          afterSourceKind: "scraper",
          afterRevision: 1,
          createdAt: "2026-12-21T10:00:00Z",
        },
      ],
    })
    revertMetadataScrapeBatch.mockResolvedValue({
      batchId: "batch-1",
      revertedCount: 1,
      conflictSkippedCount: 0,
      alreadyRevertedCount: 0,
      items: [{ changeId: "c-1", movieId: "m-1", fieldName: "summary", status: "reverted" }],
    })

    const wrapper = mount(LibraryHealthScrapeReviewCard, {
      props: { supported: true },
      global: { plugins: [i18n] },
    })
    await flushPromises()
    expect(wrapper.text()).toContain("batch-1")

    await wrapper.find("li > button").trigger("click")
    await flushPromises()
    expect(wrapper.text()).toContain("ABC-001")
    expect(wrapper.text()).toContain("New")

    const revertButtons = wrapper.findAll("button").filter((b) => b.text().includes("整批撤回"))
    await revertButtons[0]!.trigger("click")
    await flushPromises()
    expect(revertMetadataScrapeBatch).toHaveBeenCalledWith("batch-1", undefined)
    expect(wrapper.text()).toContain("已撤回 1 项")
  })
})
