package logging

import (
	"context"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type requestIDKey struct{}

// NewRequest generates a server-owned ID independent of headers and client operation IDs.
func NewRequest(ctx context.Context) (context.Context, string) {
	id := uuid.NewString()
	return context.WithValue(ctx, requestIDKey{}, id), id
}

// ForRequest adds the HTTP origin when present. Background jobs can use the same logger.
func ForRequest(ctx context.Context, logger *zap.Logger) *zap.Logger {
	if logger == nil {
		return zap.NewNop()
	}
	if ctx != nil {
		if id, ok := ctx.Value(requestIDKey{}).(string); ok {
			return logger.With(zap.String("requestId", id))
		}
	}
	return logger
}
