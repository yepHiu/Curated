import type { Movie } from "@/domain/movie/types"

/** 番号宽松比较：小写并去掉空格、连字符、下划线，便于 `mkb100` 命中 `MKB-100` */
export function normalizeLooseCode(s: string): string {
  return s.toLowerCase().replace(/[\s\-_]/g, "")
}

/** FC2 可直接输入流水号，也可保留 PPV。 */
export function codeSearchKey(code: string): string {
  return normalizeLooseCode(code).replace(/^fc2ppv(?=\d)/, "fc2")
}

/** 供库页搜索：一次性拼成可 match 的小写串，避免多处重复 join 逻辑 */
export function movieSearchHaystack(movie: Movie): string {
  const loose = movie.code?.trim() ? normalizeLooseCode(movie.code) : ""
  const base = `${movie.title} ${movie.code} ${movie.studio} ${movie.actors.join(" ")} ${movie.tags.join(" ")} ${movie.userTags.join(" ")}`
  const withLoose = loose ? `${base} ${loose}` : base
  return withLoose.trim().toLowerCase()
}

/** 系列取流水号前的字母。FC2 的 PPV 和非 PPV 番号属于同一系列。 */
export function movieCodeSeries(code: string): string {
  const loose = normalizeLooseCode(code)
  if (loose.startsWith("fc2")) return "FC2"
  return loose.match(/^[a-z]+(?=\d)/)?.[0]?.toUpperCase() ?? ""
}

/** 使用现有 q 字段，让书签、详情返回与播放队列保留精确系列。 */
export function seriesFromSearch(query: string): string {
  return query.trim().match(/^series:([a-z]+|fc2)$/i)?.[1]?.toUpperCase() ?? ""
}

export function movieSearchPredicate(query: string): (movie: Movie) => boolean {
  const series = seriesFromSearch(query)
  if (series) return movie => movieCodeSeries(movie.code) === series
  const needle = query.trim().toLowerCase()
  const loose = codeSearchKey(needle)
  return movie => movieSearchHaystack(movie).includes(needle) ||
    Boolean(loose && (loose !== needle || loose.startsWith("fc2")) && codeSearchKey(movie.code).includes(loose))
}
