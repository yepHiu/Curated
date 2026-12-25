import type {
  ConnectedClientsDTO,
  LibraryPathStorageStatusDTO,
  TaskDTO,
} from "@/api/types"
import type { LibrarySetting } from "@/domain/library/types"
import { isLtxFilename } from "@/lib/movie-number"
import type { Movie } from "@/domain/movie/types"
import { HttpClientError } from "@/api/http-client"

export const movieSeeds: Omit<Movie, "id" | "code" | "location" | "addedAt">[] = [
  {
    title: "Midnight Kiss Broadcast",
    studio: "Velvet North",
    actors: ["Mina Kaze", "Rin Asuka"],
    tags: ["Romance", "4K", "Late Night"],
    userTags: [],
    runtimeMinutes: 134,
    rating: 4.8,
    summary:
      "A polished late-night feature with a slow-burn mood, crisp lighting, and strong cast chemistry.",
    isFavorite: true,
    resolution: "2160p",
    year: 2025,
    tone: "from-primary/35 via-primary/10 to-card",
    coverClass: "aspect-[4/5.6]",
  },
  {
    title: "Silk Line Directive",
    studio: "Studio Garnet",
    actors: ["Airi Sena"],
    tags: ["Drama", "Office", "High Rating"],
    userTags: [],
    runtimeMinutes: 126,
    rating: 4.7,
    summary:
      "An elegant office-set release with high production values and detailed metadata coverage.",
    isFavorite: true,
    resolution: "1080p",
    year: 2025,
    tone: "from-secondary via-accent/60 to-card",
    coverClass: "aspect-[4/4.8]",
  },
  {
    title: "Neon Velvet Archive",
    studio: "Moonlight Works",
    actors: ["Yua Mori", "Nao Shin"],
    tags: ["Sci-Fi", "Stylized", "New"],
    userTags: [],
    runtimeMinutes: 118,
    rating: 4.5,
    summary:
      "A stylized catalog favorite that mixes strong visual direction with a fast pace.",
    isFavorite: false,
    resolution: "2160p",
    year: 2026,
    tone: "from-accent via-primary/15 to-card",
    coverClass: "aspect-[4/5.2]",
  },
  {
    title: "Horizon Zero Kisses",
    studio: "North Pier",
    actors: ["Emi Kisaragi"],
    tags: ["Travel", "Outdoor", "Recently Added"],
    userTags: [],
    runtimeMinutes: 142,
    rating: 4.2,
    summary:
      "A travel-heavy feature with standout scenery and a well-tagged scene structure.",
    isFavorite: false,
    resolution: "1080p",
    year: 2026,
    tone: "from-muted via-primary/10 to-card",
    coverClass: "aspect-[4/5.8]",
  },
  {
    title: "Private Room Memoir",
    studio: "Golden Frame",
    actors: ["Sora Minami", "Miu Arata"],
    tags: ["Character", "Favorites", "Longform"],
    userTags: [],
    runtimeMinutes: 151,
    rating: 4.9,
    summary:
      "One of the strongest longform entries in the library, with rich cast notes and clean artwork.",
    isFavorite: true,
    resolution: "2160p",
    year: 2024,
    tone: "from-primary/25 via-accent/50 to-card",
    coverClass: "aspect-[4/5]",
  },
  {
    title: "Lovers in Static",
    studio: "Afterglow",
    actors: ["Kanna Rei"],
    tags: ["Moody", "Slow Burn", "Archive"],
    userTags: [],
    runtimeMinutes: 129,
    rating: 4.1,
    summary:
      "A moody catalog entry used as a reference for poster-heavy browsing and tag grouping.",
    isFavorite: false,
    resolution: "1080p",
    year: 2023,
    tone: "from-secondary/80 via-muted to-card",
    coverClass: "aspect-[4/4.6]",
  },
]

