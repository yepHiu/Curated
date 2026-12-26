// Package assets downloads and caches remote images (cover, thumb, previews, actor avatars).
package assets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"curated-backend/internal/browserheaders"
	"curated-backend/internal/proxyenv"
	"curated-backend/internal/scraper"
)

// DownloadedAsset describes a single downloaded asset with its local path.
type DownloadedAsset struct {
	Type       string
	SourceURL  string
	LocalPath  string
	HTTPStatus int
}

// ImageFetchOptions carries optional request parameters for image downloads.
type ImageFetchOptions struct {
	Referer string
}

type avatarFlightCall struct {
	done       chan struct{}
	cancel     context.CancelFunc
	waiters    int
	httpStatus int
	err        error
}

// Service downloads and caches remote assets with controlled concurrency and body size limits.
type Service struct {
	logger          *zap.Logger
	cacheDir        string
	client          *http.Client
	maxConcurrent   int
	downloadSem     chan struct{}
	maxResponseBody int64
	flightMu        sync.Mutex
	avatarFlight    map[string]*avatarFlightCall
}

// NewService creates an asset downloader. Pass 0 for maxConcurrentDownloads to default to 3,
// and 0 for maxResponseBodyMB to default to 50 MiB per response.
func NewService(logger *zap.Logger, cacheDir string, requestTimeout time.Duration, maxConcurrentDownloads int, maxResponseBodyMB int) *Service {
	if requestTimeout <= 0 {
		requestTimeout = 30 * time.Second
	}
	if maxConcurrentDownloads <= 0 {
		maxConcurrentDownloads = 3
	}
	maxBytes := int64(maxResponseBodyMB) * 1024 * 1024
	if maxBytes <= 0 {
		maxBytes = 50 * 1024 * 1024
	}

	return &Service{
		logger:   logger,
		cacheDir: cacheDir,
		client: &http.Client{
			Timeout:   requestTimeout,
			Transport: proxyenv.DynamicTransport(),
		},
		maxConcurrent:   maxConcurrentDownloads,
		downloadSem:     make(chan struct{}, maxConcurrentDownloads),
		maxResponseBody: maxBytes,
		avatarFlight:    make(map[string]*avatarFlightCall),
	}
}

// DownloadAll downloads cover, thumb and preview images into the cache directory for a movie.
func (s *Service) DownloadAll(ctx context.Context, metadata scraper.Metadata) ([]DownloadedAsset, error) {
	destDir := filepath.Join(s.cacheDir, metadata.MovieID)
	return s.DownloadAllTo(ctx, metadata, destDir)
}

// DownloadAllTo downloads cover, thumb, and preview images into destDir (e.g. library番号 folder).
// Duplicate URLs within the same batch (e.g. cover == thumb or repeated previews) are downloaded once and copied locally.
func (s *Service) DownloadAllTo(ctx context.Context, metadata scraper.Metadata, destDir string) ([]DownloadedAsset, error) {
	specs := make([]DownloadedAsset, 0, 2+len(metadata.PreviewImages))
	if coverURL := strings.TrimSpace(metadata.CoverURL); coverURL != "" {
		specs = append(specs, DownloadedAsset{Type: "cover", SourceURL: coverURL})
	}
	if thumbURL := strings.TrimSpace(metadata.ThumbURL); thumbURL != "" {
		specs = append(specs, DownloadedAsset{Type: "thumb", SourceURL: thumbURL})
	}
	seenPreview := make(map[string]struct{}, len(metadata.PreviewImages))
	for _, rawPreviewURL := range metadata.PreviewImages {
		previewURL := strings.TrimSpace(rawPreviewURL)
		if previewURL == "" {
			continue
		}
		if _, dup := seenPreview[previewURL]; dup {
			continue
		}
		seenPreview[previewURL] = struct{}{}
		specs = append(specs, DownloadedAsset{Type: "preview_image", SourceURL: previewURL})
	}

	if len(specs) == 0 {
		return nil, nil
	}
	priority := make([]DownloadedAsset, 0, 2)
	previews := make([]DownloadedAsset, 0, len(specs))
	for _, spec := range specs {
		if spec.Type == "preview_image" {
			previews = append(previews, spec)
			continue
		}
		priority = append(priority, spec)
	}
	downloadedByURL := make(map[string]string, len(specs))
	// 封面和缩略图先占用进程级名额，避免同一批预览图挤掉海报。
	downloaded, err := s.downloadBatch(ctx, destDir, metadata.Number, priority, downloadedByURL)
	if err != nil {
		return nil, err
	}
	rest, err := s.downloadBatch(ctx, destDir, metadata.Number, previews, downloadedByURL)
	if err != nil {
		return nil, err
	}
	return append(downloaded, rest...), nil
}

