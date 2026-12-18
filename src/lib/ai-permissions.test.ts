import { beforeEach, describe, expect, it } from "vitest"
import { useAIPermissions } from "./ai-permissions"

const STORAGE_KEY = "curated-agent-experimental-v1"

describe("useAIPermissions", () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it("defaults to disabled when storage is empty", () => {
    const { enabled } = useAIPermissions()
    expect(enabled.value).toBe(false)
  })

  it("persists the toggle to localStorage", () => {
    const { enabled, setEnabled } = useAIPermissions()
    setEnabled(true)
    expect(enabled.value).toBe(true)
    expect(localStorage.getItem(STORAGE_KEY)).toBe("true")

    setEnabled(false)
    expect(enabled.value).toBe(false)
    expect(localStorage.getItem(STORAGE_KEY)).toBe("false")
  })

  it("shares one state across composable calls", () => {
    const first = useAIPermissions()
    const second = useAIPermissions()
    first.setEnabled(true)
    expect(second.enabled.value).toBe(true)
  })
})
