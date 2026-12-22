import type {
  CaptureInsights,
  CreateRecommendationFeedbackBody,
  HomepageDailyRecommendationsDTO,
  PersonalInsightsBreakdownDTO,
  PersonalInsightsDimension,
  PersonalInsightsOverviewDTO,
  PersonalInsightsRange,
  RecommendationFeedbackDTO,
  RecommendationFeedbackListDTO,
  RefreshHomepageDailyRecommendationsBody,
} from "@/api/types"

export interface LibraryInsightsContract {
  getHomepageDailyRecommendations(): Promise<HomepageDailyRecommendationsDTO>
  refreshHomepageDailyRecommendations(body?: RefreshHomepageDailyRecommendationsBody): Promise<HomepageDailyRecommendationsDTO>
  listHomepageRecommendationFeedback(): Promise<RecommendationFeedbackListDTO>
  createHomepageRecommendationFeedback(body: CreateRecommendationFeedbackBody): Promise<RecommendationFeedbackDTO>
  deleteHomepageRecommendationFeedback(id: string): Promise<void>
  /** Return bounded, server-side personal viewing metrics for one local calendar range. */
  getCaptureInsights(params: { range: PersonalInsightsRange; timezone: string }): Promise<CaptureInsights>
  setCaptureRecommendations(enabled: boolean): Promise<{ enabled: boolean }>
  getPersonalInsightsOverview(params: {
    range: PersonalInsightsRange
    timezone: string
  }): Promise<PersonalInsightsOverviewDTO>
  /** Return one bounded actor, studio, or tag attribution ranking for the same range. */
  getPersonalInsightsBreakdown(params: {
    range: PersonalInsightsRange
    timezone: string
    dimension: PersonalInsightsDimension
    limit?: number
  }): Promise<PersonalInsightsBreakdownDTO>
}
