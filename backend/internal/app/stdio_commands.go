package app

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/version"
)

// Run reads JSONL commands from input, dispatches them, and writes responses to output (stdio mode).
func (a *App) Run(ctx context.Context, input io.Reader, output io.Writer) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return err
			}
			return nil
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var command contracts.Command
		if err := json.Unmarshal([]byte(line), &command); err != nil {
			if writeErr := a.writeResponse(output, contracts.Response{
				Kind:      "response",
				ID:        "",
				OK:        false,
				Error:     badRequest("invalid command json", map[string]any{"cause": err.Error()}),
				Timestamp: nowUTC(),
			}); writeErr != nil {
				return writeErr
			}
			continue
		}

		if err := a.handleCommand(ctx, output, command); err != nil {
			return err
		}
	}
}

func (a *App) handleCommand(ctx context.Context, output io.Writer, command contracts.Command) error {
	a.logger.Info("handling command", zap.String("command", command.Type), zap.String("commandId", command.ID))

	switch command.Type {
	case contracts.CommandSystemHealth:
		return a.respondOK(output, command.ID, contracts.HealthDTO{
			Name:             version.BackendName(),
			Version:          version.ProductVersion(),
			BuildStamp:       version.Stamp(),
			Channel:          version.Channel,
			InstallerVersion: version.PackageVersion(),
			Transport:        "stdio-jsonl",
			DatabasePath:     a.cfg.DatabasePath,
		})

	case contracts.CommandLibraryList:
		var request contracts.ListMoviesRequest
		if err := decodePayload(command.Payload, &request); err != nil {
			return a.respondError(output, command.ID, badRequest("invalid library.list payload", map[string]any{"cause": err.Error()}))
		}

		result, err := a.store.ListMovies(ctx, request)
		if err != nil {
			return a.respondError(output, command.ID, internalError("failed to list movies", map[string]any{"cause": err.Error()}))
		}
		return a.respondOK(output, command.ID, result)

	case contracts.CommandLibraryDetail:
		var request contracts.GetMovieDetailRequest
		if err := decodePayload(command.Payload, &request); err != nil {
			return a.respondError(output, command.ID, badRequest("invalid library.detail payload", map[string]any{"cause": err.Error()}))
		}
		if request.MovieID == "" {
			return a.respondError(output, command.ID, badRequest("movieId is required", nil))
		}

		movie, err := a.store.GetMovieDetail(ctx, request.MovieID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return a.respondError(output, command.ID, notFound("movie was not found", map[string]any{"movieId": request.MovieID}))
			}
			return a.respondError(output, command.ID, internalError("failed to load movie", map[string]any{"movieId": request.MovieID}))
		}

		return a.respondOK(output, command.ID, movie)

	case contracts.CommandSettingsGet:
		libraryPaths, err := a.store.ListLibraryPaths(ctx)
		if err != nil {
			return a.respondError(output, command.ID, internalError("failed to list library paths", map[string]any{"cause": err.Error()}))
		}

		comicPaths, err := a.store.ListComicLibraryPaths(ctx)
		if err != nil {
			return a.respondError(output, command.ID, internalError("failed to list comic paths", map[string]any{"cause": err.Error()}))
		}
		photoPaths, err := a.store.ListPhotoLibraryPaths(ctx)
		if err != nil {
			return a.respondError(output, command.ID, internalError("failed to list photo paths", map[string]any{"cause": err.Error()}))
		}
		p := a.Proxy()
		settings := contracts.SettingsDTO{
			LibraryPaths:                    libraryPaths,
			DefaultImportLibraryPathID:      a.DefaultImportLibraryPathID(),
			ComicLibraryEnabled:             len(comicPaths) > 0,
			AutoComicLibraryWatch:           a.AutoComicLibraryWatch(),
			ComicLibraryPaths:               comicPaths,
			DefaultComicImportLibraryPathID: a.DefaultComicImportLibraryPathID(),
			ComicReader:                     a.ComicReaderSettings(),
			ComicCache:                      a.ComicCacheSettings(),
			PhotoLibraryEnabled:             len(photoPaths) > 0,
			AutoPhotoLibraryWatch:           a.AutoPhotoLibraryWatch(),
			PhotoLibraryPaths:               photoPaths,
			DefaultPhotoImportLibraryPathID: a.DefaultPhotoImportLibraryPathID(),
			PhotoViewer:                     a.PhotoViewerSettings(),
			PhotoCache:                      a.PhotoCacheSettings(),
			Player:                          a.PlayerSettings(),
			OrganizeLibrary:                 a.OrganizeLibrary(),
			AutoLibraryWatch:                a.AutoLibraryWatch(),
			AutoActorProfileScrape:          a.AutoActorProfileScrape(),
			AutoDownloadUpdates:             a.AutoDownloadUpdates(),
			LANEnabled:                      a.LANEnabled(),
			BrowserPluginEnabled:            a.BrowserPluginEnabled(),
			LANListening:                    a.LANListening(),
			LANAccessURLs:                   a.LANAccessURLs(),
			CuratedFrameExportFormat:        a.CuratedFrameExportFormat(),
			MetadataMovieProvider:           a.MetadataMovieProvider(),
			SpecialistMetadataUnavailable:   a.scraper == nil,
			MetadataMovieProviders:          a.ListMetadataMovieProviders(),
			MetadataMovieProviderChain:      a.MetadataMovieProviderChain(),
			MetadataMovieScrapeMode:         a.MetadataMovieScrapeMode(),
			Proxy: contracts.ProxySettingsDTO{
				Enabled:  p.Enabled,
				URL:      p.URL,
				Username: p.Username,
				Password: p.Password,
			},
			BackendLog: a.BackendLogSettings(),
		}
		return a.respondOK(output, command.ID, settings)

	case contracts.CommandScanStart:
		var request contracts.StartScanRequest
		if err := decodePayload(command.Payload, &request); err != nil {
			return a.respondError(output, command.ID, badRequest("invalid scan.start payload", map[string]any{"cause": err.Error()}))
		}

		task, err := a.startLibraryScan(ctx, output, request.Paths, nil)
		if err != nil {
			if errors.Is(err, contracts.ErrScanAlreadyRunning) {
				return a.respondError(output, command.ID, &contracts.AppError{
					Code:      contracts.ErrorCodeConflict,
					Message:   "scan already in progress",
					Retryable: false,
				})
			}
			return a.respondError(output, command.ID, internalError("failed to start scan", map[string]any{"cause": err.Error()}))
		}

		if err := a.emitEvent(output, contracts.EventTaskStarted, contracts.TaskEventDTO{Task: task}); err != nil {
			return err
		}
		if err := a.emitEvent(output, contracts.EventScanStarted, contracts.TaskEventDTO{Task: task}); err != nil {
			return err
		}

		return a.respondOK(output, command.ID, task)

	case contracts.CommandScanStatus:
		var request contracts.GetTaskStatusRequest
		if err := decodePayload(command.Payload, &request); err != nil {
			return a.respondError(output, command.ID, badRequest("invalid scan.status payload", map[string]any{"cause": err.Error()}))
		}
		if request.TaskID == "" {
			return a.respondError(output, command.ID, badRequest("taskId is required", nil))
		}

		task, ok := a.tasks.Get(request.TaskID)
		if !ok {
			return a.respondError(output, command.ID, notFound("scan task was not found", map[string]any{"taskId": request.TaskID}))
		}

		return a.respondOK(output, command.ID, task)

	default:
		return a.respondError(output, command.ID, &contracts.AppError{
			Code:      contracts.ErrorCodeUnsupported,
			Message:   "unsupported command",
			Retryable: false,
			Details: map[string]any{
				"command": command.Type,
			},
		})
	}
}

