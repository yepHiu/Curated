package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"

	"curated-backend/internal/agent/core"
	"curated-backend/internal/agent/tools"
	"curated-backend/internal/contracts"
	"curated-backend/internal/library/importcheck"
	"curated-backend/internal/storage"
)

const (
	mcpImageMaxBytes    = 512 * 1024
	mcpSubtitleMaxFiles = 200
	mcpSubtitleMaxSize  = 16 * 1024 * 1024
	mcpSubtitleMaxHits  = 50
)

// Compile-time guarantee that *App implements tools.MCPExtendedCapabilities directly
// so type assertions inside query, rest, and mcp_write tools always succeed at runtime.
var _ tools.MCPExtendedCapabilities = (*App)(nil)

var srtTimeRe = regexp.MustCompile(`^(\d{2}):(\d{2}):(\d{2})[,.](\d{3})\s*-->\s*(\d{2}):(\d{2}):(\d{2})[,.](\d{3})`)

func parseSRTTimestamp(h, m, s, ms string) float64 {
	hv, _ := strconv.Atoi(h)
	mv, _ := strconv.Atoi(m)
	sv, _ := strconv.Atoi(s)
	msv, _ := strconv.Atoi(ms)
	return float64(hv*3600+mv*60+sv) + float64(msv)/1000.0
}

func parseSubtitleText(raw string) []tools.MCPSubtitleCueDTO {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	blocks := strings.Split(norm, "\n\n")
	cues := make([]tools.MCPSubtitleCueDTO, 0, len(blocks))
	idx := 1
	for _, block := range blocks {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if len(lines) == 0 {
			continue
		}
		timeLineIdx := -1
		for i, line := range lines {
			if srtTimeRe.MatchString(strings.TrimSpace(line)) {
				timeLineIdx = i
				break
			}
		}
		if timeLineIdx >= 0 {
			m := srtTimeRe.FindStringSubmatch(strings.TrimSpace(lines[timeLineIdx]))
			text := strings.TrimSpace(strings.Join(lines[timeLineIdx+1:], "\n"))
			if text == "" {
				continue
			}
			cues = append(cues, tools.MCPSubtitleCueDTO{
				Index:    idx,
				StartSec: parseSRTTimestamp(m[1], m[2], m[3], m[4]),
				EndSec:   parseSRTTimestamp(m[5], m[6], m[7], m[8]),
				Text:     text,
			})
			idx++
		}
	}
	if len(cues) > 0 {
		return cues
	}
	for _, line := range strings.Split(norm, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cues = append(cues, tools.MCPSubtitleCueDTO{Index: idx, Text: line})
		idx++
	}
	return cues
}

// MCPListMovieSubtitles returns completed subtitle assets for a movie (optionally filtered by fileId).
func (a *App) MCPListMovieSubtitles(ctx context.Context, movieID, fileID string) ([]tools.MCPSubtitleAssetInfoDTO, error) {
	if a.store == nil {
		return []tools.MCPSubtitleAssetInfoDTO{}, nil
	}
	records, err := a.store.ListSubtitleRecords(ctx, strings.TrimSpace(movieID))
	if err != nil {
		return nil, err
	}
	out := []tools.MCPSubtitleAssetInfoDTO{}
	fileID = strings.TrimSpace(fileID)
	for _, rec := range records {
		if rec.Job.State != "completed" {
			continue
		}
		if fileID != "" && rec.Job.FileID != fileID {
			continue
		}
		for _, asset := range rec.Job.Assets {
			out = append(out, tools.MCPSubtitleAssetInfoDTO{
				AssetID:  asset.ID,
				JobID:    rec.Job.ID,
				MovieID:  rec.Job.MovieID,
				FileID:   rec.Job.FileID,
				Language: asset.Language,
				Format:   asset.Format,
				Missing:  asset.Missing,
			})
		}
	}
	return out, nil
}

func (a *App) resolveSubtitleAssetPath(ctx context.Context, assetID string) (string, error) {
	if a.subtitles == nil {
		return "", fmt.Errorf("subtitle service unavailable")
	}
	return a.subtitles.AssetPath(ctx, strings.TrimSpace(assetID))
}

