package app

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/scraper"
	"curated-backend/internal/storage"
)

type homepageRecommendationFixture struct {
	app   *App
	store *storage.SQLiteStore
}

func newHomepageRecommendationFixture(t *testing.T, movieCount int) *homepageRecommendationFixture {
	t.Helper()

	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "homepage-recommendations.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	for i := 1; i <= movieCount; i++ {
		code := testMovieCode(i)
		path := filepath.Join("D:/Media/JAV/Main", code+".mp4")

		outcome, err := store.PersistScanMovie(ctx, contracts.ScanFileResultDTO{
			TaskID:   "task-" + code,
			Path:     path,
			FileName: code + ".mp4",
			Number:   code,
		})
		if err != nil {
			t.Fatalf("PersistScanMovie(%s) error = %v", code, err)
		}
		if err := store.SaveMovieMetadata(ctx, scraper.Metadata{
			MovieID:        outcome.MovieID,
			Number:         code,
			Title:          "Movie " + code,
			Summary:        "Summary " + code,
			Studio:         "Studio A",
			Actors:         []string{"Actor A"},
			Tags:           []string{"Tag A"},
			RuntimeMinutes: 120,
			Rating:         4.5,
		}); err != nil {
			t.Fatalf("SaveMovieMetadata(%s) error = %v", code, err)
		}
	}

	return &homepageRecommendationFixture{
		app: &App{
			logger: zap.NewNop(),
			store:  store,
		},
		store: store,
	}
}

func (f *homepageRecommendationFixture) mustSaveSnapshot(t *testing.T, dateUTC string, heroMovieIDs []string, recommendationMovieIDs []string) {
	t.Helper()

	err := f.store.UpsertHomepageDailyRecommendationSnapshot(context.Background(), storage.HomepageDailyRecommendationSnapshot{
		DateUTC:                dateUTC,
		HeroMovieIDs:           heroMovieIDs,
		RecommendationMovieIDs: recommendationMovieIDs,
		GeneratedAt:            dateUTC + "T00:00:00Z",
		GenerationVersion:      "v1",
	})
	if err != nil {
		t.Fatalf("UpsertHomepageDailyRecommendationSnapshot() error = %v", err)
	}
}

func (f *homepageRecommendationFixture) mustResaveMovieMetadata(t *testing.T, movieID string, rating float64) {
	t.Helper()

	normalizedMovieID := strings.ToLower(movieID)
	if err := f.store.SaveMovieMetadata(context.Background(), scraper.Metadata{
		MovieID:        normalizedMovieID,
		Number:         strings.ToUpper(movieID),
		Title:          "Movie " + normalizedMovieID,
		Summary:        "Summary " + normalizedMovieID,
		Studio:         "Studio A",
		Actors:         []string{"Actor A"},
		Tags:           []string{"Tag A"},
		RuntimeMinutes: 120,
		Rating:         rating,
	}); err != nil {
		t.Fatalf("SaveMovieMetadata(%s) error = %v", movieID, err)
	}
}

func (f *homepageRecommendationFixture) mustResaveMovieMetadataWithProfile(
	t *testing.T,
	movieID string,
	rating float64,
	studio string,
	actors ...string,
) {
	t.Helper()

	normalizedMovieID := strings.ToLower(movieID)
	if len(actors) == 0 {
		actors = []string{"Actor A"}
	}
	if err := f.store.SaveMovieMetadata(context.Background(), scraper.Metadata{
		MovieID:        normalizedMovieID,
		Number:         strings.ToUpper(movieID),
		Title:          "Movie " + normalizedMovieID,
		Summary:        "Summary " + normalizedMovieID,
		Studio:         studio,
		Actors:         actors,
		Tags:           []string{"Tag A"},
		RuntimeMinutes: 120,
		Rating:         rating,
	}); err != nil {
		t.Fatalf("SaveMovieMetadata(%s) error = %v", movieID, err)
	}
}

func testMovieCode(i int) string {
	return fmt.Sprintf("M%02d", i)
}

