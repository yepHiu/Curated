package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/contracts"
	"curated-backend/internal/diskutil"
	"curated-backend/internal/storage"
)

const (
	importCopyBufferSize          = 4 * 1024 * 1024
	importTaskSnapshotMinBytes    = 64 * 1024 * 1024
	importTaskSnapshotMinInterval = time.Second
)

// Handler holds all HTTP handler dependencies and implements the API route handlers.
func (h *Handler) handleImportMovies(w http.ResponseWriter, r *http.Request) {
	timing := newImportTiming("multipart")
	if r.Method != http.MethodPost {
		writeAppError(w, http.StatusMethodNotAllowed, contracts.ErrorCodeBadRequest, "method not allowed")
		return
	}
	if h.store == nil || h.tasks == nil {
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "movie import runtime not available")
		return
	}

	targetID := h.defaultImportLibraryPathID()
	if targetID == "" {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeImportTargetNotConfigured, "default import library path is not configured")
		return
	}
	target, err := h.store.GetLibraryPath(r.Context(), targetID)
	if err != nil {
		if errors.Is(err, storage.ErrLibraryPathNotFound) {
			writeAppError(w, http.StatusNotFound, contracts.ErrorCodeImportTargetUnavailable, "default import library path was not found")
			return
		}
		if h.logger != nil {
			h.logger.Warn("load default import library path failed", zap.Error(err), zap.String("libraryPathId", targetID))
		}
		writeAppError(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "failed to load default import library path")
		return
	}
	targetRoot := filepath.Clean(strings.TrimSpace(target.Path))
	if targetRoot == "" || targetRoot == "." {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeImportTargetUnavailable, "default import library path is invalid")
		return
	}
	if stat, err := os.Stat(targetRoot); err != nil || !stat.IsDir() {
		writeAppError(w, http.StatusNotFound, contracts.ErrorCodeImportTargetUnavailable, "default import library path is unavailable")
		return
	}

	reader, err := r.MultipartReader()
	if err != nil {
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "multipart form data is required")
		return
	}

	task := h.tasks.CreateContext(r.Context(), contracts.TaskTypeImportMovies, map[string]any{
		"targetLibraryPathId": target.ID,
		"targetPath":          targetRoot,
		"stage":               "copying",
		"completedFiles":      0,
		"failedFiles":         0,
	})
	task = h.tasks.Start(task.TaskID, "Importing movies")
	h.saveTaskSnapshot(r.Context(), task)
	throttle := newImportProgressThrottle(time.Now())

	var (
		totalFiles      int
		completedFiles  int
		failedFiles     int
		copiedBytes     int64
		declaredBytes   int64
		pendingRelPath  string
		errorItems      []map[string]any
		published       []string
		lastCurrentName string
	)

	defer func() {
		timing.outcome = task.Status
		timing.bytes = copiedBytes
		timing.log(h.logger, task.Type, task.TaskID)
	}()

	progressPatch := func(extra map[string]any) map[string]any {
		patch := map[string]any{
			"targetLibraryPathId": target.ID,
			"targetPath":          targetRoot,
			"stage":               "copying",
			"totalFiles":          totalFiles,
			"completedFiles":      completedFiles,
			"failedFiles":         failedFiles,
			"copiedBytes":         copiedBytes,
			"totalBytes":          declaredBytes,
			"currentFileName":     lastCurrentName,
			"errorItems":          errorItems,
		}
		for k, v := range extra {
			patch[k] = v
		}
		return patch
	}

	interrupted := false
	for {
		part, err := reader.NextPart()
		// Only a clean final boundary returns bare EOF. A truncated stream can wrap EOF.
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(published) > 0 {
				interrupted = true
				break
			}
			task = h.tasks.ProgressWithMetadata(task.TaskID, task.Progress, "Failed to read import payload", progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeImportSourceUnavailable, "failed to read import payload")
			h.saveTaskSnapshot(r.Context(), task)
			writeJSON(w, http.StatusAccepted, task)
			return
		}

		formName := part.FormName()
		fileName := strings.TrimSpace(part.FileName())
		if fileName == "" {
			value, _ := io.ReadAll(io.LimitReader(part, 64*1024))
			switch formName {
			case "relativePath":
				pendingRelPath = strings.TrimSpace(string(value))
			case "totalBytes":
				if n, err := strconv.ParseInt(strings.TrimSpace(string(value)), 10, 64); err == nil && n > 0 {
					declaredBytes = n
					if totalFiles == 0 {
						if err := ensureImportDiskSpace(targetRoot, declaredBytes); err != nil {
							task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeImportNotEnoughSpace, "not enough disk space on the default import path")
							h.saveTaskSnapshot(r.Context(), task)
							writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeImportNotEnoughSpace, "not enough disk space on the default import path")
							return
						}
					}
				}
			}
			_ = part.Close()
			continue
		}

		totalFiles++
		lastCurrentName = fileName
		relPath := sanitizeImportRelativePath(pendingRelPath, fileName)
		pendingRelPath = ""
		if !isSupportedImportVideoPath(relPath) {
			failedFiles++
			errorItems = append(errorItems, importErrorItem(fileName, contracts.ErrorCodeImportSourceUnavailable, "unsupported video file type"))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Skipped unsupported file "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		destPath, err := importDestinationPath(targetRoot, relPath)
		if err != nil {
			failedFiles++
			errorItems = append(errorItems, importErrorItem(fileName, contracts.ErrorCodeImportSourceUnavailable, "invalid destination path"))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Skipped invalid path "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		if _, err := os.Stat(destPath); err == nil {
			failedFiles++
			errorItems = append(errorItems, importErrorItem(fileName, contracts.ErrorCodeImportConflict, "target file already exists"))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Skipped existing file "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to prepare "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			_, _ = io.Copy(io.Discard, part)
			_ = part.Close()
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to prepare "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}

		tempPath := destPath + "." + task.TaskID + ".tmp"
		start := time.Now()
		n, err := copyImportPartToFile(tempPath, part, func(delta int64) {
			copiedBytes += delta
			publish, save := throttle.due(time.Now(), copiedBytes)
			if !publish {
				return
			}
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Copying "+fileName, progressPatch(nil))
			if save {
				h.saveTaskSnapshot(r.Context(), task)
			}
		})
		timing.copyTime += time.Since(start)
		_ = part.Close()
		if err != nil {
			_ = os.Remove(tempPath)
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to copy "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}
		start = time.Now()
		// 预览后目标可能已被其他任务占用，普通上传也要排他发布。
		err = h.publishImport("scan.library", destPath, func() error {
			return commitMovieImportStagingFile(r.Context(), tempPath, destPath)
		})
		timing.publish += time.Since(start)
		if err != nil {
			_ = os.Remove(tempPath)
			copiedBytes -= n
			if copiedBytes < 0 {
				copiedBytes = 0
			}
			failedFiles++
			code := classifyImportCopyError(err)
			errorItems = append(errorItems, importErrorItem(fileName, code, err.Error()))
			task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Failed to finish "+fileName, progressPatch(nil))
			h.saveTaskSnapshot(r.Context(), task)
			continue
		}
		completedFiles++
		published = append(published, destPath)
		task = h.tasks.ProgressWithMetadata(task.TaskID, importProgressPercent(copiedBytes, declaredBytes), "Copied "+fileName, progressPatch(nil))
		h.saveTaskSnapshot(r.Context(), task)
	}

	finalPatch := progressPatch(map[string]any{"stage": "completed"})
	if totalFiles == 0 {
		finalPatch["stage"] = "failed"
		task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "No movie files were provided", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeBadRequest, "no movie files were provided")
		h.saveTaskSnapshot(r.Context(), task)
		writeAppError(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "no movie files were provided")
		return
	}

	batch := contracts.ImportScan{Type: "scan.library", ImportTaskID: task.TaskID, LibraryID: target.ID, Root: targetRoot, Files: published}
	scanErr := h.queueMultipartScan(r.Context(), batch, finalPatch, &timing)
	if interrupted {
		task = h.interruptedImport(r.Context(), task.TaskID, finalPatch)
		writeJSON(w, http.StatusAccepted, task)
		return
	}
	if scanErr != nil && failedFiles == 0 {
		finalPatch["stage"] = "partial_failed"
		task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "Movies copied, but scan could not start", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		task = h.tasks.PartialFail(task.TaskID, contracts.ErrorCodeImportScanFailed, "movies copied, but scan could not start", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		writeJSON(w, http.StatusAccepted, task)
		return
	}

	if failedFiles > 0 {
		finalPatch["stage"] = "partial_failed"
		if completedFiles == 0 {
			finalPatch["stage"] = "failed"
			task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "Movie import failed", finalPatch)
			h.saveTaskSnapshot(r.Context(), task)
			task = h.tasks.Fail(task.TaskID, contracts.ErrorCodeImportCopyFailed, "movie import failed")
			h.saveTaskSnapshot(r.Context(), task)
			writeJSON(w, http.StatusAccepted, task)
			return
		}
		task = h.tasks.PartialFail(task.TaskID, contracts.ErrorCodeImportCopyFailed, "movie import partially completed", finalPatch)
		h.saveTaskSnapshot(r.Context(), task)
		writeJSON(w, http.StatusAccepted, task)
		return
	}

	task = h.tasks.ProgressWithMetadata(task.TaskID, 100, "Movie import completed", finalPatch)
	h.saveTaskSnapshot(r.Context(), task)
	task = h.tasks.Complete(task.TaskID, "Movie import completed")
	h.saveTaskSnapshot(r.Context(), task)
	writeJSON(w, http.StatusAccepted, task)
}