func readSubtitleFileLimited(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() > mcpSubtitleMaxSize {
		return "", fmt.Errorf("subtitle file exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, mcpSubtitleMaxSize+1))
	if err != nil {
		return "", err
	}
	if len(data) > mcpSubtitleMaxSize {
		return "", fmt.Errorf("subtitle file exceeds size limit")
	}
	return string(data), nil
}

// MCPReadSubtitleContent parses and pages subtitle cues with optional time-range filtering.
func (a *App) MCPReadSubtitleContent(ctx context.Context, assetID string, startSec, endSec *float64, offset, limit int) ([]tools.MCPSubtitleCueDTO, int, error) {
	path, err := a.resolveSubtitleAssetPath(ctx, assetID)
	if err != nil {
		return nil, 0, err
	}
	raw, err := readSubtitleFileLimited(path)
	if err != nil {
		return nil, 0, err
	}
	all := parseSubtitleText(raw)
	filtered := make([]tools.MCPSubtitleCueDTO, 0, len(all))
	for _, cue := range all {
		if startSec != nil && cue.EndSec > 0 && cue.EndSec < *startSec {
			continue
		}
		if endSec != nil && cue.StartSec > *endSec {
			continue
		}
		filtered = append(filtered, cue)
	}
	total := len(filtered)
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset >= total {
		return []tools.MCPSubtitleCueDTO{}, total, nil
	}
	end := min(offset+limit, total)
	return filtered[offset:end], total, nil
}

// MCPSearchSubtitles searches completed subtitle cues for one movie or across recent completed subtitle assets.
func (a *App) MCPSearchSubtitles(ctx context.Context, query, movieID, language string, limit int) ([]tools.MCPSubtitleSearchHitDTO, int, error) {
	if a.store == nil {
		return []tools.MCPSubtitleSearchHitDTO{}, 0, nil
	}
	qLower := strings.ToLower(strings.TrimSpace(query))
	if qLower == "" {
		return nil, 0, fmt.Errorf("query is required")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > mcpSubtitleMaxHits {
		limit = mcpSubtitleMaxHits
	}
	langFilter := strings.ToLower(strings.TrimSpace(language))
	records, err := a.store.ListSubtitleRecords(ctx, strings.TrimSpace(movieID))
	if err != nil {
		return nil, 0, err
	}

	hits := []tools.MCPSubtitleSearchHitDTO{}
	scannedFiles := 0
	movieCache := map[string]contracts.MovieDetailDTO{}
	for _, rec := range records {
		if rec.Job.State != "completed" {
			continue
		}
		for _, asset := range rec.Job.Assets {
			if asset.Missing {
				continue
			}
			if langFilter != "" && !strings.EqualFold(asset.Language, langFilter) {
				continue
			}
			if scannedFiles >= mcpSubtitleMaxFiles {
				break
			}
			path, err := a.resolveSubtitleAssetPath(ctx, asset.ID)
			if err != nil {
				continue
			}
			raw, err := readSubtitleFileLimited(path)
			if err != nil {
				continue
			}
			scannedFiles++
			cues := parseSubtitleText(raw)
			for _, cue := range cues {
				if !strings.Contains(strings.ToLower(cue.Text), qLower) {
					continue
				}
				mv, ok := movieCache[rec.Job.MovieID]
				if !ok {
					if detail, derr := a.store.GetMovieDetail(ctx, rec.Job.MovieID); derr == nil {
						mv = detail
					}
					movieCache[rec.Job.MovieID] = mv
				}
				hits = append(hits, tools.MCPSubtitleSearchHitDTO{
					MovieID:  rec.Job.MovieID,
					Code:     mv.Code,
					Title:    mv.Title,
					FileID:   rec.Job.FileID,
					AssetID:  asset.ID,
					Language: asset.Language,
					StartSec: cue.StartSec,
					EndSec:   cue.EndSec,
					Text:     cue.Text,
				})
				if len(hits) >= limit {
					return hits, scannedFiles, nil
				}
			}
		}
	}
	return hits, scannedFiles, nil
}

func detailMaxEdge(detail string) int {
	switch strings.ToLower(strings.TrimSpace(detail)) {
	case "thumb":
		return 320
	case "high":
		return 1280
	default:
		return 768
	}
}

func encodeResizedJPEG(raw []byte, detail string) (core.ImageContent, int, int, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return core.ImageContent{}, 0, 0, fmt.Errorf("decode image: %w", err)
	}
	maxEdge := detailMaxEdge(detail)
	bounds := img.Bounds()
	if bounds.Dx() > maxEdge || bounds.Dy() > maxEdge {
		img = imaging.Fit(img, maxEdge, maxEdge, imaging.Lanczos)
	}
	quality := 82
	var buf bytes.Buffer
	for quality >= 50 {
		buf.Reset()
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return core.ImageContent{}, 0, 0, fmt.Errorf("encode jpeg: %w", err)
		}
		if buf.Len() <= mcpImageMaxBytes {
			break
		}
		quality -= 10
	}
	if buf.Len() > mcpImageMaxBytes {
		img = imaging.Fit(img, 512, 512, imaging.Lanczos)
		buf.Reset()
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 70}); err != nil {
			return core.ImageContent{}, 0, 0, fmt.Errorf("encode fallback jpeg: %w", err)
		}
	}
	finalBounds := img.Bounds()
	return core.ImageContent{
		MIMEType:   "image/jpeg",
		Base64Data: base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, finalBounds.Dx(), finalBounds.Dy(), nil
}

