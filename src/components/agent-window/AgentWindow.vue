<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import { useRoute, useRouter } from "vue-router"
import { onKeyStroke, useElementSize } from "@vueuse/core"
import { PanelLeft, Plus, X } from "lucide-vue-next"
import { Button } from "@/components/ui/button"
import type { AIAgentBookCardDTO, AIAgentMovieCardDTO, AIChatContextDTO, AIChatMessageDTO, AIChatOutcomeDTO, AIChatSessionDTO, AIChatStoredMessageDTO, AIEntityCandidateDTO } from "@/api/types"
import { agentPageContext } from "@/lib/agent-page-context"
import { restoreChatHistory } from "./restore-history"
import { AGENT_PROCESS_HIDDEN_TOOLS, AGENT_TOOL_I18N_KEYS, isAgentProcessTool } from "@/lib/agent-tool-labels"
import { mentionsStillInText, type AgentMention } from "@/lib/agent-mentions"
import {
  AGENT_WINDOW_CHAT_WIDE_MIN,
  AGENT_WINDOW_MIN_WIDTH,
  AGENT_WINDOW_MAX_WIDTH,
  AGENT_WINDOW_SIDEBAR_INLINE_MIN_WIDTH,
  useAgentWindow,
} from "@/composables/use-agent-window"
import { useAIService } from "@/services/ai-service"
import { useLibraryService } from "@/services/library-service"
import { AIServiceError } from "@/services/contracts/ai-service"
import AgentChatComposer from "./AgentChatComposer.vue"
import AgentChatSidebar from "./AgentChatSidebar.vue"
import AgentChatThread from "./AgentChatThread.vue"
import type { AgentChatEntry } from "./types"

const AI_PROVIDER_UNAVAILABLE_CODE = "AI_PROVIDER_UNAVAILABLE"
const SESSION_STORAGE_KEY = "curated-agent-session-id-v1"

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const aiService = useAIService()
const libraryService = useLibraryService()
const {
  open,
  width,
  sidebarOpen,
  isMobileViewport,
  closeWindow,
  resizeTo,
  setSidebarOpen,
} = useAgentWindow()

const entries = ref<AgentChatEntry[]>([])
const sessions = ref<AIChatSessionDTO[]>([])
const sessionId = ref("")
const draft = ref("")
const mentions = ref<AgentMention[]>([])
const omittedContext = ref<string[]>([])
const retryDraft = ref<{ outcomeId: string; content: string; mentions: AgentMention[]; omitted: string[] } | null>(null)
const canEditFailedQuestion = computed(() => Boolean(retryDraft.value && (!draft.value || draft.value === retryDraft.value.content)))
const streaming = ref(false)
const loadingSession = ref(false)
const historyFailure = ref<"list" | "session" | null>(null)
const loadingOlder = ref(false)
const historyCursor = ref("")
let storedHistory: AIChatStoredMessageDTO[] = []
let historyEntryIds = new Set<string>()
const providerUnconfigured = ref(false)
const errorMessage = ref("")
const threadRef = ref<{ scrollToEnd: (force?: boolean) => void; captureAnchor?: () => (() => void) } | null>(null)
const composerRef = ref<{ focus: () => void; mentionOpen?: boolean; closeMentions?: () => void } | null>(null)

let abortController: AbortController | null = null
let streamSeq = 0
let sessionLoadSeq = 0
let entrySeq = 0

const panelRef = ref<HTMLElement | null>(null)
const { width: measuredWidth } = useElementSize(panelRef, { width: 0, height: 0 }, { box: "border-box" })
const containerRef = computed(() => panelRef.value?.parentElement ?? null)
const { width: containerWidth } = useElementSize(containerRef)
const panelWidth = computed(() => measuredWidth.value || width.value)
const maxPanelWidth = computed(() => Math.max(AGENT_WINDOW_MIN_WIDTH,
  Math.min(AGENT_WINDOW_MAX_WIDTH, containerWidth.value ? Math.floor(containerWidth.value / 2) : AGENT_WINDOW_MAX_WIDTH)))

const sidebarOverlays = computed(
  () => isMobileViewport.value || panelWidth.value < AGENT_WINDOW_SIDEBAR_INLINE_MIN_WIDTH,
)

const chatWide = computed(
  () => !isMobileViewport.value && panelWidth.value >= AGENT_WINDOW_CHAT_WIDE_MIN,
)

