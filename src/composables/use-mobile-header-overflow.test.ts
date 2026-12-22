import { mount } from "@vue/test-utils"
import { defineComponent, nextTick } from "vue"
import { describe, expect, it, vi } from "vitest"
import {
  MOBILE_HEADER_MEDIA_QUERY,
  provideMobileHeaderOverflow,
  useMobileHeaderOverflow,
  useMobileHeaderOverflowItems,
} from "./use-mobile-header-overflow"

const mediaMock = vi.hoisted(() => ({ mobile: true }))

vi.mock("@vueuse/core", async () => {
  const { ref } = await import("vue")
  return {
    useMediaQuery: (query: string) => ref(query === MOBILE_HEADER_MEDIA_QUERY ? mediaMock.mobile : false),
  }
})

describe("use-mobile-header-overflow", () => {
  it("falls back safely when used outside AppShell provider", () => {
    let isMobile = true
    let itemCount = -1
    const Standalone = defineComponent({
      setup() {
        const ctx = useMobileHeaderOverflow()
        isMobile = ctx.isMobileHeader.value
        itemCount = ctx.items.value.length
        useMobileHeaderOverflowItems("standalone", () => [{ id: "a", label: "A", onSelect: vi.fn() }])
        return () => null
      },
    })
    const wrapper = mount(Standalone)
    expect(isMobile).toBe(false)
    expect(itemCount).toBe(0)
    wrapper.unmount()
  })

  it("aggregates page overflow items reactively and cleans them up on unmount", async () => {
    mediaMock.mobile = true
    const onSelect = vi.fn()
    const Child = defineComponent({
      props: { show: Boolean },
      setup(props) {
        useMobileHeaderOverflowItems("child", () =>
          props.show ? [{ id: "batch", label: "Batch", onSelect }] : [],
        )
        return () => null
      },
    })

    const Parent = defineComponent({
      components: { Child },
      props: { mounted: Boolean, showItem: Boolean },
      setup() {
        const ctx = provideMobileHeaderOverflow()
        return { ctx }
      },
      template: `
        <div>
          <span data-mobile>{{ ctx.isMobileHeader.value }}</span>
          <span data-items>{{ ctx.items.value.map(i => i.id).join(',') }}</span>
          <Child v-if="mounted" :show="showItem" />
        </div>
      `,
    })

    const wrapper = mount(Parent, { props: { mounted: true, showItem: false } })
    expect(wrapper.get("[data-mobile]").text()).toBe("true")
    expect(wrapper.get("[data-items]").text()).toBe("")

    await wrapper.setProps({ showItem: true })
    await nextTick()
    expect(wrapper.get("[data-items]").text()).toBe("batch")

    await wrapper.setProps({ mounted: false })
    await nextTick()
    expect(wrapper.get("[data-items]").text()).toBe("")
    wrapper.unmount()
  })
})
