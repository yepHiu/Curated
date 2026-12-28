package tools

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// MCPExtendedCapabilities is the unified backend surface for MCP v2 packs.
// Implemented by app.App.
type MCPExtendedCapabilities interface {
	ResolveSelection(context.Context, string, int, int) (contracts.SelectionPage, error)
	ListMovies(ctx context.Context, req contracts.ListMoviesRequest) (contracts.MoviesPageDTO, error)
	MCPGetLibraryFacets(ctx context.Context, req contracts.ListMoviesRequest, topLimit int) (storage.LibraryFacets, error)
	MCPGetRelatedMovies(ctx context.Context, movieID string, limit int) ([]storage.RelatedMovie, error)
	MCPGetActorCollaborations(ctx context.Context, actorName string, limit int) (storage.ActorCollaborations, error)
	MCPGetTopicDetail(ctx context.Context, topicIDOrName string) (contracts.LibraryTopicDTO, error)
	MCPListDailyWatchTime(ctx context.Context, days int) ([]storage.PlaybackWatchTimeDailyRow, error)
	ListMCPSnapshotBatches(ctx context.Context, limit, offset int) (contracts.MCPSnapshotBatchListDTO, error)
	GetMCPSnapshotBatchDetail(ctx context.Context, batchID string) (contracts.MCPSnapshotBatchDetailDTO, error)
	MCPPreviewMovieTopicChanges(ctx context.Context, movieIDs []string, setTopics *[]string, addTopics, removeTopics []string) (storage.MovieTopicPreview, error)
	MCPCheckWishlistStatus(ctx context.Context, codes []string) (contracts.WishlistStatusDTO, error)
	MCPAddWishlist(ctx context.Context, wctx storage.MCPSnapshotWriteContext, code, sourceURL, note string) (contracts.WishlistItemDTO, storage.MCPSnapshotWriteReceipt, error)
	MCPUpdateWishlist(ctx context.Context, wctx storage.MCPSnapshotWriteContext, itemID string, note *string, completed *bool) (contracts.WishlistItemDTO, storage.MCPSnapshotWriteReceipt, error)
	GetOrCreateHomepageDailyRecommendations(ctx context.Context, dateUTC string) (contracts.HomepageDailyRecommendationsDTO, error)
	RegenerateHomepageDailyRecommendations(ctx context.Context, dateUTC string, options ...contracts.HomepageDailyRecommendationsRefreshOptions) (contracts.HomepageDailyRecommendationsDTO, error)
	ListHomepageRecommendationFeedback(ctx context.Context) (contracts.RecommendationFeedbackListDTO, error)
	MCPSubmitRecommendationFeedback(ctx context.Context, wctx storage.MCPSnapshotWriteContext, body contracts.CreateRecommendationFeedbackBody) (contracts.RecommendationFeedbackDTO, storage.MCPSnapshotWriteReceipt, error)
	MCPCheckImportCodes(ctx context.Context, names []string) (contracts.ImportMovieCodeCheckDTO, error)
	MCPListMovieSubtitles(ctx context.Context, movieID, fileID string) ([]MCPSubtitleAssetInfoDTO, error)
	MCPReadSubtitleContent(ctx context.Context, assetID string, startSec, endSec *float64, offset, limit int) ([]MCPSubtitleCueDTO, int, error)
	MCPSearchSubtitles(ctx context.Context, query, movieID, language string, limit int) ([]MCPSubtitleSearchHitDTO, int, error)
	GetCaptureInsights(ctx context.Context, period, timezone string) (contracts.CaptureInsights, error)
	MCPListCuratedFrameFacets(ctx context.Context) (tags []storage.CuratedFrameFacet, actors []storage.CuratedFrameFacet, err error)
	MCPUpdateCuratedFrameTags(ctx context.Context, wctx storage.MCPSnapshotWriteContext, frameID string, setTags *[]string, addTags, removeTags []string) (storage.MCPSnapshotWriteReceipt, error)
	MCPGetCuratedFrameImage(ctx context.Context, frameID, detail string) (core.ImageContent, int, int, error)
	MCPGetMovieCoverImage(ctx context.Context, movieID, kind string, previewIndex int, detail string) (core.ImageContent, int, int, error)
	MCPUpdateComicData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, comicID string, patch storage.MCPBookDataPatch) (storage.MCPSnapshotWriteReceipt, error)
	MCPUpdatePhotoData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, photoID string, patch storage.MCPBookDataPatch) (storage.MCPSnapshotWriteReceipt, error)
	MCPListScrapeBatches(ctx context.Context, limit, offset int) (contracts.MetadataScrapeBatchListDTO, error)
	MCPGetScrapeBatch(ctx context.Context, batchID string) (contracts.MetadataScrapeBatchDetailDTO, error)
	MCPGetFileRecoverySnapshot(ctx context.Context) (contracts.FileRecoverySnapshotDTO, error)
	LaunchNativePlayback(ctx context.Context, movieID string, startPositionSec float64) (contracts.NativePlaybackLaunchDTO, error)
	MCPMarkMoviePlayed(ctx context.Context, movieID string) error
	StartScan(ctx context.Context, paths []string) (contracts.TaskDTO, error)
}