func TestGenerateHomepageDailyRecommendationsAvoidsYesterdayWhenInventoryAllows(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 28)
	fixture.mustSaveSnapshot(t, "2026-04-14",
		[]string{"m01", "m02", "m03", "m04", "m05", "m06", "m07", "m08"},
		[]string{"m09", "m10", "m11", "m12", "m13", "m14"},
	)

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	got := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	disallowed := map[string]struct{}{
		"m01": {}, "m02": {}, "m03": {}, "m04": {}, "m05": {}, "m06": {}, "m07": {}, "m08": {},
		"m09": {}, "m10": {}, "m11": {}, "m12": {}, "m13": {}, "m14": {},
	}
	for _, id := range got {
		if _, ok := disallowed[id]; ok {
			t.Fatalf("today reused yesterday movie %q in %#v", id, got)
		}
	}
}

func TestGetOrCreateHomepageDailyRecommendationsRegeneratesStaleGenerationVersion(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 20)
	fixture.mustSaveSnapshot(t, "2026-04-15",
		[]string{"m01"},
		[]string{"m02"},
	)

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	if dto.GenerationVersion != homepageDailyRecommendationGenerationVersion {
		t.Fatalf("GenerationVersion = %q, want %q", dto.GenerationVersion, homepageDailyRecommendationGenerationVersion)
	}
	if len(dto.HeroMovieIDs) != 8 || len(dto.RecommendationMovieIDs) != 6 {
		t.Fatalf("stale snapshot was reused: hero=%#v recommendations=%#v", dto.HeroMovieIDs, dto.RecommendationMovieIDs)
	}
}

func TestGetOrCreateHomepageDailyRecommendationsReturnsEmptyArraysForCachedSnapshot(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 6)
	if err := fixture.store.UpsertHomepageDailyRecommendationSnapshot(ctx, storage.HomepageDailyRecommendationSnapshot{
		DateUTC:                "2026-04-15",
		HeroMovieIDs:           []string{"m01", "m02", "m03", "m04", "m05", "m06"},
		RecommendationMovieIDs: []string{},
		GeneratedAt:            "2026-04-15T00:00:00Z",
		GenerationVersion:      homepageDailyRecommendationGenerationVersion,
	}); err != nil {
		t.Fatalf("UpsertHomepageDailyRecommendationSnapshot() error = %v", err)
	}

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	if dto.RecommendationMovieIDs == nil {
		t.Fatal("RecommendationMovieIDs is nil, want empty non-nil slice")
	}
	if len(dto.RecommendationMovieIDs) != 0 {
		t.Fatalf("len(RecommendationMovieIDs) = %d, want 0", len(dto.RecommendationMovieIDs))
	}
}

func TestRegenerateHomepageDailyRecommendationsPreservesRequestedHeroMovieIDs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 28)
	preservedHeroMovieIDs := []string{"m01", "m02", "m03", "m04", "m05", "m06", "m07", "m08"}

	dto, err := fixture.app.RegenerateHomepageDailyRecommendations(ctx, "2026-04-15", contracts.HomepageDailyRecommendationsRefreshOptions{
		PreserveHeroMovieIDs: preservedHeroMovieIDs,
	})
	if err != nil {
		t.Fatalf("RegenerateHomepageDailyRecommendations() error = %v", err)
	}

	if !reflect.DeepEqual(dto.HeroMovieIDs, preservedHeroMovieIDs) {
		t.Fatalf("HeroMovieIDs = %#v, want preserved %#v", dto.HeroMovieIDs, preservedHeroMovieIDs)
	}

	snapshot, ok, err := fixture.store.GetHomepageDailyRecommendationSnapshot(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetHomepageDailyRecommendationSnapshot() error = %v", err)
	}
	if !ok {
		t.Fatal("expected persisted homepage snapshot")
	}
	if !reflect.DeepEqual(snapshot.HeroMovieIDs, preservedHeroMovieIDs) {
		t.Fatalf("persisted HeroMovieIDs = %#v, want preserved %#v", snapshot.HeroMovieIDs, preservedHeroMovieIDs)
	}
}

