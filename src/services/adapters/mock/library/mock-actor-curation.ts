import type { ActorCurationContract, CurationChange, CurationSubject, CurationValue } from "@/api/actor-curation"
import type { ActorListItemDTO } from "@/api/types"
import type { PhotoBook } from "@/domain/photo/types"
import type { MockLibraryState } from "./mock-library-state"

const key = "curated-mock-actor-history-v1"
type Entry = CurationChange & { subject: CurationSubject }
function read(): Entry[] {
  try {
    const data = JSON.parse(localStorage.getItem(key) ?? "[]")
    if (Array.isArray(data) && data.every(item => item?.subject && item?.after && item?.before)) return data
  } catch { /* No local mock data. */ }
  return []
}
const entries = read()
function changes(subject: CurationSubject) {
  return entries.filter(({ subject: s }) => "name" in subject
    ? "name" in s && s.name === subject.name
    : "model" in s && s.model === subject.model && s.photoId === subject.photoId)
}
function record(subject: CurationSubject, after: CurationValue, source: string) {
  const before = changes(subject)[0]?.after ?? {}
  if (before.actorId === after.actorId && JSON.stringify(before.tags ?? []) === JSON.stringify(after.tags ?? [])) return
  const entry = { id: (entries[0]?.id ?? 0) + 1, subject, before, after, source, createdAt: new Date().toISOString() }
  localStorage.setItem(key, JSON.stringify([entry, ...entries]))
  entries.unshift(entry)
}
export function mockPhotoLinks(photo: PhotoBook) {
  const links = new Map<string, string>()
  for (const { name } of photo.metadata?.models ?? []) {
    const model = name.trim()
    const actor = changes({ photoId: photo.id, model })[0]?.after.actorName
    if (actor) links.set(model, actor)
  }
  return Object.fromEntries(links)
}
export function linkMockModels(photo: PhotoBook, matches: Record<string, string>, source: string) {
  let linked = 0
  for (const [model, actorName] of Object.entries(matches)) {
    const subject = { photoId: photo.id, model: model.trim() }
    if (changes(subject).length) continue
    record(subject, { actorId: actorName, actorName }, source)
    linked++
  }
  return linked
}
export function mergeMockCuration(from: string, to: string, tags: string[]) {
  record({ name: to }, { tags }, "merge")
  for (const { subject } of entries.slice()) {
    if ("model" in subject && changes(subject)[0]?.after.actorId === from)
      record(subject, { actorId: to, actorName: to }, "merge")
  }
}
export function createMockActorCuration(state: MockLibraryState, actors: () => ActorListItemDTO[], match: (names: string[]) => Record<string, string>) {
  for (const { subject, after } of entries.slice().reverse()) {
    if ("name" in subject) state.mockActorUserTags.value.set(subject.name, after.tags ?? [])
  }
  function setTags(name: string, tags: string[], source = "manual") {
    const normalized = [...new Set(tags.map(tag => tag.trim()).filter(Boolean))].sort()
    if (normalized.length > 64 || normalized.some(tag => [...tag].length > 64)) throw new Error("Invalid tags")
    record({ name }, { tags: normalized }, source)
    state.mockActorUserTags.value.set(name, normalized)
  }
  async function photos() {
    const { mockPhotoLibraryService } = await import("../mock-photo-library-service")
    return mockPhotoLibraryService.photos.value
  }
  const contract: ActorCurationContract = {
    async actorTagOptions() {
      const counts = new Map<string, number>()
      for (const actor of actors()) for (const tag of actor.userTags ?? []) counts.set(tag, (counts.get(tag) ?? 0) + 1)
      return Array.from(counts, ([name, count]) => ({ name, count }))
    },
    async curationHistory(subject, cursor) {
      const log = changes(subject)
      return { head: log[0]?.id ?? 0, current: log[0]?.after ?? {}, changes: log.filter(c => !cursor || c.id < cursor).slice(0, 50) }
    },
    async editCuration(edit) {
      const subject = "name" in edit ? { name: edit.name } : { photoId: edit.photoId, model: edit.model }
      const log = changes(edit)
      if ((log[0]?.id ?? 0) !== edit.head) throw new Error("Stale edit")
      const target = "restoreId" in edit ? log.find(c => c.id === edit.restoreId)?.[edit.side] : edit
      if (!target) throw new Error("Missing change")
      const source = "restoreId" in edit ? "restore" : "manual"
      if ("name" in edit) setTags(edit.name, "tags" in target ? target.tags ?? [] : [], source)
      else {
        const actorId = "actorId" in target ? target.actorId : undefined
        if (actorId && !actors().some(a => a.name === actorId)) throw new Error("Missing actor")
        record(subject, actorId ? { actorId, actorName: actorId } : {}, source)
      }
    },
    async actorPhotos(actorId, offset) {
      const items = (await photos()).filter(photo => Object.values(mockPhotoLinks(photo)).includes(actorId))
      return { total: items.length, items: items.slice(offset, offset + 24) }
    },
    async linkPhotoModels() {
      let linked = 0
      let checked = 0
      for (const photo of await photos()) {
        const models = photo.metadata?.models
        if (!models?.length) continue
        checked++
        linked += linkMockModels(photo, match(models.map(m => m.name)), "batch")
      }
      return { checked, linked, next: "" }
    },
  }
  return { contract, setTags }
}