func (a *App) respondOK(output io.Writer, id string, data any) error {
	return a.writeResponse(output, contracts.Response{
		Kind:      "response",
		ID:        id,
		OK:        true,
		Data:      data,
		Timestamp: nowUTC(),
	})
}

func (a *App) respondError(output io.Writer, id string, appErr *contracts.AppError) error {
	return a.writeResponse(output, contracts.Response{
		Kind:      "response",
		ID:        id,
		OK:        false,
		Error:     appErr,
		Timestamp: nowUTC(),
	})
}

func (a *App) emitEvent(output io.Writer, eventType string, payload any) error {
	return a.writeEvent(output, contracts.Event{
		Kind:      "event",
		Type:      eventType,
		Payload:   payload,
		Timestamp: nowUTC(),
	})
}

func (a *App) writeResponse(output io.Writer, response contracts.Response) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	return json.NewEncoder(output).Encode(response)
}

func (a *App) writeEvent(output io.Writer, event contracts.Event) error {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	return json.NewEncoder(output).Encode(event)
}

func decodePayload(payload json.RawMessage, target any) error {
	if len(payload) == 0 {
		return nil
	}
	return json.Unmarshal(payload, target)
}

func badRequest(message string, details map[string]any) *contracts.AppError {
	return &contracts.AppError{
		Code:      contracts.ErrorCodeBadRequest,
		Message:   message,
		Retryable: false,
		Details:   details,
	}
}

func notFound(message string, details map[string]any) *contracts.AppError {
	return &contracts.AppError{
		Code:      contracts.ErrorCodeNotFound,
		Message:   message,
		Retryable: false,
		Details:   details,
	}
}

func internalError(message string, details map[string]any) *contracts.AppError {
	return &contracts.AppError{
		Code:      contracts.ErrorCodeInternal,
		Message:   message,
		Retryable: true,
		Details:   details,
	}
}
