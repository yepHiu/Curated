import { httpClient, resolveApiBaseUrl } from "@/api/http-client"
import type { MovieListItemDTO } from "@/api/types"
import type { Movie } from "@/domain/movie/types"
import { mapMovieListItem } from "@/services/adapters/web/mappers"
import { randomUuid } from "@/lib/random-uuid"

export const kinds = ["movie", "frame", "comic", "photo", "actor", "wishlist"] as const
export type SelectionKind = typeof kinds[number]
export interface SelectionHead {
  kind: SelectionKind
  code: string
  count: number
  expiresAt: string
  createdAt: string
}
export interface LocalReference extends SelectionHead { revokeKey: string }
export interface SelectionItem {
  index: number
  status: "available" | "missing" | "trashed" | "merged"
  label?: string
  caption?: string
  thumbnail?: string
  movie?: Movie
  target: Record<string, string> | null
}
export interface SelectionPage extends SelectionHead { items: SelectionItem[] }
export interface Capabilities { scope: string; enabled: boolean; kinds: SelectionKind[] }
export interface SelectionDraft { kind: SelectionKind; ids: string[]; requestId: string; revokeKey: string }
export function draftFor(kind: SelectionKind, ids: string[]): SelectionDraft {
  return { kind, ids: [...new Set(ids)], requestId: randomUuid(), revokeKey: randomUuid() }
}

const path = "/agent-selections"
const base = resolveApiBaseUrl(import.meta.env)
const validHead = (h: SelectionHead) => h && kinds.includes(h.kind) && /^[A-Z]{2}-[A-Z2-9]{4}-[A-Z2-9]{4}$/.test(h.code)
  && Number.isInteger(h.count) && h.count > 0 && h.count <= 100 && Number.isFinite(Date.parse(h.expiresAt))

type MovieSummary = Omit<MovieListItemDTO, "tags" | "addedAt" | "location">
const localAsset = (url?: string) => url?.startsWith("/api/") ? base + url.slice(4) : undefined

// Join by ID so missing movies and out-of-order responses never shift group indices.
async function populateMovieCards(items: SelectionItem[]) {
  const ids = items.flatMap(item => item.status === "available" && item.target?.movieId ? [item.target.movieId] : [])
  const batches: Promise<MovieSummary[]>[] = []
  for (let i = 0; i < ids.length; i += 50) {
    batches.push(httpClient.post<{ items: MovieSummary[] }>("/library/movies/summaries", { movieIds: ids.slice(i, i + 50) })
      .then(result => Array.isArray(result.items) ? result.items : [])
      .catch(() => [])) // Keep copying and revocation available if a summary request fails.
  }
  const summaries = new Map((await Promise.all(batches)).flat().map(movie => [movie.id, movie]))
  for (const item of items) {
    const id = item.target?.movieId
    if (item.status !== "available" || !id) continue
    const summary = summaries.get(id)
    item.movie = mapMovieListItem({
      id, code: item.label ?? "", title: item.caption || item.label || "", actors: [], studio: "",
      runtimeMinutes: 0, rating: 0, isFavorite: false, resolution: "", year: 0,
      ...summary, tags: [], location: "", addedAt: "",
      thumbUrl: localAsset(summary?.thumbUrl),
      coverUrl: localAsset(summary?.coverUrl) ?? (summary && !summary.coverUrl && !summary.thumbUrl ? undefined : item.thumbnail),
    })
  }
}

export const selectionService = {
  async capabilities() {
    const data = await httpClient.get<Capabilities>(path)
    if (!data?.scope || !Array.isArray(data.kinds)) throw new Error("Unsupported server")
    return data
  },
  async create(draft: SelectionDraft) {
    const h = await httpClient.post<SelectionHead>(path, draft)
    if (!validHead(h) || h.kind !== draft.kind || h.count !== draft.ids.length) throw new Error("Invalid selection")
    return { ...h, revokeKey: draft.revokeKey }
  },
  async resolve(ref: SelectionHead) {
    const detail = await httpClient.get<SelectionPage>(path + "/" + ref.code)
    if (!validHead(detail) || detail.code !== ref.code || detail.kind !== ref.kind || detail.count !== ref.count ||
      !Array.isArray(detail.items) || detail.items.length !== detail.count || detail.items.some((v, i) => v.index !== i + 1)) {
      throw new Error("Invalid selection details")
    }
    for (const item of detail.items) {
      item.movie = undefined
      item.thumbnail = localAsset(item.thumbnail)
    }
    if (detail.kind === "movie") await populateMovieCards(detail.items)
    return detail
  },
  revoke(ref: LocalReference) {
    return httpClient.delete(path + "/" + ref.code, { "X-Selection-Revoke": ref.revokeKey })
  },
}

// Only the creating browser retains the revoke key. Never persist object IDs or thumbnails.
export function readRecent(scope: string): LocalReference[] {
  try {
    const raw: LocalReference[] = JSON.parse(localStorage.getItem(`curated-references:${base}:${scope}`) || "[]")
    return raw.filter(r => validHead(r) && typeof r.revokeKey === "string" && Date.parse(r.expiresAt) > Date.now())
  } catch { return [] }
}
export function saveRecent(scope: string, items: LocalReference[]) {
  try {
    localStorage.setItem(`curated-references:${base}:${scope}`, JSON.stringify(items))
    return true
  } catch { return false }
}
