import { execFileSync } from "node:child_process"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { flushPromises, mount } from "@vue/test-utils"
import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest"
import * as guards from "@/api/guards"
import { api } from "@/api/endpoints"
import ActorMergeDialog from "@/components/jav-library/ActorMergeDialog.vue"

interface ApiContractFixture {
  name: string
  method: string
  path: string
  guard: string
  status: number
  body: unknown
}

type GuardFn = (value: unknown) => boolean

const GUARDS: Record<string, GuardFn> = {
  isHealthDTO: guards.isHealthDTO,
  isActorMergePreviewDTO: guards.isActorMergePreviewDTO,
  isActorMergeAuditDTO: guards.isActorMergeAuditDTO,
  isActorMergeAuditListDTO: guards.isActorMergeAuditListDTO,
  isLibraryHealthReportDTO: guards.isLibraryHealthReportDTO,
  isDirectoryRepairReport: guards.isDirectoryRepairReport,
  isLibraryHealthRepairDTO: guards.isLibraryHealthRepairDTO,
  isConnectedClientsDTO: guards.isConnectedClientsDTO,
  isBackupManifestDTO: guards.isBackupManifestDTO,
  isBackupVerificationDTO: guards.isBackupVerificationDTO,
  isBackupRestorePreflightDTO: guards.isBackupRestorePreflightDTO,
  isMovieDetailDTO: guards.isMovieDetailDTO,
  isMovieUserCoverPreviewDTO: guards.isMovieUserCoverPreviewDTO,
  isMoviesPageDTO: guards.isMoviesPageDTO,
  isImportMovieCodeCheckDTO: guards.isImportMovieCodeCheckDTO,
  isSavedViewDTO: guards.isSavedViewDTO,
  isSavedViewsDTO: guards.isSavedViewsDTO,
  isHomepageDailyRecommendationsDTO: guards.isHomepageDailyRecommendationsDTO,
  isRecommendationFeedbackDTO: guards.isRecommendationFeedbackDTO,
  isRecommendationFeedbackListDTO: guards.isRecommendationFeedbackListDTO,
  isCapturePreference: guards.isCapturePreference,
  isCaptureInsights: guards.isCaptureInsights,
  isPersonalInsightsOverviewDTO: guards.isPersonalInsightsOverviewDTO,
  isPersonalInsightsBreakdownDTO: guards.isPersonalInsightsBreakdownDTO,
  isBackupFileSelectionDTO: guards.isBackupFileSelectionDTO,
  isBackupFileInspectionDTO: guards.isBackupFileInspectionDTO,
}

const serviceMocks = vi.hoisted(() => ({
  listActors: vi.fn(),
  getActorProfile: vi.fn(),
  previewActorMerge: vi.fn(),
  applyActorMerge: vi.fn(),
}))

vi.mock("vue-i18n", () => ({
  useI18n: () => ({
    t: (key: string, values?: Record<string, unknown>) =>
      values ? `${key}:${JSON.stringify(values)}` : key,
  }),
}))

vi.mock("@/services/library-service", () => ({
  useLibraryService: () => serviceMocks,
}))

vi.mock("@/composables/use-app-toast", () => ({
  pushAppToast: vi.fn(),
}))

const SlotStub = { template: "<div><slot /></div>" }
const ButtonStub = {
  inheritAttrs: false,
  props: ["disabled"],
  emits: ["click"],
  template:
    '<button v-bind="$attrs" :disabled="disabled" @click="$emit(\'click\', $event)"><slot /></button>',
}
const InputStub = {
  inheritAttrs: false,
  props: ["modelValue", "disabled"],
  emits: ["update:modelValue", "keydown"],
  template:
    '<input v-bind="$attrs" :value="modelValue" :disabled="disabled" @input="$emit(\'update:modelValue\', $event.target.value)" @keydown="$emit(\'keydown\', $event)" />',
}

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const repoRoot = path.resolve(__dirname, "../..")
const backendDir = path.join(repoRoot, "backend")
const endpointsPath = path.join(repoRoot, "src/api/endpoints.ts")

let tempDir = ""
let fixtures: ApiContractFixture[] = []

function findFixture(name: string): ApiContractFixture {
  const fixture = fixtures.find((item) => item.name === name)
  if (!fixture) {
    throw new Error(`Missing exported Go contract fixture: ${name}`)
  }
  return fixture
}

function mountActorMergeDialog(sourceName: string) {
  return mount(ActorMergeDialog, {
    props: { open: true, sourceName },
    global: {
      stubs: {
        Badge: SlotStub,
        Button: ButtonStub,
        Dialog: SlotStub,
        DialogContent: SlotStub,
        DialogDescription: SlotStub,
        DialogFooter: SlotStub,
        DialogHeader: SlotStub,
        DialogTitle: SlotStub,
        Input: InputStub,
        GitMerge: true,
        Loader2: true,
        RefreshCw: true,
      },
    },
  })
}

function buttonContaining(wrapper: ReturnType<typeof mountActorMergeDialog>, text: string) {
  const button = wrapper.findAll("button").find((candidate) => candidate.text().includes(text))
  if (!button) throw new Error(`button not found: ${text}`)
  return button
}