const headerTitle = computed(() => {
  const title = sessions.value.find((item) => item.id === sessionId.value)?.title?.trim()
  return title || t("agentWindow.sessionPlaceholder")
})

function nextEntryId(prefix: string) {
  entrySeq += 1
  return `${prefix}-${entrySeq}`
}

onKeyStroke("Escape", (e) => {
  if (!open.value) return
  if (e.defaultPrevented) return
  e.preventDefault()
  if (composerRef.value?.mentionOpen) {
    composerRef.value.closeMentions?.()
    return
  }
  if (sidebarOpen.value && sidebarOverlays.value) {
    setSidebarOpen(false)
    return
  }
  close()
})

onBeforeUnmount(() => {
  sessionLoadSeq += 1
  abortController?.abort()
})

watch(open, async (isOpen) => {
  if (isOpen) {
    await refreshSessions(true)
    await nextTick()
    composerRef.value?.focus()
    return
  }
  abortController?.abort()
}, { immediate: true })

function close() {
  abortController?.abort()
  closeWindow()
}

async function scrollListToEnd(force = false) {
  await nextTick()
  threadRef.value?.scrollToEnd(force)
}

function persistSessionId(id: string) {
  if (sessionId.value !== id) resetHistoryPage()
  sessionId.value = id
  if (id) {
    localStorage.setItem(SESSION_STORAGE_KEY, id)
  } else {
    localStorage.removeItem(SESSION_STORAGE_KEY)
  }
}

function resetHistoryPage() {
  historyCursor.value = ""
  loadingOlder.value = false
  storedHistory = []
  historyEntryIds = new Set()
}

async function loadOlder() {
  if (!historyCursor.value || loadingOlder.value || loadingSession.value || streaming.value) return
  const seq = sessionLoadSeq
  const id = sessionId.value
  loadingOlder.value = true
  errorMessage.value = ""
  try {
    const page = await aiService.getSession(id, historyCursor.value)
    if (seq !== sessionLoadSeq || id !== sessionId.value) return
    const restoreAnchor = threadRef.value?.captureAnchor?.()
    const known = new Set(storedHistory.map(message => message.id))
    storedHistory = [...page.messages.filter(message => !known.has(message.id)), ...storedHistory]
    const live = entries.value.filter(entry => !historyEntryIds.has(entry.id))
    const previous = new Map(entries.value.map(entry => [entry.id, entry]))
    const restored = restoreChatHistory(storedHistory)
    for (const entry of restored) {
      const old = previous.get(entry.id)
      if (entry.kind === "resolution" && old?.kind === "resolution") entry.selected = old.selected
      if (entry.kind === "process" && old?.kind === "process") entry.open = old.open
    }
    historyEntryIds = new Set(restored.map(entry => entry.id))
    entries.value = [...restored, ...live]
    historyCursor.value = page.nextCursor ?? ""
    await nextTick()
    restoreAnchor?.()
  } catch {
    if (seq === sessionLoadSeq) errorMessage.value = t("agentWindow.historyLoadFailed")
  } finally {
    if (seq === sessionLoadSeq) loadingOlder.value = false
  }
}

async function refreshSessions(restore = false) {
  const loadSeq = sessionLoadSeq
  const initialLoad = restore && !entries.value.length && !loadingSession.value
  if (initialLoad) {
    loadingSession.value = true
    historyFailure.value = null
  }
  try {
    const rows = await aiService.listSessions()
    if (loadSeq !== sessionLoadSeq) return
    sessions.value = rows
  } catch {
    if (loadSeq !== sessionLoadSeq) return
    if (initialLoad) historyFailure.value = "list"
    return
  } finally {
    if (initialLoad && loadSeq === sessionLoadSeq) loadingSession.value = false
  }
  if (!restore || loadingSession.value) return
  const remembered = sessionId.value || localStorage.getItem(SESSION_STORAGE_KEY) || ""
  if (remembered && sessions.value.some((item) => item.id === remembered)) {
    if (sessionId.value !== remembered || entries.value.length === 0) {
      await loadSession(remembered)
    }
    return
  }
  if (!sessionId.value && sessions.value[0]) {
    await loadSession(sessions.value[0].id)
  }
}

