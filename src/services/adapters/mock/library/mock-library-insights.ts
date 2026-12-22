import type {
  CreateRecommendationFeedbackBody,
  HomepageDailyRecommendationsDTO,
  HomepageRecommendationFeedbackEffectDTO,
  HomepageRecommendationItemDTO,
  PersonalInsightsBreakdownDTO,
  PersonalInsightsDimension,
  PersonalInsightsOverviewDTO,
  PersonalInsightsRange,
  RecommendationFeedbackDTO,
  RecommendationFeedbackListDTO,
  RefreshHomepageDailyRecommendationsBody,
} from "@/api/types"
import type { Movie } from "@/domain/movie/types"
import { normalizeActorIdentity } from "@/lib/actor-identity"
import { getCurrentUtcDayKey } from "@/lib/current-utc-day-key"
import { buildHomepagePortalModel } from "@/lib/homepage-portal"
import { buildPersonalInsightsBreakdown, buildPersonalInsightsOverview } from "@/lib/personal-insights"
import { listSortedByUpdatedDesc } from "@/lib/playback-progress-storage"
import { listPlaybackWatchTimeMovieEntries } from "@/lib/playback-watch-time-storage"
import type { LibraryInsightsContract } from "@/services/contracts/library/insights-contract"
import { mockHttpError } from "./mock-library-seeds"
import {
  mockRecommendationFeedbackTargetKey,
  type MockLibraryState,
} from "./mock-library-state"

function mockRecommendationFeedbackID(): string {
  const uuid = globalThis.crypto?.randomUUID?.()
  return `feedback_${uuid ?? `${Date.now()}_${Math.random().toString(16).slice(2)}`}`
}

function canonicalMockFeedbackTarget(
  movie: Movie,
  targetType: CreateRecommendationFeedbackBody["targetType"],
  targetValue: string,
): string | undefined {
  const wanted = targetValue.trim()
  if (targetType === "movie") return movie.id.toLocaleLowerCase() === wanted.toLocaleLowerCase() ? movie.id : undefined
  if (targetType === "studio") return movie.studio.trim().toLocaleLowerCase() === wanted.toLocaleLowerCase() ? movie.studio.trim() : undefined
  const values = targetType === "actor" ? movie.actors : [...movie.tags, ...movie.userTags]
  const wantedKey = targetType === "actor"
    ? normalizeActorIdentity(wanted)
    : wanted.toLocaleLowerCase()
  return values.find((value) => {
    const valueKey = targetType === "actor"
      ? normalizeActorIdentity(value)
      : value.trim().toLocaleLowerCase()
    return valueKey === wantedKey
  })?.trim()
}

function isValidMockFeedbackShape(body: CreateRecommendationFeedbackBody): boolean {
  if (body.action === "not_interested") return body.targetType === "movie" && body.durationDays === undefined
  if (body.action === "snooze") {
    return body.targetType === "movie" && Number.isInteger(body.durationDays) && (body.durationDays ?? 0) >= 1 && (body.durationDays ?? 0) <= 365
  }
  return body.action === "less" && ["actor", "studio", "tag"].includes(body.targetType) && body.durationDays === undefined
}