func TestRegenerateHomepageDailyRecommendationsRefreshesRecommendationsWhenCandidatesAreCooling(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 28)
	preservedHeroMovieIDs := []string{"m01", "m02", "m03", "m04", "m05", "m06", "m07", "m08"}
	excludedRecommendationMovieIDs := []string{"m09", "m10", "m11", "m12", "m13", "m14"}

	coolingStates := make([]storage.HomepageRecommendationState, 0, 28)
	for i := 1; i <= 28; i++ {
		coolingStates = append(coolingStates, storage.HomepageRecommendationState{
			MovieID:           strings.ToLower(testMovieCode(i)),
			LastRecommendedAt: "2026-04-15T00:00:00Z",
			RecommendCount:    1,
			SkipUntil:         "2026-04-18T00:00:00Z",
			UpdatedAt:         "2026-04-15T00:00:00Z",
		})
	}
	if err := fixture.store.UpsertHomepageRecommendationStates(ctx, coolingStates); err != nil {
		t.Fatalf("UpsertHomepageRecommendationStates() error = %v", err)
	}

	dto, err := fixture.app.RegenerateHomepageDailyRecommendations(ctx, "2026-04-15", contracts.HomepageDailyRecommendationsRefreshOptions{
		PreserveHeroMovieIDs:          preservedHeroMovieIDs,
		ExcludeRecommendationMovieIDs: excludedRecommendationMovieIDs,
	})
	if err != nil {
		t.Fatalf("RegenerateHomepageDailyRecommendations() error = %v", err)
	}

	if !reflect.DeepEqual(dto.HeroMovieIDs, preservedHeroMovieIDs) {
		t.Fatalf("HeroMovieIDs = %#v, want preserved %#v", dto.HeroMovieIDs, preservedHeroMovieIDs)
	}
	if len(dto.RecommendationMovieIDs) == 0 {
		t.Fatal("RecommendationMovieIDs is empty, want refreshed recommendations")
	}

	disallowed := make(map[string]struct{}, len(preservedHeroMovieIDs)+len(excludedRecommendationMovieIDs))
	for _, movieID := range append(append([]string{}, preservedHeroMovieIDs...), excludedRecommendationMovieIDs...) {
		disallowed[movieID] = struct{}{}
	}
	for _, movieID := range dto.RecommendationMovieIDs {
		if _, ok := disallowed[movieID]; ok {
			t.Fatalf("RecommendationMovieIDs includes disallowed movie %q in %#v", movieID, dto.RecommendationMovieIDs)
		}
	}
}

func TestGenerateHomepageDailyRecommendationsPersistsSelectedMovieState(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 20)

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	selected := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	if len(selected) != 14 {
		t.Fatalf("len(selected) = %d, want 14", len(selected))
	}

	states, err := fixture.store.ListHomepageRecommendationStates(ctx)
	if err != nil {
		t.Fatalf("ListHomepageRecommendationStates() error = %v", err)
	}
	stateByMovieID := make(map[string]storage.HomepageRecommendationState, len(states))
	for _, state := range states {
		stateByMovieID[state.MovieID] = state
	}

	for _, movieID := range selected {
		state, ok := stateByMovieID[movieID]
		if !ok {
			t.Fatalf("missing recommendation state for selected movie %q; states=%#v", movieID, states)
		}
		if state.RecommendCount != 1 {
			t.Fatalf("RecommendCount[%s] = %d, want 1", movieID, state.RecommendCount)
		}
		if state.LastRecommendedAt != "2026-04-15T00:00:00Z" {
			t.Fatalf("LastRecommendedAt[%s] = %q, want date-based timestamp", movieID, state.LastRecommendedAt)
		}
		if state.SkipUntil != "2026-04-18T00:00:00Z" {
			t.Fatalf("SkipUntil[%s] = %q, want hard cooldown from dateUTC", movieID, state.SkipUntil)
		}
		if state.UpdatedAt == "" {
			t.Fatalf("state[%s] missing UpdatedAt: %#v", movieID, state)
		}
	}
}