func (h *Handler) defaultImportLibraryPathID() string {
	if h.defaultImportLibraryPathCtl != nil {
		return strings.TrimSpace(h.defaultImportLibraryPathCtl.DefaultImportLibraryPathID())
	}
	return strings.TrimSpace(h.cfg.DefaultImportLibraryPathID)
}

func (h *Handler) saveTaskSnapshot(ctx context.Context, task contracts.TaskDTO) {
	if h.store == nil {
		return
	}
	if err := h.store.SaveTask(ctx, task); err != nil && h.logger != nil {
		h.logger.Warn("save task snapshot failed", zap.Error(err), zap.String("taskId", task.TaskID))
	}
}

type importProgressThrottle struct {
	progress *importTaskSnapshotThrottle
	snapshot *importTaskSnapshotThrottle
}

func newImportProgressThrottle(start time.Time) importProgressThrottle {
	return importProgressThrottle{
		progress: newImportTaskSnapshotThrottle(start, 200*time.Millisecond, 8<<20),
		snapshot: newImportTaskSnapshotThrottle(start, importTaskSnapshotMinInterval, importTaskSnapshotMinBytes),
	}
}

// A due snapshot needs fresh metadata even if progress was just published.
// File results and terminal states bypass both throttles.
func (t importProgressThrottle) due(now time.Time, copiedBytes int64) (publish, save bool) {
	save = t.snapshot.ShouldSave(now, copiedBytes, false)
	return t.progress.ShouldSave(now, copiedBytes, save), save
}

