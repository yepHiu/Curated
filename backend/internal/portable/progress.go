package portable

import "context"

type Progress struct {
	Phase     string `json:"phase"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
}
type progressKey struct{}

// WithProgress attaches a stage observer for administrative jobs. The CLI does not need an observer.
func WithProgress(ctx context.Context, notify func(Progress)) context.Context {
	return context.WithValue(ctx, progressKey{}, notify)
}
func progress(ctx context.Context, phase string, completed, total int) {
	if notify, ok := ctx.Value(progressKey{}).(func(Progress)); ok {
		notify(Progress{phase, completed, total})
	}
}
