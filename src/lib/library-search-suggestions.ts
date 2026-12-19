import type { Movie } from "@/domain/movie/types"
import { isFC2MovieCode } from "@/lib/movie-category"
import { codeSearchKey, movieCodeSeries, normalizeLooseCode } from "@/lib/movie-search"

type Category = "library" | "fc2"
type Facet = "series" | "actor" | "tag"
type SearchItem = { category: Category; label: string; key: string } & (
  | { kind: Facet; count: number }
  | { kind: "movie"; movieId: string; title: string; titleKey: string }
)

/** 按分类聚合，首页同名标签可分别进入普通影片和 FC2。 */
export function buildLibrarySearchIndex(movies: readonly Movie[]): SearchItem[] {
  const facets = new Map<string, SearchItem & { kind: Facet }>()
  const items: SearchItem[] = []
  for (const movie of movies) {
    const category = isFC2MovieCode(movie.code) ? "fc2" : "library"
    function collect(kind: Facet, labels: string[]) {
      const seen = new Set<string>()
      for (const raw of labels) {
        const label = raw.trim()
        const id = `${category}:${kind}:${label.toLowerCase()}`
        if (!label || seen.has(id)) continue
        seen.add(id)
        const existing = facets.get(id)
        if (existing) existing.count++
        else facets.set(id, { kind, category, label, key: normalizeLooseCode(label), count: 1 })
      }
    }
    collect("series", [movieCodeSeries(movie.code)])
    collect("actor", movie.actors)
    collect("tag", [...movie.tags, ...movie.userTags])
    items.push({
      category, kind: "movie", movieId: movie.id, label: movie.code.trim(),
      key: codeSearchKey(movie.code), title: movie.title, titleKey: normalizeLooseCode(movie.title),
    })
  }
  return [...facets.values(), ...items]
}

// Exact, prefix and substring hits precede ordered non-contiguous characters.
function relevance(text: string, needle: string): number {
  if (text === needle) return 0
  if (text.startsWith(needle)) return 1
  if (text.includes(needle)) return 2
  if (needle.length < 2) return Infinity
  let offset = 0
  for (const char of needle) {
    const i = text.indexOf(char, offset)
    if (i < 0) return Infinity
    offset = i + char.length
  }
  return 3
}

export function searchLibraryIndex(index: readonly SearchItem[], query: string, limit = 6) {
  const needle = normalizeLooseCode(query)
  if (!needle || limit <= 0) return []
  const groups = new Map<SearchItem["kind"], { item: SearchItem; score: number }[]>()
  const codeNeedle = codeSearchKey(query)
  for (const item of index) {
    let score: number
    if (item.kind === "movie") {
      // Group bare prefixes. Only contiguous serial digits qualify as a code match.
      const prefix = item.key.startsWith(codeNeedle)
      if (prefix && movieCodeSeries(item.label).toLowerCase().startsWith(codeNeedle)) continue
      const partial = item.key.includes(codeNeedle) ||
        (item.category === "fc2" && normalizeLooseCode(item.label).includes(needle))
      const codeScore = item.key === codeNeedle ? -1 : prefix ? 1 : partial ? 2 : Infinity
      const titleScore = relevance(item.titleKey, needle)
      // A series such as MKB should not pull in unrelated titles like Midnight Kiss Broadcast.
      const exactSeries = groups.get("series")?.[0]?.score === 0
      score = Math.min(codeScore, exactSeries && titleScore === 3 ? Infinity : titleScore)
    } else {
      score = relevance(item.key, needle)
    }
    if (!Number.isFinite(score)) continue
    const group = groups.get(item.kind) ?? []
    const at = group.findIndex(row => row.score > score ||
      (row.score === score && row.item.label.localeCompare(item.label) > 0))
    if (at >= 0) group.splice(at, 0, { item, score })
    else if (group.length < limit) group.push({ item, score })
    if (group.length > limit) group.pop()
    groups.set(item.kind, group)
  }
  const priority = ["series", "movie", "actor", "tag"]
  return [...groups.entries()]
    .sort(([a, left], [b, right]) => left[0]!.score - right[0]!.score || priority.indexOf(a) - priority.indexOf(b))
    .flatMap(([, rows]) => rows.map(row => row.item))
}
