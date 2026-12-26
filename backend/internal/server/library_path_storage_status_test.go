package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap"

	"curated-backend/internal/config"
	"curated-backend/internal/contracts"
)

type stubLibraryPathStorageStatusProvider struct {
	checkIDs []string
}

func (p *stubLibraryPathStorageStatusProvider) ListLibraryPathStorageStatus(ctx context.Context) (contracts.LibraryPathStorageStatusListDTO, error) {
	_ = ctx
	return contracts.LibraryPathStorageStatusListDTO{
		Items: []contracts.LibraryPathStorageStatusDTO{{
			LibraryPathID: "library-1",
			Path:          `E:\Movies`,
			Title:         "External HDD",
			Status:        contracts.LibraryPathStorageStatusOffline,
			Message:       "storage root is not available",
			CheckedAt:     "2026-05-11T00:00:00Z",
			RootPath:      `E:\`,
			DriveType:     "removable",
			CanRescan:     false,
			CanImport:     false,
		}},
	}, nil
}

func (p *stubLibraryPathStorageStatusProvider) CheckLibraryPathStorageStatus(ctx context.Context, ids []string) (contracts.LibraryPathStorageStatusListDTO, error) {
	_ = ctx
	p.checkIDs = append([]string(nil), ids...)
	return contracts.LibraryPathStorageStatusListDTO{
		Items: []contracts.LibraryPathStorageStatusDTO{{
			LibraryPathID: "library-2",
			Path:          `F:\Movies`,
			Title:         "Vault",
			Status:        contracts.LibraryPathStorageStatusOnline,
			Message:       "Storage path is online.",
			CheckedAt:     "2026-05-11T00:00:01Z",
			RootPath:      `F:\`,
			CanRescan:     true,
			CanImport:     true,
		}},
	}, nil
}

func (p *stubLibraryPathStorageStatusProvider) RebindLibraryPathStorage(ctx context.Context, id string) (contracts.LibraryPathStorageStatusDTO, error) {
	_ = ctx
	return contracts.LibraryPathStorageStatusDTO{
		LibraryPathID: id,
		Path:          `F:\Movies`,
		Title:         "Vault",
		Status:        contracts.LibraryPathStorageStatusOnline,
		Message:       "Storage path is online.",
		CheckedAt:     "2026-05-11T00:00:02Z",
		RootPath:      `F:\`,
		CanRescan:     true,
		CanImport:     true,
	}, nil
}

func TestHandleGetLibraryPathStorageStatus(t *testing.T) {
	t.Parallel()

	h := NewHandler(Deps{
		Cfg:                              config.Default(),
		Logger:                           zap.NewNop(),
		LibraryPathStorageStatusProvider: &stubLibraryPathStorageStatusProvider{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/library/paths/storage-status", http.NoBody)
	req.Host = "127.0.0.1:8080"
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	var dto contracts.LibraryPathStorageStatusListDTO
	if err := json.NewDecoder(rr.Body).Decode(&dto); err != nil {
		t.Fatal(err)
	}
	if len(dto.Items) != 1 || dto.Items[0].Status != contracts.LibraryPathStorageStatusOffline {
		t.Fatalf("dto = %+v", dto)
	}
}

func TestHandleCheckLibraryPathStorageStatus(t *testing.T) {
	t.Parallel()

	provider := &stubLibraryPathStorageStatusProvider{}
	h := NewHandler(Deps{
		Cfg:                              config.Default(),
		Logger:                           zap.NewNop(),
		LibraryPathStorageStatusProvider: provider,
	})

	body := []byte(`{"libraryPathIds":["library-2"]}`)
	req := httptest.NewRequest(http.MethodPost, "/api/library/paths/storage-status/check", bytes.NewReader(body))
	req.Host = "127.0.0.1:8080"
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if len(provider.checkIDs) != 1 || provider.checkIDs[0] != "library-2" {
		t.Fatalf("checkIDs = %#v", provider.checkIDs)
	}
}

func TestHandleRebindLibraryPathStorage(t *testing.T) {
	t.Parallel()

	h := NewHandler(Deps{
		Cfg:                              config.Default(),
		Logger:                           zap.NewNop(),
		LibraryPathStorageStatusProvider: &stubLibraryPathStorageStatusProvider{},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/library/paths/library-2/storage-binding/rebind", http.NoBody)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Host = "127.0.0.1:8080"
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	var dto contracts.LibraryPathStorageStatusDTO
	if err := json.NewDecoder(rr.Body).Decode(&dto); err != nil {
		t.Fatal(err)
	}
	if dto.LibraryPathID != "library-2" || dto.Status != contracts.LibraryPathStorageStatusOnline {
		t.Fatalf("dto = %+v", dto)
	}
}

type stubComicStorageStatusProvider struct {
	checkIDs []string
}

func (p *stubComicStorageStatusProvider) ListComicLibraryPathStorageStatus(context.Context) (contracts.LibraryPathStorageStatusListDTO, error) {
	return contracts.LibraryPathStorageStatusListDTO{
		Items: []contracts.LibraryPathStorageStatusDTO{{
			LibraryPathID: "comic-library-1",
			Path:          `E:\Comics`,
			Title:         "Comics HDD",
			Status:        contracts.LibraryPathStorageStatusOffline,
			Message:       "offline",
			CheckedAt:     "2026-12-25T00:00:00Z",
			CanRescan:     false,
			CanImport:     false,
		}},
	}, nil
}

func (p *stubComicStorageStatusProvider) CheckComicLibraryPathStorageStatus(_ context.Context, ids []string) (contracts.LibraryPathStorageStatusListDTO, error) {
	p.checkIDs = append([]string(nil), ids...)
	return contracts.LibraryPathStorageStatusListDTO{
		Items: []contracts.LibraryPathStorageStatusDTO{{
			LibraryPathID: "comic-library-2",
			Path:          `F:\Comics`,
			Title:         "Comics SSD",
			Status:        contracts.LibraryPathStorageStatusOnline,
			Message:       "online",
			CheckedAt:     "2026-12-25T00:00:01Z",
			CanRescan:     true,
			CanImport:     true,
		}},
	}, nil
}

type stubPhotoStorageStatusProvider struct {
	checkIDs []string
}

func (p *stubPhotoStorageStatusProvider) ListPhotoLibraryPathStorageStatus(context.Context) (contracts.LibraryPathStorageStatusListDTO, error) {
	return contracts.LibraryPathStorageStatusListDTO{
		Items: []contracts.LibraryPathStorageStatusDTO{{
			LibraryPathID: "photo-library-1",
			Path:          `E:\Photos`,
			Title:         "Photos HDD",
			Status:        contracts.LibraryPathStorageStatusPathMissing,
			Message:       "missing",
			CheckedAt:     "2026-12-25T00:00:00Z",
			CanRescan:     false,
			CanImport:     false,
		}},
	}, nil
}

func (p *stubPhotoStorageStatusProvider) CheckPhotoLibraryPathStorageStatus(_ context.Context, ids []string) (contracts.LibraryPathStorageStatusListDTO, error) {
	p.checkIDs = append([]string(nil), ids...)
	return contracts.LibraryPathStorageStatusListDTO{
		Items: []contracts.LibraryPathStorageStatusDTO{{
			LibraryPathID: "photo-library-2",
			Path:          `F:\Photos`,
			Title:         "Photos SSD",
			Status:        contracts.LibraryPathStorageStatusOnline,
			Message:       "online",
			CheckedAt:     "2026-12-25T00:00:01Z",
			CanRescan:     true,
			CanImport:     true,
		}},
	}, nil
}

func TestHandleComicAndPhotoLibraryPathStorageStatus(t *testing.T) {
	t.Parallel()

	comicProvider := &stubComicStorageStatusProvider{}
	photoProvider := &stubPhotoStorageStatusProvider{}
	h := NewHandler(Deps{
		Cfg:                                   config.Default(),
		Logger:                                zap.NewNop(),
		ComicLibraryPathStorageStatusProvider: comicProvider,
		PhotoLibraryPathStorageStatusProvider: photoProvider,
	})
	routes := h.Routes()

	for _, tc := range []struct {
		method     string
		target     string
		body       string
		wantID     string
		wantStatus contracts.LibraryPathStorageStatus
	}{
		{http.MethodGet, "/api/library/comics/paths/storage-status", "", "comic-library-1", contracts.LibraryPathStorageStatusOffline},
		{http.MethodPost, "/api/library/comics/paths/storage-status/check", `{"libraryPathIds":["comic-library-2"]}`, "comic-library-2", contracts.LibraryPathStorageStatusOnline},
		{http.MethodGet, "/api/library/photos/paths/storage-status", "", "photo-library-1", contracts.LibraryPathStorageStatusPathMissing},
		{http.MethodPost, "/api/library/photos/paths/storage-status/check", `{"libraryPathIds":["photo-library-2"]}`, "photo-library-2", contracts.LibraryPathStorageStatusOnline},
	} {
		req := httptest.NewRequest(tc.method, tc.target, bytes.NewBufferString(tc.body))
		req.Host = "127.0.0.1:8080"
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("%s %s status = %d body=%s", tc.method, tc.target, rr.Code, rr.Body.String())
		}
		var dto contracts.LibraryPathStorageStatusListDTO
		if err := json.NewDecoder(rr.Body).Decode(&dto); err != nil {
			t.Fatal(err)
		}
		if len(dto.Items) != 1 || dto.Items[0].LibraryPathID != tc.wantID || dto.Items[0].Status != tc.wantStatus {
			t.Fatalf("%s %s dto = %+v", tc.method, tc.target, dto)
		}
	}

	if len(comicProvider.checkIDs) != 1 || comicProvider.checkIDs[0] != "comic-library-2" {
		t.Fatalf("comic checkIDs = %#v", comicProvider.checkIDs)
	}
	if len(photoProvider.checkIDs) != 1 || photoProvider.checkIDs[0] != "photo-library-2" {
		t.Fatalf("photo checkIDs = %#v", photoProvider.checkIDs)
	}
}