/** 演示库只保存手动来源，模拟刷新后重新读取。 */
export function mockFileLtx(fileId: string, manual?: boolean): boolean {
  const key = "curated-mock-ltx:" + fileId
  try {
    if (manual === true) localStorage.setItem(key, "1")
    if (manual === false) localStorage.removeItem(key)
    return localStorage.getItem(key) === "1"
  } catch {
    // 隐私浏览禁止写入时沿用会话内状态。
    return manual ?? false
  }
}

const codePrefixes = ["MKB", "SLD", "NVA", "HZK", "PRM", "LVS", "KTR", "AMR", "VLT", "NOA"]
const storagePools = ["D:/Media/JAV/Main", "E:/Vault/JAV/New", "F:/Offline/Collections"]

/** 用种子与序号拼出一部演示影片；入库时刻带秒偏移，避免同一天再按番号排序。 */
export const buildMovie = (index: number): Movie => {
  const seed = movieSeeds[index % movieSeeds.length]
  const prefix = codePrefixes[index % codePrefixes.length]
  const serial = String(100 + index).padStart(3, "0")
  const month = String((index % 12) + 1).padStart(2, "0")
  const day = String((index % 27) + 1).padStart(2, "0")
  const runtimeOffset = index % 17
  const ratingOffset = (index % 5) * 0.1
  const yearOffset = index % 3
  const storage = storagePools[index % storagePools.length]

  // 首部演示影片提供两份同名视频，便于核对跨目录管理流程。
  const fileName = prefix + "-" + serial + (index % 11 === 1 ? "-LTX" : "") + (index % 2 === 0 ? ".mkv" : ".mp4")
  const files = (index === 0 ? storagePools.slice(0, 2) : [storage]).map(/* 演示路径和容量不对应真实磁盘。 */ (pool, i) => ({
    ltxManual: mockFileLtx("mock-" + index + "-" + i), ltxAuto: isLtxFilename(fileName),
    id: "mock-" + index + "-" + i, fileName, location: pool + "/" + fileName, partIndex: 0,
    fileSize: (i + 3) * 1024 ** 3, durationSec: (seed.runtimeMinutes + runtimeOffset) * 60, resolution: i ? "2160p" : seed.resolution,
  }))
  const rating = Math.max(3.9, Number((seed.rating - ratingOffset).toFixed(1)))
  return {
    ...seed,
    files, fileCount: files.length, hasLtx: files.some(/* 汇总在库来源。 */ f => f.ltxAuto || f.ltxManual),
    id: `${prefix.toLowerCase()}-${serial}`,
    title: `${seed.title} ${index + 1}`,
    code: `${prefix}-${serial}`,
    runtimeMinutes: seed.runtimeMinutes + runtimeOffset,
    rating,
    metadataRating: rating,
    userRating: undefined,
    isFavorite: index % 4 === 0 ? true : seed.isFavorite,
    addedAt: new Date(Date.UTC(2026, Number(month) - 1, Number(day), 0, 0, index)).toISOString(),
    location: storage + "/" + fileName,
    year: seed.year + yearOffset,
    releaseDate: `${seed.year + yearOffset}-${month}-${day}`,
    userTags: [],
    tags: [...seed.tags, index % 6 === 0 ? "Trending" : "Catalog"],
    thumbUrl: `https://picsum.photos/seed/jav-thumb-${prefix}-${serial}/280/400`,
    coverUrl: `https://picsum.photos/seed/jav-cover-${prefix}-${serial}/560/840`,
    metadataProvider: ["JavBus", "FANZA", "JavLibrary"][index % 3],
    previewImages: [
      `https://picsum.photos/seed/jav-p1-${prefix}-${serial}/640/360`,
      `https://picsum.photos/seed/jav-p2-${prefix}-${serial}/640/360`,
      `https://picsum.photos/seed/jav-p3-${prefix}-${serial}/640/360`,
    ],
  }
}