// MCPSubtitleAssetInfoDTO mirrors app.MCPSubtitleAssetInfo to avoid package import cycles.
type MCPSubtitleAssetInfoDTO struct {
	AssetID  string `json:"assetId"`
	JobID    string `json:"jobId"`
	MovieID  string `json:"movieId"`
	FileID   string `json:"fileId"`
	Language string `json:"language"`
	Format   string `json:"format"`
	Missing  bool   `json:"missing"`
}

// MCPSubtitleCueDTO mirrors app.MCPSubtitleCue.
type MCPSubtitleCueDTO struct {
	Index    int     `json:"index"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Text     string  `json:"text"`
}

// MCPSubtitleSearchHitDTO mirrors app.MCPSubtitleSearchHit.
type MCPSubtitleSearchHitDTO struct {
	MovieID  string  `json:"movieId"`
	Code     string  `json:"code"`
	Title    string  `json:"title"`
	FileID   string  `json:"fileId"`
	AssetID  string  `json:"assetId"`
	Language string  `json:"language"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Text     string  `json:"text"`
}

// RegisterMCPv2Tools registers all new v2 capability pack tools using RegisterTyped.
func RegisterMCPv2Tools(reg *core.Registry, ext MCPExtendedCapabilities) error {
	if ext == nil {
		return nil
	}
	if err := registerSelectionTool(reg, ext); err != nil {
		return err
	}
	if err := registerCatalogV2Tools(reg, ext); err != nil {
		return err
	}
	if err := registerDiscoveryTools(reg, ext); err != nil {
		return err
	}
	if err := registerSubtitlesAndVisualTools(reg, ext); err != nil {
		return err
	}
	if err := registerOpsTools(reg, ext); err != nil {
		return err
	}
	return nil
}

