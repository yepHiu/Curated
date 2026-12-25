import type { MovieFileChange, TrashedMovieFile } from "@/domain/movie/types"
import { httpClient } from "./http-client"

/** 获取独立回收的文件，整片回收由已有影片接口管理。 */
export async function listTrashedMovieFiles(offset = 0) {
  return httpClient.get<{ items: TrashedMovieFile[]; hasMore: boolean }>("/library/trashed-movie-files", { offset })
}

/** 仅传递服务器文件身份，恢复和永久删除同时校验回收时间。 */
export function changeMovieFile(change: MovieFileChange): Promise<void> {
  const path = `/library/movies/`+encodeURIComponent(change.movieId)+"/files/"+encodeURIComponent(change.fileId)
  if (change.action === "trash") return httpClient.delete(path)
  const stamp = encodeURIComponent(change.trashedAt)
  if (change.action === "restore") return httpClient.post(path + "/restore?trashedAt=" + stamp)
  return httpClient.delete(path + "?permanent=true&trashedAt=" + stamp)
}
