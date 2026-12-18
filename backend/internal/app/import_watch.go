package app

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Match exact publications only. Another file under the same root (or a
// subsequent edit of the same file) must still trigger a watch scan.
type importWatch struct {
	mu     sync.Mutex
	active map[string]*publication
}

type publication struct{ info os.FileInfo }

func (a *App) TrackImportFile(kind, path string) func(bool) {
	w := &a.importWatch
	key := kind + "\x00" + filepath.Clean(path)
	entry := &publication{}
	w.mu.Lock()
	if w.active == nil {
		w.active = make(map[string]*publication)
	}
	w.active[key] = entry
	w.mu.Unlock()
	remove := func() {
		w.mu.Lock()
		if w.active[key] == entry {
			delete(w.active, key)
		}
		w.mu.Unlock()
	}
	return func(success bool) {
		if !success {
			remove()
			return
		}
		info, err := os.Stat(path)
		if err != nil {
			remove()
			return
		}
		w.mu.Lock()
		entry.info = info
		w.mu.Unlock()
		time.AfterFunc(2*a.cfg.LibraryWatchDebounce(), remove)
	}
}
func (a *App) ignoreImportedFile(kind string) func(string) bool {
	return func(path string) bool {
		w := &a.importWatch
		w.mu.Lock()
		entry := w.active[kind+"\x00"+filepath.Clean(path)]
		if entry == nil {
			w.mu.Unlock()
			return false
		}
		info := entry.info
		w.mu.Unlock()
		if info == nil {
			return true
		}
		current, err := os.Stat(path)
		return os.IsNotExist(err) || (err == nil && os.SameFile(info, current) && current.Size() == info.Size() && current.ModTime().Equal(info.ModTime()))
	}
}