// MCPGetCuratedFrameImage returns a resized JPEG content block for one curated frame.
func (a *App) MCPGetCuratedFrameImage(ctx context.Context, frameID, detail string) (core.ImageContent, int, int, error) {
	if a.store == nil {
		return core.ImageContent{}, 0, 0, fmt.Errorf("store unavailable")
	}
	var raw []byte
	var err error
	if strings.EqualFold(strings.TrimSpace(detail), "thumb") {
		raw, err = a.store.GetCuratedFrameThumbnail(ctx, strings.TrimSpace(frameID))
	} else {
		raw, err = a.store.GetCuratedFrameImage(ctx, strings.TrimSpace(frameID))
	}
	if err != nil {
		return core.ImageContent{}, 0, 0, err
	}
	return encodeResizedJPEG(raw, detail)
}

// MCPGetMovieCoverImage returns a resized JPEG content block for a movie's cover, thumb, or preview image.
func (a *App) MCPGetMovieCoverImage(ctx context.Context, movieID, kind string, previewIndex int, detail string) (core.ImageContent, int, int, error) {
	if a.store == nil {
		return core.ImageContent{}, 0, 0, fmt.Errorf("store unavailable")
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "cover"
	}
	var f *os.File
	var err error
	switch kind {
	case "cover", "thumb":
		f, err = a.store.OpenMovieAssetFile(ctx, strings.TrimSpace(movieID), kind, a.cfg.CacheDir)
	case "preview":
		if previewIndex < 1 {
			previewIndex = 1
		}
		f, err = a.store.OpenMoviePreviewImageFile(ctx, strings.TrimSpace(movieID), previewIndex, a.cfg.CacheDir)
	default:
		return core.ImageContent{}, 0, 0, fmt.Errorf("unsupported image kind %q", kind)
	}
	if err != nil {
		return core.ImageContent{}, 0, 0, err
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, 20*1024*1024))
	if err != nil {
		return core.ImageContent{}, 0, 0, err
	}
	return encodeResizedJPEG(raw, detail)
}

// MCPCheckImportCodes checks candidate filenames/codes against the active library index.
func (a *App) MCPCheckImportCodes(ctx context.Context, names []string) (contracts.ImportMovieCodeCheckDTO, error) {
	if msg := importcheck.ValidateNames(names); msg != "" {
		return contracts.ImportMovieCodeCheckDTO{}, fmt.Errorf("%s", msg)
	}
	index, err := a.store.ListActiveMovieCodeIndex(ctx)
	if err != nil {
		return contracts.ImportMovieCodeCheckDTO{}, err
	}
	rows := make([]importcheck.IndexItem, 0, len(index))
	for _, item := range index {
		rows = append(rows, importcheck.IndexItem{ID: item.ID, Code: item.Code, Title: item.Title, PartIndexes: item.PartIndexes})
	}
	checked := importcheck.Check(names, rows)
	out := contracts.ImportMovieCodeCheckDTO{
		Items: make([]contracts.ImportMovieCodeCheckItemDTO, 0, len(checked)),
	}
	for _, item := range checked {
		dto := contracts.ImportMovieCodeCheckItemDTO{
			Name:          item.Name,
			FileStatus:    item.FileStatus,
			ExtractedCode: item.ExtractedCode,
			Matches:       make([]contracts.ImportMovieCodeMatchDTO, 0, len(item.Matches)),
		}
		for _, match := range item.Matches {
			dto.Matches = append(dto.Matches, contracts.ImportMovieCodeMatchDTO{
				MovieID:   match.MovieID,
				Code:      match.Code,
				Title:     match.Title,
				MatchKind: match.MatchKind,
			})
		}
		if len(dto.Matches) > 0 {
			out.MatchedCount++
		}
		out.Items = append(out.Items, dto)
	}
	return out, nil
}