type importTaskSnapshotThrottle struct {
	lastSavedAt    time.Time
	lastSavedBytes int64
	minInterval    time.Duration
	minBytes       int64
}

func newImportTaskSnapshotThrottle(start time.Time, minInterval time.Duration, minBytes int64) *importTaskSnapshotThrottle {
	return &importTaskSnapshotThrottle{
		lastSavedAt: start,
		minInterval: minInterval,
		minBytes:    minBytes,
	}
}

func (t *importTaskSnapshotThrottle) ShouldSave(now time.Time, copiedBytes int64, force bool) bool {
	if force {
		t.markSaved(now, copiedBytes)
		return true
	}
	if t.minBytes > 0 && copiedBytes-t.lastSavedBytes >= t.minBytes {
		t.markSaved(now, copiedBytes)
		return true
	}
	if t.minInterval > 0 && now.Sub(t.lastSavedAt) >= t.minInterval {
		t.markSaved(now, copiedBytes)
		return true
	}
	return false
}

func (t *importTaskSnapshotThrottle) markSaved(now time.Time, copiedBytes int64) {
	t.lastSavedAt = now
	t.lastSavedBytes = copiedBytes
}

func mergeTaskMetadata(current map[string]any, patch map[string]any) map[string]any {
	if current == nil && patch == nil {
		return nil
	}
	out := make(map[string]any, len(current)+len(patch))
	for k, v := range current {
		out[k] = v
	}
	for k, v := range patch {
		out[k] = v
	}
	return out
}

func importErrorItem(fileName, code, message string) map[string]any {
	return map[string]any{
		"fileName": fileName,
		"code":     code,
		"message":  message,
	}
}

