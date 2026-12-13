// Package localmedia indexes existing videos without invoking providers,
// legacy organization, image caches or the shared task feed.
package localmedia

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"curated-backend/internal/contracts"
	"curated-backend/internal/librarywatch"
	"curated-backend/internal/storage"
	"curated-backend/internal/tasks"
)

type Service struct {
	ctx           context.Context
	store         *storage.SQLiteStore
	tasks         *tasks.Manager
	watcher       *librarywatch.Watcher
	mu            sync.Mutex
	policy        sync.RWMutex
	changed       map[string]int64
	active        map[string]string
	pending       map[string]bool
	lookups       map[string]context.CancelFunc
	fetchWikidata wikidataLookup
}

func New(ctx context.Context, store *storage.SQLiteStore) *Service {
	s := &Service{
		ctx: ctx, store: store, tasks: tasks.NewManager(),
		active: map[string]string{}, pending: map[string]bool{}, changed: map[string]int64{},
		lookups: map[string]context.CancelFunc{}, fetchWikidata: lookupWikidata,
	}
	if ctx == nil {
		s.ctx = context.Background()
		return s
	}
	watcher, err := librarywatch.New(librarywatch.Options{Enabled: true, Lister: s, Queue: s})
	if err == nil {
		s.watcher = watcher
		go watcher.Run(ctx)
	}
	return s
}

// A committed policy change fences in-flight scans before their next sidecar
// read. The storage revision check independently fences the final write.
func (s *Service) Save(ctx context.Context, id string, input contracts.LocalLibraryInput) (string, error) {
	s.policy.Lock()
	defer s.policy.Unlock()
	saved, err := s.store.SaveLocalLibrary(ctx, id, input)
	if err == nil {
		s.policyChanged(saved)
	}
	return saved, err
}
func (s *Service) Delete(ctx context.Context, id string) error {
	s.policy.Lock()
	defer s.policy.Unlock()
	err := s.store.DeleteLocalLibrary(ctx, id)
	if err == nil {
		s.policyChanged(id)
	}
	return err
}

func (s *Service) Reload() {
	if s.watcher != nil {
		_ = s.watcher.Reload(s.ctx)
	}
}
func (s *Service) ListLibraryPathStrings(ctx context.Context) ([]string, error) {
	libs, err := s.store.LocalLibraries(ctx)
	if err != nil {
		return nil, err
	}
	var roots []string
	for _, lib := range libs {
		if lib.AutoScan {
			roots = append(roots, lib.Roots...)
		}
	}
	return roots, nil
}
func (s *Service) EnqueueLibraryWatchScanRoots(roots []string) {
	libs, err := s.store.LocalLibraries(s.ctx)
	if err != nil {
		return
	}
	for _, lib := range libs {
		if lib.AutoScan && slices.ContainsFunc(roots, func(path string) bool { return slices.Contains(lib.Roots, path) }) {
			_, _ = s.start(lib, true)
		}
	}
}

func (s *Service) Start(ctx context.Context, id string) (contracts.TaskDTO, error) {
	libs, err := s.store.LocalLibraries(ctx)
	if err != nil {
		return contracts.TaskDTO{}, err
	}
	for _, lib := range libs {
		if lib.ID == id {
			if lib.AutoScan {
				// A manual rescan also reattaches watchers to reconnected roots.
				s.Reload()
			}
			return s.start(lib, false)
		}
	}
	return contracts.TaskDTO{}, sql.ErrNoRows
}
func (s *Service) start(lib contracts.LocalLibrary, watch bool) (contracts.TaskDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return contracts.TaskDTO{}, err
	}
	if existing := s.active[lib.ID]; existing != "" {
		if watch {
			s.pending[lib.ID] = true
		}
		task, _ := s.tasks.Get(existing)
		return task, nil
	}
	task := s.tasks.Create("scan.local", map[string]any{"libraryId": lib.ID, "watch": watch})
	task = s.tasks.Start(task.TaskID, "Indexing local video files")
	s.active[lib.ID] = task.TaskID
	go func() {
		err := s.scan(lib)
		s.mu.Lock()
		delete(s.active, lib.ID)
		pending := s.pending[lib.ID]
		delete(s.pending, lib.ID)
		if errors.Is(err, errPartialScan) {
			s.tasks.PartialFail(task.TaskID, contracts.ErrorCodeNotFound, "Skipped offline directories or replaced files with user data.", nil)
		} else if err != nil {
			s.tasks.Fail(task.TaskID, contracts.ErrorCodeInternal, "Local scan failed. Check directories and retry.")
		} else {
			s.tasks.Complete(task.TaskID, "Local index updated")
		}
		s.mu.Unlock()
		if pending {
			s.EnqueueLibraryWatchScanRoots(lib.Roots)
		}
	}()
	return task, nil
}
func (s *Service) Task(id, taskID string) (contracts.TaskDTO, bool) {
	task, ok := s.tasks.Get(taskID)
	return task, ok && task.Metadata["libraryId"] == id
}

