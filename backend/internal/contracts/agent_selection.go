package contracts

import "errors"

var (
	ErrSelectionInput       = errors.New("invalid selection or missing resource")
	ErrSelectionUnavailable = errors.New("selection unavailable or expired")
	ErrSelectionDisabled    = errors.New("selection capability disabled")
	ErrSelectionRate        = errors.New("too many new selections")
)

type SelectionRequest struct {
	RequestID string   `json:"requestId"`
	Kind      string   `json:"kind"`
	IDs       []string `json:"ids"`
	RevokeKey string   `json:"revokeKey"`
}

type SelectionHeader struct {
	Code      string `json:"code"`
	Kind      string `json:"kind"`
	Count     int    `json:"count"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}
type SelectionItem struct {
	Index     int               `json:"index"`
	Status    string            `json:"status"`
	Target    map[string]string `json:"target"`
	Label     string            `json:"label,omitempty"`
	Caption   string            `json:"caption,omitempty"`
	Thumbnail string            `json:"thumbnail,omitempty"`
}
type SelectionPage struct {
	SelectionHeader
	Items      []SelectionItem `json:"items"`
	NextOffset *int            `json:"nextOffset"`
}
type SelectionCapabilities struct {
	Scope   string   `json:"scope"`
	Kinds   []string `json:"kinds"`
	Enabled bool     `json:"enabled"`
}