export function createMockLibraryInsights(state: MockLibraryState): LibraryInsightsContract {
  function refreshActiveMockRecommendationFeedback() {
    const now = Date.now()
    const active = state.recommendationFeedbackMock.value.filter(
      (item) => !item.expiresAt || Date.parse(item.expiresAt) > now,
    )
    if (active.length !== state.recommendationFeedbackMock.value.length) {
      state.persistMockRecommendationFeedback(active)
    }
  }

  function mockFeedbackEffects(movie: Movie): HomepageRecommendationFeedbackEffectDTO[] {
    const values = {
      actor: new Set(movie.actors.map(normalizeActorIdentity)),
      studio: new Set([movie.studio.trim().toLocaleLowerCase()]),
      tag: new Set([...movie.tags, ...movie.userTags].map((value) => value.trim().toLocaleLowerCase())),
    }
    return state.recommendationFeedbackMock.value
      .filter((item) => {
        if (item.action !== "less" || item.targetType === "movie") return false
        const normalized = item.targetType === "actor"
          ? normalizeActorIdentity(item.targetValue)
          : item.targetValue.trim().toLocaleLowerCase()
        return values[item.targetType].has(normalized)
      })
      .map((item) => ({
        feedbackId: item.id,
        targetType: item.targetType as "actor" | "studio" | "tag",
        targetValue: item.targetValue,
        effect: "weight_reduced" as const,
      }))
      .sort((left, right) => left.targetType.localeCompare(right.targetType) || left.targetValue.localeCompare(right.targetValue))
  }

  function isMockRecommendationMovieBlocked(movieId: string): boolean {
    return state.recommendationFeedbackMock.value.some(
      (item) =>
        item.targetType === "movie" &&
        (item.action === "not_interested" || item.action === "snooze") &&
        item.targetValue.toLocaleLowerCase() === movieId.toLocaleLowerCase(),
    )
  }

  function mockRecommendationItem(
    entry: ReturnType<typeof buildHomepagePortalModel>["recommendations"][number],
  ): HomepageRecommendationItemDTO {
    return {
      movieId: entry.movie.id,
      reasons: entry.reasons.length > 0 ? entry.reasons.map((reason) => ({ ...reason })) : [{ code: "catalog_discovery" }],
      feedbackEffects: mockFeedbackEffects(entry.movie),
    }
  }

  async function getHomepageDailyRecommendations(): Promise<HomepageDailyRecommendationsDTO> {
    refreshActiveMockRecommendationFeedback()
    const dateUtc = getCurrentUtcDayKey()
    const model = buildHomepagePortalModel({
      movies: state.moviesState.value.filter((movie) => !isMockRecommendationMovieBlocked(movie.id)),
      daySeed: dateUtc,
    })
    const recommendations = model.recommendations
      .map((entry, index) => ({ entry, index, effects: mockFeedbackEffects(entry.movie) }))
      .sort((left, right) => left.effects.length - right.effects.length || left.index - right.index)
      .map(({ entry }) => mockRecommendationItem(entry))
    return {
      dateUtc,
      generatedAt: `${dateUtc}T00:00:00Z`,
      generationVersion: "mock-v2",
      heroMovieIds: model.heroMovies.map((movie) => movie.id),
      recommendationMovieIds: recommendations.map((item) => item.movieId),
      recommendations,
    }
  }

  return {
    getHomepageDailyRecommendations,

    async refreshHomepageDailyRecommendations(
      body?: RefreshHomepageDailyRecommendationsBody,
    ): Promise<HomepageDailyRecommendationsDTO> {
      const snapshot = await getHomepageDailyRecommendations()
      const preservedHeroMovieIds = body?.preserveHeroMovieIds
        ?.map((movieId) => movieId.trim())
        .filter(Boolean)
      const excludedRecommendationMovieIds = new Set(
        body?.excludeRecommendationMovieIds
          ?.map((movieId) => movieId.trim())
          .filter(Boolean) ?? [],
      )

      if (!preservedHeroMovieIds || preservedHeroMovieIds.length === 0) {
        return snapshot
      }

      const blockedMovieIds = new Set([...preservedHeroMovieIds, ...excludedRecommendationMovieIds])
      const recommendationMovieIds = [
        ...snapshot.recommendationMovieIds.filter((movieId) => !blockedMovieIds.has(movieId)),
        ...state.moviesState.value
          .map((movie) => movie.id)
          .filter((movieId) => !blockedMovieIds.has(movieId) && !isMockRecommendationMovieBlocked(movieId)),
      ].slice(0, Math.max(snapshot.recommendationMovieIds.length, 6))

      const recommendationByMovieID = new Map(snapshot.recommendations.map((item) => [item.movieId, item]))
      const recommendations = recommendationMovieIds.map((movieId) => recommendationByMovieID.get(movieId) ?? {
        movieId,
        reasons: [{ code: "catalog_discovery" as const }],
        feedbackEffects: mockFeedbackEffects(state.moviesState.value.find((movie) => movie.id === movieId)!),
      })

      return {
        ...snapshot,
        heroMovieIds: preservedHeroMovieIds,
        recommendationMovieIds,
        recommendations,
      }
    },

    async listHomepageRecommendationFeedback(): Promise<RecommendationFeedbackListDTO> {
      refreshActiveMockRecommendationFeedback()
      return { items: state.recommendationFeedbackMock.value.map((item) => ({ ...item })) }
    },

    async createHomepageRecommendationFeedback(
      body: CreateRecommendationFeedbackBody,
    ): Promise<RecommendationFeedbackDTO> {
      refreshActiveMockRecommendationFeedback()
      if (!isValidMockFeedbackShape(body)) {
        throw mockHttpError(400, "RECOMMENDATION_FEEDBACK_INVALID")
      }
      const movie = state.moviesState.value.find(
        (candidate) => candidate.id === body.sourceMovieId.trim() && !candidate.trashedAt,
      )
      if (!movie) throw mockHttpError(404, "RECOMMENDATION_FEEDBACK_TARGET_NOT_FOUND")
      const targetValue = canonicalMockFeedbackTarget(movie, body.targetType, body.targetValue)
      if (!targetValue) throw mockHttpError(404, "RECOMMENDATION_FEEDBACK_TARGET_NOT_FOUND")
      const key = `${body.action}\u0000${body.targetType}\u0000${mockRecommendationFeedbackTargetKey(body.targetType, targetValue)}`
      const existing = state.recommendationFeedbackMock.value.find(
        (item) => `${item.action}\u0000${item.targetType}\u0000${mockRecommendationFeedbackTargetKey(item.targetType, item.targetValue)}` === key,
      )
      if (existing) return { ...existing }
      if (state.recommendationFeedbackMock.value.length >= 500) {
        throw mockHttpError(409, "RECOMMENDATION_FEEDBACK_LIMIT_REACHED")
      }
      const now = new Date()
      const item: RecommendationFeedbackDTO = {
        id: mockRecommendationFeedbackID(),
        action: body.action,
        targetType: body.targetType,
        targetValue,
        sourceMovieId: movie.id,
        ...(body.action === "snooze"
          ? { expiresAt: new Date(now.getTime() + body.durationDays! * 86_400_000).toISOString() }
          : {}),
        createdAt: now.toISOString(),
        updatedAt: now.toISOString(),
      }
      state.persistMockRecommendationFeedback([item, ...state.recommendationFeedbackMock.value])
      return { ...item }
    },

    async deleteHomepageRecommendationFeedback(id: string): Promise<void> {
      const next = state.recommendationFeedbackMock.value.filter((item) => item.id !== id.trim())
      if (next.length === state.recommendationFeedbackMock.value.length) {
        throw mockHttpError(404, "RECOMMENDATION_FEEDBACK_TARGET_NOT_FOUND")
      }
      state.persistMockRecommendationFeedback(next)
    },

    async getCaptureInsights(params) {
      const { listCaptureMetadata } = await import("@/lib/curated-frames/db")
      const { buildCaptureInsights } = await import("@/lib/personal-insights")
      return buildCaptureInsights({
        ...params,
        movies: state.moviesState.value,
        progressEntries: [],
        watchTimeEntries: listPlaybackWatchTimeMovieEntries(),
      }, await listCaptureMetadata())
    },

    async setCaptureRecommendations() {
      throw new Error("Capture recommendations require a connected server")
    },

    async getPersonalInsightsOverview(params: {
      range: PersonalInsightsRange
      timezone: string
    }): Promise<PersonalInsightsOverviewDTO> {
      return buildPersonalInsightsOverview({
        movies: state.moviesState.value,
        progressEntries: listSortedByUpdatedDesc(),
        watchTimeEntries: listPlaybackWatchTimeMovieEntries(),
        range: params.range,
        timezone: params.timezone,
      })
    },

    async getPersonalInsightsBreakdown(params: {
      range: PersonalInsightsRange
      timezone: string
      dimension: PersonalInsightsDimension
      limit?: number
    }): Promise<PersonalInsightsBreakdownDTO> {
      return buildPersonalInsightsBreakdown({
        movies: state.moviesState.value,
        progressEntries: listSortedByUpdatedDesc(),
        watchTimeEntries: listPlaybackWatchTimeMovieEntries(),
        range: params.range,
        timezone: params.timezone,
        dimension: params.dimension,
        limit: params.limit,
      })
    },
  }
}
