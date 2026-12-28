import { computed, defineComponent, h, provide } from "vue"
import { mount } from "@vue/test-utils"
import { describe, expect, it } from "vitest"
import { overlayHostContextKey, useOverlayHostContext } from "./overlay-host-context"

const Probe = defineComponent({
  setup() {
    const ctx = useOverlayHostContext()
    return () =>
      h("div", {
        "data-has-ctx": String(Boolean(ctx)),
        "data-static": String(ctx?.staticPreview.value ?? false),
        "data-portal": String(ctx?.portalTo.value ?? ""),
      })
  },
})

describe("overlay-host-context", () => {
  it("returns undefined outside a preview host so production primitives keep defaults", () => {
    const wrapper = mount(Probe)
    expect(wrapper.attributes("data-has-ctx")).toBe("false")
    expect(wrapper.attributes("data-static")).toBe("false")
    expect(wrapper.attributes("data-portal")).toBe("")
  })

  it("exposes provided portal target and static preview flag to descendants", () => {
    const Host = defineComponent({
      setup() {
        provide(overlayHostContextKey, {
          portalTo: computed(() => "#stage-a"),
          staticPreview: computed(() => true),
        })
        return () => h(Probe)
      },
    })
    const wrapper = mount(Host)
    expect(wrapper.attributes("data-has-ctx")).toBe("true")
    expect(wrapper.attributes("data-static")).toBe("true")
    expect(wrapper.attributes("data-portal")).toBe("#stage-a")
  })
})
