import { mount } from "@vue/test-utils"
import { createI18n } from "vue-i18n"
import { expect, it } from "vitest"
import zhCN from "@/locales/zh-CN.json"
import ComicCard from "../comics/ComicCard.vue"
import PhotoCard from "../photos/PhotoCard.vue"

const global = { plugins: [createI18n({ legacy: false, locale: "zh-CN", messages: { "zh-CN": zhCN } })] }
const book = {
  id: "book-1", title: "Summer", tags: [], rating: null, isFavorite: false,
  readStatus: "unread", pageCount: 12, currentPageIndex: 0, sourceFileName: "summer.zip",
  location: "summer.zip", addedAt: "", updatedAt: "",
}

it("shows a single add hint on an empty comic and keeps the card action", /* 整卡点击进入详情，作者名也能替换占位。 */ async () => {
  const wrapper = mount(ComicCard, { global, props: { comic: book } })
  const hint = wrapper.get('[data-slot="badge"]')
  expect(hint.text()).toBe("添加标签")
  expect(hint.find("svg").exists()).toBe(true)
  expect(wrapper.findAll("button")).toHaveLength(1)
  await hint.trigger("click")
  expect(wrapper.emitted("openDetails")).toEqual([[book.id]])

  const metadata = { cleanTitle: "", translatedTitle: "", authors: [{ name: "Aoi", evidence: "Aoi" }] }
  await wrapper.setProps({ comic: { ...book, metadata } })
  expect(wrapper.text()).toContain("Aoi")
  expect(wrapper.text()).not.toContain("添加标签")
})

it("keeps the hint next to a photo rating until tags appear", /* 评分不影响空态，批量模式下点击提示仍勾选卡片。 */ async () => {
  const photo = { ...book, rating: 4.5, tags: ["  "] }
  const wrapper = mount(PhotoCard, { global, props: { photo, batchMode: true } })
  const badges = wrapper.findAll('[data-slot="badge"]')
  expect(badges).toHaveLength(2)
  expect(badges[0]!.text()).toBe("4.5")
  expect(badges[1]!.text()).toBe("添加标签")
  await badges[1]!.trigger("click")
  expect(wrapper.emitted("toggleBatchSelect")).toEqual([[{ id: book.id, shiftKey: false }]])
  expect(wrapper.emitted("openDetails")).toBeUndefined()

  await wrapper.setProps({ photo: { ...photo, tags: ["sky", "sea", "sand", "sun"] } })
  const labels = wrapper.findAll('[data-slot="badge"]').map(/* 逐个核对标签顺序与溢出计数。 */ badge => badge.text())
  expect(labels).toEqual(["4.5", "sky", "sea", "sand", "+1"])
})
