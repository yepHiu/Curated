import { flushPromises, mount } from "@vue/test-utils"
import { ref } from "vue"
import { beforeEach, expect, it, vi } from "vitest"
import { i18n } from "@/i18n"
import BookOrganizationDialog from "./BookOrganizationDialog.vue"
import { resetBookOrganizationStateForTests, useBookOrganization } from "@/composables/use-book-organization"

const api = vi.hoisted(() => ({
  stats: vi.fn(),
  list: vi.fn(),
  issues: vi.fn(),
  start: vi.fn(),
  control: vi.fn(),
  reloadComicsFromApi: vi.fn(async () => {}),
  reloadPhotosFromApi: vi.fn(async () => {}),
}))
const access = vi.hoisted(() => ({ writeEnabled: true, isServerLocal: true }))

vi.mock("@/services/book-organization-service", () => ({ useBookOrganizationService: () => api }))
vi.mock("@/services/comic-library-service", () => ({ useComicLibraryService: () => api }))
vi.mock("@/services/photo-library-service", () => ({ usePhotoLibraryService: () => api }))
vi.mock("@/lib/ai-permissions", () => ({ useAIPermissions: () => ({ writeEnabled: ref(access.writeEnabled) }) }))
vi.mock("@/composables/use-server-local-access", () => ({ useServerLocalAccess: () => ({ isServerLocal: ref(access.isServerLocal) }) }))
vi.mock("@/composables/use-app-toast", () => ({ pushAppToast: vi.fn() }))
vi.mock("@/components/ui/dialog", () => ({
  Dialog: { props: ["open"], template: "<section v-if='open' role='dialog'><slot /></section>" },
  DialogClose: { template: "<span><slot /></span>" },
  ...Object.fromEntries(["DialogContent", "DialogHeader", "DialogTitle"].map(name => [name, { template: "<div><slot /></div>" }])),
}))
vi.mock("@/components/ui/dropdown-menu", () => ({
  DropdownMenu: { template: "<div><slot /></div>" },
  DropdownMenuTrigger: { template: "<div><slot /></div>" },
  DropdownMenuContent: { template: "<div><slot /></div>" },
  DropdownMenuGroup: { template: "<div><slot /></div>" },
  DropdownMenuItem: { props: ["disabled"], emits: ["select"], template: "<button :disabled='disabled' @click=\"$emit('select')\"><slot /></button>" },
}))

beforeEach(() => {
  vi.clearAllMocks()
  resetBookOrganizationStateForTests()
  i18n.global.locale.value = "zh-CN"
  access.writeEnabled = true
  access.isServerLocal = true
  api.stats.mockResolvedValue({ total: 5, organized: 2, unorganized: 2, needsAttention: 1 })
  api.list.mockResolvedValue([])
  api.issues.mockResolvedValue([{ bookId: "b-fail", title: "Failed Book", reason: "BOOK_METADATA_PROVIDER_FAILED" }])
  api.start.mockResolvedValue({ id: "job-1", kind: "comic", locale: "zh-CN", status: "queued", stage: "queued", total: 2, processed: 0, pendingReview: 0, applied: 0, failed: 0, createdAt: "", updatedAt: "" })
})

it("displays coverage, starts unorganized scope, and views/retries issues", async () => {
  const wrapper = mount(BookOrganizationDialog, {
    props: { kind: "comic" },
    global: { plugins: [i18n], stubs: { RouterLink: { props: ["to"], template: "<a :href='to'><slot /></a>" } } },
  })
  useBookOrganization("comic").openDialog()
  await flushPromises()
  expect(wrapper.get("[data-book-organization-count='organized']").text()).toBe("2")
  expect(wrapper.get("[data-book-organization-count='unorganized']").text()).toBe("2")
  expect(wrapper.get("[data-book-organization-count='needsAttention']").text()).toBe("1")
  await wrapper.get("[data-book-organize-unorganized]").trigger("click")
  await flushPromises()
  expect(api.start).toHaveBeenCalledWith(expect.objectContaining({ kind: "comic", scope: "unorganized" }))

  await wrapper.findAll("button").find(b => b.text().includes("查看问题"))!.trigger("click")
  await flushPromises()
  expect(wrapper.get("[data-book-organization-issue-list]").text()).toContain("Failed Book")
  await wrapper.get("[data-book-retry-issues]").trigger("click")
  await flushPromises()
  expect(api.start).toHaveBeenLastCalledWith(expect.objectContaining({ kind: "comic", scope: "issues" }))
  wrapper.unmount()
})

it("disables start buttons when remote read-only or when unorganized count is zero", async () => {
  access.isServerLocal = false
  api.stats.mockResolvedValue({ total: 3, organized: 3, unorganized: 0, needsAttention: 0 })
  const wrapper = mount(BookOrganizationDialog, {
    props: { kind: "photo" },
    global: { plugins: [i18n], stubs: { RouterLink: { props: ["to"], template: "<a :href='to'><slot /></a>" } } },
  })
  useBookOrganization("photo").openDialog()
  await flushPromises()
  expect(wrapper.get("[data-book-organize-unorganized]").attributes("disabled")).toBeDefined()
  expect(wrapper.text()).toContain("仅支持在服务端本机发起")
  wrapper.unmount()
})
