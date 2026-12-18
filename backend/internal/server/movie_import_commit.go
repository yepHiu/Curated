package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

const publishedMovieUpload = "files_published"

func (h *Handler) replayMovieUpload(w http.ResponseWriter, r *http.Request, commit bool) {
	if h.store != nil {
		result, err := h.store.MovieUploadReceipt(r.Context(), strings.TrimSpace(r.PathValue("uploadId")), "", h.importUploads.currentTime())
		if err == nil {
			if commit {
				writeJSON(w, http.StatusAccepted, result.Task)
			} else {
				writeJSON(w, http.StatusOK, result)
			}
			return
		}
		if !errors.Is(err, storage.ErrMovieImportUploadNotFound) {
			writeAppError(w, 500, contracts.ErrorCodeImportUploadPersistFailed, "failed to read upload result")
			return
		}
	}
	writeAppError(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "upload session not found")
}

func (h *Handler) resumeMovieCommits() {
	s := h.importUploads
	s.mu.RLock()
	var pending []*movieImportUploadSession
	for _, session := range s.sessions {
		if session.state == movieImportUploadStateCommitting && session.recoveryStatus == movieImportUploadRecoveryReady {
			pending = append(pending, session)
		}
	}
	s.mu.RUnlock()
	for _, session := range pending {
		session.commitActive = true
		s.commits.Go(func() { h.runMovieCommit(session, newImportTiming("commit")) })
	}
}

