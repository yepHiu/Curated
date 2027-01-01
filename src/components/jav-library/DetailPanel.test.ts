import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { describe, expect, it, vi } from "vitest"
import DetailPanel from "./DetailPanel.vue"
import type { Movie } from "@/domain/movie/types"
import { useAIPermissions } from "@/lib/ai-permissions"

const runAction = vi.hoisted(() => vi.fn())

vi.mock("@/services/ai-service", () => ({
  useAIService: () => ({ runAction }),
}))

function makeMovie(overrides: Partial<Movie> = {}): Movie {
  return {
    id: "movie-1",
    title: "Movie 1",
    code: "CODE-1",
    studio: "Studio",
    actors: ["Actor A"],
    tags: ["meta-a"],
    userTags: [],
    runtimeMinutes: 120,
    rating: 4.5,
    metadataRating: 4.5,
    userRating: undefined,
    summary: "Summary",
    isFavorite: false,
    addedAt: "2026-04-01T00:00:00.000Z",
    location: "D:/Library/movie-1.mp4",
    resolution: "1080p",
    year: 2026,
    releaseDate: "2026-04-01",
    tone: "from-primary/35 via-primary/10 to-card",
    coverClass: "aspect-[4/5.6]",
    coverUrl: "",
    thumbUrl: "",
    previewImages: [],
    actorAvatarUrls: {},
    ...overrides,
  }
}

vi.mock("vue-i18n", async (importOriginal) => ({
  ...await importOriginal<typeof import("vue-i18n")>(),
  useI18n: () => ({
    t: (key: string) => key,
    locale: ref("zh-CN"),
  }),
}))

vi.mock("@vueuse/core", () => ({
  useFocusWithin: () => ({
    focused: ref(true),
  }),
  onClickOutside: vi.fn(),
}))

vi.mock("@/components/ui/avatar", () => ({
  Avatar: { name: "Avatar", template: "<div><slot /></div>" },
  AvatarFallback: { name: "AvatarFallback", template: "<div><slot /></div>" },
  AvatarImage: { name: "AvatarImage", template: "<img />" },
}))

vi.mock("@/components/ui/badge", () => ({
  Badge: {
    name: "Badge",
    props: ["as", "variant"],
    template: '<component :is="as || \'div\'" v-bind="$attrs" :data-variant="variant"><slot /></component>',
  },
}))

vi.mock("@/components/ui/button", () => ({
  Button: {
    name: "Button",
    emits: ["click"],
    template: "<button @click=\"$emit('click', $event)\"><slot /></button>",
  },
}))

vi.mock("@/components/ui/card", () => ({
  Card: { name: "Card", template: "<div><slot /></div>" },
  CardContent: {
    name: "CardContent",
    props: ["class"],
    template: '<div data-card-content :class="$props.class"><slot /></div>',
  },
  CardDescription: { name: "CardDescription", template: "<div><slot /></div>" },
  CardTitle: { name: "CardTitle", template: "<div><slot /></div>" },
}))

vi.mock("@/components/ui/dropdown-menu", () => ({
  DropdownMenu: { name: "DropdownMenu", template: "<div><slot /></div>" },
  DropdownMenuContent: { name: "DropdownMenuContent", template: "<div><slot /></div>" },
  DropdownMenuGroup: { name: "DropdownMenuGroup", template: "<div><slot /></div>" },
  DropdownMenuItem: {
    name: "DropdownMenuItem",
    emits: ["click"],
    template: '<button @click="$emit(\'click\', $event)"><slot /></button>',
  },
  DropdownMenuTrigger: { name: "DropdownMenuTrigger", template: "<div><slot /></div>" },
}))

vi.mock("@/components/ui/separator", () => ({
  Separator: { name: "Separator", template: "<hr />" },
}))

vi.mock("@/components/jav-library/MediaStill.vue", () => ({
  default: { name: "MediaStill", template: "<div />" },
}))

// 分部控件只替代渲染，保留真实 v-model 契约以验证详情的默认选择与播放目标。
vi.mock("@/components/jav-library/MoviePartSelect.vue", () => ({
  default: {
    name: "MoviePartSelect",
    props: ["files", "modelValue"],
    emits: ["update:modelValue"],
    template: '<div data-part-select :data-file-id="modelValue" />',
  },
}))

