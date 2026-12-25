import type { ComputedRef } from "vue"
import type {
  MovieCommentDTO,
  MovieFieldProtectionBody,
  MovieUserCoverPreviewDTO,
  PatchMovieBody,
  PreviewMovieUserCoverBody,
  PutMovieCommentBody,
  SavedViewDTO,
  SavedViewFiltersV1,
  SetMovieUserCoverBody,
  TaskDTO,
} from "@/api/types"
import type { LibraryStat } from "@/domain/library/types"
import type { Movie, MovieFileChange, TrashedMovieFile } from "@/domain/movie/types"

export interface LibraryMoviesContract {
  /** 单文件回收站，分页独立于整片回收站。 */
  listTrashedMovieFiles(offset?: number): Promise<{ items: TrashedMovieFile[]; hasMore: boolean }>
  /** 操作成功后同步影片和播放缓存，返回最新详情。 */
  changeMovieFile(change: MovieFileChange): Promise<Movie | undefined>
  /** 按文件身份设置手动版本标记，返回更新后的详情。 */
  setMovieFileLtx(movieId: string, fileId: string, manual: boolean): Promise<Movie | undefined>
  movies: ComputedRef<readonly Movie[]>
  /** 电影主列表首轮加载是否已完成；true 代表拿到过一次明确结果，不代表一定有数据。 */
  moviesLoaded: ComputedRef<boolean>
  /** 最近一次资料库列表/详情加载错误；用于视图层展示用户可见反馈。 */
  loadError: ComputedRef<string | null>
  /** 回收站列表（Web：mode=trash；Mock：带 trashedAt 的条目） */
  trashedMovies: ComputedRef<readonly Movie[]>
  libraryStats: ComputedRef<readonly LibraryStat[]>
  /** Ordered user-defined library filters (SQLite in Web API; localStorage in Mock). */
  savedViews: ComputedRef<readonly SavedViewDTO[]>
  /** Web 合并刷新请求，指定 ID 时优先批量补取。返回值等待本轮结束。Mock 为空操作。 */
  reloadMoviesFromApi(movieIds?: readonly string[]): Promise<void>
  /** Web/Mock: returns the full active movie list used by CSV export. */
  listMoviesForExport(): Promise<readonly Movie[]>
  /** Web：仅在需要展示回收站时再拉取 trashed 列表；Mock：空操作 */
  ensureTrashLoaded(): Promise<void>
  refreshSavedViews(): Promise<void>
  createSavedView(name: string, filters: SavedViewFiltersV1): Promise<SavedViewDTO>
  updateSavedView(id: string, patch: { name?: string; filters?: SavedViewFiltersV1 }): Promise<SavedViewDTO>
  deleteSavedView(id: string): Promise<void>
  reorderSavedViews(ids: string[]): Promise<void>
  /** 单部影片重新刮削；Web 返回任务供轮询；mock 返回 null。 */
  refreshMovieMetadata(movieId: string): Promise<TaskDTO | null>
  /** 烘一张多帧封面预览。Web 由服务端合成；Mock 在浏览器画布合成。 */
  previewMovieUserCover(movieId: string, body: PreviewMovieUserCoverBody): Promise<MovieUserCoverPreviewDTO>
  /** 用萃取帧保存用户封面，刮削原图保留。 */
  setMovieUserCover(movieId: string, body: SetMovieUserCoverBody): Promise<Movie>
  /** 删除用户封面并恢复刮削海报。 */
  restoreMovieUserCover(movieId: string): Promise<Movie>
  /** Web：请求后端在系统文件管理器中显示该片主视频；Mock 会拒绝。 */
  revealMovieInFileManager(movieId: string): Promise<void>
  getMovieById(movieId?: string): Movie | undefined
  /** Load one movie through the active adapter and merge it into that adapter's cache when possible. */
  loadMovieDetail(movieId: string): Promise<Movie | undefined>
  /**
   * Web：列表未包含该 id 时拉取单条并写入缓存（避免仅加载首页导致播放/详情找不到）。
   * Mock：空操作。
   */
  ensureMovieCached(movieId: string): Promise<void>
  /**
   * 从当前库缓存中随机推荐若干部（排除自身），最多 `limit` 条（默认 6）。
   * 顺序与选集由 `movieId` 派生种子决定，同一影片在候选集合不变时可复现，避免界面无意义跳动。
   */
  getRelatedMovies(movieId: string, limit?: number): Movie[]
  /**
   * 更新收藏与/或用户评分（Web：PATCH /api/library/movies/{id}；Mock：内存）。
   * 失败时 Web 适配器会恢复列表快照并抛出错误。
   */
  patchMovie(movieId: string, body: PatchMovieBody): Promise<Movie | undefined>
  /** 仅更新收藏；等价于 patchMovie(id, { isFavorite }) */
  toggleFavorite(movieId: string, nextValue?: boolean): Promise<Movie | undefined>
  /** 移入回收站（Web：DELETE 无 permanent；Mock：标记 trashedAt） */
  deleteMovie(movieId: string): Promise<void>
  /** 从回收站恢复（Web：POST …/restore；Mock：清除 trashedAt） */
  restoreMovie(movieId: string): Promise<void>
  /** 永久删除（须已在回收站；Web：DELETE ?permanent=true） */
  deleteMoviePermanently(movieId: string): Promise<void>
  /**
   * Web：把详情合并进列表缓存（已存在则覆盖同 id）。Mock：空操作。
   */
  mergeMovieIntoCache(movie: Movie): void
  /** Web：GET /library/movies/{id}/comment；Mock：localStorage */
  getMovieComment(movieId: string): Promise<MovieCommentDTO>
  /** Web：PUT /library/movies/{id}/comment；Mock：localStorage */
  putMovieComment(movieId: string, body: PutMovieCommentBody): Promise<MovieCommentDTO>
  /** REQ-0071: protect/unlock/clear a single tracked scraped metadata field. */
  setMovieFieldProtection(movieId: string, body: MovieFieldProtectionBody): Promise<Movie | undefined>
}
