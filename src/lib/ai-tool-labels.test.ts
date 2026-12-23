import { describe, expect, it } from "vitest"
import { AI_TOOL_I18N_KEYS } from "./ai-tool-labels"

describe("AI tool labels", () => {
  it("maps known tools to product copy keys", () => {
    expect(AI_TOOL_I18N_KEYS.movies_search).toBe("aiTools.searchMovies")
    expect(AI_TOOL_I18N_KEYS.library_facets).toBe("aiTools.libraryFacets")
    expect(AI_TOOL_I18N_KEYS.subtitles_search).toBe("aiTools.subtitlesSearch")
    expect(AI_TOOL_I18N_KEYS.frames_get_image).toBe("aiTools.framesGetImage")
    expect(AI_TOOL_I18N_KEYS.playback_launch).toBe("aiTools.playbackLaunch")
    expect(AI_TOOL_I18N_KEYS.search_movies).toBe("aiTools.searchMovies")
    expect(AI_TOOL_I18N_KEYS.search_comics).toBe("aiTools.searchComics")
    expect(AI_TOOL_I18N_KEYS.save_comic_comment).toBe("aiTools.saveComment")
    expect(AI_TOOL_I18N_KEYS.save_movie_comment).toBe("aiTools.saveComment")
    expect(AI_TOOL_I18N_KEYS.update_comic_title).toBe("aiTools.updateDisplay")
    expect(AI_TOOL_I18N_KEYS.update_photo_title).toBe("aiTools.updateDisplay")
    expect(AI_TOOL_I18N_KEYS.create_saved_view).toBe("aiTools.createSavedView")
    expect(AI_TOOL_I18N_KEYS.search_provider_titles).toBe("aiTools.searchProviderTitles")
    expect(AI_TOOL_I18N_KEYS.get_source_page).toBe("aiTools.getSourcePage")
  })
})