async function loadSession(id: string) {
  abandonStream()
  resetHistoryPage()
  const loadSeq = ++sessionLoadSeq
  loadingSession.value = true
  historyFailure.value = null
  persistSessionId(id)
  entries.value = []
  errorMessage.value = ""
  providerUnconfigured.value = false
  try {
    const detail = await aiService.getSession(id)
    if (loadSeq !== sessionLoadSeq) return
    entries.value = restoreChatHistory(detail.messages)
    storedHistory = detail.messages
    historyEntryIds = new Set(entries.value.map(entry => entry.id))
    historyCursor.value = detail.nextCursor ?? ""
  } catch {
    if (loadSeq !== sessionLoadSeq) return
    historyFailure.value = "session"
  } finally {
    if (loadSeq === sessionLoadSeq) loadingSession.value = false
  }
  void scrollListToEnd(true)
}

function retryHistory() {
  if (historyFailure.value === "list") void refreshSessions(true)
  if (historyFailure.value === "session") void loadSession(sessionId.value)
}

async function selectSession(id: string) {
  await loadSession(id)
  if (sidebarOverlays.value) {
    setSidebarOpen(false)
  }
}

async function startNewChat() {
  abandonStream()
  const loadSeq = ++sessionLoadSeq
  loadingSession.value = true
  historyFailure.value = null
  persistSessionId("")
  entries.value = []
  try {
    const created = await aiService.createSession()
    if (loadSeq !== sessionLoadSeq) return
    sessions.value = [created, ...sessions.value.filter((item) => item.id !== created.id)]
    persistSessionId(created.id)
  } catch {
    if (loadSeq !== sessionLoadSeq) return
    persistSessionId("")
  } finally {
    if (loadSeq === sessionLoadSeq) loadingSession.value = false
  }
  entries.value = []
  providerUnconfigured.value = false
  errorMessage.value = ""
  mentions.value = []
  draft.value = ""
  if (sidebarOverlays.value) {
    setSidebarOpen(false)
  }
  await nextTick()
  composerRef.value?.focus()
}

async function deleteChat(id: string) {
  if (sessionId.value === id) {
    abandonStream()
    sessionLoadSeq += 1
    loadingSession.value = false
  }
  try {
    await aiService.deleteSession(id)
  } catch {
    return
  }
  sessions.value = sessions.value.filter((item) => item.id !== id)
  if (sessionId.value !== id) return
  persistSessionId("")
  historyFailure.value = null
  entries.value = []
  if (sessions.value[0]) {
    await loadSession(sessions.value[0].id)
  }
}

/** 把本轮 present_movies 卡片挂到对应助手气泡。 */
function attachMovies(assistantId: string, movies: AIAgentMovieCardDTO[]) {
  const current = entries.value.find((entry) => entry.id === assistantId)
  if (current?.kind === "assistant") {
    current.movies = movies
  }
}

/** 把本轮 present_comics / present_photos 卡片挂到对应助手气泡。 */
function attachBooks(assistantId: string, books: AIAgentBookCardDTO[]) {
  const current = entries.value.find((entry) => entry.id === assistantId)
  if (current?.kind === "assistant") {
    current.books = books
  }
}

