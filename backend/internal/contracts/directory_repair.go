package contracts

import "errors"

var ErrDirectoryChanged = errors.New("library directory changed or unavailable")

type DirectoryRepairRequest struct {
	Action    string `json:"action"`
	PreviewID string `json:"previewId,omitempty"`
}

type DirectoryRepairReport struct {
	PreviewID string                `json:"previewId,omitempty"`
	Items     []DirectoryRepairItem `json:"items"`
}

type DirectoryRepairItem struct {
	Source          string `json:"source"`
	Target          string `json:"target,omitempty"`
	Status          string `json:"status"`
	Images          int    `json:"images,omitempty"`
	Unresolved      int    `json:"unresolved,omitempty"`
	SubtitleWarning bool   `json:"subtitleWarning,omitempty"`
}
