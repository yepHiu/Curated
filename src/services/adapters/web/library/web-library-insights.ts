import type {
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
import { api } from "@/api/endpoints"
import type { LibraryInsightsContract } from "@/services/contracts/library/insights-contract"

export function createWebLibraryInsights(): LibraryInsightsContract {
  return {
    async getHomepageDailyRecommendations(): Promise<HomepageDailyRecommendationsDTO> {
      return await api.getHomepageDailyRecommendations()
    },

    async refreshHomepageDailyRecommendations(
      body?: RefreshHomepageDailyRecommendationsBody,
    ): Promise<HomepageDailyRecommendationsDTO> {
      return await api.refreshHomepageDailyRecommendations(body)
    },

    async listHomepageRecommendationFeedback(): Promise<RecommendationFeedbackListDTO> {
      return await api.listHomepageRecommendationFeedback()
    },

    async createHomepageRecommendationFeedback(
      body: CreateRecommendationFeedbackBody,
    ): Promise<RecommendationFeedbackDTO> {
      return await api.createHomepageRecommendationFeedback(body)
    },

    async deleteHomepageRecommendationFeedback(id: string): Promise<void> {
      await api.deleteHomepageRecommendationFeedback(id)
    },

    getCaptureInsights: api.getCaptureInsights,
    setCaptureRecommendations: api.setCaptureRecommendations,

    async getPersonalInsightsOverview(params: {
      range: PersonalInsightsRange
      timezone: string
    }): Promise<PersonalInsightsOverviewDTO> {
      return await api.getPersonalInsightsOverview(params)
    },

    async getPersonalInsightsBreakdown(params: {
      range: PersonalInsightsRange
      timezone: string
      dimension: PersonalInsightsDimension
      limit?: number
    }): Promise<PersonalInsightsBreakdownDTO> {
      return await api.getPersonalInsightsBreakdown(params)
    },
  }
}
