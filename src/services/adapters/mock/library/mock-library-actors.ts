import { createMockActorCuration, mergeMockCuration } from "./mock-actor-curation"
import type {
  ActorListItemDTO,
  ActorMergeAuditDTO,
  ActorMergeAuditListDTO,
  ActorMergePreviewDTO,
  ActorMergePreviewRequest,
  ActorMergeProfileFieldDTO,
  ActorProfileDTO,
  ActorsListDTO,
  ApplyActorMergeRequest,
  ListActorsParams,
  RecommendationFeedbackDTO,
  TaskDTO,
} from "@/api/types"
import { saveLocalActorMergeState } from "@/lib/actor-merge-local-storage"
import type { LibraryActorsContract } from "@/services/contracts/library/actors-contract"
import { buildMockCompletedTask, mockHttpError } from "./mock-library-seeds"
import {
  mockRecommendationFeedbackTargetKey,
  normalizeMockActorIdentity,
  type MockLibraryState,
} from "./mock-library-state"

const mockActorMergeProfileFieldNames = [
  "avatarRemoteUrl",
  "avatarLocalPath",
  "summary",
  "homepage",
  "provider",
  "providerActorId",
  "height",
  "birthday",
] as const

function mockActorMergeProfileFields(): ActorMergeProfileFieldDTO[] {
  return mockActorMergeProfileFieldNames.map((field) => ({
    field,
    sourceValue: "",
    targetValue: "",
    defaultSelection: "target",
    conflict: false,
  }))
}

function mockActorMergeError(code: string, message = code) {
  const status = code === "ACTOR_MERGE_NOT_FOUND" ? 404 : code === "ACTOR_MERGE_INVALID" ? 400 : 409
  return mockHttpError(status, code, message)
}

function mockActorMergeStableUnique(values: string[]): string[] {
  const seen = new Set<string>()
  const result: string[] = []
  for (const raw of values) {
    const value = raw.trim()
    const key = value
    if (!key || seen.has(key)) continue
    seen.add(key)
    result.push(value)
  }
  return result
}

function mockActorMergeStableUniqueActors(values: string[]): string[] {
  const seen = new Set<string>()
  const result: string[] = []
  for (const raw of values) {
    const value = raw.trim()
    const key = normalizeMockActorIdentity(value)
    if (!key || seen.has(key)) continue
    seen.add(key)
    result.push(value)
  }
  return result
}

function mockActorMergeSummary(source: string[], target: string[]) {
  const targetSet = new Set(target)
  const duplicateCount = source.filter((value) => targetSet.has(value)).length
  return {
    sourceCount: source.length,
    targetCount: target.length,
    duplicateCount,
    resultCount: source.length + target.length - duplicateCount,
  }
}

function mockActorMergeHash(value: unknown): string {
  const text = JSON.stringify(value)
  let hash = 0xcbf29ce484222325n
  const prime = 0x100000001b3n
  for (let index = 0; index < text.length; index += 1) {
    hash ^= BigInt(text.charCodeAt(index))
    hash = BigInt.asUintN(64, hash * prime)
  }
  return hash.toString(16).padStart(16, "0")
}

