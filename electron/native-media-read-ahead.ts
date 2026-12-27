// 部分 MP4 同一时间的音频、视频相隔很远。mpv 交替跳读时会关闭旧连接，
// 下一次 Range 却经常落在刚写入旧连接的字节内。仅保留本次播放最近的响应片段。
const maxBytes = 16 * 1024 * 1024
const maxChunks = 1024
const lifetimeMs = 2000

interface Chunk { start: number; data: Buffer; at: number }

export function openRangeStart(range?: string): number | undefined {
  const match = /^bytes=(\d+)-$/.exec(range ?? "")
  if (match && Number.isSafeInteger(Number(match[1]))) return Number(match[1])
}

/** 只接受长度已知、带强 ETag、从请求位置一直到文件末尾的 206。 */
export function mediaRange(response: Response, start?: number) {
  if (start === undefined || response.status !== 206 || !response.body || response.headers.has("content-encoding")) return
  const headers = response.headers
  const etag = headers.get("etag")
  const total = start + Number(headers.get("content-length"))
  if (!etag || !/^"[^"]*"$/.test(etag) || !Number.isSafeInteger(total) || total <= start ||
    headers.get("content-range") !== `bytes ${start}-${total - 1}/${total}`) return
  return { etag, total, headers }
}

type MediaRange = NonNullable<ReturnType<typeof mediaRange>>

export class NativeMediaReadAhead {
  private chunks: Chunk[] = []
  private bytes = 0
  private media?: MediaRange

  clear(): void {
    this.chunks = []
    this.bytes = 0
    this.media = undefined
  }

  remember(media: MediaRange, start: number, data: Buffer): void {
    if (this.media?.etag !== media.etag || this.media.total !== media.total) this.clear()
    if (!data.length || data.length > maxBytes || start + data.length > media.total) return
    this.media = media
    this.chunks.push({ start, data, at: performance.now() })
    this.bytes += data.length
    while (this.bytes > maxBytes || this.chunks.length > maxChunks) this.bytes -= this.chunks.shift()!.data.length
  }

  lookup(start?: number) {
    if (start === undefined || !this.media) return
    const since = performance.now() - lifetimeMs
    let next = start
    const parts: Buffer[] = []
    for (const chunk of this.chunks) {
      if (chunk.at < since || chunk.start > next || chunk.start + chunk.data.length <= next) continue
      parts.push(chunk.data.subarray(next - chunk.start))
      next = chunk.start + chunk.data.length
    }
    if (parts.length) return { ...this.media, start, parts, next }
  }
}
