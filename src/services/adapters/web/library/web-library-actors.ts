import type {
  ActorMergeAuditDTO,
  ActorMergeAuditListDTO,
  ActorMergePreviewDTO,
  ActorMergePreviewRequest,
  ApplyActorMergeRequest,
  ListActorsParams,
} from "@/api/types"
import { api } from "@/api/endpoints"
import type { LibraryActorsContract } from "@/services/contracts/library/actors-contract"

export function createWebLibraryActors(deps: {
  reloadMoviesFromApiImmediate: (options?: { includeTrash?: boolean }, fresh?: boolean) => Promise<boolean>
}): LibraryActorsContract {
  return {
    actorTagOptions: () => api.actorTagOptions(),
    curationHistory: (subject, cursor) => api.curationHistory(subject, cursor),
    editCuration: edit => api.editCuration(edit),
    linkPhotoModels: after => api.linkPhotoModels(after),
    actorPhotos: (id, offset) => api.actorPhotos(id, offset),
    async listActors(params?: ListActorsParams) {
      return await api.listActors(params)
    },

    async getActorProfile(name: string) {
      return await api.getActorProfile(name)
    },

    async scrapeActorProfile(name: string) {
      return await api.scrapeActorProfile(name)
    },

    async patchActorUserTags(name: string, userTags: string[]) {
      return await api.patchActorUserTags(name.trim(), userTags)
    },

    async patchActorExternalLinks(name: string, externalLinks: string[]) {
      return await api.patchActorExternalLinks(name.trim(), externalLinks)
    },

    async previewActorMerge(body: ActorMergePreviewRequest): Promise<ActorMergePreviewDTO> {
      return await api.previewActorMerge(body)
    },

    async applyActorMerge(
      body: ApplyActorMergeRequest,
    ): Promise<ActorMergeAuditDTO & { refreshFailed?: boolean }> {
      const audit = await api.applyActorMerge(body)
      const refreshed = await deps.reloadMoviesFromApiImmediate()
      // The transaction has committed even when the subsequent refresh fails.
      return refreshed ? audit : { ...audit, refreshFailed: true }
    },

    async listActorMergeAudits(params?: { limit?: number; offset?: number }): Promise<ActorMergeAuditListDTO> {
      return await api.listActorMergeAudits(params)
    },
  }
}
