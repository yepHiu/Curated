import { mount } from "@vue/test-utils"
import { nextTick } from "vue"
import { ref } from "vue"
import { afterEach, describe, expect, it, vi } from "vitest"
import type { Movie } from "@/domain/movie/types"
import HomeHeroCarousel from "./HomeHeroCarousel.vue"

function makeMovie(id: string, overrides: Partial<Movie> = {}): Movie {
  return {
    id,
    title: `A Very Long Movie Title ${id} That Should Be Truncated In The Hero Frame`,
    code: `CODE-${id}`,
    studio: "Studio A",
    actors: ["Actor A"],
    tags: ["tag-a"],
    userTags: [],
    runtimeMinutes: 120,
    rating: 4.0,
    metadataRating: 4.0,
    userRating: undefined,
    summary: `Summary ${id}`,
    isFavorite: false,
    addedAt: "2026-04-01T00:00:00.000Z",
    location: `D:/Library/${id}.mp4`,
    resolution: "1080p",
    year: 2026,
    releaseDate: "2026-04-01",
    tone: "from-primary/35 via-primary/10 to-card",
    coverClass: "aspect-[4/5.6]",
    coverUrl: `https://example.com/${id}.jpg`,
    ...overrides,
  }
}

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    locale: ref("zh-CN"),
    t: (key: string) => key,
  }),
}))

vi.mock("@/components/jav-library/MediaStill.vue", () => ({
  default: {
    name: "MediaStill",
    props: ["src", "alt"],
    template: "<div class='media-still-stub' />",
  },
}))

