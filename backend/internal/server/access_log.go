package server

import (
	"net/http"
	"strings"
	"time"

	"curated-backend/internal/logging"
	"go.uber.org/zap"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Flush() {
	if flusher, ok := s.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// WithAccessLog keeps routine reads at Debug and correlates writes and failures with business events.
func WithAccessLog(logger *zap.Logger, next http.Handler) http.Handler {
	if logger == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx, id := logging.NewRequest(r.Context())
		r = r.WithContext(ctx)
		w.Header().Set("X-Request-ID", id)
		sr := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sr, r)
		level := zap.InfoLevel
		switch {
		case sr.status >= 400:
			level = zap.WarnLevel
		case r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions:
			level = zap.DebugLevel
		}
		if entry := logger.Check(level, "http_access"); entry != nil {
			// Use the registered pattern to avoid logging concrete session IDs or file names.
			_, path, found := strings.Cut(r.Pattern, " ")
			if !found {
				path = r.Pattern
			}
			if path == "" {
				path = "unmatched"
			}
			entry.Write(
				zap.String("requestId", id), zap.String("method", r.Method),
				zap.String("path", path), zap.Int("status", sr.status),
				zap.Int64("duration_ms", time.Since(start).Milliseconds()),
				zap.String("remote", r.RemoteAddr),
			)
		}
	})
}