func sanitizeImportRelativePath(relativePath string, fallbackFileName string) string {
	raw := strings.TrimSpace(relativePath)
	if raw == "" {
		raw = strings.TrimSpace(fallbackFileName)
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	parts := strings.Split(raw, "/")
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		part = sanitizeImportPathSegment(part)
		if part == "" || part == "." || part == ".." {
			continue
		}
		clean = append(clean, part)
	}
	if len(clean) == 0 {
		name := sanitizeImportPathSegment(filepath.Base(strings.TrimSpace(fallbackFileName)))
		if name == "" {
			name = "movie"
		}
		clean = append(clean, name)
	}
	return filepath.Join(clean...)
}

func sanitizeImportPathSegment(segment string) string {
	segment = strings.TrimSpace(segment)
	segment = filepath.Base(segment)
	segment = strings.TrimSpace(segment)
	if segment == "" || segment == "." || segment == ".." {
		return ""
	}
	replacer := strings.NewReplacer(
		"<", "_",
		">", "_",
		":", "_",
		`"`, "_",
		"|", "_",
		"?", "_",
		"*", "_",
	)
	segment = replacer.Replace(segment)
	segment = strings.Map(func(r rune) rune {
		if r < 32 {
			return '_'
		}
		return r
	}, segment)
	return strings.Trim(segment, " .")
}

func importDestinationPath(root string, relativePath string) (string, error) {
	root = filepath.Clean(root)
	dest := filepath.Clean(filepath.Join(root, relativePath))
	rel, err := filepath.Rel(root, dest)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("destination escapes import root")
	}
	return dest, nil
}

func isSupportedImportVideoPath(path string) bool {
	return contracts.IsSupportedVideoExtension(filepath.Ext(strings.TrimSpace(path)))
}

// importDiskSpaceMarginBytes keeps a safety buffer on top of the declared import
// payload so a copy does not fill the target volume to the last byte.
const importDiskSpaceMarginBytes = 512 * 1024 * 1024

var errImportNotEnoughSpace = errors.New("target volume does not have enough free space for the import payload")

// ensureImportDiskSpace returns errImportNotEnoughSpace when targetRoot cannot
// hold requiredBytes plus the safety margin. The probe is advisory: on lookup
// failure the import proceeds and still relies on write-time error classification.
func ensureImportDiskSpace(targetRoot string, requiredBytes int64) error {
	if requiredBytes <= 0 {
		return nil
	}
	available, err := diskutil.AvailableDiskBytes(targetRoot)
	if err != nil {
		return nil
	}
	need := uint64(requiredBytes)
	if need > available || available-need < importDiskSpaceMarginBytes {
		return errImportNotEnoughSpace
	}
	return nil
}

// Each copy owns its buffer until the final read or write has returned.
var importCopyBuffers = sync.Pool{New: func() any { return new([importCopyBufferSize]byte) }}

func copyImportPartToFile(tempPath string, src io.Reader, onProgress func(delta int64)) (int64, error) {
	dst, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer func() { _ = dst.Close() }()

	buf := importCopyBuffers.Get().(*[importCopyBufferSize]byte)
	defer importCopyBuffers.Put(buf)
	var copied int64
	for {
		nr, er := src.Read(buf[:])
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw > 0 {
				copied += int64(nw)
				if onProgress != nil {
					onProgress(int64(nw))
				}
			}
			if ew != nil {
				return copied, ew
			}
			if nw != nr {
				return copied, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				break
			}
			return copied, er
		}
	}
	if err := dst.Sync(); err != nil {
		return copied, err
	}
	return copied, nil
}

func importProgressPercent(copiedBytes int64, declaredTotalBytes int64) int {
	if declaredTotalBytes <= 0 {
		return 0
	}
	p := int((float64(copiedBytes) / float64(declaredTotalBytes)) * 100)
	if p < 0 {
		return 0
	}
	if p > 99 {
		return 99
	}
	return p
}

func classifyImportCopyError(err error) string {
	if err == nil {
		return contracts.ErrorCodeImportCopyFailed
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "no space left") || strings.Contains(msg, "not enough space") || strings.Contains(msg, "disk full") {
		return contracts.ErrorCodeImportNotEnoughSpace
	}
	return contracts.ErrorCodeImportCopyFailed
}
