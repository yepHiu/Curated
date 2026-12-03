import { recommendCollages } from "@/lib/user-cover-collage"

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

describe('collage recommendations', () => {
  it('stacks three landscape frames on the wall and puts three portraits across the detail cover', () => {
    const frames = (aspect: number) => ['a', 'b', 'c'].map(id => ({ id, aspect }))
    const wall = recommendCollages(frames(16 / 9), 800, 1200)[0]
    const detail = recommendCollages(frames(9 / 16), 1200, 900)[0]
    expect(wall.items.map(tile => tile.width)).toEqual([800, 800, 800])
    expect(detail.items.map(tile => tile.height)).toEqual([900, 900, 900])
  })

  it('fits every selected frame once in non-overlapping integer tiles across all layouts', () => {
    for (let count = 2; count <= 8; count++) {
      const frames = Array.from({ length: count }, (_, i) => ({ id: String(i), aspect: [2.4, 0.5, 1][i % 3] }))
      for (const [width, height] of [[1200, 900], [800, 1200]]) {
        const options = recommendCollages(frames, width, height)
        expect(options.length).toBeGreaterThanOrEqual(2)
        for (const { items } of options) {
          expect(items.map(tile => tile.frameId).sort()).toEqual(frames.map(frame => frame.id))
          for (const [index, a] of items.entries()) {
            expect([a.x, a.y, a.width, a.height].every(Number.isInteger)).toBe(true)
            expect(a.x >= 0 && a.y >= 0 && a.width >= 16 && a.height >= 16).toBe(true)
            expect(a.x + a.width <= width && a.y + a.height <= height).toBe(true)
            for (const b of items.slice(index + 1)) {
              expect(a.x + a.width <= b.x || b.x + b.width <= a.x || a.y + a.height <= b.y || b.y + b.height <= a.y).toBe(true)
            }
          }
        }
      }
    }
  })
})
