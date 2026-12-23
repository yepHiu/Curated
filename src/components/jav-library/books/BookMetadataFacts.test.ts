import { RouterLinkStub, mount } from "@vue/test-utils"
import { expect, it, vi } from "vitest"
import BookMetadataFacts from "./BookMetadataFacts.vue"

vi.mock("vue-i18n", () => ({ useI18n: () => ({ t: (key: string) => key }) }))

it("keeps review evidence non-interactive until explicitly used for library browsing", async () => {
  const wrapper = mount(BookMetadataFacts, { props: {
    evidence: true,
    metadata: { cleanTitle: "作品", translatedTitle: "作品", authors: [{ name: "青井", evidence: "作者 青井" }] },
  } })
  expect(wrapper.text()).toContain("作者 青井")
  expect(wrapper.find("button").exists()).toBe(false)
  await wrapper.setProps({ browseable: true, evidence: false })
  await wrapper.get("button").trigger("click")
  expect(wrapper.emitted("browseByTag")).toEqual([["青井"]])
  wrapper.unmount()
})

// 预览不提供跳转，已确认模特的别名仍用于写真筛选，独立链接指向演员主名。
it("keeps the model tag separate from the matched actor profile", async () => {
  const wrapper = mount(BookMetadataFacts, {
    props: {
      metadata: { cleanTitle: "星空", translatedTitle: "星空", models: [{ name: "青井空", evidence: "青井空写真集" }, { name: "未匹配", evidence: "未匹配" }] },
      modelActorMatches: { 青井空: "Aoi Sora" },
    },
    global: { stubs: { RouterLink: RouterLinkStub } },
  })
  expect(wrapper.findComponent(RouterLinkStub).exists()).toBe(false)
  await wrapper.setProps({ browseable: true })
  expect(wrapper.findAllComponents(RouterLinkStub)).toHaveLength(1)
  expect(wrapper.getComponent(RouterLinkStub).props("to")).toEqual({ name: "actor-detail", params: { actorName: "Aoi Sora" } })
  await wrapper.get('[data-book-credit-tag="青井空"]').trigger("click")
  expect(wrapper.emitted("browseByTag")).toEqual([["青井空"]])
  wrapper.unmount()
})