func (h *Handler) handleCommitMovieImportUpload(w http.ResponseWriter, r *http.Request) {
	s, ok := h.importUploads.get(strings.TrimSpace(r.PathValue("uploadId")))
	if !ok {
		h.replayMovieUpload(w, r, true)
		return
	}
	timing := newImportTiming("commit")
	s.mu.Lock()
	if err := s.waitForWrites(r.Context(), nil); err != nil {
		s.mu.Unlock()
		writeAppError(w, http.StatusRequestTimeout, contracts.ErrorCodeImportCancelled, "commit interrupted")
		return
	}
	timing.lockWait = time.Since(timing.started)
	timing.bytes = s.totalBytes
	reject := func(status int, code, message string) {
		id := s.taskID
		s.mu.Unlock()
		timing.log(h.logger, contracts.TaskTypeImportMovies, id)
		writeAppError(w, status, code, message)
	}
	if s.commitActive || s.state == movieImportUploadStateCommitted {
		task := h.uploadTaskSnapshot(s)
		s.mu.Unlock()
		writeJSON(w, http.StatusAccepted, task)
		return
	}
	if s.recoveryStatus != movieImportUploadRecoveryReady {
		_ = h.importUploads.refreshUnavailable(r.Context(), s)
	}
	if s.state != movieImportUploadStateUploading && s.state != movieImportUploadStateCommitting {
		reject(409, contracts.ErrorCodeConflict, "upload session cannot be committed")
		return
	}
	if s.recoveryStatus != movieImportUploadRecoveryReady {
		reject(409, contracts.ErrorCodeImportTargetUnavailable, s.recoveryError)
		return
	}
	for _, file := range s.files {
		if file.bytesReceived != file.size {
			reject(400, contracts.ErrorCodeBadRequest, "upload is incomplete")
			return
		}
	}
	if s.state == movieImportUploadStateUploading {
		// Check late conflicts before accepting a commit. All slow publication I/O
		// runs under the server lifetime after the intent is persisted.
		for _, file := range s.files {
			if _, err := os.Lstat(file.finalPath); err == nil {
				reject(409, contracts.ErrorCodeImportConflict, "target file already exists")
				return
			} else if !errors.Is(err, os.ErrNotExist) {
				reject(500, classifyImportCopyError(err), "failed to inspect import destination")
				return
			}
		}
		now := h.importUploads.currentTime()
		expiry := now.Add(h.importUploads.activeTTL)
		if err := h.store.TransitionMovieImportUploadState(r.Context(), s.uploadID, []string{movieImportUploadStateUploading}, movieImportUploadStateCommitting, now, formatUploadRuntimeTime(expiry), "", "", ""); err != nil {
			reject(500, contracts.ErrorCodeImportUploadPersistFailed, "failed to persist upload commit state")
			return
		}
		s.state = movieImportUploadStateCommitting
		s.updatedAt = now
		s.expiresAt = expiry
	}
	s.commitActive = true
	task := recoveredMovieImportUploadTask(s)
	h.tasks.Restore(task)
	s.mu.Unlock()
	if r.URL.Query().Get("async") == "1" {
		h.importUploads.commits.Go(func() { h.runMovieCommit(s, timing) })
		writeJSON(w, http.StatusAccepted, task)
		return
	}
	// Legacy callers expect the terminal result in the original response.
	result := h.runMovieCommit(s, timing)
	if result.Status == contracts.TaskFailed {
		status := 500
		if result.ErrorCode == contracts.ErrorCodeImportConflict {
			status = 409
		}
		writeAppError(w, status, result.ErrorCode, result.ErrorMessage)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) runMovieCommit(s *movieImportUploadSession, timing importTiming) contracts.TaskDTO {
	ctx := h.runtimeContext
	if ctx == nil {
		ctx = context.Background()
	}
	timing.bytes = s.totalBytes
	defer timing.log(h.logger, contracts.TaskTypeImportMovies, s.taskID)
	fail := func(code, msg string, err error) contracts.TaskDTO {
		if h.logger != nil {
			h.logger.Warn(msg, zap.String("taskId", s.taskID), zap.Error(err))
		}
		task := h.tasks.Fail(s.taskID, code, msg)
		h.saveTaskSnapshot(ctx, task)
		s.mu.Lock()
		s.commitActive = false
		s.mu.Unlock()
		return task
	}
	batch := contracts.ImportScan{Type: "scan.library", ImportTaskID: s.taskID, LibraryID: s.targetLibraryPathID, Root: s.targetRoot}
	for _, id := range s.fileOrder {
		file := *s.files[id]
		batch.Files = append(batch.Files, file.finalPath)
		if s.published {
			continue
		}
		if err := ctx.Err(); err != nil {
			return fail(contracts.ErrorCodeImportCancelled, "commit interrupted", err)
		}
		start := time.Now()
		err := h.commitMovieImportUploadFile(ctx, s, &file)
		timing.publish += time.Since(start)
		if err != nil {
			code := classifyImportCopyError(err)
			if errors.Is(err, os.ErrExist) {
				code = contracts.ErrorCodeImportConflict
			}
			return fail(code, "failed to publish uploaded file", err)
		}
		s.mu.Lock()
		s.files[id].state = file.state
		s.files[id].committedAt = file.committedAt
		s.mu.Unlock()
	}
	// The organizer can move files immediately after enqueue. Record this point
	// before handoff so recovery never tries to republish those original paths.
	if !s.published {
		if err := h.store.TransitionMovieImportUploadState(ctx, s.uploadID, []string{movieImportUploadStateCommitting}, movieImportUploadStateCommitting, h.importUploads.currentTime(), formatUploadRuntimeTime(s.expiresAt), "", publishedMovieUpload, ""); err != nil {
			return fail(contracts.ErrorCodeImportUploadPersistFailed, "failed to checkpoint published files", err)
		}
		s.published = true
	}
	start := time.Now()
	scan, err := h.scanPublished(ctx, batch)
	timing.scanStart = time.Since(start)
	timing.scanTaskID = scan.TaskID
	now := h.importUploads.currentTime()
	cleanup := now.Add(h.importUploads.terminalCleanupDelay)
	task := h.uploadTaskSnapshot(s)
	task.Metadata = s.taskMetadata("completed")
	task.Metadata["uploadSessionState"] = movieImportUploadStateCommitted
	task.Status = contracts.TaskCompleted
	task.Progress = 100
	task.Message = "Movie import completed"
	task.FinishedAt = formatUploadRuntimeTime(now)
	if err != nil {
		task.Status = contracts.TaskPartialFailed
		task.ErrorCode = contracts.ErrorCodeImportScanFailed
		task.ErrorMessage = "movies uploaded, but scan could not start"
		task.Message = task.ErrorMessage
		task.Metadata["scanError"] = err.Error()
	} else if scan.TaskID != "" {
		task.Metadata["scanTaskId"] = scan.TaskID
	}
	result := contracts.MovieImportUploadDTO{UploadID: s.uploadID, TargetPath: s.targetRoot, ChunkSize: s.chunkSize, BytesReceived: s.bytesReceived, TotalBytes: s.totalBytes, State: movieImportUploadStateCommitted, Files: []contracts.MovieImportUploadFileDTO{}, Task: task}
	if err := h.store.CompleteMovieUpload(ctx, result, now, cleanup, now.Add(24*time.Hour)); err != nil {
		return fail(contracts.ErrorCodeImportUploadPersistFailed, "failed to finalize uploaded files", err)
	}
	s.mu.Lock()
	s.state = movieImportUploadStateCommitted
	s.commitActive = false
	s.updatedAt = now
	if task.Status == contracts.TaskPartialFailed {
		task = h.tasks.PartialFail(s.taskID, task.ErrorCode, task.Message, task.Metadata)
	} else {
		h.tasks.ProgressWithMetadata(s.taskID, 100, task.Message, task.Metadata)
		task = h.tasks.Complete(s.taskID, task.Message)
	}
	candidate := s.cleanupCandidate(formatUploadRuntimeTime(cleanup))
	s.mu.Unlock()
	h.saveTaskSnapshot(ctx, task)
	h.importUploads.delete(s.uploadID)
	if err := h.importUploads.cleanupPersistedSession(ctx, candidate, "session_committed"); err != nil && h.logger != nil {
		h.logger.Warn("defer committed upload cleanup to janitor", zap.String("uploadId", s.uploadID), zap.Error(err))
	}
	timing.outcome = task.Status
	return task
}

// WaitForMovieCommits drains background work after HTTP requests have stopped.
func (h *Handler) WaitForMovieCommits() {
	h.importUploads.commits.Wait()
}
