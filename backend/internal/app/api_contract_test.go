package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

type apiContractFixture struct {
	Name   string          `json:"name"`
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Guard  string          `json:"guard"`
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

func TestAPIContractWireResponses(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	root := t.TempDir()
	dbPath := filepath.Join(root, "curated.db")
	cacheDir := filepath.Join(root, "cache")
	backupDir := filepath.Join(root, "backups")
	libraryDir := filepath.Join(root, "library")
	settingsPath := filepath.Join(root, "library-config.cfg")
	for _, dir := range []string{cacheDir, backupDir, libraryDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(settingsPath, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := storage.NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.DatabasePath = dbPath
	cfg.CacheDir = cacheDir
	cfg.BackupDirectory = backupDir

	a, err := New(ctx, cfg, zap.NewNop(), store, settingsPath)
	if err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		_ = store.Close()
	})

	handler := a.HTTPHandler()
	fixtures := make([]apiContractFixture, 0, 48)

	capture := func(name, method, path, guard string, expectedStatus int, body io.Reader, contentType string) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, body)
		req.RemoteAddr = "127.0.0.1:12345"
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != expectedStatus {
			t.Fatalf("%s (%s %s): status = %d, want %d, body = %s", name, method, path, rr.Code, expectedStatus, rr.Body.String())
		}
		raw := append([]byte(nil), rr.Body.Bytes()...)
		if !json.Valid(raw) {
			t.Fatalf("%s (%s %s): response is not valid JSON: %s", name, method, path, string(raw))
		}
		fixtures = append(fixtures, apiContractFixture{
			Name:   name,
			Method: method,
			Path:   path,
			Guard:  guard,
			Status: rr.Code,
			Body:   json.RawMessage(raw),
		})
		return json.RawMessage(raw)
	}

	captureJSON := func(name, method, path, guard string, expectedStatus int, payload any) json.RawMessage {
		t.Helper()
		var body io.Reader
		var contentType string
		if payload != nil {
			encoded, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(encoded)
			contentType = "application/json"
		}
		return capture(name, method, path, guard, expectedStatus, body, contentType)
	}

	// Empty / initial states
	captureJSON("health", http.MethodGet, "/api/health", "isHealthDTO", http.StatusOK, nil)
	captureJSON("connected-clients", http.MethodGet, "/api/connected-clients", "isConnectedClientsDTO", http.StatusOK, nil)
	captureJSON("movies-empty", http.MethodGet, "/api/library/movies", "isMoviesPageDTO", http.StatusOK, nil)
	captureJSON("saved-views-empty", http.MethodGet, "/api/library/saved-views", "isSavedViewsDTO", http.StatusOK, nil)
	captureJSON("actor-merge-audits-empty", http.MethodGet, "/api/library/actors/merge-audits", "isActorMergeAuditListDTO", http.StatusOK, nil)
	captureJSON("homepage-recommendations-empty", http.MethodGet, "/api/homepage/recommendations", "isHomepageDailyRecommendationsDTO", http.StatusOK, nil)
	captureJSON("homepage-feedback-empty", http.MethodGet, "/api/homepage/recommendations/feedback", "isRecommendationFeedbackListDTO", http.StatusOK, nil)
	captureJSON("insights-captures-empty", http.MethodGet, "/api/insights/captures?range=30d&timezone=UTC", "isCaptureInsights", http.StatusOK, nil)
	captureJSON("insights-capture-preference", http.MethodPut, "/api/insights/captures/recommendations", "isCapturePreference", http.StatusOK, map[string]any{"enabled": false})
	captureJSON("insights-overview-empty", http.MethodGet, "/api/insights/overview?range=30d&timezone=UTC", "isPersonalInsightsOverviewDTO", http.StatusOK, nil)
	captureJSON("insights-breakdown-empty", http.MethodGet, "/api/insights/breakdown?range=30d&timezone=UTC&dimension=actor&limit=10", "isPersonalInsightsBreakdownDTO", http.StatusOK, nil)
	captureJSON("library-health-scan-empty", http.MethodPost, "/api/library/health/scan", "isLibraryHealthReportDTO", http.StatusOK, nil)
	captureJSON("backup-latest-empty", http.MethodGet, "/api/maintenance/backups/latest", "isBackupFileSelectionDTO", http.StatusOK, nil)
	captureJSON("import-code-check-unmatched", http.MethodPost, "/api/import/movies/code-check", "isImportMovieCodeCheckDTO", http.StatusOK, contracts.CheckImportMovieCodesRequest{
		Names: []string{"NO-MATCH-999.mp4"},
	})

	// Seed deterministic movies, metadata, progress, watch time, and curated frame.
	libraryPath, err := store.AddLibraryPath(ctx, libraryDir, "Contract library")
	if err != nil {
		t.Fatal(err)
	}
	movie1ID := seedContractMovie(t, store, libraryDir, "CTR-001", "Contract Movie One", "Studio Alpha", []string{"Merge NoConflict Source", "Shared Actor"}, []string{"tag-a", "tag-b"})
	movie2ID := seedContractMovie(t, store, libraryDir, "CTR-002", "Contract Movie Two", "Studio Beta", []string{"Merge NoConflict Target", "Shared Actor"}, []string{"tag-b", "tag-c"})
	captureJSON("directory-repair-preview", http.MethodPost, "/api/library/paths/"+libraryPath.ID+"/directory-repair", "isDirectoryRepairReport", http.StatusOK, contracts.DirectoryRepairRequest{Action: "preview"})

	fav := true
	if err := store.PatchMovieUserPrefs(ctx, movie1ID, contracts.PatchMovieInput{
		Favorite:      &fav,
		UserRatingSet: true,
		UserRating:    4.5,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertPlaybackProgress(ctx, movie1ID, 120, 120); err != nil {
		t.Fatal(err)
	}
	dayKey := time.Now().UTC().Format("2006-01-02")
	if err := store.AddPlaybackWatchTime(ctx, movie1ID, dayKey, 180); err != nil {
		t.Fatal(err)
	}

	frameBlob := contractSolidPNG(t, 300, 450, color.RGBA{R: 20, G: 80, B: 140, A: 255})
	if err := store.InsertCuratedFrame(ctx, storage.CuratedFrameMeta{
		ID:          "contract-frame-1",
		MovieID:     movie1ID,
		FileID:      "contract-file-1",
		Title:       "Contract Frame",
		Code:        "CTR-001",
		Actors:      []string{"Merge NoConflict Source"},
		PositionSec: 12,
		CapturedAt:  time.Now().UTC().Format(time.RFC3339),
		Tags:        []string{"frame-tag"},
	}, frameBlob); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertCuratedFrame(ctx, storage.CuratedFrameMeta{
		ID:          "contract-frame-2",
		MovieID:     movie1ID,
		FileID:      "contract-file-1",
		Title:       "Contract Frame Two",
		Code:        "CTR-001",
		Actors:      []string{"Merge NoConflict Source"},
		PositionSec: 24,
		CapturedAt:  time.Now().UTC().Format(time.RFC3339),
		Tags:        []string{"frame-tag"},
	}, frameBlob); err != nil {
		t.Fatal(err)
	}

	// Seed actor pairs for merge tests: conflict & blocked (no-conflict actors were seeded via CTR-001/CTR-002).
	seedContractMovie(t, store, libraryDir, "CTR-003", "Contract Movie Three", "Studio Gamma", []string{
		"Merge Conflict Source",
		"Merge Conflict Target",
		"Merge Blocked Source",
		"Merge Blocked Target",
	}, []string{"tag-d"})
	seedContractActor(t, store, "Merge Conflict Source", "source bio", nil)
	seedContractActor(t, store, "Merge Conflict Target", "target bio", nil)
	sourceLinks := make([]string, 0, 9)
	targetLinks := make([]string, 0, 9)
	for i := 0; i < 9; i++ {
		sourceLinks = append(sourceLinks, fmt.Sprintf("https://source.example/%d", i))
		targetLinks = append(targetLinks, fmt.Sprintf("https://target.example/%d", i))
	}
	seedContractActor(t, store, "Merge Blocked Source", "", sourceLinks)
	seedContractActor(t, store, "Merge Blocked Target", "", targetLinks)

	// Seed a persisted library health repair run directly (avoids spawning background scrape tasks).
	repairID := "contract-repair-1"
	if err := store.CreateLibraryHealthRepairRun(ctx, storage.LibraryHealthRepairRun{
		RepairID:       repairID,
		TaskID:         "contract-task-1",
		Action:         "rescrape_metadata",
		CategoriesJSON: `["metadata_missing"]`,
		Status:         contracts.TaskPending,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339),
		Items: []storage.LibraryHealthRepairItem{{
			Ordinal:   0,
			FindingID: "contract-finding-1",
			Category:  "metadata_missing",
			MovieID:   movie2ID,
			Label:     "CTR-002",
			Status:    "pending",
		}},
	}); err != nil {
		t.Fatal(err)
	}

	// Populated states
	captureJSON("movies-populated", http.MethodGet, "/api/library/movies", "isMoviesPageDTO", http.StatusOK, nil)
	captureJSON("movie-detail", http.MethodGet, "/api/library/movies/"+movie1ID, "isMovieDetailDTO", http.StatusOK, nil)
	captureJSON("movie-patch", http.MethodPatch, "/api/library/movies/"+movie1ID, "isMovieDetailDTO", http.StatusOK, map[string]any{
		"isFavorite": true,
		"userRating": 4.5,
	})
	captureJSON("movie-user-cover-preview", http.MethodPost, "/api/library/movies/"+movie1ID+"/user-cover/preview", "isMovieUserCoverPreviewDTO", http.StatusOK, map[string]any{
		"canvasWidth":  200,
		"canvasHeight": 300,
		"items": []map[string]any{
			{"frameId": "contract-frame-1", "x": 0, "y": 0, "width": 100, "height": 150, "z": 1},
			{"frameId": "contract-frame-2", "x": 100, "y": 0, "width": 100, "height": 150, "z": 2},
		},
	})
	captureJSON("movie-user-cover-set", http.MethodPost, "/api/library/movies/"+movie1ID+"/user-cover", "isMovieDetailDTO", http.StatusOK, map[string]any{
		"sourceKind": "single_frame",
		"frameId":    "contract-frame-1",
		"crop":       map[string]float64{"x": 0, "y": 0, "width": 1, "height": 1},
	})
	captureJSON("movie-user-cover-restore", http.MethodDelete, "/api/library/movies/"+movie1ID+"/user-cover", "isMovieDetailDTO", http.StatusOK, nil)

	savedViewRaw := captureJSON("saved-view-create", http.MethodPost, "/api/library/saved-views", "isSavedViewDTO", http.StatusCreated, contracts.CreateSavedViewBody{
		Name: "Favorites",
		Filters: contracts.SavedViewFiltersV1{
			SchemaVersion: 1,
			Mode:          "favorites",
		},
	})
	var createdView contracts.SavedViewDTO
	if err := json.Unmarshal(savedViewRaw, &createdView); err != nil {
		t.Fatal(err)
	}
	captureJSON("saved-view-patch", http.MethodPatch, "/api/library/saved-views/"+createdView.ID, "isSavedViewDTO", http.StatusOK, map[string]any{
		"name": "Top Favorites",
	})
	captureJSON("saved-view-reorder", http.MethodPut, "/api/library/saved-views/order", "isSavedViewsDTO", http.StatusOK, contracts.ReorderSavedViewsBody{
		IDs: []string{createdView.ID},
	})

	// Actor merge preview (no-conflict, conflict, blocked), apply, and populated audits.
	noConflictRaw := captureJSON("actor-merge-preview-no-conflict", http.MethodPost, "/api/library/actors/merge-preview", "isActorMergePreviewDTO", http.StatusOK, contracts.ActorMergePreviewRequest{
		SourceName: "Merge NoConflict Source",
		TargetName: "Merge NoConflict Target",
	})
	captureJSON("actor-merge-preview-conflict", http.MethodPost, "/api/library/actors/merge-preview", "isActorMergePreviewDTO", http.StatusOK, contracts.ActorMergePreviewRequest{
		SourceName: "Merge Conflict Source",
		TargetName: "Merge Conflict Target",
	})
	captureJSON("actor-merge-preview-blocked", http.MethodPost, "/api/library/actors/merge-preview", "isActorMergePreviewDTO", http.StatusOK, contracts.ActorMergePreviewRequest{
		SourceName: "Merge Blocked Source",
		TargetName: "Merge Blocked Target",
	})
	var noConflictPreview contracts.ActorMergePreviewDTO
	if err := json.Unmarshal(noConflictRaw, &noConflictPreview); err != nil {
		t.Fatal(err)
	}
	captureJSON("actor-merge-apply", http.MethodPost, "/api/library/actors/merge", "isActorMergeAuditDTO", http.StatusOK, contracts.ApplyActorMergeRequest{
		SourceName:   noConflictPreview.Source.Name,
		TargetName:   noConflictPreview.Target.Name,
		PreviewToken: noConflictPreview.PreviewToken,
		Confirm:      true,
	})
	captureJSON("actor-merge-audits-populated", http.MethodGet, "/api/library/actors/merge-audits", "isActorMergeAuditListDTO", http.StatusOK, nil)

	captureJSON("homepage-recommendations-populated", http.MethodGet, "/api/homepage/recommendations", "isHomepageDailyRecommendationsDTO", http.StatusOK, nil)
	captureJSON("homepage-recommendations-refresh", http.MethodPost, "/api/homepage/recommendations/refresh", "isHomepageDailyRecommendationsDTO", http.StatusOK, nil)
	captureJSON("homepage-feedback-create", http.MethodPost, "/api/homepage/recommendations/feedback", "isRecommendationFeedbackDTO", http.StatusCreated, contracts.CreateRecommendationFeedbackBody{
		Action:        "less",
		TargetType:    "actor",
		TargetValue:   "Shared Actor",
		SourceMovieID: movie1ID,
	})
	captureJSON("homepage-feedback-populated", http.MethodGet, "/api/homepage/recommendations/feedback", "isRecommendationFeedbackListDTO", http.StatusOK, nil)

	captureJSON("insights-captures-populated", http.MethodGet, "/api/insights/captures?range=30d&timezone=UTC", "isCaptureInsights", http.StatusOK, nil)
	captureJSON("insights-overview-populated", http.MethodGet, "/api/insights/overview?range=30d&timezone=UTC", "isPersonalInsightsOverviewDTO", http.StatusOK, nil)
	captureJSON("insights-breakdown-populated", http.MethodGet, "/api/insights/breakdown?range=30d&timezone=UTC&dimension=actor&limit=10", "isPersonalInsightsBreakdownDTO", http.StatusOK, nil)

	captureJSON("library-health-scan-populated", http.MethodPost, "/api/library/health/scan", "isLibraryHealthReportDTO", http.StatusOK, nil)
	captureJSON("library-health-repair-get", http.MethodGet, "/api/library/health/repairs/"+repairID, "isLibraryHealthRepairDTO", http.StatusOK, nil)
	captureJSON("import-code-check-matched", http.MethodPost, "/api/import/movies/code-check", "isImportMovieCodeCheckDTO", http.StatusOK, contracts.CheckImportMovieCodesRequest{
		Names: []string{"CTR-001.mp4"},
	})

	backupPath := filepath.Join(backupDir, "contract.curated-backup")
	captureJSON("backup-create", http.MethodPost, "/api/maintenance/backups", "isBackupManifestDTO", http.StatusCreated, contracts.BackupCreateRequest{
		DestinationPath: backupPath,
	})
	captureJSON("backup-verify", http.MethodPost, "/api/maintenance/backups/verify", "isBackupVerificationDTO", http.StatusOK, contracts.BackupPathRequest{
		BackupPath: backupPath,
	})
	captureJSON("backup-preflight", http.MethodPost, "/api/maintenance/backups/preflight", "isBackupRestorePreflightDTO", http.StatusOK, contracts.BackupPathRequest{
		BackupPath: backupPath,
	})
	captureJSON("backup-latest-populated", http.MethodGet, "/api/maintenance/backups/latest", "isBackupFileSelectionDTO", http.StatusOK, nil)

	backupBytes, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatal(err)
	}
	var multipartBody bytes.Buffer
	mw := multipart.NewWriter(&multipartBody)
	part, err := mw.CreateFormFile("file", "contract.curated-backup")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(backupBytes); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	capture("backup-inspect-file", http.MethodPost, "/api/maintenance/backups/inspect-file", "isBackupFileInspectionDTO", http.StatusOK, &multipartBody, mw.FormDataContentType())

	if exportPath := os.Getenv("CURATED_EXPORT_API_CONTRACT_PATH"); exportPath != "" {
		encoded, err := json.MarshalIndent(fixtures, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exportPath, encoded, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func seedContractMovie(t *testing.T, store *storage.SQLiteStore, dir, code, title, studio string, actors, tags []string) string {
	t.Helper()
	ctx := context.Background()
	videoPath := filepath.Join(dir, code+".mp4")
	if err := os.WriteFile(videoPath, []byte("contract-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
		TaskID:   "contract-scan-" + code,
		Path:     videoPath,
		FileName: code + ".mp4",
		Number:   code,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveMovieMetadata(ctx, scraper.Metadata{
		MovieID: outcome.MovieID,
		Number:  code,
		Title:   title,
		Studio:  studio,
		Actors:  actors,
		Tags:    tags,
	}); err != nil {
		t.Fatal(err)
	}
	return outcome.MovieID
}

func seedContractActor(t *testing.T, store *storage.SQLiteStore, name, summary string, links []string) {
	t.Helper()
	ctx := context.Background()
	if err := store.UpdateActorProfile(ctx, scraper.ActorProfile{
		DisplayName: name,
		Summary:     summary,
	}); err != nil {
		t.Fatal(err)
	}
	if len(links) > 0 {
		if err := store.ReplaceActorExternalLinksByName(ctx, name, links); err != nil {
			t.Fatal(err)
		}
	}
}

func contractSolidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