function chatContextFrom(text: string, active: AgentMention[], omitted: readonly string[] = [], selected?: AIEntityCandidateDTO): AIChatContextDTO | undefined {
  const page: AIChatContextDTO = { ...(agentPageContext(route) ?? {}) }
  const omittedKeys = new Set(omitted)
  if (omittedKeys.has("route")) delete page.route
  if (omittedKeys.has("movie")) delete page.movieId
  if (omittedKeys.has("comic")) delete page.comicId
  if (omittedKeys.has("photo")) delete page.photoId
  if (omittedKeys.has("actor")) delete page.actorName
  if (page.activeFilters) {
    const filters = { ...page.activeFilters }
    if (omittedKeys.has("filter:query")) {
      delete filters.query
      delete page.query
    }
    if (omittedKeys.has("filter:tag")) delete filters.tag
    if (omittedKeys.has("filter:actor")) delete filters.actor
    if (omittedKeys.has("filter:playState")) delete filters.playState
    if (omittedKeys.has("filter:runtime")) delete filters.runtime
    if (omittedKeys.has("filter:favorite")) delete filters.favorite
    if (omittedKeys.has("filter:readStatus")) delete filters.readStatus
    page.activeFilters = Object.keys(filters).length > 0 ? filters : undefined
  }
  const kept = mentionsStillInText(active, text).slice(0, 8)
  if (kept.length > 0) {
    page.mentions = kept.map((item) => ({
      kind: item.kind,
      id: item.id,
      label: item.label,
    }))
    const movieIds = kept.filter((item) => item.kind === "movie").map((item) => item.id)
    const comicIds = kept.filter((item) => item.kind === "comic").map((item) => item.id)
    const photoIds = kept.filter((item) => item.kind === "photo").map((item) => item.id)
    const actors = kept.filter((item) => item.kind === "actor").map((item) => item.id || item.label)
    if (movieIds.length > 0) page.selectedMovieIds = [...new Set(movieIds)]
    if (comicIds.length > 0) page.selectedComicIds = [...new Set(comicIds)]
    if (photoIds.length > 0) page.selectedPhotoIds = [...new Set(photoIds)]
    if (actors.length > 0) page.selectedActors = [...new Set(actors)]
    if (page.selectedMovieIds?.length || page.selectedActors?.length || page.selectedComicIds?.length || page.selectedPhotoIds?.length) page.contextVersion = 1
  }
  if (selected?.kind === "movie" && selected.movieId) {
    page.selectedMovieIds = [...new Set([...(page.selectedMovieIds ?? []), selected.movieId])]
    page.contextVersion = 1
  }
  if (selected?.kind === "actor" && selected.actorName) {
    page.selectedActors = [...new Set([...(page.selectedActors ?? []), selected.actorName])]
    page.contextVersion = 1
  }
  if (!page.activeFilters && !page.selectedMovieIds?.length && !page.selectedActors?.length && !page.selectedComicIds?.length && !page.selectedPhotoIds?.length) {
    delete page.contextVersion
  }
  return Object.keys(page).length > 0 ? page : undefined
}

type AgentContextChip = { key: string; label: string }

const contextChips = computed<AgentContextChip[]>(() => {
  const page = chatContextFrom(draft.value, mentions.value, omittedContext.value)
  if (!page) return []
  const chips: AgentContextChip[] = []
  if (page.route) chips.push({ key: "route", label: t("agentWindow.contextRoute", { route: page.route }) })
  if (page.movieId) chips.push({ key: "movie", label: t("agentWindow.contextMovie", { id: page.movieId }) })
  if (page.comicId) chips.push({ key: "comic", label: t("agentWindow.contextComic", { id: page.comicId }) })
  if (page.photoId) chips.push({ key: "photo", label: t("agentWindow.contextPhoto", { id: page.photoId }) })
  if (page.actorName) chips.push({ key: "actor", label: t("agentWindow.contextActor", { name: page.actorName }) })
  if (page.activeFilters?.query) chips.push({ key: "filter:query", label: t("agentWindow.contextQuery", { value: page.activeFilters.query }) })
  if (page.activeFilters?.tag) chips.push({ key: "filter:tag", label: t("agentWindow.contextTag", { value: page.activeFilters.tag }) })
  if (page.activeFilters?.actor) chips.push({ key: "filter:actor", label: t("agentWindow.contextFilterActor", { value: page.activeFilters.actor }) })
  if (page.activeFilters?.playState) chips.push({ key: "filter:playState", label: t("agentWindow.contextPlayState", { value: page.activeFilters.playState }) })
  if (page.activeFilters?.runtime) chips.push({ key: "filter:runtime", label: t("agentWindow.contextRuntime", { value: page.activeFilters.runtime }) })
  if (page.activeFilters?.favorite != null) chips.push({ key: "filter:favorite", label: t("agentWindow.contextFavorite", { value: page.activeFilters.favorite }) })
  if (page.activeFilters?.readStatus) chips.push({ key: "filter:readStatus", label: t("agentWindow.contextReadStatus", { value: page.activeFilters.readStatus }) })
  return chips
})

function omitContext(key: string) {
  if (!omittedContext.value.includes(key)) omittedContext.value = [...omittedContext.value, key]
}

/** 打开影片详情；窄屏先收起 Agent 面板。 */
function openMovieDetail(movieId: string) {
  const id = movieId.trim()
  if (!id) return
  if (isMobileViewport.value) close()
  void router.push({ name: "detail", params: { id } })
}

/** 按书卡 kind 打开漫画或写真详情，不走影片详情路由。 */
function openBookDetail(book: AIAgentBookCardDTO) {
  if (isMobileViewport.value) close()
  if (book.kind === "comic" && book.comicId) {
    void router.push({ name: "comic-detail", params: { id: book.comicId } })
    return
  }
  if (book.kind === "photo" && book.photoId) {
    void router.push({ name: "photo-detail", params: { id: book.photoId } })
  }
}

