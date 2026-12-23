package contracts

// MovieTrackedMetadataFields lists all 9 scraped movie metadata fields tracked for provenance,
// protection, and scrape-batch review/undo (REQ-0071 / REQ-0072).
var MovieTrackedMetadataFields = []string{
	"title",
	"studio",
	"summary",
	"release_date",
	"runtime_minutes",
	"director",
	"rating",
	"metadata_tags",
	"actors",
}

// MovieFieldProvenanceDTO describes the ownership, source, and protection state of one scraped movie field.
type MovieFieldProvenanceDTO struct {
	FieldName    string `json:"fieldName"`
	SourceKind   string `json:"sourceKind"`
	SourceDetail string `json:"sourceDetail,omitempty"`
	Protected    bool   `json:"protected"`
	ValueCleared bool   `json:"valueCleared"`
	Revision     int64  `json:"revision"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

// MovieFieldProtectionRequest updates the protection state of a single movie metadata field.
// Action must be one of "confirm", "unlock", or "clear".
type MovieFieldProtectionRequest struct {
	FieldName string `json:"fieldName"`
	Action    string `json:"action"`
}

// MetadataScrapeBatchDTO summarizes one automatic or manual metadata scrape batch.
type MetadataScrapeBatchDTO struct {
	ID            string `json:"id"`
	TriggerKind   string `json:"triggerKind"`
	TaskID        string `json:"taskId,omitempty"`
	Provider      string `json:"provider,omitempty"`
	MovieCount    int    `json:"movieCount"`
	AppliedCount  int    `json:"appliedCount"`
	SkippedCount  int    `json:"skippedCount"`
	RevertedCount int    `json:"revertedCount"`
	CreatedAt     string `json:"createdAt"`
	FinishedAt    string `json:"finishedAt,omitempty"`
}

// MetadataScrapeChangeDTO describes one field-level scrape change or protected skip.
type MetadataScrapeChangeDTO struct {
	ID                 string `json:"id"`
	BatchID            string `json:"batchId"`
	MovieID            string `json:"movieId"`
	MovieCode          string `json:"movieCode,omitempty"`
	MovieTitle         string `json:"movieTitle,omitempty"`
	FieldName          string `json:"fieldName"`
	Action             string `json:"action"`
	BeforeValue        string `json:"beforeValue"`
	AfterValue         string `json:"afterValue"`
	BeforeSourceKind   string `json:"beforeSourceKind"`
	BeforeSourceDetail string `json:"beforeSourceDetail,omitempty"`
	BeforeProtected    bool   `json:"beforeProtected"`
	BeforeCleared      bool   `json:"beforeCleared"`
	BeforeRevision     int64  `json:"beforeRevision"`
	AfterSourceKind    string `json:"afterSourceKind"`
	AfterSourceDetail  string `json:"afterSourceDetail,omitempty"`
	AfterRevision      int64  `json:"afterRevision"`
	SkipReason         string `json:"skipReason,omitempty"`
	RevertedAt         string `json:"revertedAt,omitempty"`
	RevertBatchID      string `json:"revertBatchId,omitempty"`
	CreatedAt          string `json:"createdAt"`
}

// MetadataScrapeBatchDetailDTO returns one batch header with its field-level changes.
type MetadataScrapeBatchDetailDTO struct {
	Batch   MetadataScrapeBatchDTO    `json:"batch"`
	Changes []MetadataScrapeChangeDTO `json:"changes"`
}

// MetadataScrapeBatchListDTO returns a paginated list of metadata scrape batches.
type MetadataScrapeBatchListDTO struct {
	Items []MetadataScrapeBatchDTO `json:"items"`
	Total int                      `json:"total"`
}

// RevertMetadataScrapeRequest reverts selected changes (or all applied changes when ChangeIDs is empty).
type RevertMetadataScrapeRequest struct {
	ChangeIDs []string `json:"changeIds,omitempty"`
}

// RevertMetadataScrapeItemResultDTO reports the outcome of reverting a single change entry.
type RevertMetadataScrapeItemResultDTO struct {
	ChangeID  string `json:"changeId"`
	MovieID   string `json:"movieId"`
	FieldName string `json:"fieldName"`
	Status    string `json:"status"` // reverted | conflict_skipped | already_reverted | not_applicable
	Reason    string `json:"reason,omitempty"`
}

// RevertMetadataScrapeResultDTO summarizes a partial or full batch undo operation.
type RevertMetadataScrapeResultDTO struct {
	BatchID              string                              `json:"batchId"`
	RevertBatchID        string                              `json:"revertBatchId,omitempty"`
	RevertedCount        int                                 `json:"revertedCount"`
	ConflictSkippedCount int                                 `json:"conflictSkippedCount"`
	AlreadyRevertedCount int                                 `json:"alreadyRevertedCount"`
	Items                []RevertMetadataScrapeItemResultDTO `json:"items"`
}