var yearSuffix = regexp.MustCompile(`^(.+?)\s+\(((?:19|20)[0-9]{2})\)$`)

var errPartialScan = errors.New("some local roots are offline")

func (s *Service) scan(lib contracts.LocalLibrary) error {
	s.policy.RLock()
	epoch := s.changed[lib.ID]
	valid, err := s.store.LocalRevisionCurrent(s.ctx, lib.ID, lib.Revision)
	s.policy.RUnlock()
	if err != nil {
		return err
	}
	if !valid {
		return storage.ErrLibraryConflict
	}
	var online []string
	var entries []storage.LocalIndexEntry
	for _, path := range lib.Roots {
		root, err := openRoot(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		online = append(online, path)
		// Collect subtitle names during the existing walk, once per directory.
		first := len(entries)
		subtitles := subtitleIndex{}
		err = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err = s.ctx.Err(); err != nil {
				return err
			}
			if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if !contracts.IsSupportedVideoExtension(filepath.Ext(rel)) {
				if lib.ReadSidecars && isSubtitle(rel) {
					s.policy.RLock()
					defer s.policy.RUnlock()
					if s.changed[lib.ID] != epoch {
						return storage.ErrLibraryConflict
					}
					subtitles.add(filepath.FromSlash(rel), d)
				}
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			name := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			year := 0
			if lib.Profile == "title-year" {
				if match := yearSuffix.FindStringSubmatch(name); match != nil {
					name = match[1]
					year, _ = strconv.Atoi(match[2])
				}
			}
			local := filepath.FromSlash(rel)
			entry := storage.LocalIndexEntry{Root: path, RelativePath: local, Title: name, Year: year, FileKey: fileIdentity(root, local, info)}
			if lib.ReadNFO || lib.ReadSidecars {
				s.policy.RLock()
				defer s.policy.RUnlock()
				if s.changed[lib.ID] != epoch {
					return storage.ErrLibraryConflict
				}
				if lib.ReadNFO {
					entry.NFO = readNFO(root, local)
				}
				if lib.ReadSidecars {
					entry.Poster = matchSidecar(root, local, maxPoster, ".jpg", ".jpeg", ".png")
				}
			}
			entries = append(entries, entry)
			return nil
		})
		for i := first; i < len(entries); i++ {
			if tracks := subtitles.forVideo(entries[i].RelativePath); len(tracks) > 0 {
				entries[i].Subtitle = filepath.Ext(tracks[0].path)
			}
		}
		root.Close()
		if err != nil {
			return err
		}
	}
	if len(online) == 0 {
		return fs.ErrNotExist
	}
	partial := len(online) != len(lib.Roots)
	lib.Roots = online
	if err := s.store.IndexLocalMovies(s.ctx, lib, entries); errors.Is(err, storage.ErrLocalReplacement) {
		return errPartialScan
	} else if err != nil {
		return err
	}
	if partial {
		return errPartialScan
	}
	return nil
}
func openRoot(path string) (*os.Root, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if resolved != path {
		return nil, fs.ErrPermission
	}
	return os.OpenRoot(path)
}
func (s *Service) Open(ctx context.Context, id, movie string) (*os.File, error) {
	path, rel, key, err := s.store.LocalMediaBinding(ctx, id, movie)
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(rel) || !contracts.IsSupportedVideoExtension(filepath.Ext(rel)) {
		return nil, fs.ErrPermission
	}
	root, err := openRoot(path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || (key != "" && fileIdentity(root, rel, actual) != key) {
		f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}