// downloadBatch 下载一批图片。并发名额来自 Service，而不是这次调用自己的信号量。
// 同批或前序阶段已下载的相同 SourceURL 直接本地原子复制，避免重复 HTTP 请求。
func (s *Service) downloadBatch(ctx context.Context, destDir, number string, specs []DownloadedAsset, downloadedByURL map[string]string) ([]DownloadedAsset, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	type plannedItem struct {
		index int
		seq   int
		spec  DownloadedAsset
	}
	results := make([]DownloadedAsset, len(specs))
	errs := make([]error, len(specs))
	var toFetch []plannedItem
	var toCopy []plannedItem
	queuedURL := make(map[string]struct{}, len(specs))
	previewIndex := 0
	for i, spec := range specs {
		seq := i + 1
		if spec.Type == "preview_image" {
			previewIndex++
			seq = previewIndex
		}
		item := plannedItem{index: i, seq: seq, spec: spec}
		if _, exists := downloadedByURL[spec.SourceURL]; exists {
			toCopy = append(toCopy, item)
			continue
		}
		if _, queued := queuedURL[spec.SourceURL]; queued {
			toCopy = append(toCopy, item)
			continue
		}
		queuedURL[spec.SourceURL] = struct{}{}
		toFetch = append(toFetch, item)
	}

	var wg sync.WaitGroup
	for _, item := range toFetch {
		wg.Add(1)
		go func(item plannedItem) {
			defer wg.Done()
			localPath, err := s.downloadOne(ctx, destDir, number, item.spec.Type, item.seq, item.spec.SourceURL)
			if err != nil {
				errs[item.index] = err
				return
			}
			item.spec.LocalPath = localPath
			results[item.index] = item.spec
		}(item)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	for _, item := range toFetch {
		res := results[item.index]
		if res.LocalPath != "" {
			downloadedByURL[res.SourceURL] = res.LocalPath
		}
	}
	for _, item := range toCopy {
		srcPath := downloadedByURL[item.spec.SourceURL]
		if srcPath == "" {
			continue
		}
		if err := os.MkdirAll(destDir, 0o755); err != nil {
			return nil, err
		}
		dstPath := filepath.Join(destDir, buildFileName(item.spec.Type, item.seq, item.spec.SourceURL))
		if srcPath != dstPath {
			if err := copyFileAtomically(srcPath, dstPath); err != nil {
				return nil, err
			}
		}
		item.spec.LocalPath = dstPath
		results[item.index] = item.spec
	}
	out := make([]DownloadedAsset, 0, len(results))
	for _, result := range results {
		if result.LocalPath != "" {
			out = append(out, result)
		}
	}
	return out, nil
}

// acquireDownload 等待进程级下载名额；取消时不再占住槽位。
func (s *Service) acquireDownload(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case s.downloadSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// releaseDownload 归还一个下载名额。
func (s *Service) releaseDownload() {
	<-s.downloadSem
}

func (s *Service) downloadOne(ctx context.Context, destDir, number, assetType string, sequence int, sourceURL string) (string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}

	fileName := buildFileName(assetType, sequence, sourceURL)
	localPath := filepath.Join(destDir, fileName)

	// Previews: stable names (preview-01.jpg, …); skip re-download when we already have bytes
	// so rescrapes stay cheap. Cover/thumb always re-fetch so poster matches new source_url.
	if assetType == "preview_image" {
		if info, err := os.Stat(localPath); err == nil && info.Size() > 0 {
			return localPath, nil
		}
	}
	if err := s.acquireDownload(ctx); err != nil {
		return "", err
	}
	defer s.releaseDownload()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", browserheaders.UserAgentChrome120)
	request.Header.Set("Accept", browserheaders.AcceptLikeChrome)

	response, err := s.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("unexpected asset response status %d for %s", response.StatusCode, sourceURL)
	}
	if !looksLikeImageContentType(response.Header.Get("Content-Type")) {
		return "", fmt.Errorf("unexpected asset content type %q for %s", response.Header.Get("Content-Type"), sourceURL)
	}

	tmpFile, err := os.CreateTemp(destDir, ".asset-dl-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	limited := http.MaxBytesReader(nil, response.Body, s.maxResponseBody)
	if _, err := io.Copy(tmpFile, limited); err != nil {
		_ = tmpFile.Close()
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return "", fmt.Errorf("asset response exceeds max size (%d bytes) for %s", s.maxResponseBody, sourceURL)
		}
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		return "", err
	}

	if err := replaceFileAtomically(tmpPath, localPath); err != nil {
		return "", err
	}
	cleanupTmp = false

	s.logger.Info("asset downloaded",
		zap.String("destDir", destDir),
		zap.String("number", number),
		zap.String("type", assetType),
		zap.String("localPath", localPath),
	)
	return localPath, nil
}