func TestGenerateHomepageDailyRecommendationsSkipsPersistedHardCooldownWhenInventoryAllows(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 28)

	coolingStates := make([]storage.HomepageRecommendationState, 0, 14)
	for i := 1; i <= 14; i++ {
		movieID := strings.ToLower(testMovieCode(i))
		fixture.mustResaveMovieMetadata(t, movieID, 5.0)
		coolingStates = append(coolingStates, storage.HomepageRecommendationState{
			MovieID:           movieID,
			LastRecommendedAt: "2026-04-14T00:00:00Z",
			RecommendCount:    1,
			SkipUntil:         "2026-04-18T00:00:00Z",
			UpdatedAt:         "2026-04-14T00:00:00Z",
		})
	}
	for i := 15; i <= 28; i++ {
		fixture.mustResaveMovieMetadata(t, testMovieCode(i), 4.0)
	}
	if err := fixture.store.UpsertHomepageRecommendationStates(ctx, coolingStates); err != nil {
		t.Fatalf("UpsertHomepageRecommendationStates() error = %v", err)
	}

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	coolingMovieIDs := make(map[string]struct{}, 14)
	for i := 1; i <= 14; i++ {
		coolingMovieIDs[strings.ToLower(testMovieCode(i))] = struct{}{}
	}
	all := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	if len(all) != 14 {
		t.Fatalf("len(all) = %d, want 14", len(all))
	}
	for _, movieID := range all {
		if _, ok := coolingMovieIDs[movieID]; ok {
			t.Fatalf("hard-cooling movie %q appeared in %#v", movieID, all)
		}
	}
}

func TestGenerateHomepageDailyRecommendationsBackfillsYesterdayOnlyAfterExhaustingFreshTitles(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 16)
	fixture.mustSaveSnapshot(t, "2026-04-14",
		[]string{"m01", "m02", "m03", "m04", "m05", "m06", "m07", "m08"},
		[]string{"m09", "m10", "m11", "m12", "m13", "m14"},
	)

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	all := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	if len(all) != 14 {
		t.Fatalf("len(all) = %d, want 14", len(all))
	}

	freshCount := 0
	for _, id := range all {
		if id == "m15" || id == "m16" {
			freshCount++
		}
	}
	if freshCount != 2 {
		t.Fatalf("freshCount = %d, want 2, all=%#v", freshCount, all)
	}
}

func TestGenerateHomepageDailyRecommendationsPenalizesRecentlyOverexposedTitles(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 30)

	for i := 15; i <= 20; i++ {
		fixture.mustResaveMovieMetadata(t, testMovieCode(i), 4.9)
	}
	for i := 21; i <= 30; i++ {
		fixture.mustResaveMovieMetadata(t, testMovieCode(i), 4.4)
	}

	for _, dateUTC := range []string{"2026-04-10", "2026-04-11", "2026-04-12", "2026-04-13"} {
		fixture.mustSaveSnapshot(t, dateUTC,
			[]string{"m15", "m16", "m17", "m18", "m19", "m20", "m01", "m02"},
			[]string{"m03", "m04", "m05", "m06", "m07", "m08"},
		)
	}
	fixture.mustSaveSnapshot(t, "2026-04-14",
		[]string{"m01", "m02", "m03", "m04", "m05", "m06", "m07", "m08"},
		[]string{"m09", "m10", "m11", "m12", "m13", "m14"},
	)

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	all := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	selected := make(map[string]struct{}, len(all))
	for _, id := range all {
		selected[id] = struct{}{}
	}

	for i := 21; i <= 30; i++ {
		id := strings.ToLower(testMovieCode(i))
		if _, ok := selected[id]; !ok {
			t.Fatalf("underexposed movie %q missing from %#v", id, all)
		}
	}

	overexposedCount := 0
	for i := 15; i <= 20; i++ {
		if _, ok := selected[strings.ToLower(testMovieCode(i))]; ok {
			overexposedCount++
		}
	}
	if overexposedCount != 4 {
		t.Fatalf("overexposedCount = %d, want 4, all=%#v", overexposedCount, all)
	}
}