vi.mock("@/components/jav-library/MovieDeleteConfirmDialog.vue", () => ({
  default: {
    name: "MovieDeleteConfirmDialog",
    props: ["variant"],
    emits: ["confirm", "update:open"],
    template: '<button :data-delete-variant="variant" @click="$emit(\'confirm\')" />',
  },
}))

vi.mock("@/components/jav-library/MovieEditDialog.vue", () => ({
  default: { name: "MovieEditDialog", template: "<div />" },
}))
vi.mock("@/components/jav-library/MovieProvenanceDialog.vue", () => ({
  default: { name: "MovieProvenanceDialog", template: "<div />" },
}))

vi.mock("@/components/jav-library/MovieMetadataRefreshConfirmDialog.vue", () => ({
  default: {
    name: "MovieMetadataRefreshConfirmDialog",
    props: ["open", "movieTitle"],
    emits: ["update:open", "confirm"],
    template:
      '<div v-if="open" data-refresh-confirm><button type="button" @click="$emit(\'confirm\')">Confirm</button></div>',
  },
}))

vi.mock("@/components/jav-library/MovieRatingStars.vue", () => ({
  default: {
    name: "MovieRatingStars",
    props: ["modelValue"],
    emits: ["commit"],
    template: '<button data-rating-stars @click="$emit(\'commit\', 3.5)" />',
  },
}))

vi.mock("@/components/jav-library/ExpandableText.vue", () => ({
  default: { name: "ExpandableText", props: ["text"], template: "<div data-summary-text>{{ text }}</div>" },
}))

