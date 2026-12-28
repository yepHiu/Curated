import { mount } from "@vue/test-utils"
import { nextTick } from "vue"
import { afterEach, describe, expect, it, vi } from "vitest"
import { i18n as globalI18n } from "@/i18n"
import { movieDeleteDialogCancelButtonProps } from "@/components/jav-library/MovieDeleteConfirmDialog.vue"
import { copyTextToClipboard } from "@/lib/clipboard"
import BoardSearchBar from "./BoardSearchBar.vue"
import PreviewSandbox from "./PreviewSandbox.vue"
import SpecimenInspectorPanel from "./SpecimenInspectorPanel.vue"
import OverlaySample from "./samples/OverlaySample.vue"
import LocalVariantSample from "./samples/LocalVariantSample.vue"
import { COVERAGE_MANIFEST } from "./coverage-manifest"
import { formatSpecimenReference, validateBoardCatalog } from "./reference-format"
import { BOARD_SPECIMENS } from "./registry"
import { DEPRECATED_SPECIMENS } from "./registry/deprecated"

vi.mock("@/lib/clipboard", () => ({
  copyTextToClipboard: vi.fn(async () => {}),
}))

afterEach(() => {
  document.body.replaceChildren()
  document.body.style.overflow = ""
  document.body.style.pointerEvents = ""
  vi.clearAllMocks()
})

describe("control-board phase 3 catalog, overlays, and single-source guarantees", () => {
  it("validates the live catalog and manifest with zero integrity issues", () => {
    const issues = validateBoardCatalog(BOARD_SPECIMENS, DEPRECATED_SPECIMENS, COVERAGE_MANIFEST)
    expect(issues).toEqual([])
  })

  it("mounts two real MovieDeleteConfirmDialog instances side-by-side without locking body (AC04)", async () => {
    const mountDialog = (kind: "movie-delete-trash" | "movie-delete-permanent") =>
      mount(PreviewSandbox, {
        props: { theme: "light", locale: "zh-CN", containerWidth: 448, isOverlay: true, interactive: false },
        global: {
          plugins: [globalI18n],
          components: { OverlaySample },
        },
        slots: {
          default: `<OverlaySample kind="${kind}" :interactive="false" :reset-key="0" />`,
        },
        attachTo: document.body,
      })

    const trash = mountDialog("movie-delete-trash")
    const permanent = mountDialog("movie-delete-permanent")
    await nextTick()
    await nextTick()

    expect(trash.findAll("[data-slot='dialog-content']")).toHaveLength(1)
    expect(permanent.findAll("[data-slot='dialog-content']")).toHaveLength(1)
    expect(document.body.style.overflow).toBe("")
    expect(document.body.style.pointerEvents).not.toBe("none")

    const confirmBtn = trash.findAll("button").find((b) => b.classes().includes("bg-destructive"))!
    await confirmBtn.trigger("click")
    await nextTick()
    expect(trash.get("[data-board-demo-notice]").text()).toContain("真实资料库与文件未变化")

    trash.unmount()
    permanent.unmount()
  })

  it("binds the local cancel variant directly from MovieDeleteConfirmDialog export and distinguishes it in references (AC05/AC09)", () => {
    expect(movieDeleteDialogCancelButtonProps.class).toBe("rounded-2xl")
    const wrapper = mount(LocalVariantSample, {
      global: { plugins: [globalI18n] },
    })
    const btn = wrapper.get("[data-single-source-cancel-btn]")
    expect(btn.classes()).toContain("rounded-2xl")

    const outline = BOARD_SPECIMENS.find((s) => s.id === "ui.button.outline.default")!
    const localCancel = BOARD_SPECIMENS.find((s) => s.id === "movie.delete-dialog.cancel")!
    expect(formatSpecimenReference(outline, { state: "default", theme: "light", locale: "zh-CN", containerWidth: 448 }))
      .toContain("通用实现")
    expect(formatSpecimenReference(localCancel, { state: "default", theme: "light", locale: "zh-CN", containerWidth: 448 }))
      .toContain("局部圆角 rounded-2xl")
  })

  it("falls back to manual copy textarea when clipboard fails (AC06)", async () => {
    vi.mocked(copyTextToClipboard).mockRejectedValueOnce(new Error("denied"))
    const specimen = BOARD_SPECIMENS.find((s) => s.id === "movie.delete-dialog.cancel")!
    const wrapper = mount(SpecimenInspectorPanel, {
      props: {
        specimen,
        state: "disabled",
        theme: "light",
        locale: "zh-CN",
        containerWidth: 448,
        interactive: false,
      },
    })
    await wrapper.get("[data-board-copy-ref]").trigger("click")
    await nextTick()
    const manual = wrapper.get("[data-board-manual-copy]")
    expect((manual.element as HTMLTextAreaElement).value).toContain("[movie.delete-dialog.cancel]")
    expect((manual.element as HTMLTextAreaElement).value).toContain("禁用")
  })

  it("surfaces deprecation reason and replacement without silently redirecting (AC08)", async () => {
    const wrapper = mount(BoardSearchBar, {
      props: {
        query: "legacy.button.old",
        specimens: BOARD_SPECIMENS,
        deprecated: [
          {
            id: "legacy.button.old",
            status: "deprecated",
            title: "旧版按钮样例",
            formerPurpose: "旧版取消按钮",
            deprecatedAt: "2026-12-28",
            deprecatedReason: "已被统一按钮替代",
            replacedById: "ui.button.outline.default",
          },
        ],
      },
    })
    await nextTick()
    const notice = wrapper.get("[data-board-deprecated-notice]")
    expect(notice.text()).toContain("已被统一按钮替代")
    expect(notice.text()).toContain("ui.button.outline.default")
    expect(notice.text()).toContain("不会静默跳转")
    expect(wrapper.emitted("locate")).toBeUndefined()
  })
})