func registerCatalogV2Tools(reg *core.Registry, ext MCPExtendedCapabilities) error {
	type facetsInput struct {
		Mode     string `json:"mode,omitempty" enum:"all,library,fc2,favorites,recent" desc:"Optional browse mode filter"`
		Actor    string `json:"actor,omitempty" desc:"Optional comma-separated actor filter"`
		Studio   string `json:"studio,omitempty" desc:"Optional comma-separated studio filter"`
		Tag      string `json:"tag,omitempty" desc:"Optional comma-separated tag filter"`
		Year     string `json:"year,omitempty" desc:"Optional 4-digit year filter"`
		TopLimit int    `json:"topLimit,omitempty" min:"1" max:"100" desc:"Max rows per facet bucket (default 30, max 100)"`
	}
	if err := core.RegisterTyped[facetsInput](reg, core.TypedToolMeta{
		Name:        "library_facets",
		Description: "Aggregate global library distributions (total, favorite, FC2, playState, rated/unrated counts, top metadata/user tags, studios, years, resolutions) in one query.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args facetsInput) (core.Result, error) {
		mode := args.Mode
		if mode == "all" {
			mode = ""
		}
		facets, err := ext.MCPGetLibraryFacets(ctx, contracts.ListMoviesRequest{
			Mode:   mode,
			Actor:  args.Actor,
			Studio: args.Studio,
			Tag:    args.Tag,
			Year:   args.Year,
		}, args.TopLimit)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Verify filter arguments and retry."), nil
		}
		return core.Result{OK: true, Data: wrapSource(facets)}, nil
	}); err != nil {
		return err
	}

	type batchGetInput struct {
		MovieIDs []string `json:"movieIds" required:"true" minItems:"1" maxItems:"50" desc:"List of movie IDs (max 50)"`
	}
	if err := core.RegisterTyped[batchGetInput](reg, core.TypedToolMeta{
		Name:        "movies_batch_get",
		Description: "Fetch movie cards for up to 50 explicit movie IDs in a single call.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args batchGetInput) (core.Result, error) {
		ids := dedupeNonEmpty(args.MovieIDs)
		if len(ids) == 0 {
			return mcpErr(core.ErrCodeInvalidArgs, "movieIds must contain at least one non-empty ID", "Provide valid movie IDs from movies_search."), nil
		}
		page, err := ext.ListMovies(ctx, contracts.ListMoviesRequest{MovieIDs: ids, Limit: len(ids)})
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		cards := make([]map[string]any, 0, len(page.Items))
		found := map[string]bool{}
		for _, item := range page.Items {
			found[item.ID] = true
			cards = append(cards, movieCard(item))
		}
		missing := []string{}
		for _, id := range ids {
			if !found[id] {
				missing = append(missing, id)
			}
		}
		return core.Result{OK: true, Data: wrapSource(map[string]any{
			"total":      len(cards),
			"items":      cards,
			"missingIds": missing,
		})}, nil
	}); err != nil {
		return err
	}

	type relatedInput struct {
		MovieID string `json:"movieId" required:"true" minLen:"1" desc:"Target movie ID"`
		Limit   int    `json:"limit,omitempty" min:"1" max:"30" desc:"Max related movies (default 10, max 30)"`
	}
	if err := core.RegisterTyped[relatedInput](reg, core.TypedToolMeta{
		Name:        "movies_related",
		Description: "Find movies related to a given movieId based on shared actors, studio, and tags, with match explanations.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args relatedInput) (core.Result, error) {
		rel, err := ext.MCPGetRelatedMovies(ctx, args.MovieID, args.Limit)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, storage.ErrMovieNotFound) {
				return mcpErr(core.ErrCodeNotFound, "movie not found", "Resolve movieId via movies_search first."), nil
			}
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		items := make([]map[string]any, 0, len(rel))
		for _, r := range rel {
			items = append(items, map[string]any{
				"movie":        movieCard(r.Movie),
				"score":        r.Score,
				"sameStudio":   r.SameStudio,
				"sharedActors": r.SharedActors,
				"sharedTags":   r.SharedTags,
			})
		}
		return core.Result{OK: true, Data: wrapSource(map[string]any{"items": items, "total": len(items)})}, nil
	}); err != nil {
		return err
	}

	type collabInput struct {
		Name  string `json:"name" required:"true" minLen:"1" desc:"Actor canonical name or alias"`
		Limit int    `json:"limit,omitempty" min:"1" max:"50" desc:"Max items per list (default 15, max 50)"`
	}
	if err := core.RegisterTyped[collabInput](reg, core.TypedToolMeta{
		Name:        "actors_collaborations",
		Description: "Analyze an actor's frequent co-stars, studios, metadata tags, and user tags.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args collabInput) (core.Result, error) {
		collab, err := ext.MCPGetActorCollaborations(ctx, args.Name, args.Limit)
		if err != nil {
			if errors.Is(err, contracts.ErrActorNotFound) || errors.Is(err, sql.ErrNoRows) {
				return mcpErr(core.ErrCodeNotFound, "actor not found", "Use actors_list to find the canonical actor name."), nil
			}
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(collab)}, nil
	}); err != nil {
		return err
	}

	type topicDetailInput struct {
		Topic string `json:"topic" required:"true" minLen:"1" desc:"Topic ID or exact topic name"`
	}
	if err := core.RegisterTyped[topicDetailInput](reg, core.TypedToolMeta{
		Name:        "topics_get",
		Description: "Get full metadata (id, name, description, aliases, movieCount, hidden) for one curated topic.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args topicDetailInput) (core.Result, error) {
		t, err := ext.MCPGetTopicDetail(ctx, args.Topic)
		if err != nil {
			if errors.Is(err, storage.ErrMCPSnapshotTopicNotFound) {
				return mcpErr(core.ErrCodeNotFound, "topic not found", "Use topics_list to discover topic IDs and names."), nil
			}
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(t)}, nil
	}); err != nil {
		return err
	}

	type watchTimeInput struct {
		Days int `json:"days,omitempty" min:"1" max:"365" desc:"Number of trailing days (default 30, max 365)"`
	}
	if err := core.RegisterTyped[watchTimeInput](reg, core.TypedToolMeta{
		Name:        "watch_time_daily",
		Description: "Get daily watch-time totals (for heatmaps and habit analysis) over the last 1-365 days.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCatalog,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args watchTimeInput) (core.Result, error) {
		rows, err := ext.MCPListDailyWatchTime(ctx, args.Days)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(map[string]any{"items": rows, "total": len(rows)})}, nil
	}); err != nil {
		return err
	}

	type changesListInput struct {
		Limit  int `json:"limit,omitempty" min:"1" max:"50" desc:"Page size (default 20, max 50)"`
		Offset int `json:"offset,omitempty" min:"0" max:"100000" desc:"Rows to skip"`
	}
	if err := core.RegisterTyped[changesListInput](reg, core.TypedToolMeta{
		Name:        "changes_list",
		Description: "List recent MCP snapshot change batches (id, title, status, changeCount, timestamps) for self-inspection.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCuration,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args changesListInput) (core.Result, error) {
		limit := clampLimit(args.Limit)
		res, err := ext.ListMCPSnapshotBatches(ctx, limit, args.Offset)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(res)}, nil
	}); err != nil {
		return err
	}

	type changesGetInput struct {
		BatchID string `json:"batchId" required:"true" minLen:"1" desc:"Snapshot batch ID from changes_list or changes_begin_batch"`
	}
	if err := core.RegisterTyped[changesGetInput](reg, core.TypedToolMeta{
		Name:        "changes_get",
		Description: "Inspect one snapshot change batch and its ordered before/after row-level diffs.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackCoreCuration,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args changesGetInput) (core.Result, error) {
		detail, err := ext.GetMCPSnapshotBatchDetail(ctx, args.BatchID)
		if err != nil {
			if errors.Is(err, storage.ErrMCPSnapshotBatchNotFound) {
				return mcpErr(core.ErrCodeNotFound, "snapshot batch not found", "Use changes_list to find valid batch IDs."), nil
			}
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(detail)}, nil
	}); err != nil {
		return err
	}
	return nil
}

