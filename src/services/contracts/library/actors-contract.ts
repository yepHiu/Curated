import type { ActorCurationContract } from "@/api/actor-curation"
import type {
  ActorListItemDTO,
  ActorMergeAuditDTO,
  ActorMergeAuditListDTO,
  ActorMergePreviewDTO,
  ActorMergePreviewRequest,
  ActorProfileDTO,
  ActorsListDTO,
  ApplyActorMergeRequest,
  ListActorsParams,
  TaskDTO,
} from "@/api/types"

export interface LibraryActorsContract extends ActorCurationContract {
  /** Web：GET /library/actors；Mock：由内存影片聚合 */
  listActors(params?: ListActorsParams): Promise<ActorsListDTO>
  /** Web：GET /library/actors/profile；Mock：由内存演员聚合基础资料 */
  getActorProfile(name: string): Promise<ActorProfileDTO>
  /** Web：POST /library/actors/scrape；Mock：返回已完成任务 */
  scrapeActorProfile(name: string): Promise<TaskDTO>
  /** Web：PATCH /library/actors/tags；Mock：内存 Map */
  patchActorUserTags(name: string, userTags: string[]): Promise<ActorListItemDTO>
  /** Web：PATCH /library/actors/external-links；Mock：内存 Map */
  patchActorExternalLinks(name: string, externalLinks: string[]): Promise<ActorProfileDTO>
  /** Read-only merge preview with stale-preview token and every affected association. */
  previewActorMerge(body: ActorMergePreviewRequest): Promise<ActorMergePreviewDTO>
  /** Confirm and transactionally apply a previously previewed canonical merge. */
  applyActorMerge(body: ApplyActorMergeRequest): Promise<ActorMergeAuditDTO & { refreshFailed?: boolean }>
  /** Query persisted canonical merge audit history. */
  listActorMergeAudits(params?: { limit?: number; offset?: number }): Promise<ActorMergeAuditListDTO>
}