async function applyConfirm(entryId: string) {
  const entry = entries.value.find((item) => item.id === entryId)
  if (!entry || entry.kind !== "confirm" || entry.status !== "pending") return
  entry.status = "applying"
  entry.error = undefined
  try {
    const result = await aiService.confirmTool({
      sessionId: entry.sessionId,
      name: entry.name,
      arguments: entry.arguments,
      confirmToken: entry.confirmToken,
    })
    if (!result.ok) throw new AIServiceError(t("agentWindow.errorFallback"))
    entry.status = "applied"
    if (entry.name === "create_saved_view") {
      try {
        await libraryService.refreshSavedViews()
      } catch {
        // Write already succeeded; the next library visit can catch up.
      }
    }
  } catch (err) {
    entry.status = "pending"
    entry.error = err instanceof AIServiceError ? err.message : (err as Error).message
  }
}

function discardConfirm(entryId: string) {
  const entry = entries.value.find((item) => item.id === entryId)
  if (!entry || entry.kind !== "confirm" || entry.status === "applied") return
  entry.status = "discarded"
}

function stop() {
  if (!streaming.value || abortController?.signal.aborted) return
  abortController?.abort()
  entries.value.push({
    id: nextEntryId("outcome"),
    kind: "outcome",
    outcome: { status: "cancelled", reason: t("agentWindow.cancelledReason") },
  })
}

function abandonStream() {
  streamSeq += 1
  abortController?.abort()
  abortController = null
  retryDraft.value = null
  streaming.value = false
}

function editFailedQuestion() {
  const saved = retryDraft.value
  if (!saved || streaming.value || !canEditFailedQuestion.value) return
  draft.value = saved.content
  mentions.value = saved.mentions
  omittedContext.value = saved.omitted
  composerRef.value?.focus()
}

