import { flushPromises, mount } from "@vue/test-utils"
import { beforeEach, describe, expect, it, vi } from "vitest"
import { createI18n } from "vue-i18n"
import zhCN from "@/locales/zh-CN.json"
import LibraryHealthFileRecoveryCard from "./LibraryHealthFileRecoveryCard.vue"

const listFileRecoveryCandidates = vi.fn()
const confirmFileRecoveryCandidate = vi.fn()
const rejectFileRecoveryCandidate = vi.fn()

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => ({
    listFileRecoveryCandidates,
    confirmFileRecoveryCandidate,
    rejectFileRecoveryCandidate,
  }),
}))

const i18n = createI18n({
  legacy: false,
  locale: "zh-CN",
  messages: { "zh-CN": zhCN },
})

describe("LibraryHealthFileRecoveryCard", () => {
  beforeEach(() => {
    listFileRecoveryCandidates.mockReset()
    confirmFileRecoveryCandidate.mockReset()
    rejectFileRecoveryCandidate.mockReset()
  })

  it("renders vanished files and pending candidates and supports confirm/reject", async () => {
    listFileRecoveryCandidates.mockResolvedValue({
      vanishedFiles: [
        { id: "f-1", partIndex: 2, fileName: "CD2.mp4", location: "/media/CD2.mp4", status: "vanished" },
      ],
      candidates: [
        {
          id: "c-1",
          vanishedFileId: "f-1",
          movieId: "m-1",
          movieCode: "ABC-500",
          vanishedPath: "/media/CD2.mp4",
          vanishedPartIndex: 2,
          vanishedSize: 1024,
          candidatePath: "/media/CD2-new.mp4",
          candidateSize: 2048,
          matchKind: "same_path_changed",
          status: "pending",
          createdAt: "2026-12-21T10:00:00Z",
        },
      ],
    })
    confirmFileRecoveryCandidate.mockResolvedValue({ id: "c-1", status: "accepted" })
    rejectFileRecoveryCandidate.mockResolvedValue({ id: "c-1", status: "rejected" })

    const wrapper = mount(LibraryHealthFileRecoveryCard, {
      props: { supported: true },
      global: { plugins: [i18n] },
    })
    await flushPromises()
    expect(wrapper.text()).toContain("ABC-500")
    expect(wrapper.text()).toContain("同路径内容已变")

    const btns = wrapper.find("[data-recovery-candidate='c-1']").findAll("button")
    await btns[0]!.trigger("click")
    await flushPromises()
    expect(confirmFileRecoveryCandidate).toHaveBeenCalledWith("c-1")

    await btns[1]!.trigger("click")
    await flushPromises()
    expect(rejectFileRecoveryCandidate).toHaveBeenCalledWith("c-1")
  })
})