describe("HomeHeroCarousel", () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it("renders a sliding track with previous and next preview frames plus in-frame metadata", async () => {
    const wrapper = mount(HomeHeroCarousel, {
      props: {
        movies: [makeMovie("m1"), makeMovie("m2"), makeMovie("m3"), makeMovie("m4")],
        autoplayMs: 12000,
        manualTransitionMs: 420,
        autoplayTransitionMs: 760,
      },
    })

    expect(wrapper.get("[data-home-hero-shell]").classes()).toContain("px-0")
    expect(wrapper.get("[data-home-hero-frame]").classes()).not.toContain("rounded-[2rem]")
    expect(wrapper.get("[data-home-hero-frame]").classes()).not.toContain("bg-card/35")
    expect(wrapper.get("[data-home-hero-progress-rail]").classes()).toContain("mx-auto")
    expect(wrapper.get("[data-home-hero-progress-rail]").classes()).toContain("max-w-[28rem]")
    expect(wrapper.get("[data-home-hero-track]").classes()).toContain("transition-transform")
    expect(wrapper.findAll('[data-hero-slide-clone="head"]').map((slide) => slide.find("[data-hero-slide-code]").text())).toEqual(["CODE-m3", "CODE-m4"])
    expect(wrapper.findAll('[data-hero-slide-clone="tail"]').map((slide) => slide.find("[data-hero-slide-code]").text())).toEqual(["CODE-m1", "CODE-m2"])
    expect(wrapper.find('[data-hero-slide-state="prev"]').exists()).toBe(true)
    expect(wrapper.find('[data-hero-slide-state="active"]').exists()).toBe(true)
    expect(wrapper.find('[data-hero-slide-state="next"]').exists()).toBe(true)
    expect(wrapper.find("[data-hero-slide-overlay]").exists()).toBe(true)
    expect(wrapper.get("[data-hero-slide-overlay]").classes()).toContain("bg-[linear-gradient(180deg,rgba(8,10,14,0.04)_0%,rgba(8,10,14,0.22)_58%,rgba(8,10,14,0.72)_100%)]")
    expect(wrapper.get('[data-hero-slide-state="active"]').classes()).toContain("shadow-foreground/10")
    expect(wrapper.get('[data-hero-slide-state="active"]').classes()).not.toContain("shadow-[0_24px_64px_rgba(0,0,0,0.34)]")
    expect(wrapper.get('[data-hero-slide-state="prev"]').classes()).toContain("brightness-75")
    expect(wrapper.get('[data-hero-slide-state="prev"]').classes()).toContain("saturate-[0.82]")
    expect(wrapper.get("[data-hero-slide-title]").classes()).toContain("truncate")
    expect(wrapper.get("[data-hero-slide-code]").classes()).toContain("tracking-normal")
    expect(wrapper.get("[data-hero-slide-code]").classes()).toContain("sm:text-xl")
    expect(wrapper.get("[data-hero-slide-code]").classes()).toContain("lg:text-2xl")
    expect(wrapper.get("[data-hero-slide-code]").element.parentElement?.classList.contains("space-y-0")).toBe(true)
    expect(wrapper.get("[data-hero-slide-code]").classes()).not.toContain("rounded-full")
    expect(wrapper.get("[data-hero-slide-code]").classes()).not.toContain("bg-black/44")
    expect(wrapper.get('[data-hero-slide-state="active"]').text()).toContain("CODE-m1")
    expect(wrapper.get("[data-home-hero-track]").attributes("style")).toContain("transition-duration: 760ms")

    await wrapper.findAll("[data-hero-progress-item]")[1]!.trigger("click")

    expect(wrapper.get('[data-hero-slide-state="active"]').text()).toContain("CODE-m2")
    expect(wrapper.get("[data-home-hero-track]").attributes("style")).toContain("transition-duration: 420ms")
  })

  it("restarts the active fill and autoplay together on manual selection and reselection", async () => {
    vi.useFakeTimers()
    const wrapper = mount(HomeHeroCarousel, {
      props: { movies: [makeMovie("m1"), makeMovie("m2"), makeMovie("m3")], autoplayMs: 2000 },
    })
    const items = wrapper.findAll("[data-hero-progress-item]")
    const fill = "[data-hero-progress-fill]"
    expect(wrapper.findAll(fill)).toHaveLength(1)
    expect(items[0]!.get(fill).attributes("style")).toContain("animation-duration: 2000ms")

    vi.advanceTimersByTime(1500)
    await items[1]!.trigger("click")
    expect(items[0]!.find(fill).exists()).toBe(false)
    const secondFill = items[1]!.get(fill).element
    vi.advanceTimersByTime(1500)
    await nextTick()
    expect(items[1]!.get(fill).element).toBe(secondFill)

    await items[1]!.trigger("click")
    expect(items[1]!.get(fill).element).not.toBe(secondFill)
    vi.advanceTimersByTime(1999)
    await nextTick()
    expect(items[1]!.attributes("aria-current")).toBe("true")
    vi.advanceTimersByTime(1)
    await nextTick()
    expect(items[2]!.get(fill).classes()).toContain("hero-countdown")
    expect(wrapper.findAll(fill)).toHaveLength(1)
    wrapper.unmount()
  })

  it("only animates when there is another slide and follows changes to the interval", async () => {
    vi.useFakeTimers()
    const wrapper = mount(HomeHeroCarousel, { props: { movies: [makeMovie("m1")] } })
    const fill = "[data-hero-progress-fill]"
    expect(wrapper.get(fill).classes()).not.toContain("hero-countdown")
    await wrapper.setProps({ movies: [makeMovie("m1"), makeMovie("m2")] })
    const original = wrapper.get(fill).element
    vi.advanceTimersByTime(5500)
    await wrapper.setProps({ autoplayMs: 3000 })
    expect(wrapper.get(fill).element).not.toBe(original)
    expect(wrapper.get(fill).attributes("style")).toContain("animation-duration: 3000ms")
    vi.advanceTimersByTime(2999)
    await nextTick()
    expect(wrapper.get('[aria-current="true"]').attributes("aria-label")).toContain("1")
    vi.advanceTimersByTime(1)
    await nextTick()
    expect(wrapper.get('[aria-current="true"]').attributes("aria-label")).toContain("2")
    wrapper.unmount()
  })

  it("keeps the next preview visible through the eighth-to-first wrap and snap", async () => {
    vi.useFakeTimers()

    const wrapper = mount(HomeHeroCarousel, {
      props: {
        movies: Array.from({ length: 8 }, (_, index) => makeMovie(`m${index + 1}`)),
        autoplayMs: 1000,
      },
    })

    const slides = wrapper.findAll("[data-home-hero-slide]")
    expect(slides).toHaveLength(12)
    expect(slides.slice(-3).map((slide) => slide.find("[data-hero-slide-code]").text())).toEqual(["CODE-m8", "CODE-m1", "CODE-m2"])

    vi.advanceTimersByTime(7000)
    await nextTick()
    expect(wrapper.get('[data-hero-progress-item-active="true"]').attributes("aria-label")).toContain("8")

    vi.advanceTimersByTime(1000)
    await nextTick()

    expect(wrapper.get("[data-home-hero-track]").attributes("style")).toContain("- 10 *")
    expect(wrapper.get("[data-home-hero-track]").attributes("style")).toContain("transition-duration: 760ms")
    const wrappedActiveSlides = wrapper
      .findAll('[data-hero-slide-state="active"]')
      .filter((slide) => slide.text().includes("CODE-m1"))
    expect(wrappedActiveSlides).toHaveLength(2)
    expect(slides.at(-1)?.attributes("data-hero-slide-state")).toBe("next")

    vi.advanceTimersByTime(800)
    await nextTick()

    expect(wrapper.get("[data-home-hero-track]").attributes("style")).toContain("- 2 *")
    const snappedActiveSlides = wrapper
      .findAll('[data-hero-slide-state="active"]')
      .filter((slide) => slide.text().includes("CODE-m1"))
    expect(snappedActiveSlides).toHaveLength(2)
    expect(slides[3]?.attributes("data-hero-slide-state")).toBe("next")

    vi.advanceTimersByTime(200)
    await nextTick()
    expect(wrapper.get("[data-home-hero-track]").attributes("style")).toContain("- 3 *")
    expect(wrapper.get('[data-hero-progress-item-active="true"]').attributes("aria-label")).toContain("2")
  })

  it("supports horizontal touch swipe and ignores touches inside the left OS edge-back zone", async () => {
    const wrapper = mount(HomeHeroCarousel, {
      props: {
        movies: [makeMovie("m1"), makeMovie("m2"), makeMovie("m3")],
        autoplayMs: 60000,
      },
    })
    const stage = wrapper.get("[data-home-hero-stage]")

    // Touch inside left edge guard (clientX = 12) should be ignored
    await stage.trigger("touchstart", { touches: [{ clientX: 12, clientY: 120 }] })
    await stage.trigger("touchmove", { touches: [{ clientX: 160, clientY: 122 }] })
    await stage.trigger("touchend", { touches: [], changedTouches: [{ clientX: 160, clientY: 122 }] })
    await nextTick()
    expect(wrapper.get('[data-hero-progress-item-active="true"]').attributes("aria-label")).toContain("1")

    // Swipe left advances to slide 2
    await stage.trigger("touchstart", { touches: [{ clientX: 280, clientY: 120 }] })
    await stage.trigger("touchmove", { touches: [{ clientX: 120, clientY: 124 }] })
    await stage.trigger("touchend", { touches: [], changedTouches: [{ clientX: 120, clientY: 124 }] })
    await nextTick()
    expect(wrapper.get('[data-hero-progress-item-active="true"]').attributes("aria-label")).toContain("2")

    // Swipe right returns to slide 1
    await stage.trigger("touchstart", { touches: [{ clientX: 120, clientY: 120 }] })
    await stage.trigger("touchmove", { touches: [{ clientX: 280, clientY: 124 }] })
    await stage.trigger("touchend", { touches: [], changedTouches: [{ clientX: 280, clientY: 124 }] })
    await nextTick()
    expect(wrapper.get('[data-hero-progress-item-active="true"]').attributes("aria-label")).toContain("1")
  })
})