func TestGenerateHomepageDailyRecommendationsBalancesActorsAndStudiosAcrossSlate(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 18)

	for i := 1; i <= 8; i++ {
		fixture.mustResaveMovieMetadataWithProfile(
			t,
			testMovieCode(i),
			4.9,
			"Studio Cluster",
			"Actor Cluster",
		)
	}
	for i := 9; i <= 18; i++ {
		fixture.mustResaveMovieMetadataWithProfile(
			t,
			testMovieCode(i),
			4.8,
			"Studio "+testMovieCode(i),
			"Actor "+testMovieCode(i),
		)
	}

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	all := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	selected := make(map[string]struct{}, len(all))
	for _, id := range all {
		selected[id] = struct{}{}
	}

	for i := 9; i <= 18; i++ {
		id := strings.ToLower(testMovieCode(i))
		if _, ok := selected[id]; !ok {
			t.Fatalf("diverse movie %q missing from %#v", id, all)
		}
	}

	clusterCount := 0
	for i := 1; i <= 8; i++ {
		if _, ok := selected[strings.ToLower(testMovieCode(i))]; ok {
			clusterCount++
		}
	}
	if clusterCount != 4 {
		t.Fatalf("clusterCount = %d, want 4, all=%#v", clusterCount, all)
	}
}

func TestGenerateHomepageDailyRecommendationsAvoidsLast7DaysWhenInventoryAllows(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 112)
	for i := 1; i <= 98; i++ {
		fixture.mustResaveMovieMetadata(t, testMovieCode(i), 5.0)
	}
	for i := 99; i <= 112; i++ {
		fixture.mustResaveMovieMetadata(t, testMovieCode(i), 1.0)
	}

	for offset := 1; offset <= 7; offset++ {
		dateUTC := fmt.Sprintf("2026-04-%02d", 15-offset)
		start := (offset-1)*14 + 1
		heroIDs := make([]string, 0, 8)
		recommendationIDs := make([]string, 0, 6)
		for i := 0; i < 8; i++ {
			heroIDs = append(heroIDs, strings.ToLower(testMovieCode(start+i)))
		}
		for i := 8; i < 14; i++ {
			recommendationIDs = append(recommendationIDs, strings.ToLower(testMovieCode(start+i)))
		}
		fixture.mustSaveSnapshot(t, dateUTC, heroIDs, recommendationIDs)
	}

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	recentIDs := make(map[string]struct{}, 98)
	for i := 1; i <= 98; i++ {
		recentIDs[strings.ToLower(testMovieCode(i))] = struct{}{}
	}

	all := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	if len(all) != 14 {
		t.Fatalf("len(all) = %d, want 14", len(all))
	}
	for _, id := range all {
		if _, ok := recentIDs[id]; ok {
			t.Fatalf("last-7-day movie %q reappeared in %#v", id, all)
		}
	}
}

func TestGenerateHomepageDailyRecommendationsAvoidsTwoWeekMondayRepeatWhenInventoryAllows(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 42)

	for i := 1; i <= 14; i++ {
		fixture.mustResaveMovieMetadata(t, testMovieCode(i), 5.0)
	}
	for i := 15; i <= 42; i++ {
		fixture.mustResaveMovieMetadata(t, testMovieCode(i), 4.8)
	}

	fixture.mustSaveSnapshot(t, "2026-04-13",
		[]string{"m01", "m02", "m03", "m04", "m05", "m06", "m07", "m08"},
		[]string{"m09", "m10", "m11", "m12", "m13", "m14"},
	)

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-27")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	twoWeekOldIDs := make(map[string]struct{}, 14)
	for i := 1; i <= 14; i++ {
		twoWeekOldIDs[strings.ToLower(testMovieCode(i))] = struct{}{}
	}

	all := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	if len(all) != 14 {
		t.Fatalf("len(all) = %d, want 14", len(all))
	}
	for _, id := range all {
		if _, ok := twoWeekOldIDs[id]; ok {
			t.Fatalf("two-week-old Monday movie %q reappeared in %#v", id, all)
		}
	}
}

