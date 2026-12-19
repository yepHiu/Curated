import { mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import CuratedFrameCard from "./CuratedFrameCard.vue"

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string) => key,
  }),
}))

const row = {
  id: "frame-a",
  movieId: "movie-a",
  title: "Scene A",
  code: "ABC-001",
  actors: ["Alice"],
  positionSec: 65,
  capturedAt: "2026-05-01T00:00:00.000Z",
  tags: [],
}

describe("CuratedFrameCard", () => {
  it("renders frame image, code metadata, selection state, and duplicate badge without the movie title", () => {
    const wrapper = mount(CuratedFrameCard, {
      props: {
        row,
        imageUrl: "blob:frame-a",
        positionLabel: "01:05",
        batchMode: true,
        selected: true,
        nearDuplicate: true,
        sectionActor: "Alice",
      },
    })

    expect(wrapper.get("img").attributes("src")).toBe("blob:frame-a")
    expect(wrapper.get("img").attributes("alt")).toBe("ABC-001")
    expect(wrapper.text()).not.toContain("Scene A")
    expect(wrapper.text()).toContain("ABC-001 · 01:05")
    expect(wrapper.text()).toContain("curated.duplicateReviewBadge")
    expect(wrapper.find("input[type='checkbox']").exists()).toBe(false)
    expect(wrapper.get("[data-frame-batch-toggle]").attributes("aria-pressed")).toBe("true")
    expect(wrapper.classes()).toEqual(expect.arrayContaining(["border", "border-primary", "ring-1", "ring-primary", "shadow-lg", "shadow-primary/20"]))
    expect(wrapper.classes()).not.toContain("border-warning/70")
  })

  it("uses one button for batch selection and only opens details after leaving batch mode", async () => {
    const wrapper = mount(CuratedFrameCard, {
      props: {
        row,
        imageUrl: "blob:frame-a",
        positionLabel: "01:05",
        batchMode: true,
        selected: false,
        nearDuplicate: false,
        sectionActor: "Alice",
      },
    })

    expect(wrapper.findAll("button")).toHaveLength(1)
    const card = wrapper.get("button")
    expect(card.attributes("aria-label")).toContain("curated.batchSelectFrame")
    expect(card.attributes("aria-pressed")).toBe("false")
    await wrapper.get("img").trigger("click")
    await wrapper.get("img").trigger("click", { shiftKey: true })
    expect(wrapper.emitted("toggleSelection")).toEqual([
      [{ id: "frame-a", sectionActor: "Alice", shiftKey: false }],
      [{ id: "frame-a", sectionActor: "Alice", shiftKey: true }],
    ])
    expect(wrapper.emitted("open")).toBeUndefined()

    await wrapper.setProps({ batchMode: false })
    expect(card.attributes("aria-label")).toContain("curated.viewFrameDetails")
    expect(card.attributes("aria-pressed")).toBeUndefined()
    await wrapper.get("img").trigger("click")
    await card.trigger("contextmenu")

    expect(wrapper.emitted("toggleSelection")).toHaveLength(2)
    expect(wrapper.emitted("open")).toEqual([[row, "Alice"]])
    expect(wrapper.emitted("contextmenu")?.[0]?.[1]).toEqual(row)
    expect(wrapper.emitted("contextmenu")?.[0]?.[2]).toBe("Alice")
  })

  it("hides selection controls outside batch mode", () => {
    const wrapper = mount(CuratedFrameCard, {
      props: {
        row,
        imageUrl: "blob:frame-a",
        positionLabel: "01:05",
        batchMode: false,
        selected: false,
        nearDuplicate: false,
      },
    })

    expect(wrapper.find("[data-frame-batch-toggle]").exists()).toBe(false)
  })

  it("plays a ready motion artifact only after the card is hovered", async () => {
    const motionRow = {
      ...row,
      motion: {
        status: "ready" as const,
        contentType: "image/gif",
        durationSec: 2,
        width: 640,
        height: 360,
        fps: 10,
        fileSize: 1200,
        artifactUrl: "/api/curated-frames/frame-a/motion",
      },
    }
    const wrapper = mount(CuratedFrameCard, {
      props: {
        row: motionRow,
        imageUrl: "blob:frame-a",
        positionLabel: "01:05",
        batchMode: false,
        selected: false,
        nearDuplicate: false,
      },
    })

    expect(wrapper.find("video").exists()).toBe(false)
    await wrapper.trigger("mouseenter")
    expect(wrapper.find("img").attributes("src")).toBe("/api/curated-frames/frame-a/motion")
    expect(wrapper.find("video").exists()).toBe(false)
    await wrapper.get("img").trigger("error")
    expect(wrapper.get("img").attributes("src")).toBe("blob:frame-a")
    await wrapper.trigger("mouseleave")
    expect(wrapper.find("video").exists()).toBe(false)
  })
})
