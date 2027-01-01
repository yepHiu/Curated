import type { PhotoBookListItemDTO } from "./types"

export type CurationSubject = { name: string } | { photoId: string; model: string }
export interface CurationValue {
  tags?: string[]
  actorId?: string
  actorName?: string
}
export interface CurationChange {
  id: number
  source: string
  createdAt: string
  before: CurationValue
  after: CurationValue
}
export interface CurationHistory {
  current: CurationValue
  head: number
  changes: CurationChange[]
}
export type CurationAction = { tags: string[] } | { actorId: string } | { restoreId: number; side: "before" | "after" }
export type CurationEdit = CurationSubject & { head: number } & CurationAction
export interface ActorCurationContract {
  actorTagOptions(): Promise<{ name: string; count: number }[]>
  curationHistory(subject: CurationSubject, cursor?: number): Promise<CurationHistory>
  editCuration(edit: CurationEdit): Promise<void>
  linkPhotoModels(after?: string): Promise<{ checked: number; linked: number; next: string }>
  actorPhotos(actorId: string, offset: number): Promise<{
    items: Pick<PhotoBookListItemDTO, "id" | "title" | "coverUrl">[]
    total: number
  }>
}