func registerDiscoveryTools(reg *core.Registry, ext MCPExtendedCapabilities) error {
	type wishlistCheckInput struct {
		Codes []string `json:"codes" required:"true" minItems:"1" maxItems:"100" desc:"Movie codes to check (max 100)"`
	}
	if err := core.RegisterTyped[wishlistCheckInput](reg, core.TypedToolMeta{
		Name:        "wishlist_check",
		Description: "Batch-check up to 100 movie codes to see whether each is already in the library, in the wishlist, or missing.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackDiscoveryWishlist,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args wishlistCheckInput) (core.Result, error) {
		st, err := ext.MCPCheckWishlistStatus(ctx, args.Codes)
		if err != nil {
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Provide 1 to 100 non-empty movie codes."), nil
		}
		return core.Result{OK: true, Data: wrapSource(st)}, nil
	}); err != nil {
		return err
	}

	type wishlistAddInput struct {
		Code      string `json:"code" required:"true" minLen:"1" maxLen:"128" desc:"Movie code to add"`
		SourceURL string `json:"sourceUrl,omitempty" desc:"Optional source webpage URL"`
		Note      string `json:"note,omitempty" maxLen:"2000" desc:"Optional personal note"`
		BatchID   string `json:"batchId,omitempty" desc:"Optional snapshot batchId"`
	}
	if err := core.RegisterTyped[wishlistAddInput](reg, core.TypedToolMeta{
		Name:        "wishlist_add",
		Description: "Add a movie code to the wishlist (with optional source URL and note) under transactional snapshot rollback.",
		Permission:  core.PermissionSnapshotWrite,
		Domain:      core.DomainMCPWrite,
		Pack:        core.PackDiscoveryWishlist,
		Annotations: core.WriteAnnotations(),
	}, func(ctx context.Context, call core.Call, args wishlistAddInput) (core.Result, error) {
		item, receipt, err := ext.MCPAddWishlist(ctx, mcpWriteCtx(call, args.BatchID), args.Code, args.SourceURL, args.Note)
		if err != nil {
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Verify the code format and note length."), nil
		}
		return core.Result{OK: true, Data: map[string]any{"item": item, "snapshot": receipt}}, nil
	}); err != nil {
		return err
	}

	type wishlistUpdateInput struct {
		ItemID    string  `json:"itemId" required:"true" minLen:"1" desc:"Wishlist item ID"`
		Note      *string `json:"note,omitempty" maxLen:"2000" desc:"Replacement note (empty clears)"`
		Completed *bool   `json:"completed,omitempty" desc:"Mark item completed/pending"`
		BatchID   string  `json:"batchId,omitempty" desc:"Optional snapshot batchId"`
	}
	if err := core.RegisterTyped[wishlistUpdateInput](reg, core.TypedToolMeta{
		Name:        "wishlist_update",
		Description: "Update note or completed state on a wishlist item under snapshot rollback.",
		Permission:  core.PermissionSnapshotWrite,
		Domain:      core.DomainMCPWrite,
		Pack:        core.PackDiscoveryWishlist,
		Annotations: core.WriteAnnotations(),
	}, func(ctx context.Context, call core.Call, args wishlistUpdateInput) (core.Result, error) {
		item, receipt, err := ext.MCPUpdateWishlist(ctx, mcpWriteCtx(call, args.BatchID), args.ItemID, args.Note, args.Completed)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return mcpErr(core.ErrCodeNotFound, "wishlist item not found", "Use wishlist_search to find a valid itemId."), nil
			}
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check note length and arguments."), nil
		}
		return core.Result{OK: true, Data: map[string]any{"item": item, "snapshot": receipt}}, nil
	}); err != nil {
		return err
	}

	type recGetInput struct {
		DateUTC string `json:"dateUtc,omitempty" desc:"Optional YYYY-MM-DD UTC date (defaults to today)"`
	}
	if err := core.RegisterTyped[recGetInput](reg, core.TypedToolMeta{
		Name:        "recommendations_get",
		Description: "Get today's homepage daily recommendations with reasons and feedback effects explaining why each movie was selected.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackDiscoveryWishlist,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args recGetInput) (core.Result, error) {
		dto, err := ext.GetOrCreateHomepageDailyRecommendations(ctx, args.DateUTC)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Use YYYY-MM-DD dateUtc or omit it."), nil
		}
		return core.Result{OK: true, Data: wrapSource(dto)}, nil
	}); err != nil {
		return err
	}

	type recFeedbackListInput struct{}
	if err := core.RegisterTyped[recFeedbackListInput](reg, core.TypedToolMeta{
		Name:        "recommendations_feedback_list",
		Description: "List active homepage recommendation feedback rules (not_interested, snooze, less).",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackDiscoveryWishlist,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, _ recFeedbackListInput) (core.Result, error) {
		res, err := ext.ListHomepageRecommendationFeedback(ctx)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(res)}, nil
	}); err != nil {
		return err
	}

	type recFeedbackSubmitInput struct {
		Action        string `json:"action" required:"true" enum:"not_interested,snooze,less" desc:"Feedback action"`
		TargetType    string `json:"targetType" required:"true" enum:"movie,actor,studio,tag" desc:"Target dimension"`
		TargetValue   string `json:"targetValue" required:"true" minLen:"1" desc:"Movie ID or actor/studio/tag name"`
		SourceMovieID string `json:"sourceMovieId" required:"true" minLen:"1" desc:"Movie ID where the feedback originated"`
		DurationDays  int    `json:"durationDays,omitempty" min:"1" max:"365" desc:"Required for snooze"`
		BatchID       string `json:"batchId,omitempty" desc:"Optional snapshot batchId"`
	}
	if err := core.RegisterTyped[recFeedbackSubmitInput](reg, core.TypedToolMeta{
		Name:        "recommendations_feedback_submit",
		Description: "Submit homepage recommendation feedback (not_interested/snooze for movie, or less for actor/studio/tag) with snapshot rollback.",
		Permission:  core.PermissionSnapshotWrite,
		Domain:      core.DomainMCPWrite,
		Pack:        core.PackDiscoveryWishlist,
		Annotations: core.WriteAnnotations(),
	}, func(ctx context.Context, call core.Call, args recFeedbackSubmitInput) (core.Result, error) {
		dto, receipt, err := ext.MCPSubmitRecommendationFeedback(ctx, mcpWriteCtx(call, args.BatchID), contracts.CreateRecommendationFeedbackBody{
			Action:        args.Action,
			TargetType:    args.TargetType,
			TargetValue:   args.TargetValue,
			SourceMovieID: args.SourceMovieID,
			DurationDays:  args.DurationDays,
		})
		if err != nil {
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Use not_interested/snooze with targetType=movie, or less with actor/studio/tag."), nil
		}
		return core.Result{OK: true, Data: map[string]any{"feedback": dto, "snapshot": receipt}}, nil
	}); err != nil {
		return err
	}

	type importCheckInput struct {
		Names []string `json:"names" required:"true" minItems:"1" maxItems:"100" desc:"Candidate filenames or catalog codes"`
	}
	if err := core.RegisterTyped[importCheckInput](reg, core.TypedToolMeta{
		Name:        "import_check_codes",
		Description: "Check candidate filenames or codes against the active library index to detect existing movies, new parts, or duplicate parts.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackDiscoveryWishlist,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args importCheckInput) (core.Result, error) {
		dto, err := ext.MCPCheckImportCodes(ctx, args.Names)
		if err != nil {
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Provide 1 to 100 valid filenames or codes."), nil
		}
		return core.Result{OK: true, Data: wrapSource(dto)}, nil
	}); err != nil {
		return err
	}
	return nil
}