func TestGenerateHomepageDailyRecommendationsFallsBackToShorterRecentWindow(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fixture := newHomepageRecommendationFixture(t, 35)

	groupA := []string{"m01", "m02", "m03", "m04", "m05", "m06", "m07"}
	groupB := []string{"m08", "m09", "m10", "m11", "m12", "m13", "m14"}
	groupC := []string{"m15", "m16", "m17", "m18", "m19", "m20", "m21"}
	groupD := []string{"m22", "m23", "m24", "m25", "m26", "m27", "m28"}
	groupE := []string{"m29", "m30", "m31", "m32", "m33", "m34", "m35"}

	for _, id := range groupC {
		fixture.mustResaveMovieMetadata(t, strings.ToUpper(id), 5.0)
	}
	for _, id := range append(append([]string{}, groupD...), groupE...) {
		fixture.mustResaveMovieMetadata(t, strings.ToUpper(id), 3.5)
	}

	fixture.mustSaveSnapshot(t, "2026-04-14",
		append(append([]string{}, groupA...), groupB[:1]...),
		append([]string{}, groupB[1:]...),
	)
	fixture.mustSaveSnapshot(t, "2026-04-13",
		append(append([]string{}, groupB...), groupC[:1]...),
		append([]string{}, groupC[1:]...),
	)
	fixture.mustSaveSnapshot(t, "2026-04-12",
		append(append([]string{}, groupC...), groupA[:1]...),
		append([]string{}, groupA[1:]...),
	)
	fixture.mustSaveSnapshot(t, "2026-04-11",
		append(append([]string{}, groupD...), groupA[:1]...),
		append([]string{}, groupA[1:]...),
	)
	fixture.mustSaveSnapshot(t, "2026-04-10",
		append(append([]string{}, groupD...), groupB[:1]...),
		append([]string{}, groupB[1:]...),
	)
	fixture.mustSaveSnapshot(t, "2026-04-09",
		append(append([]string{}, groupE...), groupC[:1]...),
		append([]string{}, groupC[1:]...),
	)
	fixture.mustSaveSnapshot(t, "2026-04-08",
		append(append([]string{}, groupE...), groupA[:1]...),
		append([]string{}, groupA[1:]...),
	)

	dto, err := fixture.app.GetOrCreateHomepageDailyRecommendations(ctx, "2026-04-15")
	if err != nil {
		t.Fatalf("GetOrCreateHomepageDailyRecommendations() error = %v", err)
	}

	all := append(append([]string{}, dto.HeroMovieIDs...), dto.RecommendationMovieIDs...)
	if len(all) != 14 {
		t.Fatalf("len(all) = %d, want 14", len(all))
	}

	disallowed := make(map[string]struct{}, 21)
	for _, id := range append(append([]string{}, groupA...), groupB...) {
		disallowed[id] = struct{}{}
	}
	for _, id := range groupC {
		disallowed[id] = struct{}{}
	}

	for _, id := range all {
		if _, ok := disallowed[id]; ok {
			t.Fatalf("movie from the last 3 days %q reappeared in %#v", id, all)
		}
	}
}

// TestHomepageArchiveCycle 验证整组、不足一组和尾页都能覆盖最老影片，且每天预算有界。
func TestHomepageArchiveCycle(t *testing.T) {
	for _, count := range []int{1, 2000, 2001, 7801, 20000} {
		seen := make([]bool, count)
		for day := 0; day < (count+1999)/2000; day++ {
			offset := dailyArchiveOffset(count, 2000, int64(day))
			if offset < 0 || offset+min(count, 2000) > count {
				t.Fatal(count, offset)
			}
			for i := offset; i < min(count, offset+2000); i++ {
				seen[i] = true
			}
		}
		for i, ok := range seen {
			if !ok {
				t.Fatal("missed", i, count)
			}
		}
	}
}

// TestHomepageLargePoolRotation 验证候选上限、相邻日期的覆盖和日内稳定性。
func TestHomepageLargePoolRotation(t *testing.T) {
	a := newHomepageBenchmarkApp(t, 10001, 3)
	union := make(map[string]bool)
	for _, day := range []string{"2026-12-12", "2026-12-13"} {
		rows, err := a.dailyMoviePool(t.Context(), day)
		if err != nil || len(rows) != 10000 {
			t.Fatal(len(rows), err)
		}
		seen := make(map[string]bool)
		for _, movie := range rows {
			if seen[movie.ID] {
				t.Fatal("duplicate", movie.ID)
			}
			seen[movie.ID] = true
			union[movie.ID] = true
		}
		again, err := a.dailyMoviePool(t.Context(), day)
		if err != nil || !reflect.DeepEqual(rows, again) {
			t.Fatal("unstable", day, err)
		}
	}
	if len(union) != 10001 || !union["m000001"] {
		t.Fatal("missing oldest", len(union))
	}
}