export function createInitialMockLibraryPaths(): LibrarySetting[] {
  return [
    {
      id: "library-a",
      path: "D:/Media/JAV/Main",
      title: "Primary archive",
    },
    {
      id: "library-b",
      path: "E:/Vault/JAV/New",
      title: "Recently imported",
    },
    {
      id: "library-c",
      path: "F:/Offline/Collections",
      title: "Cold storage",
    },
  ]
}

export function createInitialMockStorageStatuses(): LibraryPathStorageStatusDTO[] {
  return [
    {
      libraryPathId: "library-a",
      path: "D:/Media/JAV/Main",
      title: "Primary archive",
      status: "online",
      message: "Storage path is online.",
      checkedAt: new Date().toISOString(),
      rootPath: "D:/",
      driveType: "fixed",
      volumeLabel: "Media",
      identityConfidence: "mock",
      canRescan: true,
      canImport: true,
    },
    {
      libraryPathId: "library-b",
      path: "E:/Vault/JAV/New",
      title: "Recently imported",
      status: "online",
      message: "Storage path is online.",
      checkedAt: new Date().toISOString(),
      rootPath: "E:/",
      driveType: "removable",
      volumeLabel: "Vault",
      identityConfidence: "mock",
      canRescan: true,
      canImport: true,
    },
    {
      libraryPathId: "library-c",
      path: "F:/Offline/Collections",
      title: "Cold storage",
      status: "offline",
      message: "Mock: this external archive is offline.",
      checkedAt: new Date().toISOString(),
      rootPath: "F:/",
      driveType: "removable",
      volumeLabel: "Cold",
      identityConfidence: "mock",
      canRescan: false,
      canImport: false,
    },
  ]
}

export function buildMockConnectedClients(): ConnectedClientsDTO {
  const sampledAt = new Date().toISOString()
  const clients = [
    {
      key: "mock-local-chrome",
      ip: "127.0.0.1",
      hostname: "this-device",
      browser: "Chrome",
      browserVersion: "132",
      os: "Windows",
      osVersion: "11",
      deviceType: "desktop" as const,
      accessKind: "local" as const,
      isLocalMachine: true,
      firstSeen: "2026-05-15T09:40:00Z",
      lastSeen: sampledAt,
      requestCount: 128,
    },
    {
      key: "mock-iphone-safari",
      ip: "192.168.1.8",
      hostname: "iphone.lan",
      browser: "Safari",
      browserVersion: "18",
      os: "iOS",
      osVersion: "18.2",
      deviceType: "mobile" as const,
      accessKind: "remote" as const,
      isLocalMachine: false,
      firstSeen: "2026-05-15T09:55:00Z",
      lastSeen: "2026-05-15T10:05:00Z",
      requestCount: 34,
    },
    {
      key: "mock-mac-firefox",
      ip: "192.168.1.22",
      hostname: "macbook-pro.lan",
      browser: "Firefox",
      browserVersion: "135",
      os: "macOS",
      osVersion: "15.2",
      deviceType: "laptop" as const,
      accessKind: "remote" as const,
      isLocalMachine: false,
      firstSeen: "2026-05-15T09:10:00Z",
      lastSeen: "2026-05-15T09:58:00Z",
      requestCount: 57,
    },
  ]
  return {
    clients,
    total: clients.length,
    localCount: clients.filter((client) => client.accessKind === "local").length,
    remoteCount: clients.filter((client) => client.accessKind === "remote").length,
    sampledAt,
  }
}

export function mockHttpError(status: number, code: string, message = code): HttpClientError {
  return new HttpClientError(status, {
    code,
    message,
    retryable: false,
  })
}

export function buildMockCompletedTask(taskId: string, type: string, message = ""): TaskDTO {
  const now = new Date().toISOString()
  return {
    taskId,
    type,
    status: "completed",
    createdAt: now,
    startedAt: now,
    finishedAt: now,
    progress: 1,
    message,
  }
}