func registerSubtitlesAndVisualTools(reg *core.Registry, ext MCPExtendedCapabilities) error {
	type subtitlesListInput struct {
		MovieID string `json:"movieId" required:"true" minLen:"1" desc:"Target movie ID"`
		FileID  string `json:"fileId,omitempty" desc:"Optional specific file/part ID"`
	}
	if err := core.RegisterTyped[subtitlesListInput](reg, core.TypedToolMeta{
		Name:        "subtitles_list",
		Description: "List completed subtitle assets (assetId, language, format, fileId) available for a movie.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackMediaSubtitles,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args subtitlesListInput) (core.Result, error) {
		items, err := ext.MCPListMovieSubtitles(ctx, args.MovieID, args.FileID)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Verify movieId and retry."), nil
		}
		return core.Result{OK: true, Data: wrapSource(map[string]any{"items": items, "total": len(items)})}, nil
	}); err != nil {
		return err
	}

	type subtitlesReadInput struct {
		AssetID  string   `json:"assetId" required:"true" minLen:"1" desc:"Subtitle asset ID from subtitles_list"`
		StartSec *float64 `json:"startSec,omitempty" min:"0" desc:"Optional start timestamp filter in seconds"`
		EndSec   *float64 `json:"endSec,omitempty" min:"0" desc:"Optional end timestamp filter in seconds"`
		Offset   int      `json:"offset,omitempty" min:"0" max:"100000" desc:"Cue offset"`
		Limit    int      `json:"limit,omitempty" min:"1" max:"200" desc:"Max cues per page (default 50, max 200)"`
	}
	if err := core.RegisterTyped[subtitlesReadInput](reg, core.TypedToolMeta{
		Name:        "subtitles_read",
		Description: "Read parsed SRT/TXT subtitle cues for a subtitle asset with optional timestamp window and pagination.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackMediaSubtitles,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, call core.Call, args subtitlesReadInput) (core.Result, error) {
		if call.Sanitize == core.SanitizeMinimal {
			return mcpErr(core.ErrCodePrivacyRestricted, "subtitle text is hidden under minimal privacy mode", "Switch MCP privacy to sanitized in Curated Settings -> AI to read subtitle dialogue."), nil
		}
		cues, total, err := ext.MCPReadSubtitleContent(ctx, args.AssetID, args.StartSec, args.EndSec, args.Offset, args.Limit)
		if err != nil {
			return mcpErr(core.ErrCodeNotFound, err.Error(), "Call subtitles_list to obtain a valid, non-missing assetId."), nil
		}
		limit := args.Limit
		if limit <= 0 {
			limit = 50
		}
		next, more := core.PageCursor(args.Offset, limit, total)
		return core.Result{
			OK:         true,
			Data:       wrapSource(map[string]any{"total": total, "hasMore": more, "cues": cues}),
			Truncated:  more,
			NextCursor: next,
		}, nil
	}); err != nil {
		return err
	}

	type subtitlesSearchInput struct {
		Query    string `json:"query" required:"true" minLen:"1" maxLen:"200" desc:"Substring keyword to search in subtitle cues"`
		MovieID  string `json:"movieId,omitempty" desc:"Optional movieId to restrict search; omit to scan across completed library subtitles"`
		Language string `json:"language,omitempty" desc:"Optional language filter such as zh-CN or ja"`
		Limit    int    `json:"limit,omitempty" min:"1" max:"50" desc:"Max hits (default 20, max 50)"`
	}
	if err := core.RegisterTyped[subtitlesSearchInput](reg, core.TypedToolMeta{
		Name:        "subtitles_search",
		Description: "Search dialogue text across one movie or completed library subtitles, returning movieId, fileId, timestamps, and matched lines.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackMediaSubtitles,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, call core.Call, args subtitlesSearchInput) (core.Result, error) {
		if call.Sanitize == core.SanitizeMinimal {
			return mcpErr(core.ErrCodePrivacyRestricted, "subtitle text is hidden under minimal privacy mode", "Switch MCP privacy to sanitized in Curated Settings -> AI to search subtitle dialogue."), nil
		}
		hits, scannedFiles, err := ext.MCPSearchSubtitles(ctx, args.Query, args.MovieID, args.Language, args.Limit)
		if err != nil {
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Provide a non-empty keyword query."), nil
		}
		return core.Result{OK: true, Data: wrapSource(map[string]any{
			"query":        args.Query,
			"scannedFiles": scannedFiles,
			"total":        len(hits),
			"hits":         hits,
		})}, nil
	}); err != nil {
		return err
	}

	type framesInsightsInput struct {
		Range    string `json:"range,omitempty" enum:"30d,90d,365d,all" desc:"Period (default 90d)"`
		Timezone string `json:"timezone,omitempty" desc:"IANA timezone (default UTC)"`
	}
	if err := core.RegisterTyped[framesInsightsInput](reg, core.TypedToolMeta{
		Name:        "frames_insights",
		Description: "Analyze user capture-frame preferences (covered movies, top captured actors/studios/tags).",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackMediaVisual,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args framesInsightsInput) (core.Result, error) {
		rng := args.Range
		if rng == "" {
			rng = "90d"
		}
		tz := args.Timezone
		if tz == "" {
			tz = "UTC"
		}
		ins, err := ext.GetCaptureInsights(ctx, rng, tz)
		if err != nil {
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Use range in 30d|90d|365d|all and a valid IANA timezone."), nil
		}
		return core.Result{OK: true, Data: wrapSource(ins)}, nil
	}); err != nil {
		return err
	}

	type frameTagsInput struct {
		FrameID    string    `json:"frameId" required:"true" minLen:"1" desc:"Curated frame ID"`
		SetTags    *[]string `json:"setTags,omitempty" maxItems:"32" desc:"Replace all tags on this frame"`
		AddTags    []string  `json:"addTags,omitempty" maxItems:"32" desc:"Tags to add"`
		RemoveTags []string  `json:"removeTags,omitempty" maxItems:"32" desc:"Tags to remove"`
		BatchID    string    `json:"batchId,omitempty" desc:"Optional snapshot batchId"`
	}
	if err := core.RegisterTyped[frameTagsInput](reg, core.TypedToolMeta{
		Name:        "frames_update_tags",
		Description: "Update tags on a curated frame with automatic snapshot rollback.",
		Permission:  core.PermissionSnapshotWrite,
		Domain:      core.DomainMCPWrite,
		Pack:        core.PackMediaVisual,
		Annotations: core.WriteAnnotations(),
	}, func(ctx context.Context, call core.Call, args frameTagsInput) (core.Result, error) {
		if args.SetTags == nil && len(args.AddTags) == 0 && len(args.RemoveTags) == 0 {
			return mcpErr(core.ErrCodeInvalidArgs, "supply setTags, addTags, or removeTags", "Specify at least one tag operation."), nil
		}
		receipt, err := ext.MCPUpdateCuratedFrameTags(ctx, mcpWriteCtx(call, args.BatchID), args.FrameID, args.SetTags, args.AddTags, args.RemoveTags)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return mcpErr(core.ErrCodeNotFound, "curated frame not found", "Use frames_search to find a valid frameId."), nil
			}
			return mcpErr(core.ErrCodeInvalidArgs, err.Error(), "Check tag values and frameId."), nil
		}
		return core.Result{OK: true, Data: receipt}, nil
	}); err != nil {
		return err
	}

	type frameImageInput struct {
		FrameID string `json:"frameId" required:"true" minLen:"1" desc:"Curated frame ID"`
		Detail  string `json:"detail,omitempty" enum:"thumb,medium,high" desc:"Resize preset: thumb (<=320px), medium (<=768px, default), high (<=1280px)"`
	}
	if err := core.RegisterTyped[frameImageInput](reg, core.TypedToolMeta{
		Name:        "frames_get_image",
		Description: "Return a curated frame as a resized JPEG MCP image content block for multimodal inspection and auto-tagging.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackMediaVisual,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args frameImageInput) (core.Result, error) {
		detail := args.Detail
		if detail == "" {
			detail = "medium"
		}
		img, w, h, err := ext.MCPGetCuratedFrameImage(ctx, args.FrameID, detail)
		if err != nil {
			return mcpErr(core.ErrCodeNotFound, err.Error(), "Use frames_search to confirm frameId exists."), nil
		}
		return core.Result{
			OK:     true,
			Data:   map[string]any{"frameId": args.FrameID, "width": w, "height": h, "detail": detail, "mimeType": img.MIMEType},
			Images: []core.ImageContent{img},
		}, nil
	}); err != nil {
		return err
	}

	type movieImageInput struct {
		MovieID      string `json:"movieId" required:"true" minLen:"1" desc:"Movie ID"`
		Kind         string `json:"kind,omitempty" enum:"cover,thumb,preview" desc:"Asset kind (default cover)"`
		PreviewIndex int    `json:"previewIndex,omitempty" min:"1" max:"50" desc:"1-based preview index when kind=preview"`
		Detail       string `json:"detail,omitempty" enum:"thumb,medium,high" desc:"Resize preset (default medium)"`
	}
	if err := core.RegisterTyped[movieImageInput](reg, core.TypedToolMeta{
		Name:        "movies_get_cover_image",
		Description: "Return a movie's cover, thumbnail, or preview image as a resized JPEG MCP image content block.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackMediaVisual,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args movieImageInput) (core.Result, error) {
		kind := args.Kind
		if kind == "" {
			kind = "cover"
		}
		detail := args.Detail
		if detail == "" {
			detail = "medium"
		}
		img, w, h, err := ext.MCPGetMovieCoverImage(ctx, args.MovieID, kind, args.PreviewIndex, detail)
		if err != nil {
			return mcpErr(core.ErrCodeNotFound, err.Error(), "Ensure the movie has a cached local poster or preview image."), nil
		}
		return core.Result{
			OK:     true,
			Data:   map[string]any{"movieId": args.MovieID, "kind": kind, "width": w, "height": h, "detail": detail, "mimeType": img.MIMEType},
			Images: []core.ImageContent{img},
		}, nil
	}); err != nil {
		return err
	}
	return nil
}

