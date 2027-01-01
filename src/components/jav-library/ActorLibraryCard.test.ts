import { mount } from "@vue/test-utils"
import { describe, expect, it, vi } from "vitest"
import type { ActorListItemDTO } from "@/api/types"

const routerPush = vi.fn()

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params?.n != null ? `${key}:${params.n}` : key,
  }),
}))

vi.mock("vue-router", () => ({
  useRouter: () => ({
    push: routerPush,
  }),
}))

vi.mock("@/components/ui/avatar", () => ({
  Avatar: {
    props: ["class"],
    template: '<div data-avatar :class="$props.class"><slot /></div>',
  },
  AvatarFallback: {
    props: ["class"],
    template: '<div data-avatar-fallback :class="$props.class"><slot /></div>',
  },
  AvatarImage: {
    props: ["src", "alt", "class"],
    template: '<img data-avatar-image :src="src" :alt="alt" :class="$props.class" />',
  },
}))

function actor(overrides: Partial<ActorListItemDTO> = {}): ActorListItemDTO {
  return {
    name: "Alpha Star",
    avatarUrl: "https://example.com/alpha.jpg",
    movieCount: 12,
    userTags: ["Hidden Actor Tag"],
    ...overrides,
  }
}

describe("ActorLibraryCard", () => {
  it("shows personal tags only in the compact directory", async () => {
    const { default: ActorLibraryCard } = await import("./ActorLibraryCard.vue")

    const wrapper = mount(ActorLibraryCard, {
      props: {
        actor: actor(),
      },
    })

    expect(wrapper.text()).toContain("Alpha Star")
    expect(wrapper.text()).toContain("actors.shortMovieCount:12")
    expect(wrapper.get("button").attributes("aria-label")).toBe("Alpha Star · actors.movieCount:12")
    expect(wrapper.html()).not.toContain("Hidden Actor Tag")
    expect(wrapper.get("button").attributes("title")).toBe("Alpha Star")

    await wrapper.setProps({ compact: true, actor: actor({ userTags: ["First", "Second", "Third"] }) })
    expect(wrapper.text()).toContain("First")
    expect(wrapper.text()).toContain("Second")
    expect(wrapper.text()).toContain("+1")
    expect(wrapper.get("button").attributes("aria-description")).toBe("First · Second · Third")
    await wrapper.setProps({ compact: false })
    expect(wrapper.html()).not.toContain("First")
    expect(wrapper.text()).not.toContain("+1")
    expect(wrapper.text()).not.toContain("common.add")
  })

  it("filters by tag without opening the actor or changing batch selection", async () => {
    const { default: ActorLibraryCard } = await import("./ActorLibraryCard.vue")
    const wrapper = mount(ActorLibraryCard, {
      props: { actor: actor({ actorId: "1", userTags: ["Portrait"] }), compact: true },
    })
    routerPush.mockClear()
    const tag = wrapper.get('button[title="Portrait"]')
    await tag.trigger("click")
    expect(wrapper.emitted("filterTag")).toEqual([["Portrait"]])
    await wrapper.setProps({ batch: true })
    expect(tag.attributes("disabled")).toBeDefined()
    await tag.trigger("click")
    expect(wrapper.emitted("filterTag")).toHaveLength(1)
    expect(wrapper.emitted("toggle")).toBeUndefined()
    expect(routerPush).not.toHaveBeenCalled()
  })

  it("uses a larger portrait-forward avatar treatment", async () => {
    const { default: ActorLibraryCard } = await import("./ActorLibraryCard.vue")

    const wrapper = mount(ActorLibraryCard, {
      props: {
        actor: actor(),
      },
    })

    const avatar = wrapper.get("[data-avatar]")
    expect(avatar.classes()).toEqual(expect.arrayContaining(["aspect-square", "w-full"]))
    expect(wrapper.get("[data-avatar-image]").attributes("alt")).toBe("Alpha Star")
  })

  it("shows initials and full counts in the compact directory", async () => {
    const { default: ActorLibraryCard } = await import("./ActorLibraryCard.vue")
    const wrapper = mount(ActorLibraryCard, {
      props: { actor: actor({ avatarUrl: undefined }), compact: true },
    })
    expect(wrapper.get("[data-avatar]").classes()).toContain("size-14")
    expect(wrapper.get("[data-avatar-fallback]").text()).toBe("AS")
    expect(wrapper.find("img").exists()).toBe(false)
    expect(wrapper.text()).toContain("actors.movieCount:12")
  })

  it.each([true, false])("opens the actor detail route (compact=%s)", async (compact) => {
    const { default: ActorLibraryCard } = await import("./ActorLibraryCard.vue")

    const wrapper = mount(ActorLibraryCard, {
      props: {
        actor: actor({ name: "Mina Kaze" }),
        compact,
      },
    })

    await wrapper.get("button").trigger("click")

    expect(routerPush).toHaveBeenCalledWith({
      name: "actor-detail",
      params: { actorName: "Mina Kaze" },
    })
  })
})