async function send(selected?: AIEntityCandidateDTO) {
  const content = selected
    ? `选择「${selected.kind === "movie" ? selected.title || selected.code : selected.actorName}」，请继续处理我刚才的请求。`
    : draft.value.trim()
  if (!content || streaming.value || loadingSession.value || loadingOlder.value || historyFailure.value) return
  retryDraft.value = null
  const activeMentions = selected ? [] : mentions.value
  const omitted = omittedContext.value
  const activeContext = chatContextFrom(content, activeMentions, omitted, selected)
  if (!selected) {
    draft.value = ""
    mentions.value = []
    omittedContext.value = []
  }
  entries.value.push({ id: nextEntryId("user"), kind: "user", content })

  // The server owns session history. Sending it again eventually exceeds the
  // request limit and cannot restore tool evidence or trusted references.
  const history: AIChatMessageDTO[] = [{ role: "user", content }]
  const process = reactive<Extract<AgentChatEntry, { kind: "process" }>>({
    id: nextEntryId("process"),
    kind: "process",
    thinking: "",
    active: true,
    tools: [],
    open: false,
  })
  const assistant: AgentChatEntry = { id: nextEntryId("assistant"), kind: "assistant", content: "", movies: [] }
  entries.value.push(process, assistant)
  const assistantId = assistant.id

  let receivedOutcome = false
  let canRecoverQuestion = !selected
  function observeTool(name: string) {
    // Only offer another attempt for known query and presentation tools.
    if (AGENT_PROCESS_HIDDEN_TOOLS.has(name)) return
    const knownRead = Object.hasOwn(AGENT_TOOL_I18N_KEYS, name) && /^(get_|search_|list_|resolve_entities$|submit_answer$)/.test(name)
    if (!knownRead) canRecoverQuestion = false
  }
  function recordOutcome(outcome: AIChatOutcomeDTO) {
    receivedOutcome = true
    const outcomeId = nextEntryId("outcome")
    const visibleOutcome = outcome.status === "failed" && !canRecoverQuestion ? { ...outcome, retryable: false } : outcome
    entries.value.push({ id: outcomeId, kind: "outcome", outcome: visibleOutcome })
    if (canRecoverQuestion && outcome.status === "failed" && outcome.retryable) {
      retryDraft.value = { outcomeId, content, mentions: activeMentions, omitted }
    }
  }

  streaming.value = true
  providerUnconfigured.value = false
  errorMessage.value = ""
  const controller = new AbortController()
  // Text, a user decision, or cancellation takes over from the activity row.
  function finishActivity() {
    if (!process.active) return
    process.active = false
    for (const tool of process.tools) tool.pending = false
    if (process.contextPhase === "compacting") process.contextPhase = "limited"
  }
  controller.signal.addEventListener("abort", finishActivity, { once: true })
  abortController = controller
  const seq = ++streamSeq
  void scrollListToEnd(true)

  try {
    await aiService.streamChat(
      {
        messages: history,
        sessionId: sessionId.value || undefined,
        context: activeContext,
        locale: locale.value,
      },
      {
        signal: controller.signal,
        onSession(id) {
          if (seq !== streamSeq || controller.signal.aborted) return
          persistSessionId(id)
        },
        /** 以本轮原生事件驱动等待状态，仅接受当前流上的更新。 */
        onAnswerProgress(phase) {
          if (seq === streamSeq && !controller.signal.aborted && process.active) process.enginePhase = phase
        },
        onThinking(delta) {
          if (seq !== streamSeq || controller.signal.aborted) return
          if (!delta) return
          // Auto-open once; phase changes and later chunks must preserve the
          // user's disclosure choice until the entire turn finishes.
          if (!process.thinking && process.active) process.open = true
          process.thinking += delta
          void scrollListToEnd()
        },
        /** 显示服务端处理状态，不接收模型原始思考文本。 */
        onContextStatus(status) {
          if (seq !== streamSeq || controller.signal.aborted) return
          process.contextPhase = status.phase
        },
        /** 仅将本请求发布的事实快照附到对应回答，避免异步结果串入其他轮次。 */
        onAnswerEvidence(evidence) {
          if (seq !== streamSeq || controller.signal.aborted) return
          const current = entries.value.find((entry) => entry.id === assistantId)
          if (current?.kind === "assistant") current.answerEvidence = evidence
        },
        onDelta(delta) {
          if (seq !== streamSeq || controller.signal.aborted) return
          if (!delta) return
          finishActivity()
          const current = entries.value.find((entry) => entry.id === assistantId)
          if (current?.kind === "assistant") {
            current.content += delta
          }
          void scrollListToEnd()
        },
        onToolStart(event) {
          if (seq !== streamSeq || controller.signal.aborted) return
          process.enginePhase = undefined
          observeTool(event.name)
          if (!isAgentProcessTool(event.name)) return
          process.tools.push({
            toolCallId: event.toolCallId,
            name: event.name,
            pending: process.active,
          })
          void scrollListToEnd()
        },
        onToolResult(event) {
          if (seq !== streamSeq || controller.signal.aborted) return
          observeTool(event.name)
          const card = process.tools.find((item) => item.toolCallId === event.toolCallId)
          if (card) {
            card.pending = false
            card.ok = event.ok
            card.evidence = event.evidence
            card.providerRows = event.providerRows
          }
          if (event.movies?.length) {
            attachMovies(assistantId, event.movies)
          }
          if (event.books?.length) {
            attachBooks(assistantId, event.books)
          }
          if (event.resolution && event.resolution.status !== "matched") {
            finishActivity()
            entries.value.push({ id: nextEntryId("resolution"), kind: "resolution", resolution: event.resolution })
          }
          void scrollListToEnd()
        },
        onMovieCards(movies) {
          if (seq !== streamSeq || controller.signal.aborted) return
          attachMovies(assistantId, movies)
          void scrollListToEnd()
        },
        onBookCards(books) {
          if (seq !== streamSeq || controller.signal.aborted) return
          attachBooks(assistantId, books)
          void scrollListToEnd()
        },
        onConfirmRequired(event) {
          if (seq !== streamSeq || controller.signal.aborted) return
          finishActivity()
          canRecoverQuestion = false
          entries.value.push({
            id: nextEntryId("confirm"),
            kind: "confirm",
            name: event.name,
            confirmToken: event.confirmToken,
            expiresAt: event.expiresAt,
            changes: event.changes,
            arguments: event.arguments,
            sessionId: event.sessionId || sessionId.value,
            status: "pending",
          })
          void scrollListToEnd()
        },
        onOutcome(outcome) {
          if (seq !== streamSeq || controller.signal.aborted) return
          finishActivity()
          recordOutcome(outcome)
          void scrollListToEnd()
        },
      },
    )
    if (seq === streamSeq && !controller.signal.aborted) void refreshSessions()
  } catch (err) {
    if (seq === streamSeq && !controller.signal.aborted && !receivedOutcome) {
      if (err instanceof AIServiceError && err.code === AI_PROVIDER_UNAVAILABLE_CODE) {
        providerUnconfigured.value = true
      } else {
        const reason = err instanceof Error && err.message ? err.message : t("agentWindow.errorFallback")
        recordOutcome({ status: "failed", reason, retryable: canRecoverQuestion })
      }
      if (canRecoverQuestion && !draft.value) {
        draft.value = content
        mentions.value = activeMentions
        omittedContext.value = omitted
      }
    }
  } finally {
    controller.signal.removeEventListener("abort", finishActivity)
    if (seq === streamSeq) {
      streaming.value = false
      finishActivity()
      process.open = false
      entries.value = entries.value.filter((entry) => {
        if (entry.id === process.id) return process.thinking || process.tools.length || process.contextPhase
        if (entry.id === assistantId && entry.kind === "assistant") return entry.content || entry.movies?.length || entry.books?.length
        return true
      })
      void scrollListToEnd()
    }
  }
}