describe("Go HTTP API <-> TypeScript runtime guard contracts", () => {
  beforeAll(() => {
    tempDir = fs.mkdtempSync(path.join(os.tmpdir(), "curated-api-contract-"))
    const exportPath = path.join(tempDir, "fixtures.json")
    execFileSync(
      "go",
      ["test", "-count=1", "./internal/app", "-run", "^TestAPIContractWireResponses$"],
      {
        cwd: backendDir,
        env: {
          ...process.env,
          CURATED_EXPORT_API_CONTRACT_PATH: exportPath,
        },
        stdio: "pipe",
        encoding: "utf8",
      },
    )
    fixtures = JSON.parse(fs.readFileSync(exportPath, "utf8")) as ApiContractFixture[]
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  afterAll(() => {
    if (tempDir) {
      fs.rmSync(tempDir, { recursive: true, force: true })
    }
  })

  it("covers every guard passed to assertApiResponse in src/api/endpoints.ts", () => {
    const source = fs.readFileSync(endpointsPath, "utf8")
    const guardMatches = [
      ...source.matchAll(/assertApiResponse\([\s\S]*?,\s*(is[A-Za-z0-9_]+)\s*,?\s*\)/g),
    ]
    const endpointGuards = [...new Set(guardMatches.map((match) => match[1]!))].sort()
    expect(endpointGuards.length).toBeGreaterThan(0)

    const coveredGuards = new Set(fixtures.map((fixture) => fixture.guard))
    const missingFromRegistry = endpointGuards.filter((name) => !(name in GUARDS))
    const missingFromFixtures = endpointGuards.filter((name) => !coveredGuards.has(name))

    expect(missingFromRegistry, "guards missing from GUARDS registry").toEqual([])
    expect(missingFromFixtures, "guards missing exported Go wire fixtures").toEqual([])
  })

  it("validates every real Go HTTP JSON payload directly against its strict guard", () => {
    expect(fixtures.length).toBeGreaterThan(0)
    for (const fixture of fixtures) {
      const guard = GUARDS[fixture.guard]
      if (!guard) {
        throw new Error(`No guard registered for ${fixture.guard} (fixture ${fixture.name})`)
      }
      const ok = guard(fixture.body)
      if (!ok) {
        throw new Error(
          [
            `Contract mismatch for fixture "${fixture.name}"`,
            `  Endpoint: ${fixture.method} ${fixture.path} (status ${fixture.status})`,
            `  Guard:    ${fixture.guard}`,
            `  Body:     ${JSON.stringify(fixture.body, null, 2)}`,
          ].join("\n"),
        )
      }
    }
  })

  it("renders ActorMergeDialog cleanly from real Go no-conflict and conflict payloads", async () => {
    const noConflict = findFixture("actor-merge-preview-no-conflict")
    serviceMocks.listActors.mockReset().mockResolvedValue({
      total: 2,
      actors: [
        { name: "Merge NoConflict Source", movieCount: 1 },
        { name: "Merge NoConflict Target", movieCount: 1 },
      ],
    })
    serviceMocks.getActorProfile.mockReset().mockResolvedValue({ name: "Merge NoConflict Source" })
    serviceMocks.previewActorMerge.mockReset().mockImplementation((body) => {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValueOnce(
          new Response(JSON.stringify(noConflict.body), {
            status: noConflict.status,
            headers: { "Content-Type": "application/json" },
          }),
        ),
      )
      return api.previewActorMerge(body)
    })

    const noConflictWrapper = mountActorMergeDialog("Merge NoConflict Source")
    await flushPromises()
    await buttonContaining(noConflictWrapper, "Merge NoConflict Target").trigger("click")
    await buttonContaining(noConflictWrapper, "actors.merge.previewAction").trigger("click")
    await flushPromises()

    expect(noConflictWrapper.find("[data-actor-merge-result]").exists()).toBe(true)
    expect(noConflictWrapper.find('[role="alert"]').exists()).toBe(false)
    expect(
      buttonContaining(noConflictWrapper, "actors.merge.confirmAction").attributes(),
    ).not.toHaveProperty("disabled")
    noConflictWrapper.unmount()

    const conflict = findFixture("actor-merge-preview-conflict")
    serviceMocks.listActors.mockReset().mockResolvedValue({
      total: 2,
      actors: [
        { name: "Merge Conflict Source", movieCount: 0 },
        { name: "Merge Conflict Target", movieCount: 0 },
      ],
    })
    serviceMocks.getActorProfile.mockReset().mockResolvedValue({ name: "Merge Conflict Source" })
    serviceMocks.previewActorMerge.mockReset().mockImplementation((body) => {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValueOnce(
          new Response(JSON.stringify(conflict.body), {
            status: conflict.status,
            headers: { "Content-Type": "application/json" },
          }),
        ),
      )
      return api.previewActorMerge(body)
    })

    const conflictWrapper = mountActorMergeDialog("Merge Conflict Source")
    await flushPromises()
    await buttonContaining(conflictWrapper, "Merge Conflict Target").trigger("click")
    await buttonContaining(conflictWrapper, "actors.merge.previewAction").trigger("click")
    await flushPromises()

    expect(conflictWrapper.find("[data-actor-merge-result]").exists()).toBe(true)
    expect(conflictWrapper.find('[role="alert"]').exists()).toBe(false)
    expect(
      buttonContaining(conflictWrapper, "actors.merge.confirmAction").attributes(),
    ).toHaveProperty("disabled")

    await conflictWrapper.get('input[name="actor-merge-summary"][value="source"]').setValue()
    expect(
      buttonContaining(conflictWrapper, "actors.merge.confirmAction").attributes(),
    ).not.toHaveProperty("disabled")
    conflictWrapper.unmount()
  })
})