// DownloadActorAvatar downloads an actor avatar image and caches it locally.
func (s *Service) DownloadActorAvatar(ctx context.Context, actorName, sourceURL string, opts ImageFetchOptions) (string, int, error) {
	destDir := filepath.Join(s.cacheDir, "actors")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", 0, err
	}
	ext := inferExt(sourceURL)
	if ext == "" {
		ext = ".jpg"
	}
	safeName := sanitizeFileName(actorName)
	if safeName == "" {
		safeName = "actor"
	}
	localPath := filepath.Join(destDir, safeName+ext)
	httpStatus, err := s.downloadWithHeaders(ctx, sourceURL, localPath, opts)
	if err != nil {
		return "", httpStatus, err
	}
	return localPath, httpStatus, nil
}

// FetchRemoteImage fetches a remote image and returns the response without saving to disk.
func (s *Service) FetchRemoteImage(ctx context.Context, sourceURL string, opts ImageFetchOptions) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserheaders.UserAgentChrome120)
	req.Header.Set("Accept", browserheaders.AcceptLikeChrome)
	if v := strings.TrimSpace(opts.Referer); v != "" {
		req.Header.Set("Referer", v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp, fmt.Errorf("unexpected asset response status %d for %s", resp.StatusCode, sourceURL)
	}
	if !looksLikeImageContentType(resp.Header.Get("Content-Type")) {
		return resp, fmt.Errorf("unexpected asset content type %q for %s", resp.Header.Get("Content-Type"), sourceURL)
	}
	return resp, nil
}

func (s *Service) downloadWithHeaders(ctx context.Context, sourceURL, localPath string, opts ImageFetchOptions) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	flightKey := localPath + "\x00" + sourceURL
	s.flightMu.Lock()
	if s.avatarFlight == nil {
		s.avatarFlight = make(map[string]*avatarFlightCall)
	}
	if call, exists := s.avatarFlight[flightKey]; exists {
		call.waiters++
		s.flightMu.Unlock()
		select {
		case <-call.done:
			return call.httpStatus, call.err
		case <-ctx.Done():
			s.releaseAvatarFlightWaiter(flightKey, call)
			return 0, ctx.Err()
		}
	}
	flightCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	call := &avatarFlightCall{done: make(chan struct{}), cancel: cancel, waiters: 1}
	s.avatarFlight[flightKey] = call
	s.flightMu.Unlock()

	go func() {
		defer cancel()
		status, err := s.downloadWithHeadersDirect(flightCtx, sourceURL, localPath, opts)
		s.flightMu.Lock()
		if s.avatarFlight[flightKey] == call {
			delete(s.avatarFlight, flightKey)
		}
		call.httpStatus = status
		call.err = err
		close(call.done)
		s.flightMu.Unlock()
	}()

	select {
	case <-call.done:
		return call.httpStatus, call.err
	case <-ctx.Done():
		s.releaseAvatarFlightWaiter(flightKey, call)
		return 0, ctx.Err()
	}
}

