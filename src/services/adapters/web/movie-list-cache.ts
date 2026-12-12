import { ref, shallowRef } from "vue"
import { api } from "@/api/endpoints"
import type { Movie } from "@/domain/movie/types"
import { i18n } from "@/i18n"
import { mapMovieListItem } from "./mappers"

const PAGE_SIZE = 500

/** 活动库与回收站独立加载。首批可展示，只有全部分页校验成功才能替换已有快照。 */
export function createMovieListCache(mode?: "trash") {
  const movies = shallowRef<Movie[]>([])
  const visible = ref(false)
  let complete = false
  let orderRevision: number | undefined
  let pending: Promise<Movie[]> | undefined
  let edits: Map<string, Movie | null> | undefined

  /** 合并读取期间完成的编辑、详情和删除，避免较早请求覆盖本地结果。 */
  function record(id: string, movie: Movie | null) {
    edits?.set(id, movie)
  }

  /** 按分页顺序合入更新，新条目不与已有 ID 重复。 */
  function reconcile(rows: Movie[]): Movie[] {
    if (!edits?.size) return rows
    const remaining = new Map(edits)
    const merged: Movie[] = []
    for (const row of rows) {
      const replacement = remaining.get(row.id)
      remaining.delete(row.id)
      if (replacement !== null) merged.push(replacement ?? row)
    }
    for (const row of remaining.values()) if (row) merged.push(row)
    return merged
  }

  /** 扫描导致顺序变化时从头重读一次。旧 Server 仍校验总数、重复 ID 和提前空页。 */
  async function readPages(): Promise<Movie[]> {
    edits = new Map()
    for (let attempt = 0; attempt < 2; attempt++) {
      const rows: Movie[] = []
      const seen = new Set<string>()
      let total = 0
      let revision: number | undefined
      do {
        const offset = rows.length
        const page = await api.listMovies({ limit: PAGE_SIZE, offset, mode })
        if (offset === 0) {
          total = page.total
          revision = page.orderRevision
        }
        if (page.total !== total || page.orderRevision !== revision || page.offset !== offset ||
          (!page.items.length && total > offset)) break
        for (const item of page.items) {
          seen.add(item.id)
          rows.push(mapMovieListItem(item))
        }
        if (seen.size !== rows.length || rows.length > total) break
        if (rows.length === total) {
          movies.value = reconcile(rows)
          orderRevision = revision
          visible.value = complete = true
          return movies.value
        }
        if (!visible.value && offset === 0) {
          movies.value = reconcile(rows.slice())
          visible.value = true
        }
      } while (rows.length < total)
    }
    throw new Error(i18n.global.t("library.loadFailed"))
  }

  /** 合并同批请求。明确发生在请求之后的变更，等待在途读取结束再拉取。 */
  async function load(fresh = false): Promise<Movie[]> {
    if (fresh && pending) {
      try { await pending } catch { /* 本次刷新仍可恢复。 */ }
    }
    if (!pending) {
      pending = readPages().catch((error) => {
        // 已显示的上一版仍可用，下一次初始化允许重试。
        complete = false
        throw error
      }).finally(() => {
        // 每轮读取单独跟踪本地变更。
        edits = undefined
        pending = undefined
      })
    }
    return pending
  }

  /** 仅刷新已知成员。旧 Server、顺序变化、未知 ID 或并发整库替换均回退完整读取。 */
  async function refreshIDs(ids: string[]): Promise<boolean> {
    if (pending) {
      try { await pending } catch { return false }
    }
    if (!complete || orderRevision === undefined || ids.length > 50 || !ids.length) return false
    const before = movies.value
    const page = await api.listMovies({ movieIds: JSON.stringify(ids), limit: ids.length })
    if (pending || movies.value !== before || page.orderRevision !== orderRevision || page.total !== ids.length) return false
    const updates = new Map<string, Movie>()
    for (const item of page.items) updates.set(item.id, mapMovieListItem(item))
    for (const id of ids) if (!updates.has(id)) return false
    let found = 0
    const next = before.map((movie) => {
      // 一次替换整个批次，保持列表原有顺序。
      const changed = updates.get(movie.id)
      if (!changed) return movie
      found++
      return changed
    })
    if (found !== ids.length) return false
    movies.value = next
    return true
  }

  /** 第一次加载失败或仅收到首批时，允许调用方继续等待或重试。 */
  function isComplete() { return complete }

  return { movies, visible, load, record, refreshIDs, isComplete }
}
