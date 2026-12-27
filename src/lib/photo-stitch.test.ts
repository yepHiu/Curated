import { describe, expect, it } from 'vitest'
import { photoStitchOrder, readPhotoEdges } from './photo-stitch'

function edges(left: number, right: number, shift = 0) {
  const data = new Uint8ClampedArray(24 * 420 * 4)
  for (let i = 0; i < data.length; i += 4) {
    const seed = i % 96 < 48 ? left : right
    const y = Math.floor(i / 96) + shift
    const value = seed ? (y * seed + seed * 13) % 229 : 255
    data.set([value, value, value, 255], i)
  }
  return data
}

describe('photoStitchOrder', () => {
  it('requires an unambiguous continuous edge, independent of reading direction', () => {
    for (const offset of [0, -2, 3]) {
      const a = edges(11, 53), b = edges(53, 31, offset)
      expect(photoStitchOrder(a, b)).toBe(1)
      expect(photoStitchOrder(b, a)).toBe(-1)
    }
  })
  it('rejects uniform borders, repeated patterns on both sides and unrelated textures', () => {
    expect(photoStitchOrder(edges(11, 0), edges(0, 53))).toBe(0)
    expect(photoStitchOrder(edges(11, 53), edges(53, 11))).toBe(0)
    expect(photoStitchOrder(edges(11, 53), edges(41, 37))).toBe(0)
    expect(photoStitchOrder(edges(11, 53), edges(11, 53))).toBe(0)
  })
  it('skips unreadable images', () => {
    expect(readPhotoEdges(new Image())).toBeUndefined()
  })
})