function selectEntity(entryId: string, candidate: AIEntityCandidateDTO) {
  if (streaming.value) return
  const entry = entries.value.find((item) => item.id === entryId)
  if (!entry || entry.kind !== "resolution" || entry.selected) return
  entry.selected = true
  void send(candidate)
}

const resizing = ref(false)
let stopResizing: (() => void) | undefined

function resizePanel(nextWidth: number) {
  resizeTo(Math.min(maxPanelWidth.value, nextWidth))
}

function onResizePointerdown(e: PointerEvent) {
  if (isMobileViewport.value || e.button !== 0) return
  e.preventDefault()
  stopResizing?.()
  resizing.value = true
  const originX = e.clientX
  const baseWidth = panelWidth.value
  const onMove = (event: PointerEvent) => resizePanel(baseWidth + originX - event.clientX)
  stopResizing = () => {
    resizing.value = false
    window.removeEventListener("pointermove", onMove)
    window.removeEventListener("pointerup", onEnd)
    window.removeEventListener("pointercancel", onEnd)
    stopResizing = undefined
  }
  const onEnd = () => stopResizing?.()
  window.addEventListener("pointermove", onMove)
  window.addEventListener("pointerup", onEnd)
  window.addEventListener("pointercancel", onEnd)
}

function onResizeKeydown(event: KeyboardEvent) {
  const step = event.shiftKey ? 64 : 16
  const next = event.key === "ArrowLeft" ? panelWidth.value + step
    : event.key === "ArrowRight" ? panelWidth.value - step
    : event.key === "Home" ? AGENT_WINDOW_MIN_WIDTH
    : event.key === "End" ? maxPanelWidth.value : undefined
  if (next === undefined) return
  event.preventDefault()
  resizePanel(next)
}

watch([open, isMobileViewport], () => stopResizing?.())
onBeforeUnmount(() => stopResizing?.())
</script>

