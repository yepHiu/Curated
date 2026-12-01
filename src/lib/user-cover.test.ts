import { describe, expect, it } from "vitest"
import { initialFrameArrangement, largestTwoByThreeCrop, moveNormCrop, resizeNormCrop } from "@/lib/user-cover"

describe("user cover geometry", () => {
  it("frames the center 2:3 of a landscape still", () => {
    const crop = largestTwoByThreeCrop(600, 300)
    expect(crop.y).toBeCloseTo(0)
    expect(crop.height).toBeCloseTo(1)
    expect(crop.width * 600).toBeCloseTo(200)
    expect(crop.x * 600).toBeCloseTo(200)
  })

  it("keeps a moved crop inside the image", () => {
    const crop = largestTwoByThreeCrop(600, 300)
    const moved = moveNormCrop(crop, -1, 0.2)
    expect(moved.x).toBe(0)
    expect(moved.y).toBe(0)
    expect(moved.width).toBeCloseTo(crop.width)
  })

  it("resizes while keeping a 2:3 pixel ratio", () => {
    const crop = largestTwoByThreeCrop(900, 600)
    const resized = resizeNormCrop(900, 600, crop, crop.width * 0.5)
    const pixelWidth = resized.width * 900
    const pixelHeight = resized.height * 600
    expect(pixelWidth / pixelHeight).toBeCloseTo(2 / 3, 2)
  })

  it("places multiple frames apart on the canvas", () => {
    const items = initialFrameArrangement([
      { id: "a", aspect: 16 / 9 },
      { id: "b", aspect: 4 / 3 },
    ])
    expect(items).toHaveLength(2)
    expect(items[0]?.frameId).toBe("a")
    expect(items[0]?.x).not.toBe(items[1]?.x)
  })
})