export function createMockLibraryActors(state: MockLibraryState): {
  contract: LibraryActorsContract
  matchMockPhotoActors: (names: string[]) => Record<string, string>
} {
  function mockActorsFromMovies(): ActorListItemDTO[] {
    const counts = new Map<string, number>()
    for (const m of state.moviesState.value) {
      if (m.trashedAt?.trim()) continue
      for (const raw of m.actors) {
        const a = raw.trim()
        if (!a) continue
        counts.set(a, (counts.get(a) ?? 0) + 1)
      }
    }
    const names = [...counts.keys()].sort((x, y) => x.localeCompare(y))
    return names.map((name) => ({
      name,
      actorId: name,
      avatarUrl: "",
      movieCount: counts.get(name) ?? 0,
      userTags: [...(state.mockActorUserTags.value.get(name) ?? [])].sort((x, y) => x.localeCompare(y)),
    }))
  }

  /** 为写真详情匹配唯一的主名或合并别名，不根据局部字串选择演员。 */
  function matchMockPhotoActors(names: string[]): Record<string, string> {
    const actors = mockActorsFromMovies()
    const matches = new Map<string, string>()
    for (const name of names) {
      const key = normalizeMockActorIdentity(name)
      if (!key) continue
      const candidates = actors.filter(/* 同一演员的主名和别名只计一次。 */ actor =>
        [actor.name, ...state.mockActorAliasesFor(actor.name)].some(/* 对齐 Server 的归一化比较。 */ alias => normalizeMockActorIdentity(alias) === key),
      )
      if (candidates.length === 1 && candidates[0]) matches.set(name, candidates[0].name)
    }
    return Object.fromEntries(matches)
  }

  function findMockActor(name: string): ActorListItemDTO | undefined {
    const normalized = state.resolveMockCanonicalActorName(name)
    if (!normalized) {
      return undefined
    }
    return mockActorsFromMovies().find((actor) => actor.name === normalized)
  }

  function buildMockActorProfile(name: string): ActorProfileDTO {
    const actor = findMockActor(name)
    if (!actor) {
      throw mockHttpError(404, "COMMON_NOT_FOUND", "actor not found")
    }
    return {
      name: actor.name,
      actorId: actor.name,
      avatarUrl: actor.avatarUrl,
      userTags: actor.userTags ?? [],
      externalLinks: [...(state.mockActorExternalLinks.value.get(actor.name) ?? [])],
      aliases: state.mockActorAliasesFor(actor.name),
      summary: "",
    }
  }

  function mockActorMergeFeedbackSummary(sourceNames: Set<string>, targetNames: Set<string>) {
    let sourceCount = 0
    let targetCount = 0
    for (const item of state.recommendationFeedbackMock.value) {
      if (item.action !== "less" || item.targetType !== "actor") continue
      const normalized = normalizeMockActorIdentity(item.targetValue)
      if (sourceNames.has(normalized)) sourceCount += 1
      else if (targetNames.has(normalized)) targetCount += 1
    }
    const total = sourceCount + targetCount
    return {
      sourceCount,
      targetCount,
      duplicateCount: total > 0 ? total - 1 : 0,
      resultCount: total > 0 ? 1 : 0,
    }
  }

  function previewMockActorMerge(body: ActorMergePreviewRequest): ActorMergePreviewDTO {
    const sourceInput = body.sourceName.trim()
    const targetInput = body.targetName.trim()
    if (!sourceInput || !targetInput) {
      throw mockActorMergeError("ACTOR_MERGE_INVALID", "sourceName and targetName are required")
    }
    const actors = mockActorsFromMovies()
    const source = actors.find((actor) => actor.name === sourceInput)
    if (!source) {
      const resolved = state.resolveMockCanonicalActorName(sourceInput)
      if (normalizeMockActorIdentity(resolved) !== normalizeMockActorIdentity(sourceInput) && findMockActor(resolved)) {
        throw mockActorMergeError("ACTOR_MERGE_SOURCE_IS_ALIAS")
      }
      throw mockActorMergeError("ACTOR_MERGE_NOT_FOUND")
    }
    const targetName = state.resolveMockCanonicalActorName(targetInput)
    const target = actors.find(
      (actor) => normalizeMockActorIdentity(actor.name) === normalizeMockActorIdentity(targetName),
    )
    if (!target) throw mockActorMergeError("ACTOR_MERGE_NOT_FOUND")
    if (source.name === target.name) throw mockActorMergeError("ACTOR_MERGE_SELF")

    const sourceAliases = state.mockActorAliasesFor(source.name)
    const targetAliases = state.mockActorAliasesFor(target.name)
    const sourceNames = new Set(
      [source.name, ...sourceAliases].map(normalizeMockActorIdentity),
    )
    const targetNames = new Set(
      [target.name, ...targetAliases].map(normalizeMockActorIdentity),
    )
    const sourceMovieIds = state.moviesState.value
      .filter((movie) => movie.actors.some((actor) => sourceNames.has(normalizeMockActorIdentity(actor))))
      .map((movie) => movie.id)
      .sort()
    const targetMovieIds = state.moviesState.value
      .filter((movie) => movie.actors.some((actor) => targetNames.has(normalizeMockActorIdentity(actor))))
      .map((movie) => movie.id)
      .sort()
    const sourceTags = [...(state.mockActorUserTags.value.get(source.name) ?? [])].sort()
    const targetTags = [...(state.mockActorUserTags.value.get(target.name) ?? [])].sort()
    const sourceLinks = [...(state.mockActorExternalLinks.value.get(source.name) ?? [])]
    const targetLinks = [...(state.mockActorExternalLinks.value.get(target.name) ?? [])]
    const aliasesToMove = mockActorMergeStableUniqueActors([source.name, ...sourceAliases])
    const blockingReasons: { code: string; message: string }[] = []
    const externalLinks = {
      source: sourceLinks,
      target: targetLinks,
      result: mockActorMergeStableUnique([...targetLinks, ...sourceLinks]),
    }
    if (externalLinks.result.length > 16) {
      blockingReasons.push({
        code: "ACTOR_MERGE_LINK_LIMIT",
        message: `merged external links would contain ${externalLinks.result.length} entries; maximum is 16`,
      })
    }
    for (const alias of aliasesToMove) {
      const normalized = normalizeMockActorIdentity(alias)
      const collision = actors.find(
        (actor) =>
          actor.name !== source.name &&
          actor.name !== target.name &&
          normalizeMockActorIdentity(actor.name) === normalized,
      )
      const aliasOwner = state.actorMergeStateMock.value.aliases[normalized]?.canonicalName
      if (collision || (aliasOwner && normalizeMockActorIdentity(state.resolveMockCanonicalActorName(aliasOwner)) !== normalizeMockActorIdentity(target.name))) {
        blockingReasons.push({
          code: "ACTOR_MERGE_CONFLICT",
          message: `alias ${alias} conflicts with another actor identity`,
        })
      }
    }
    const preview: ActorMergePreviewDTO = {
      previewToken: "",
      source: {
        id: actors.findIndex((actor) => actor.name === source.name) + 1,
        name: source.name,
        aliases: sourceAliases,
      },
      target: {
        id: actors.findIndex((actor) => actor.name === target.name) + 1,
        name: target.name,
        aliases: targetAliases,
      },
      movies: mockActorMergeSummary(sourceMovieIds, targetMovieIds),
      userTags: {
        source: sourceTags,
        target: targetTags,
        result: mockActorMergeStableUnique([...targetTags, ...sourceTags]),
      },
      externalLinks,
      recommendationFeedback: mockActorMergeFeedbackSummary(sourceNames, targetNames),
      curatedFramesAffected: 0,
      aliasesToMove,
      profileFields: mockActorMergeProfileFields(),
      canApply: blockingReasons.length === 0,
      blockingReasons,
      requiredDecisions: [],
    }
    preview.previewToken = mockActorMergeHash({
      preview,
      sourceMovieIds,
      targetMovieIds,
      feedback: state.recommendationFeedbackMock.value,
      aliases: state.actorMergeStateMock.value.aliases,
    })
    return preview
  }

  function applyMockActorMerge(body: ApplyActorMergeRequest): ActorMergeAuditDTO {
    if (!body.confirm || !body.previewToken.trim()) {
      throw mockActorMergeError("ACTOR_MERGE_INVALID", "confirm and previewToken are required")
    }
    const preview = previewMockActorMerge(body)
    if (preview.previewToken !== body.previewToken.trim()) {
      throw mockActorMergeError("ACTOR_MERGE_STALE_PREVIEW")
    }
    if (!preview.canApply) {
      const blocker = preview.blockingReasons[0]
      throw mockActorMergeError(blocker?.code ?? "ACTOR_MERGE_CONFLICT", blocker?.message)
    }
    const knownFields = new Set(mockActorMergeProfileFieldNames)
    for (const [field, selection] of Object.entries(body.profileDecisions ?? {})) {
      if (!knownFields.has(field as (typeof mockActorMergeProfileFieldNames)[number]) || !["source", "target"].includes(selection)) {
        throw mockActorMergeError("ACTOR_MERGE_INVALID", `invalid profile decision for ${field}`)
      }
    }

    for (const [first, second] of [["avatarRemoteUrl", "avatarLocalPath"], ["provider", "providerActorId"]] as const) {
      const firstSelection = body.profileDecisions?.[first] ?? "target"
      const secondSelection = body.profileDecisions?.[second] ?? "target"
      if (firstSelection !== secondSelection) {
        throw mockActorMergeError("ACTOR_MERGE_CONFLICT", "Related profile fields must use the same actor")
      }
    }

    const sourceNames = new Set(
      [preview.source.name, ...preview.source.aliases].map(normalizeMockActorIdentity),
    )
    state.moviesState.value = state.moviesState.value.map((movie) => ({
      ...movie,
      actors: mockActorMergeStableUniqueActors(
        movie.actors.map((actor) =>
          sourceNames.has(normalizeMockActorIdentity(actor)) ? preview.target.name : actor,
        ),
      ),
    }))

    mergeMockCuration(preview.source.name, preview.target.name, preview.userTags.result)
    const nextTags = new Map(state.mockActorUserTags.value)
    nextTags.set(preview.target.name, [...preview.userTags.result])
    nextTags.delete(preview.source.name)
    state.mockActorUserTags.value = nextTags
    const nextLinks = new Map(state.mockActorExternalLinks.value)
    nextLinks.set(preview.target.name, [...preview.externalLinks.result])
    nextLinks.delete(preview.source.name)
    state.mockActorExternalLinks.value = nextLinks

    const feedbackByKey = new Map<string, RecommendationFeedbackDTO>()
    for (const item of state.recommendationFeedbackMock.value) {
      const next =
        item.action === "less" &&
        item.targetType === "actor" &&
        sourceNames.has(normalizeMockActorIdentity(item.targetValue))
          ? { ...item, targetValue: preview.target.name, updatedAt: new Date().toISOString() }
          : item
      const key = `${next.action}\u0000${next.targetType}\u0000${mockRecommendationFeedbackTargetKey(next.targetType, next.targetValue)}`
      if (!feedbackByKey.has(key)) feedbackByKey.set(key, next)
    }
    state.persistMockRecommendationFeedback([...feedbackByKey.values()])

    const aliases = { ...state.actorMergeStateMock.value.aliases }
    for (const [normalizedAlias, entry] of Object.entries(aliases)) {
      if (
        sourceNames.has(
          normalizeMockActorIdentity(state.resolveMockCanonicalActorName(entry.canonicalName)),
        )
      ) {
        aliases[normalizedAlias] = { ...entry, canonicalName: preview.target.name }
      }
    }
    for (const alias of preview.aliasesToMove) {
      aliases[normalizeMockActorIdentity(alias)] = {
        alias,
        canonicalName: preview.target.name,
      }
    }
    const appliedAt = new Date().toISOString()
    const profileDecisions = Object.fromEntries(
      preview.profileFields.map((field) => [
        field.field,
        body.profileDecisions?.[field.field] ?? field.defaultSelection,
      ]),
    ) as Record<string, "source" | "target">
    const audit: ActorMergeAuditDTO = {
      id: `amrg_${globalThis.crypto?.randomUUID?.() ?? `${Date.now()}_${Math.random().toString(16).slice(2)}`}`,
      sourceActorId: preview.source.id,
      targetActorId: preview.target.id,
      sourceName: preview.source.name,
      targetName: preview.target.name,
      previewToken: preview.previewToken,
      appliedAt,
      summary: {
        movies: preview.movies,
        userTags: [...preview.userTags.result],
        externalLinks: [...preview.externalLinks.result],
        aliases: mockActorMergeStableUniqueActors([...preview.target.aliases, ...preview.aliasesToMove]),
        recommendationFeedback: preview.recommendationFeedback,
        curatedFramesAffected: preview.curatedFramesAffected,
        profileDecisions,
      },
    }
    state.actorMergeStateMock.value = {
      aliases,
      audits: [audit, ...state.actorMergeStateMock.value.audits].slice(0, 500),
    }
    saveLocalActorMergeState(
      state.actorMergeStateMock.value,
      typeof localStorage === "undefined" ? undefined : localStorage,
    )
    return audit
  }

  const curation = createMockActorCuration(state, mockActorsFromMovies, matchMockPhotoActors)
  const contract: LibraryActorsContract = {
    ...curation.contract,
    async listActors(params?: ListActorsParams): Promise<ActorsListDTO> {
      let rows = mockActorsFromMovies().filter((r) => r.movieCount > 0)
      const q = params?.q?.trim().toLowerCase() ?? ""
      if (q) {
        rows = rows.filter((r) => {
          if (r.name.toLowerCase().includes(q)) {
            return true
          }
          if (state.mockActorAliasesFor(r.name).some((alias) => alias.toLowerCase().includes(q))) {
            return true
          }
          return (r.userTags ?? []).some((t) => t.toLowerCase().includes(q))
        })
      }
      for (const actorTag of [params?.actorTag?.trim(), ...(params?.actorTags ?? [])].filter(Boolean)) {
        rows = rows.filter((r) => (r.userTags ?? []).some((t) => t === actorTag))
      }
      if (params?.sort === "movieCount") {
        rows = [...rows].sort(
          (a, b) => b.movieCount - a.movieCount || a.name.localeCompare(b.name),
        )
      }
      const total = rows.length
      const limit = params?.limit && params.limit > 0 ? params.limit : 50
      const offset = params?.offset && params.offset > 0 ? params.offset : 0
      const slice = rows.slice(offset, offset + limit)
      return { total, actors: slice }
    },

    async patchActorUserTags(name: string, userTags: string[]): Promise<ActorListItemDTO> {
      const n = state.resolveMockCanonicalActorName(name)
      if (!n) {
        throw mockHttpError(400, "COMMON_BAD_REQUEST", "actor name is required")
      }
      if (!mockActorsFromMovies().some((r) => r.name === n)) {
        throw mockHttpError(404, "COMMON_NOT_FOUND", "actor not found")
      }
      curation.setTags(n, userTags)
      const row = mockActorsFromMovies().find((r) => r.name === n)
      if (!row) {
        throw mockHttpError(404, "COMMON_NOT_FOUND", "actor not found")
      }
      return row
    },

    async getActorProfile(name: string): Promise<ActorProfileDTO> {
      return buildMockActorProfile(name)
    },

    async scrapeActorProfile(name: string): Promise<TaskDTO> {
      return buildMockCompletedTask(`mock-actor-scrape-${name.trim() || "unknown"}`, "actor-scrape")
    },

    async patchActorExternalLinks(name: string, externalLinks: string[]): Promise<ActorProfileDTO> {
      const profile = buildMockActorProfile(name)
      const normalized = externalLinks.map((link) => link.trim()).filter(Boolean)
      const next = new Map(state.mockActorExternalLinks.value)
      next.set(profile.name, normalized)
      state.mockActorExternalLinks.value = next
      return {
        ...profile,
        externalLinks: normalized,
      }
    },

    async previewActorMerge(body: ActorMergePreviewRequest): Promise<ActorMergePreviewDTO> {
      return previewMockActorMerge(body)
    },

    async applyActorMerge(body: ApplyActorMergeRequest): Promise<ActorMergeAuditDTO> {
      return applyMockActorMerge(body)
    },

    async listActorMergeAudits(params?: { limit?: number; offset?: number }): Promise<ActorMergeAuditListDTO> {
      const limit = params?.limit && params.limit > 0 ? Math.min(params.limit, 100) : 50
      const offset = params?.offset && params.offset > 0 ? params.offset : 0
      return {
        items: state.actorMergeStateMock.value.audits.slice(offset, offset + limit),
        total: state.actorMergeStateMock.value.audits.length,
        limit,
        offset,
      }
    },
  }

  return { contract, matchMockPhotoActors }
}
