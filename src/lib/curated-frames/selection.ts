export type CuratedFrameExportSelectionBucket = "none" | "anonymous" | "named"
export type CuratedFrameMainTab = "timeline" | "actors" | "movies"
export type CuratedFrameExportSelectionError = "max" | "mixed-actor"

export type CuratedFrameExportSelectionState = {
  selectedFrameIds: string[]
  exportSelectionBucket: CuratedFrameExportSelectionBucket
  namedActorForExport: string | null
}

export type CuratedFrameSelectionToggle = {
  id: string
  sectionActor?: string
  shiftKey: boolean
}

export type ToggleCuratedFrameExportSelectionInput = {
  id: string
  rangeIds?: readonly string[]
  mainTab: CuratedFrameMainTab
  sectionActor?: string
  max: number
  anonymousActorLabel: string
}

export type ToggleCuratedFrameExportSelectionResult = {
  state: CuratedFrameExportSelectionState
  error: CuratedFrameExportSelectionError | null
}

export type ReconcileCuratedFrameActorExportSelectionInput = {
  selectedFrameIds: readonly string[]
  actorGroups: readonly (readonly [actorLabel: string, frameIds: readonly string[]])[]
  currentNamedActorForExport: string | null
  anonymousActorLabel: string
}

export type ReconcileCuratedFrameActorExportSelectionResult = Pick<
  CuratedFrameExportSelectionState,
  "exportSelectionBucket" | "namedActorForExport"
>

export function clearCuratedFrameExportSelection(): CuratedFrameExportSelectionState {
  return {
    selectedFrameIds: [],
    exportSelectionBucket: "none",
    namedActorForExport: null,
  }
}

export function toggleCuratedFrameExportSelection(
  current: CuratedFrameExportSelectionState,
  input: ToggleCuratedFrameExportSelectionInput,
): ToggleCuratedFrameExportSelectionResult {
  if (!input.rangeIds && current.selectedFrameIds.includes(input.id)) {
    const selectedFrameIds = current.selectedFrameIds.filter((id) => id !== input.id)
    return {
      state:
        selectedFrameIds.length === 0
          ? clearCuratedFrameExportSelection()
          : {
              ...current,
              selectedFrameIds,
            },
      error: null,
    }
  }

  let exportSelectionBucket = current.exportSelectionBucket
  let namedActorForExport = current.namedActorForExport

  if (input.mainTab === "actors" && input.sectionActor !== undefined) {
    const anonymous = input.sectionActor === input.anonymousActorLabel
    if (exportSelectionBucket === "none") {
      exportSelectionBucket = anonymous ? "anonymous" : "named"
      namedActorForExport = anonymous ? null : input.sectionActor
    } else if (exportSelectionBucket === "anonymous") {
      if (!anonymous) {
        return { state: current, error: "mixed-actor" }
      }
    } else if (namedActorForExport !== input.sectionActor || anonymous) {
      return { state: current, error: "mixed-actor" }
    }
  }

  // Keep previous picks, including those outside the range, when reaching the export cap.
  const selected = new Set(current.selectedFrameIds)
  let error: CuratedFrameExportSelectionError | null = null
  for (const id of input.rangeIds ?? [input.id]) {
    if (selected.has(id)) continue
    if (selected.size >= input.max) {
      error = "max"
      break
    }
    selected.add(id)
  }
  return {
    state: {
      selectedFrameIds: [...selected],
      exportSelectionBucket,
      namedActorForExport,
    },
    error,
  }
}

export function reconcileCuratedFrameActorExportSelection(
  input: ReconcileCuratedFrameActorExportSelectionInput,
): ReconcileCuratedFrameActorExportSelectionResult {
  if (input.selectedFrameIds.length === 0) {
    return {
      exportSelectionBucket: "none",
      namedActorForExport: null,
    }
  }

  const selectedSet = new Set(input.selectedFrameIds)
  const candidates: string[] = []
  for (const [label, frameIds] of input.actorGroups) {
    const groupIdSet = new Set(frameIds)
    if ([...selectedSet].every((id) => groupIdSet.has(id))) {
      candidates.push(label)
    }
  }

  if (candidates.length === 0) {
    return {
      exportSelectionBucket: "none",
      namedActorForExport: null,
    }
  }

  let label = candidates[0]!
  if (input.currentNamedActorForExport && candidates.includes(input.currentNamedActorForExport)) {
    label = input.currentNamedActorForExport
  }
  const anonymous = label === input.anonymousActorLabel
  return {
    exportSelectionBucket: anonymous ? "anonymous" : "named",
    namedActorForExport: anonymous ? null : label,
  }
}
