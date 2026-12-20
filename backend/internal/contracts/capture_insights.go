package contracts

// CaptureInsightRow reports retained captures. Covered counts only titles also watched in the window.
type CaptureInsightRow struct {
	Name      string `json:"name"`
	Movies    int    `json:"movies"`
	Frames    int    `json:"frames"`
	Positions int    `json:"positions"`
	Days      int    `json:"days"`
	Watched   int    `json:"watched"`
	Covered   int    `json:"covered"`
}

type CaptureInsights struct {
	Total   CaptureInsightRow   `json:"total"`
	Movies  []CaptureInsightRow `json:"movies"`
	Actors  []CaptureInsightRow `json:"actors"`
	Tags    []CaptureInsightRow `json:"tags"`
	Enabled bool                `json:"enabled"`
	CanEdit bool                `json:"canEdit"`
}