// MCPPreviewMovieTopicChanges previews user-tag changes without mutating SQLite.
func (a *App) MCPPreviewMovieTopicChanges(ctx context.Context, movieIDs []string, setTopics *[]string, addTopics, removeTopics []string) (storage.MovieTopicPreview, error) {
	return a.store.PreviewMovieTopicChanges(ctx, movieIDs, setTopics, addTopics, removeTopics)
}

// MCPListCuratedFrameFacets returns aggregated frame tags and actors.
func (a *App) MCPListCuratedFrameFacets(ctx context.Context) (tags []storage.CuratedFrameFacet, actors []storage.CuratedFrameFacet, err error) {
	tags, err = a.store.ListCuratedFrameTags(ctx)
	if err != nil {
		return nil, nil, err
	}
	actors, err = a.store.ListCuratedFrameActors(ctx)
	return tags, actors, err
}

// MCPGetLibraryFacets delegates global facet aggregation to SQLiteStore.
func (a *App) MCPGetLibraryFacets(ctx context.Context, req contracts.ListMoviesRequest, topLimit int) (storage.LibraryFacets, error) {
	return a.store.GetLibraryFacets(ctx, req, topLimit)
}

// MCPGetRelatedMovies returns related movies for one movieId.
func (a *App) MCPGetRelatedMovies(ctx context.Context, movieID string, limit int) ([]storage.RelatedMovie, error) {
	return a.store.GetRelatedMovies(ctx, movieID, limit)
}

// MCPGetActorCollaborations returns frequent co-stars, studios, and tags for an actor.
func (a *App) MCPGetActorCollaborations(ctx context.Context, actorName string, limit int) (storage.ActorCollaborations, error) {
	return a.store.GetActorCollaborations(ctx, actorName, limit)
}

// MCPListDailyWatchTime returns daily watch-time rows.
func (a *App) MCPListDailyWatchTime(ctx context.Context, days int) ([]storage.PlaybackWatchTimeDailyRow, error) {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	return a.store.ListPlaybackWatchTimeDaily(ctx, days)
}

// MCPCheckWishlistStatus checks up to 100 codes against library + wishlist membership.
func (a *App) MCPCheckWishlistStatus(ctx context.Context, codes []string) (contracts.WishlistStatusDTO, error) {
	return a.store.WishlistStatus(ctx, codes)
}

// MCPAddWishlist adds a wishlist item under transactional snapshot protection.
func (a *App) MCPAddWishlist(ctx context.Context, wctx storage.MCPSnapshotWriteContext, code, sourceURL, note string) (contracts.WishlistItemDTO, storage.MCPSnapshotWriteReceipt, error) {
	return a.store.MCPSnapshotAddWishlistItem(ctx, a.enrichMCPWriteCtx(wctx), code, sourceURL, note)
}

// MCPUpdateWishlist updates note/completed on a wishlist item under snapshot protection.
func (a *App) MCPUpdateWishlist(ctx context.Context, wctx storage.MCPSnapshotWriteContext, itemID string, note *string, completed *bool) (contracts.WishlistItemDTO, storage.MCPSnapshotWriteReceipt, error) {
	return a.store.MCPSnapshotUpdateWishlistItem(ctx, a.enrichMCPWriteCtx(wctx), itemID, note, completed)
}

// MCPUpdateCuratedFrameTags updates tags on one curated frame under snapshot protection.
func (a *App) MCPUpdateCuratedFrameTags(ctx context.Context, wctx storage.MCPSnapshotWriteContext, frameID string, setTags *[]string, addTags, removeTags []string) (storage.MCPSnapshotWriteReceipt, error) {
	return a.store.MCPSnapshotUpdateCuratedFrameTags(ctx, a.enrichMCPWriteCtx(wctx), frameID, setTags, addTags, removeTags)
}