func registerOpsTools(reg *core.Registry, ext MCPExtendedCapabilities) error {
	type scrapeBatchesListInput struct {
		Limit  int `json:"limit,omitempty" min:"1" max:"50" desc:"Page size (default 20)"`
		Offset int `json:"offset,omitempty" min:"0" max:"100000" desc:"Rows to skip"`
	}
	if err := core.RegisterTyped[scrapeBatchesListInput](reg, core.TypedToolMeta{
		Name:        "scrape_batches_list",
		Description: "List recent metadata scrape batches with applied/skipped/reverted counters for review.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackOpsControl,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args scrapeBatchesListInput) (core.Result, error) {
		limit := clampLimit(args.Limit)
		dto, err := ext.MCPListScrapeBatches(ctx, limit, args.Offset)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(dto)}, nil
	}); err != nil {
		return err
	}

	type scrapeBatchGetInput struct {
		BatchID string `json:"batchId" required:"true" minLen:"1" desc:"Scrape batch ID"`
	}
	if err := core.RegisterTyped[scrapeBatchGetInput](reg, core.TypedToolMeta{
		Name:        "scrape_batches_get",
		Description: "Inspect field-level diffs and protected skip reasons for one metadata scrape batch.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackOpsControl,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, args scrapeBatchGetInput) (core.Result, error) {
		dto, err := ext.MCPGetScrapeBatch(ctx, args.BatchID)
		if err != nil {
			return mcpErr(core.ErrCodeNotFound, err.Error(), "Use scrape_batches_list to find valid batch IDs."), nil
		}
		return core.Result{OK: true, Data: wrapSource(dto)}, nil
	}); err != nil {
		return err
	}

	type fileRecoveryInput struct{}
	if err := core.RegisterTyped[fileRecoveryInput](reg, core.TypedToolMeta{
		Name:        "file_recovery_list",
		Description: "List vanished movie files and recovery candidates awaiting manual review.",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackOpsControl,
		Annotations: core.ReadAnnotations(),
	}, func(ctx context.Context, _ core.Call, _ fileRecoveryInput) (core.Result, error) {
		snap, err := ext.MCPGetFileRecoverySnapshot(ctx)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: wrapSource(snap)}, nil
	}); err != nil {
		return err
	}

	type deepLinkInput struct {
		Kind        string   `json:"kind" required:"true" enum:"movie,play,actor,view,comic,photo,wishlist" desc:"Target route type"`
		ID          string   `json:"id,omitempty" desc:"Entity ID or actor name"`
		PositionSec *float64 `json:"positionSec,omitempty" min:"0" desc:"Optional playback start timestamp in seconds"`
	}
	if err := core.RegisterTyped[deepLinkInput](reg, core.TypedToolMeta{
		Name:        "app_deep_link",
		Description: "Generate a canonical in-app deep link route for Curated Web/Desktop UI (movie detail, playback at timestamp, actor, view, comic, photo, wishlist).",
		Permission:  core.PermissionRead,
		Domain:      core.DomainQuery,
		Pack:        core.PackOpsControl,
		Annotations: core.ReadAnnotations(),
	}, func(_ context.Context, _ core.Call, args deepLinkInput) (core.Result, error) {
		route := buildCuratedDeepLink(args.Kind, args.ID, args.PositionSec)
		if route == "" {
			return mcpErr(core.ErrCodeInvalidArgs, "id is required for this deep link kind", "Provide a non-empty id/name for movie, play, actor, view, comic, or photo."), nil
		}
		return core.Result{OK: true, Data: map[string]any{"kind": args.Kind, "route": route}}, nil
	}); err != nil {
		return err
	}

	// Tier 2 high-privilege actions (require actionsEnabled=true in Curated Settings -> AI).
	type playbackLaunchInput struct {
		MovieID          string  `json:"movieId" required:"true" minLen:"1" desc:"Movie ID to play"`
		StartPositionSec float64 `json:"startPositionSec,omitempty" min:"0" desc:"Optional start time in seconds"`
	}
	if err := core.RegisterTyped[playbackLaunchInput](reg, core.TypedToolMeta{
		Name:        "playback_launch",
		Description: "Tier 2 action: Launch local native playback on the Curated host for one movie at an optional start timestamp. Requires actionsEnabled=true.",
		Permission:  core.PermissionAction,
		Domain:      core.DomainMCPAction,
		Pack:        core.PackOpsControl,
		Tier:        core.TierAction,
		Annotations: core.ActionAnnotations(false, false),
	}, func(ctx context.Context, _ core.Call, args playbackLaunchInput) (core.Result, error) {
		dto, err := ext.LaunchNativePlayback(ctx, args.MovieID, args.StartPositionSec)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Ensure the host player is configured and the movie file is online."), nil
		}
		return core.Result{OK: true, Data: dto}, nil
	}); err != nil {
		return err
	}

	type markPlayedInput struct {
		MovieID string `json:"movieId" required:"true" minLen:"1" desc:"Movie ID to mark as played"`
	}
	if err := core.RegisterTyped[markPlayedInput](reg, core.TypedToolMeta{
		Name:        "movies_mark_played",
		Description: "Tier 2 action: Mark a movie as played in watch history. Requires actionsEnabled=true.",
		Permission:  core.PermissionAction,
		Domain:      core.DomainMCPAction,
		Pack:        core.PackOpsControl,
		Tier:        core.TierAction,
		Annotations: core.ActionAnnotations(false, true),
	}, func(ctx context.Context, _ core.Call, args markPlayedInput) (core.Result, error) {
		if err := ext.MCPMarkMoviePlayed(ctx, args.MovieID); err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, storage.ErrMovieNotFound) {
				return mcpErr(core.ErrCodeNotFound, "movie not found", "Verify movieId with movies_search."), nil
			}
			return mcpErr(core.ErrCodeInternal, err.Error(), "Retry shortly."), nil
		}
		return core.Result{OK: true, Data: map[string]any{"movieId": args.MovieID, "played": true}}, nil
	}); err != nil {
		return err
	}

	type recRefreshInput struct {
		DateUTC string `json:"dateUtc,omitempty" desc:"Optional YYYY-MM-DD UTC date (default today)"`
	}
	if err := core.RegisterTyped[recRefreshInput](reg, core.TypedToolMeta{
		Name:        "recommendations_refresh",
		Description: "Tier 2 action: Force-regenerate the homepage daily recommendations snapshot. Requires actionsEnabled=true.",
		Permission:  core.PermissionAction,
		Domain:      core.DomainMCPAction,
		Pack:        core.PackOpsControl,
		Tier:        core.TierAction,
		Annotations: core.ActionAnnotations(false, false),
	}, func(ctx context.Context, _ core.Call, args recRefreshInput) (core.Result, error) {
		dto, err := ext.RegenerateHomepageDailyRecommendations(ctx, args.DateUTC)
		if err != nil {
			return mcpErr(core.ErrCodeInternal, err.Error(), "Use YYYY-MM-DD dateUtc or omit it."), nil
		}
		return core.Result{OK: true, Data: dto}, nil
	}); err != nil {
		return err
	}

	type scanStartInput struct{}
	if err := core.RegisterTyped[scanStartInput](reg, core.TypedToolMeta{
		Name:        "library_scan_start",
		Description: "Tier 2 action: Trigger an asynchronous movie library scan across configured library roots. Returns a taskId to poll with tasks_get. Requires actionsEnabled=true.",
		Permission:  core.PermissionAction,
		Domain:      core.DomainMCPAction,
		Pack:        core.PackOpsControl,
		Tier:        core.TierAction,
		Annotations: core.ActionAnnotations(false, false),
	}, func(ctx context.Context, _ core.Call, _ scanStartInput) (core.Result, error) {
		task, err := ext.StartScan(ctx, nil)
		if err != nil {
			return mcpErr(core.ErrCodeConflict, err.Error(), "A scan may already be running; check tasks_list_recent."), nil
		}
		return core.Result{OK: true, Data: task}, nil
	}); err != nil {
		return err
	}
	return nil
}

func buildCuratedDeepLink(kind, id string, pos *float64) string {
	id = strings.TrimSpace(id)
	switch kind {
	case "wishlist":
		return "/wishlist"
	case "movie":
		if id == "" {
			return ""
		}
		return "/movies/" + url.PathEscape(id)
	case "play":
		if id == "" {
			return ""
		}
		route := "/player/" + url.PathEscape(id)
		if pos != nil && *pos > 0 {
			route += fmt.Sprintf("?t=%.0f", *pos)
		}
		return route
	case "actor":
		if id == "" {
			return ""
		}
		return "/actors/" + url.PathEscape(id)
	case "view":
		if id == "" {
			return ""
		}
		return "/library?savedViewId=" + url.QueryEscape(id)
	case "comic":
		if id == "" {
			return ""
		}
		return "/comics/" + url.PathEscape(id)
	case "photo":
		if id == "" {
			return ""
		}
		return "/photos/" + url.PathEscape(id)
	default:
		return ""
	}
}

func dedupeNonEmpty(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