func (s *Service) releaseAvatarFlightWaiter(flightKey string, call *avatarFlightCall) {
	s.flightMu.Lock()
	call.waiters--
	shouldCancel := call.waiters == 0 && s.avatarFlight[flightKey] == call
	if shouldCancel {
		delete(s.avatarFlight, flightKey)
	}
	s.flightMu.Unlock()
	if shouldCancel {
		call.cancel()
	}
}

func (s *Service) downloadWithHeadersDirect(ctx context.Context, sourceURL, localPath string, opts ImageFetchOptions) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("User-Agent", browserheaders.UserAgentChrome120)
	request.Header.Set("Accept", browserheaders.AcceptLikeChrome)
	if v := strings.TrimSpace(opts.Referer); v != "" {
		request.Header.Set("Referer", v)
	}
	if err := s.acquireDownload(ctx); err != nil {
		return 0, err
	}
	defer s.releaseDownload()
	response, err := s.client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return response.StatusCode, fmt.Errorf("unexpected asset response status %d for %s", response.StatusCode, sourceURL)
	}
	if !looksLikeImageContentType(response.Header.Get("Content-Type")) {
		return response.StatusCode, fmt.Errorf("unexpected asset content type %q for %s", response.Header.Get("Content-Type"), sourceURL)
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(localPath), ".asset-dl-*")
	if err != nil {
		return response.StatusCode, err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	limited := http.MaxBytesReader(nil, response.Body, s.maxResponseBody)
	written, err := io.Copy(tmpFile, limited)
	if err != nil {
		_ = tmpFile.Close()
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return response.StatusCode, fmt.Errorf("asset response exceeds max size (%d bytes) for %s", s.maxResponseBody, sourceURL)
		}
		return response.StatusCode, err
	}
	if written < 64 {
		_ = tmpFile.Close()
		return response.StatusCode, fmt.Errorf("asset response too small (%d bytes) for %s", written, sourceURL)
	}
	if err := tmpFile.Close(); err != nil {
		return response.StatusCode, err
	}
	if err := replaceFileAtomically(tmpPath, localPath); err != nil {
		return response.StatusCode, err
	}
	cleanupTmp = false
	return response.StatusCode, nil
}

// replaceFileAtomically moves tmpPath to finalPath. On failure, finalPath is left unchanged
// (so a partial download never truncates an existing good file).
func replaceFileAtomically(tmpPath, finalPath string) error {
	if err := os.Rename(tmpPath, finalPath); err == nil {
		return nil
	}
	if err := os.Remove(finalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace asset file: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return fmt.Errorf("replace asset file: %w", err)
	}
	return nil
}

func copyFileAtomically(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	tmpFile, err := os.CreateTemp(filepath.Dir(dstPath), ".asset-cp-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.Copy(tmpFile, src); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := replaceFileAtomically(tmpPath, dstPath); err != nil {
		return err
	}
	cleanupTmp = false
	return nil
}

func buildFileName(assetType string, sequence int, sourceURL string) string {
	ext := inferExt(sourceURL)
	switch assetType {
	case "cover":
		return "cover" + ext
	case "thumb":
		return "thumb" + ext
	default:
		return fmt.Sprintf("preview-%02d%s", sequence, ext)
	}
}

func inferExt(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err == nil {
		ext := strings.ToLower(path.Ext(parsed.Path))
		if ext != "" && len(ext) <= 5 {
			return ext
		}
	}
	return ".jpg"
}

func sanitizeFileName(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	replacer := strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	return replacer.Replace(v)
}

func looksLikeImageContentType(v string) bool {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(v))
	if err != nil {
		mediaType = strings.TrimSpace(v)
	}
	return strings.HasPrefix(strings.ToLower(mediaType), "image/")
}