<template>
  <aside
    v-if="open"
    id="agent-panel"
    ref="panelRef"
    class="relative flex h-full min-h-0 w-full min-w-0 shrink-0 flex-col overflow-hidden bg-background text-foreground lg:w-[min(var(--agent-panel-width),50%)] lg:border-l lg:border-border"
    :class="{ 'select-none': resizing }"
    :style="{ '--agent-panel-width': `${width}px` }"
    aria-label="Curated Agent"
    data-agent-window
  >
    <div class="relative flex min-h-0 flex-1">
      <AgentChatSidebar
        v-if="sidebarOpen && !sidebarOverlays"
        :sessions="sessions"
        :active-id="sessionId"
        @create="startNewChat"
        @select="selectSession"
        @delete="deleteChat"
      />
      <div
        class="relative flex min-h-0 min-w-0 flex-1 flex-col"
        :data-agent-chat-wide="chatWide ? 'true' : 'false'"
      >
        <div
          class="flex min-h-11 shrink-0 items-center gap-1 border-b border-border px-1.5 py-1 text-foreground md:min-h-10"
          data-agent-window-header
        >
          <Button
            type="button"
            variant="ghost"
            size="icon"
            class="size-11 shrink-0 rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground md:size-8"
            :aria-label="t('agentWindow.toggleSidebar')"
            :aria-pressed="sidebarOpen"
            data-agent-window-sidebar-toggle
            @click="setSidebarOpen(!sidebarOpen)"
          >
            <PanelLeft class="size-4" />
          </Button>
          <p class="min-w-0 flex-1 truncate px-1 text-[13px] font-medium">{{ headerTitle }}</p>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            class="size-11 shrink-0 rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground md:size-8"
            :aria-label="t('agentWindow.newChat')"
            data-agent-window-header-new
            @click="startNewChat"
          >
            <Plus class="size-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            class="size-11 shrink-0 rounded-lg text-muted-foreground hover:bg-muted hover:text-foreground md:size-8"
            :aria-label="t('agentWindow.close')"
            @click="close"
          >
            <X class="size-4" />
          </Button>
        </div>
        <div class="relative flex min-h-0 flex-1 flex-col">
          <AgentChatThread
            :has-older="Boolean(historyCursor)"
            :loading-older="loadingOlder"
            :loading-session="loadingSession"
            :history-failed="Boolean(historyFailure)"
            @retry-history="retryHistory"
            :history-disabled="streaming || loadingSession"
            @load-older="loadOlder"
            ref="threadRef"
            :entries="entries"
            :provider-unconfigured="providerUnconfigured"
            :error-message="errorMessage"
            :editable-outcome-id="retryDraft?.outcomeId"
            :can-edit-question="canEditFailedQuestion && !streaming"
            @edit-question="editFailedQuestion"
            :wide="chatWide"
            @close="close"
            @open-movie="openMovieDetail"
            @open-book="openBookDetail"
            @apply-confirm="applyConfirm"
            @discard-confirm="discardConfirm"
            @select-entity="selectEntity"
          />
          <div
            class="mx-auto w-full shrink-0"
            :class="chatWide ? 'max-w-[52rem] px-6' : 'px-4'"
          >
            <div v-if="contextChips.length" class="flex flex-wrap gap-2 border-t border-border/60 py-2" data-agent-context-chips>
              <Button
                v-for="chip in contextChips"
                :key="chip.key"
                type="button"
                variant="secondary"
                size="sm"
                class="h-8 max-w-full gap-1 rounded-full px-2.5 py-1 text-xs text-muted-foreground hover:text-foreground"
                :aria-label="t('agentWindow.removeContext', { context: chip.label })"
                :data-agent-context-chip="chip.key"
                @click="omitContext(chip.key)"
              >
                <span class="truncate">{{ chip.label }}</span>
                <X class="size-3.5 shrink-0" aria-hidden="true" />
              </Button>
            </div>
            <AgentChatComposer
              ref="composerRef"
              v-model="draft"
              v-model:mentions="mentions"
              :streaming="streaming"
              :disabled="loadingSession || loadingOlder || Boolean(historyFailure)"
              @send="send"
              @stop="stop"
            />
          </div>
          <template v-if="sidebarOpen && sidebarOverlays">
            <button
              type="button"
              class="absolute inset-0 z-20 bg-background/70"
              :aria-label="t('agentWindow.toggleSidebar')"
              data-agent-window-sidebar-backdrop
              @click="setSidebarOpen(false)"
            />
            <AgentChatSidebar
              class="absolute inset-y-0 left-0 z-40 shadow-md"
              :sessions="sessions"
              :active-id="sessionId"
              @create="startNewChat"
              @select="selectSession"
              @delete="deleteChat"
            />
          </template>
        </div>
      </div>
    </div>

    <div
      v-if="!isMobileViewport"
      role="separator"
      tabindex="0"
      aria-orientation="vertical"
      :aria-label="t('agentWindow.resize')"
      aria-controls="agent-panel"
      :aria-valuemin="AGENT_WINDOW_MIN_WIDTH"
      :aria-valuemax="maxPanelWidth"
      :aria-valuenow="Math.round(panelWidth)"
      class="absolute inset-y-0 left-0 z-50 w-1.5 cursor-col-resize touch-none after:absolute after:inset-y-0 after:left-0 after:w-0.5 hover:after:bg-muted-foreground/20 focus-visible:outline-none focus-visible:after:bg-muted-foreground/40"
      data-agent-window-resize="w"
      @pointerdown="onResizePointerdown"
      @keydown="onResizeKeydown"
    />
  </aside>
</template>