describe("DetailPanel", () => {
  const multipartFiles = [
    { id: "part-1", partIndex: 1, fileName: "CODE-1-1.mp4", location: "D:/Library/CODE-1-1.mp4" },
    { id: "part-2", partIndex: 2, fileName: "CODE-1-2.mp4", location: "D:/Library/CODE-1-2.mp4" },
  ]

  it("shows a clickable code series between studio and release date for series movies", async () => {
    const wrapper = mount(DetailPanel, { props: { movie: makeMovie({ code: "sone-123" }) } })
    const field = wrapper.get("[data-movie-series]")
    expect(field.element.previousElementSibling?.textContent?.trim()).toBe("Studio")
    expect(field.element.nextElementSibling?.hasAttribute("data-release-date")).toBe(true)
    expect(field.get("button").text()).toBe("SONE")
    await field.get("button").trigger("click")
    expect(wrapper.emitted("browseBySeries")).toEqual([["SONE"]])
    for (const code of ["123-456", "FC2-PPV-123"]) {
      await wrapper.setProps({ movie: makeMovie({ code }) })
      expect(wrapper.find("[data-movie-series]").exists()).toBe(false)
    }
  })

  it("offers per-playback engine choices on capable Desktop and preserves the selected part", async () => {
    vi.stubEnv("VITE_USE_WEB_API", "true")
    window.javLibrary = { playback: { capabilities: async () => ({ protocol: 1, available: true }) } as unknown as NonNullable<Window["javLibrary"]>["playback"] }
    const wrapper = mount(DetailPanel, { props: { movie: makeMovie({ files: multipartFiles }) } })
    try {
      await flushPromises()
      expect(wrapper.find('[aria-label="desktopPlayback.choosePlayer"]').exists()).toBe(true)
      wrapper.getComponent({ name: "MoviePartSelect" }).vm.$emit("update:modelValue", "part-2")
      await flushPromises()
      const choices = wrapper.findAllComponents({ name: "DropdownMenuItem" })
      choices.find(item => item.text() === "desktopPlayback.webPlayer")!.vm.$emit("select")
      choices.find(item => item.text() === "desktopPlayback.nativePlayer")!.vm.$emit("select")
      await wrapper.findAll("button").find(button => button.text() === "detailPanel.play")!.trigger("click")
      expect(wrapper.emitted("openPlayer")).toEqual([
        ["movie-1", "part-2", "web"], ["movie-1", "part-2", "native"], ["movie-1", "part-2"],
      ])
    } finally {
      wrapper.unmount()
      delete window.javLibrary
      vi.unstubAllEnvs()
    }
  })

  it("selects and plays part one on entering details even when another file was last played", async () => {
    // 未编号文件或后续分部排在前面，也应默认选择明确的第 1 部。
    const wrapper = mount(DetailPanel, {
      props: { movie: makeMovie({
        files: [
          { id: "unnumbered", partIndex: 0, fileName: "CODE-1.mp4", location: "D:/Library/CODE-1.mp4" },
          multipartFiles[1]!,
          multipartFiles[0]!,
        ],
        playbackFileId: "part-2",
      }) },
    })

    expect(wrapper.get("[data-part-select]").attributes("data-file-id")).toBe("part-1")
    await wrapper.findAll("button").find(/* 用主播放动作验证实际发出的文件标识。 */ (button) => button.text() === "detailPanel.play")!.trigger("click")
    expect(wrapper.emitted("openPlayer")).toEqual([["movie-1", "part-1"]])
    wrapper.unmount()
  })

  it("selects part one after files arrive and preserves a manual selection on metadata refresh", async () => {
    // 同一作品先渲染概要再加载分片，不能一直停留在未选择状态。
    const wrapper = mount(DetailPanel, { props: { movie: makeMovie() } })
    await wrapper.setProps({ movie: makeMovie({ files: multipartFiles }) })
    const selector = wrapper.getComponent({ name: "MoviePartSelect" })
    expect(selector.props("modelValue")).toBe("part-1")

    selector.vm.$emit("update:modelValue", "part-2")
    await wrapper.setProps({ movie: makeMovie({ title: "Updated title", files: [...multipartFiles] }) })
    expect(selector.props("modelValue")).toBe("part-2")
    await wrapper.findAll("button").find(/* 手动切换后播放所选分部。 */ (button) => button.text() === "detailPanel.play")!.trigger("click")
    expect(wrapper.emitted("openPlayer")).toEqual([["movie-1", "part-2"]])
    wrapper.unmount()
  })

  it("resets to part one when switching movies even if file identifiers are reused", async () => {
    // 当前面板切换到另一部作品时，不继承上一部的手动选择。
    const wrapper = mount(DetailPanel, { props: { movie: makeMovie({ files: multipartFiles }) } })
    wrapper.getComponent({ name: "MoviePartSelect" }).vm.$emit("update:modelValue", "part-2")
    await wrapper.setProps({ movie: makeMovie({ id: "movie-2", files: multipartFiles }) })
    expect(wrapper.get("[data-part-select]").attributes("data-file-id")).toBe("part-1")
    wrapper.unmount()
  })

  it("falls back to the first available file and clears a selection when files disappear", async () => {
    // 第一部缺失时仍可播放现有文件；选中的文件移除后不能继续发出失效标识。
    const laterFiles = [
      multipartFiles[1]!,
      { id: "part-3", partIndex: 3, fileName: "CODE-1-3.mp4", location: "D:/Library/CODE-1-3.mp4" },
    ]
    const wrapper = mount(DetailPanel, { props: { movie: makeMovie({ files: laterFiles }) } })
    expect(wrapper.get("[data-part-select]").attributes("data-file-id")).toBe("part-2")
    await wrapper.setProps({ movie: makeMovie({ files: [multipartFiles[0]!, laterFiles[1]!] }) })
    expect(wrapper.get("[data-part-select]").attributes("data-file-id")).toBe("part-1")

    await wrapper.setProps({ movie: makeMovie({ files: [] }) })
    await wrapper.findAll("button").find(/* 列表清空后恢复无显式文件的播放契约。 */ (button) => button.text() === "detailPanel.play")!.trigger("click")
    expect(wrapper.emitted("openPlayer")).toEqual([["movie-1", undefined]])
    wrapper.unmount()
  })

  it("translates title and synopsis in place and can restore their originals", async () => {
    useAIPermissions().setEnabled(true)
    runAction.mockImplementation(async (name: string) => ({ proposedText: name === "translate_title" ? "译文标题" : "译文简介" }))
    try {
      const wrapper = mount(DetailPanel, { props: { movie: makeMovie() } })
      await wrapper.get("[data-translate-title]").trigger("click")
      await wrapper.get("[data-translate-summary]").trigger("click")
      await flushPromises()

      expect(runAction).toHaveBeenCalledWith("translate_title", { movieId: "movie-1", body: "Movie 1", locale: "zh-CN" }, expect.any(AbortSignal))
      expect(runAction).toHaveBeenCalledWith("translate_summary", { movieId: "movie-1", body: "Summary", locale: "zh-CN" }, expect.any(AbortSignal))
      expect(wrapper.get("[data-detail-title]").text()).toBe("译文标题")
      expect(wrapper.get("[data-summary-text]").text()).toBe("译文简介")

      await wrapper.get("[data-translate-title]").trigger("click")
      await wrapper.get("[data-translate-summary]").trigger("click")
      expect(wrapper.get("[data-detail-title]").text()).toBe("Movie 1")
      expect(wrapper.get("[data-summary-text]").text()).toBe("Summary")
      wrapper.unmount()
    } finally {
      useAIPermissions().setEnabled(false)
      runAction.mockReset()
    }
  })

  it("does not show a previous movie's late translation and handles an unchanged result", async () => {
    useAIPermissions().setEnabled(true)
    let finish!: (value: { proposedText: string }) => void
    runAction.mockImplementationOnce(() => new Promise((resolve) => { finish = resolve }))
      .mockResolvedValueOnce({ noop: true })
    try {
      const wrapper = mount(DetailPanel, { props: { movie: makeMovie() } })
      await wrapper.get("[data-translate-title]").trigger("click")
      await wrapper.setProps({ movie: makeMovie({ id: "movie-2", title: "Movie 2" }) })
      finish({ proposedText: "Old translation" })
      await flushPromises()
      expect(wrapper.get("[data-detail-title]").text()).toBe("Movie 2")

      await wrapper.get("[data-translate-summary]").trigger("click")
      await flushPromises()
      expect(wrapper.get("[data-summary-text]").text()).toBe("Summary")
      expect(wrapper.text()).toContain("detailPanel.movieAiTranslateSummaryNoop")
      wrapper.unmount()
    } finally {
      useAIPermissions().setEnabled(false)
      runAction.mockReset()
    }
  })

  it("keeps the original text and shows an inline error when translation fails", async () => {
    useAIPermissions().setEnabled(true)
    runAction.mockRejectedValueOnce(new Error("Translation unavailable"))
    try {
      const wrapper = mount(DetailPanel, { props: { movie: makeMovie() } })
      await wrapper.get("[data-translate-title]").trigger("click")
      await flushPromises()
      expect(wrapper.get("[data-detail-title]").text()).toBe("Movie 1")
      expect(wrapper.text()).toContain("Translation unavailable")
      wrapper.unmount()
    } finally {
      useAIPermissions().setEnabled(false)
      runAction.mockReset()
    }
  })

  it("shows a named source link directly after the metadata provider", () => {
    const sourceUrl = "https://javdb.com/v/test"
    const wrapper = mount(DetailPanel, { props: { movie: makeMovie({ metadataProvider: "JavBus" }), readOnly: true, sourceUrl } })
    const link = wrapper.get("[data-source-page-link]")
    expect(link.text()).toBe("JAVDB")
    expect(link.attributes("href")).toBe(sourceUrl)
    expect(link.attributes("target")).toBe("_blank")
    expect(link.attributes("rel")).toBe("noopener noreferrer")
    expect(wrapper.get("[data-metadata-provider]").element.nextElementSibling?.querySelector("a")).toBe(link.element)
    expect(wrapper.text()).not.toContain(sourceUrl)
  })

  it.each([undefined, "", "javascript:alert(1)"])("hides unavailable or unsafe source %s", (sourceUrl) => {
    const wrapper = mount(DetailPanel, { props: { movie: makeMovie(), sourceUrl } })
    expect(wrapper.find("[data-source-page-link]").exists()).toBe(false)
  })

  it("keeps metadata browsing while hiding local movie operations in read-only mode", () => {
    const wrapper = mount(DetailPanel, {
      props: { movie: makeMovie({ rating: 0 }), readOnly: true },
    })
    expect(wrapper.text()).toContain('Movie 1')
    expect(wrapper.text()).toContain('detailPanel.cast')
    expect(wrapper.findComponent({ name: 'DropdownMenu' }).exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'MovieEditDialog' }).exists()).toBe(false)
    expect(wrapper.find('[data-rating-stars]').exists()).toBe(false)
    expect(wrapper.find('[data-translate-title]').exists()).toBe(false)
    expect(wrapper.find('[data-translate-summary]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('detailPanel.myTags')
    expect(wrapper.text()).not.toContain('detailPanel.play')
    expect(wrapper.find('[aria-label="detailPanel.ariaRemoveNfoTag"]').exists()).toBe(false)
  })

  it("renders the cover code badge as an external JAVDB search link", () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie({ code: "JUR-681" }),
      },
    })

    const link = wrapper.findAll("a").find((candidate) => candidate.text() === "JUR-681")

    expect(link).toBeDefined()
    expect(link!.attributes("href")).toBe("https://javdb.com/search?q=JUR-681&f=all")
    expect(link!.attributes("target")).toBe("_blank")
    expect(link!.attributes("rel")).toBe("noopener noreferrer")
    expect(link!.attributes("data-variant")).toBe("outline")
    expect(link!.attributes("class")).not.toContain("hover:text-primary")
    expect(link!.attributes("class")).toContain("select-none")
  })

  it("shows the scraped metadata provider after year and resolution", () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie({ metadataProvider: "JavBus" }),
      },
    })

    const provider = wrapper.get("[data-metadata-provider]")
    expect(provider.text()).toContain("JavBus")
    expect(wrapper.text()).toContain("2026")
    expect(wrapper.text()).toContain("1080p")
  })

  it("hides the metadata provider when the movie has not been scraped", () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie({ metadataProvider: "  " }),
      },
    })

    expect(wrapper.find("[data-metadata-provider]").exists()).toBe(false)
  })

  it("keeps filtering and removing a movie tag independent", async () => {
    const wrapper = mount(DetailPanel, {
      props: { movie: makeMovie({ userTags: ["mine", "keep"] }) },
    })
    const tag = wrapper.get('[title="mine"]')
    await tag.get('button[aria-label="detailPanel.ariaSearchInLibrary"]').trigger("click")
    expect(wrapper.emitted("browseByTag")).toEqual([[{ tag: "mine" }]])
    expect(wrapper.emitted("updateUserTags")).toBeUndefined()

    await tag.get('button[aria-label="detailPanel.ariaRemoveMyTag"]').trigger("click")
    expect(wrapper.emitted("updateUserTags")).toEqual([[{ movieId: "movie-1", tags: ["keep"] }]])
    expect(wrapper.emitted("browseByTag")).toHaveLength(1)
  })

  it("places the compact rating card below tags in the info column", () => {
    // 评分卡跟在我的标签后面，固定 250px 宽，不再贴在封面列。
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie({ userTags: ["mine"] }),
      },
    })
    const info = wrapper.get("[data-detail-info-column]")
    const rating = info.get("[data-detail-rating-card]")
    expect(
      wrapper.get("[data-detail-media-column]").find("[data-detail-rating-card]").exists(),
    ).toBe(false)
    expect(rating.classes()).toEqual(expect.arrayContaining(["w-[250px]", "max-w-full"]))
    const infoHtml = info.html()
    expect(infoHtml.indexOf("detailPanel.myTags")).toBeLessThan(
      infoHtml.indexOf("data-detail-rating-card"),
    )
  })

  it("emits user rating updates from the rating stars", async () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie(),
      },
    })

    await wrapper.get("[data-rating-stars]").trigger("click")

    expect(wrapper.emitted("updateUserRating")).toEqual([
      [
        {
          movieId: "movie-1",
          value: 3.5,
        },
      ],
    ])
  })

  it("clears the local user rating override", async () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie({ userRating: 4 }),
      },
    })

    const clearButton = wrapper
      .findAll("button")
      .find((button) => button.text().includes("detailPanel.clearLocalRating"))

    expect(clearButton).toBeDefined()
    await clearButton!.trigger("click")

    expect(wrapper.emitted("updateUserRating")).toEqual([
      [
        {
          movieId: "movie-1",
          value: null,
        },
      ],
    ])
  })

  it("emits trash and permanent delete confirmations", async () => {
    const activeWrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie(),
      },
    })

    await activeWrapper.get('[data-delete-variant="trash"]').trigger("click")
    expect(activeWrapper.emitted("deleteMovie")).toEqual([["movie-1"]])

    const trashedWrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie({ trashedAt: "2026-04-02T00:00:00.000Z" }),
      },
    })

    await trashedWrapper.get('[data-delete-variant="permanent"]').trigger("click")
    expect(trashedWrapper.emitted("deleteMoviePermanently")).toEqual([["movie-1"]])
  })

  it("emits restore for trashed movies", async () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie({ trashedAt: "2026-04-02T00:00:00.000Z" }),
      },
    })

    const restoreButton = wrapper
      .findAll("button")
      .find((button) => button.text().includes("detailPanel.restoreMovie"))

    expect(restoreButton).toBeDefined()
    await restoreButton!.trigger("click")

    expect(wrapper.emitted("restoreMovie")).toEqual([["movie-1"]])
  })

  it("confirms single-movie metadata refresh before emitting the action", async () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie(),
      },
    })

    const refreshItem = wrapper
      .findAll("button")
      .find((button) => button.text().includes("detailPanel.refreshMetadata"))
    expect(refreshItem).toBeDefined()

    await refreshItem!.trigger("click")
    expect(wrapper.find("[data-refresh-confirm]").exists()).toBe(true)
    expect(wrapper.emitted("refreshMetadata")).toBeUndefined()

    await wrapper.get("[data-refresh-confirm] button").trigger("click")
    expect(wrapper.emitted("refreshMetadata")).toEqual([["movie-1"]])
  })

  it("adds a suggested user tag immediately when clicked", async () => {
    const wrapper = mount(DetailPanel, {
      props: {
        movie: makeMovie(),
        userTagSuggestions: ["alpha", "beta"],
      },
    })

    const addButton = wrapper
      .findAll("button")
      .find((button) => button.text().includes("common.add"))

    expect(addButton).toBeDefined()

    await addButton!.trigger("click")
    await wrapper.get('input[role="combobox"]').setValue("alp")

    const suggestion = wrapper
      .findAll('[role="option"]')
      .find((option) => option.text() === "alpha")

    expect(suggestion).toBeDefined()

    await suggestion!.trigger("mousedown")

    expect(wrapper.emitted("updateUserTags")).toEqual([
      [
        {
          movieId: "movie-1",
          tags: ["alpha"],
        },
      ],
    ])
  })

  it("shows the frame cover action only for FC2 titles", async () => {
    const ordinary = mount(DetailPanel, { props: { movie: makeMovie({ code: "SSIS-001" }) } })
    expect(ordinary.find("[data-user-cover-entry]").exists()).toBe(false)

    const fc2 = mount(DetailPanel, { props: { movie: makeMovie({ code: "FC2-PPV-123" }) } })
    expect(fc2.get("[data-user-cover-entry]").text()).toContain("detailPanel.setCoverFromFrames")
    await fc2.get("[data-user-cover-entry]").trigger("click")
    expect(fc2.emitted("openUserCover")).toHaveLength(1)

    const readOnly = mount(DetailPanel, { props: { movie: makeMovie({ code: "FC2-123" }), readOnly: true } })
    expect(readOnly.find("[data-user-cover-entry]").exists()).toBe(false)
  })

  it("offers restore only after a user cover is set", async () => {
    const wrapper = mount(DetailPanel, {
      props: { movie: makeMovie({ code: "FC2-1", userCover: { sourceKind: "single_frame", updatedAt: "2026-12-01T00:00:00Z" } }) },
    })
    await wrapper.get("[data-user-cover-restore]").trigger("click")
    expect(wrapper.emitted("requestRestoreUserCover")).toHaveLength(1)
  })
})

vi.mock("@/composables/use-tag-organization", async () => {
  const { ref } = await import("vue")
  return { useTagOrganization: () => ({ busy: ref(false), active: ref(undefined), jobs: ref([]), connected: ref(true), dialogOpen: ref(false), openSelected: vi.fn() }), organizationProgressText: () => "", organizationProgressValue: () => 0 }
})
