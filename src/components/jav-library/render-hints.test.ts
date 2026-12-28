import { describe, expect, it } from "vitest"
import detailPageSource from "./DetailPage.vue?raw"
import libraryBatchActionBarSource from "./LibraryBatchActionBar.vue?raw"
import scanProgressDockSource from "./ScanProgressDockView.vue?raw"

function normalizeLineEndings(source: string) {
  return source.replace(/\r\n/g, "\n")
}

describe("jav-library render hints", () => {
  it("keeps scan progress stat labels, detail placeholders, and batch confirm titles static", () => {
    const normalizedDetailPageSource = normalizeLineEndings(detailPageSource)

    expect(scanProgressDockSource).toContain("const scanPrimaryLabel = computed")

    for (const key of ["scan.newItems", "scan.updated", "scan.skipped"]) {
      expect(scanProgressDockSource).toContain(`<span v-once>{{ t("${key}") }}</span>`)
    }

    expect(normalizedDetailPageSource).toContain(`v-once
          v-for="index in 3"`)
    expect(libraryBatchActionBarSource.match(/<DialogTitle v-once>/g)).toHaveLength(4)
  })
})
