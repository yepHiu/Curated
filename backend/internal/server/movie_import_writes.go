package server

import "context"

const maxMovieChunkWrites = 2

type chunkKey struct {
	fileID string
	index  int
}

// Caller holds mu on entry and return. A change notification wakes both
// duplicate PUTs and lifecycle operations, which re-check state under mu.
func (s *movieImportUploadSession) waitForWrites(ctx context.Context, key *chunkKey) error {
	for len(s.writes) > 0 {
		if key != nil {
			if _, busy := s.writes[*key]; !busy && len(s.writes) < maxMovieChunkWrites {
				return nil
			}
		}
		changed := s.writesChanged
		s.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
		}
		s.mu.Lock()
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

// Reserve before reading any bytes. Legacy requests without a length are
// limited to the first gap; even a rejected body cannot touch acknowledged data.
func (s *movieImportUploadSession) reserveWrite(key chunkKey, f *movieImportUploadFile, offset, size int64) (int64, bool) {
	end := f.size
	limit := func(c movieImportUploadedChunk) bool {
		if c.offset <= offset {
			return offset-c.offset >= c.size
		}
		if c.offset < end {
			end = c.offset
		}
		return true
	}
	for _, c := range f.chunks {
		if !limit(c) {
			return 0, false
		}
	}
	for k, c := range s.writes {
		if k.fileID == key.fileID && !limit(c) {
			return 0, false
		}
	}
	if size > end-offset {
		return 0, false
	}
	if size == 0 {
		size = end - offset
	}
	if s.writes == nil {
		s.writes = make(map[chunkKey]movieImportUploadedChunk)
	}
	if s.writesChanged == nil {
		s.writesChanged = make(chan struct{})
	}
	s.writes[key] = movieImportUploadedChunk{offset: offset, size: size}
	return size, true
}

func (s *movieImportUploadSession) finishWrite(key chunkKey) {
	delete(s.writes, key)
	close(s.writesChanged)
	s.writesChanged = nil
	if len(s.writes) > 0 {
		s.writesChanged = make(chan struct{})
	}
}