// MCPUpdateComicData updates comic title/metadata/favorite/rating/tags under snapshot protection.
func (a *App) MCPUpdateComicData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, comicID string, patch storage.MCPBookDataPatch) (storage.MCPSnapshotWriteReceipt, error) {
	if !a.ComicLibraryEnabled() {
		return storage.MCPSnapshotWriteReceipt{}, tools.ErrComicLibraryDisabled
	}
	return a.store.MCPSnapshotUpdateBookData(ctx, a.enrichMCPWriteCtx(wctx), "comic", comicID, patch)
}

// MCPUpdatePhotoData updates photo title/metadata/favorite/rating/tags under snapshot protection.
func (a *App) MCPUpdatePhotoData(ctx context.Context, wctx storage.MCPSnapshotWriteContext, photoID string, patch storage.MCPBookDataPatch) (storage.MCPSnapshotWriteReceipt, error) {
	if !a.PhotoLibraryEnabled() {
		return storage.MCPSnapshotWriteReceipt{}, tools.ErrPhotoLibraryDisabled
	}
	return a.store.MCPSnapshotUpdateBookData(ctx, a.enrichMCPWriteCtx(wctx), "photo", photoID, patch)
}

// MCPSubmitRecommendationFeedback creates a recommendation feedback entry and records a reversible snapshot.
func (a *App) MCPSubmitRecommendationFeedback(ctx context.Context, wctx storage.MCPSnapshotWriteContext, body contracts.CreateRecommendationFeedbackBody) (contracts.RecommendationFeedbackDTO, storage.MCPSnapshotWriteReceipt, error) {
	dto, err := a.CreateHomepageRecommendationFeedback(ctx, body)
	if err != nil {
		return contracts.RecommendationFeedbackDTO{}, storage.MCPSnapshotWriteReceipt{}, err
	}
	receipt, err := a.store.MCPSnapshotRecordRecommendationFeedback(ctx, a.enrichMCPWriteCtx(wctx), dto)
	if err != nil {
		return dto, storage.MCPSnapshotWriteReceipt{}, err
	}
	return dto, receipt, nil
}

// MCPListScrapeBatches returns metadata scrape batches for read-only review.
func (a *App) MCPListScrapeBatches(ctx context.Context, limit, offset int) (contracts.MetadataScrapeBatchListDTO, error) {
	return a.store.ListMetadataScrapeBatches(ctx, limit, offset)
}

// MCPGetScrapeBatch returns one scrape batch and its field-level diffs.
func (a *App) MCPGetScrapeBatch(ctx context.Context, batchID string) (contracts.MetadataScrapeBatchDetailDTO, error) {
	return a.store.GetMetadataScrapeBatch(ctx, batchID)
}

// MCPGetFileRecoverySnapshot returns vanished files and recovery candidates.
func (a *App) MCPGetFileRecoverySnapshot(ctx context.Context) (contracts.FileRecoverySnapshotDTO, error) {
	return a.store.GetFileRecoverySnapshot(ctx)
}

// MCPMarkMoviePlayed marks a movie as played in library_played_movies.
func (a *App) MCPMarkMoviePlayed(ctx context.Context, movieID string) error {
	return a.store.RecordPlayedMovieIfMovieExists(ctx, strings.TrimSpace(movieID))
}

// MCPGetMovieFieldProvenance returns per-field provenance rows for one movie.
func (a *App) MCPGetMovieFieldProvenance(ctx context.Context, movieID string) ([]contracts.MovieFieldProvenanceDTO, error) {
	detail, err := a.store.GetMovieDetail(ctx, strings.TrimSpace(movieID))
	if err != nil {
		return nil, err
	}
	return detail.FieldProvenance, nil
}

// MCPGetTopicDetail returns one topic by ID or exact name.
func (a *App) MCPGetTopicDetail(ctx context.Context, topicIDOrName string) (contracts.LibraryTopicDTO, error) {
	target := strings.TrimSpace(topicIDOrName)
	if target == "" {
		return contracts.LibraryTopicDTO{}, storage.ErrMCPSnapshotTopicNotFound
	}
	topics, err := a.store.ListLibraryTopics(ctx, 500, 0)
	if err != nil {
		return contracts.LibraryTopicDTO{}, err
	}
	for _, t := range topics {
		if t.ID == target || strings.EqualFold(t.Name, target) {
			return t, nil
		}
	}
	return contracts.LibraryTopicDTO{}, storage.ErrMCPSnapshotTopicNotFound
}
