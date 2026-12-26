package app

import (
	"context"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
	"curated-backend/internal/storagehealth"
)

type appStorageStatusProbe struct {
	results map[string]storagehealth.ProbeResult
	calls   []string
}

func (p *appStorageStatusProbe) Probe(_ context.Context, path string) (storagehealth.ProbeResult, error) {
	p.calls = append(p.calls, path)
	return p.results[path], nil
}

func newStorageStatusTestApp(t *testing.T) (*App, *storage.SQLiteStore, *appStorageStatusProbe) {
	t.Helper()
	ctx := context.Background()
	store, err := storage.NewSQLiteStore(filepath.Join(t.TempDir(), "storage-status.db"))
	if err != nil {
		t.Fatalf("NewSQLiteStore: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	probe := &appStorageStatusProbe{results: make(map[string]storagehealth.ProbeResult)}
	return &App{
		store:         store,
		storageHealth: storagehealth.NewChecker(probe, store),
	}, store, probe
}

func TestListLibraryPathStorageStatusChecksConfiguredPaths(t *testing.T) {
	ctx := context.Background()
	a, store, probe := newStorageStatusTestApp(t)
	first, err := store.AddLibraryPath(ctx, filepath.Join(t.TempDir(), "alpha"), "Alpha")
	if err != nil {
		t.Fatalf("AddLibraryPath first: %v", err)
	}
	second, err := store.AddLibraryPath(ctx, filepath.Join(t.TempDir(), "beta"), "Beta")
	if err != nil {
		t.Fatalf("AddLibraryPath second: %v", err)
	}
	probe.results[first.Path] = onlineStorageProbeResult(`E:\`, "VOL-1")
	probe.results[second.Path] = onlineStorageProbeResult(`F:\`, "VOL-2")

	got, err := a.ListLibraryPathStorageStatus(ctx)
	if err != nil {
		t.Fatalf("ListLibraryPathStorageStatus: %v", err)
	}

	if len(got.Items) != 2 {
		t.Fatalf("items = %d, want 2: %+v", len(got.Items), got.Items)
	}
	for _, item := range got.Items {
		if item.Status != contracts.LibraryPathStorageStatusOnline {
			t.Fatalf("status for %s = %q, want online", item.LibraryPathID, item.Status)
		}
	}
}

func TestCheckLibraryPathStorageStatusFiltersByID(t *testing.T) {
	ctx := context.Background()
	a, store, probe := newStorageStatusTestApp(t)
	first, err := store.AddLibraryPath(ctx, filepath.Join(t.TempDir(), "alpha"), "Alpha")
	if err != nil {
		t.Fatalf("AddLibraryPath first: %v", err)
	}
	second, err := store.AddLibraryPath(ctx, filepath.Join(t.TempDir(), "beta"), "Beta")
	if err != nil {
		t.Fatalf("AddLibraryPath second: %v", err)
	}
	probe.results[first.Path] = onlineStorageProbeResult(`E:\`, "VOL-1")
	probe.results[second.Path] = onlineStorageProbeResult(`F:\`, "VOL-2")

	got, err := a.CheckLibraryPathStorageStatus(ctx, []string{second.ID})
	if err != nil {
		t.Fatalf("CheckLibraryPathStorageStatus: %v", err)
	}

	if len(got.Items) != 1 || got.Items[0].LibraryPathID != second.ID {
		t.Fatalf("items = %+v, want only %s", got.Items, second.ID)
	}
	if len(probe.calls) != 1 || probe.calls[0] != second.Path {
		t.Fatalf("probe calls = %+v, want only %q", probe.calls, second.Path)
	}
}

func TestRebindLibraryPathStorageUpdatesBinding(t *testing.T) {
	ctx := context.Background()
	a, store, probe := newStorageStatusTestApp(t)
	path, err := store.AddLibraryPath(ctx, filepath.Join(t.TempDir(), "movies"), "Movies")
	if err != nil {
		t.Fatalf("AddLibraryPath: %v", err)
	}
	if err := store.UpsertLibraryPathStorageBinding(ctx, storagehealth.Binding{
		LibraryPathID:      path.ID,
		RootPath:           `E:\`,
		VolumeID:           "OLD-1234",
		IdentityConfidence: "high",
	}); err != nil {
		t.Fatalf("UpsertLibraryPathStorageBinding old: %v", err)
	}
	probe.results[path.Path] = onlineStorageProbeResult(`E:\`, "NEW-5678")

	got, err := a.RebindLibraryPathStorage(ctx, path.ID)
	if err != nil {
		t.Fatalf("RebindLibraryPathStorage: %v", err)
	}

	if got.Status != contracts.LibraryPathStorageStatusOnline {
		t.Fatalf("status = %q, want online", got.Status)
	}
	binding, ok, err := store.GetLibraryPathStorageBinding(ctx, path.ID)
	if err != nil {
		t.Fatalf("GetLibraryPathStorageBinding: %v", err)
	}
	if !ok || binding.VolumeID != "NEW-5678" {
		t.Fatalf("binding after rebind = %+v, ok=%v", binding, ok)
	}
}

func TestComicAndPhotoLibraryPathStorageStatusWithoutBindings(t *testing.T) {
	ctx := context.Background()
	a, store, probe := newStorageStatusTestApp(t)

	comicOnline, err := store.AddComicLibraryPath(ctx, filepath.Join(t.TempDir(), "comics-online"), "Comics Online")
	if err != nil {
		t.Fatalf("AddComicLibraryPath online: %v", err)
	}
	comicOffline, err := store.AddComicLibraryPath(ctx, filepath.Join(t.TempDir(), "comics-offline"), "Comics Offline")
	if err != nil {
		t.Fatalf("AddComicLibraryPath offline: %v", err)
	}
	photoMissing, err := store.AddPhotoLibraryPath(ctx, filepath.Join(t.TempDir(), "photos-missing"), "Photos Missing")
	if err != nil {
		t.Fatalf("AddPhotoLibraryPath missing: %v", err)
	}
	photoOnline, err := store.AddPhotoLibraryPath(ctx, filepath.Join(t.TempDir(), "photos-online"), "Photos Online")
	if err != nil {
		t.Fatalf("AddPhotoLibraryPath online: %v", err)
	}

	probe.results[comicOnline.Path] = onlineStorageProbeResult(`E:\`, "VOL-C1")
	probe.results[comicOffline.Path] = storagehealth.ProbeResult{RootPath: `F:\`, RootAvailable: false}
	probe.results[photoMissing.Path] = storagehealth.ProbeResult{RootPath: `G:\`, RootAvailable: true, PathExists: false}
	probe.results[photoOnline.Path] = onlineStorageProbeResult(`H:\`, "VOL-P1")

	comicList, err := a.ListComicLibraryPathStorageStatus(ctx)
	if err != nil {
		t.Fatalf("ListComicLibraryPathStorageStatus: %v", err)
	}
	if len(comicList.Items) != 2 {
		t.Fatalf("comic items = %d, want 2", len(comicList.Items))
	}
	comicByID := map[string]contracts.LibraryPathStorageStatusDTO{}
	for _, item := range comicList.Items {
		comicByID[item.LibraryPathID] = item
		if _, found, err := store.GetLibraryPathStorageBinding(ctx, item.LibraryPathID); err != nil || found {
			t.Fatalf("expected no binding persisted for comic path %s (found=%v err=%v)", item.LibraryPathID, found, err)
		}
	}
	if comicByID[comicOnline.ID].Status != contracts.LibraryPathStorageStatusOnline || !comicByID[comicOnline.ID].CanRescan {
		t.Fatalf("comic online = %+v", comicByID[comicOnline.ID])
	}
	if comicByID[comicOffline.ID].Status != contracts.LibraryPathStorageStatusOffline || comicByID[comicOffline.ID].CanRescan {
		t.Fatalf("comic offline = %+v", comicByID[comicOffline.ID])
	}

	photoList, err := a.ListPhotoLibraryPathStorageStatus(ctx)
	if err != nil {
		t.Fatalf("ListPhotoLibraryPathStorageStatus: %v", err)
	}
	if len(photoList.Items) != 2 {
		t.Fatalf("photo items = %d, want 2", len(photoList.Items))
	}
	photoByID := map[string]contracts.LibraryPathStorageStatusDTO{}
	for _, item := range photoList.Items {
		photoByID[item.LibraryPathID] = item
		if _, found, err := store.GetLibraryPathStorageBinding(ctx, item.LibraryPathID); err != nil || found {
			t.Fatalf("expected no binding persisted for photo path %s (found=%v err=%v)", item.LibraryPathID, found, err)
		}
	}
	if photoByID[photoMissing.ID].Status != contracts.LibraryPathStorageStatusPathMissing || photoByID[photoMissing.ID].CanRescan {
		t.Fatalf("photo missing = %+v", photoByID[photoMissing.ID])
	}
	if photoByID[photoOnline.ID].Status != contracts.LibraryPathStorageStatusOnline || !photoByID[photoOnline.ID].CanRescan {
		t.Fatalf("photo online = %+v", photoByID[photoOnline.ID])
	}

	probe.calls = nil
	filteredComic, err := a.CheckComicLibraryPathStorageStatus(ctx, []string{comicOffline.ID})
	if err != nil {
		t.Fatalf("CheckComicLibraryPathStorageStatus: %v", err)
	}
	if len(filteredComic.Items) != 1 || filteredComic.Items[0].LibraryPathID != comicOffline.ID {
		t.Fatalf("filtered comic = %+v", filteredComic.Items)
	}
	if len(probe.calls) != 1 || probe.calls[0] != comicOffline.Path {
		t.Fatalf("probe calls = %+v, want only %q", probe.calls, comicOffline.Path)
	}

	probe.calls = nil
	filteredPhoto, err := a.CheckPhotoLibraryPathStorageStatus(ctx, []string{photoOnline.ID})
	if err != nil {
		t.Fatalf("CheckPhotoLibraryPathStorageStatus: %v", err)
	}
	if len(filteredPhoto.Items) != 1 || filteredPhoto.Items[0].LibraryPathID != photoOnline.ID {
		t.Fatalf("filtered photo = %+v", filteredPhoto.Items)
	}
	if len(probe.calls) != 1 || probe.calls[0] != photoOnline.Path {
		t.Fatalf("probe calls = %+v, want only %q", probe.calls, photoOnline.Path)
	}
}

func onlineStorageProbeResult(root string, volumeID string) storagehealth.ProbeResult {
	return storagehealth.ProbeResult{
		RootPath:           root,
		RootAvailable:      true,
		PathExists:         true,
		PathIsDir:          true,
		PathReadable:       true,
		VolumeID:           volumeID,
		VolumeLabel:        "CURATED",
		FileSystem:         "NTFS",
		DriveType:          "removable",
		IdentityConfidence: "high",
	}
}
