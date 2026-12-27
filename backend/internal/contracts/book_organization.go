package contracts

type BookOrganizationRequest struct {
	Kind      string   `json:"kind"`
	Scope     string   `json:"scope,omitempty"`
	BookIDs   []string `json:"bookIds,omitempty"`
	Locale    string   `json:"locale"`
	RequestID string   `json:"requestId"`
}

type BookOrganizationStatsDTO struct {
	Total          int `json:"total"`
	Organized      int `json:"organized"`
	Unorganized    int `json:"unorganized"`
	NeedsAttention int `json:"needsAttention"`
}

type BookOrganizationIssueDTO struct {
	BookID string `json:"bookId"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}
type BookOrganizationJob struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Locale        string `json:"locale"`
	Status        string `json:"status"`
	Stage         string `json:"stage"`
	Total         int    `json:"total"`
	Processed     int    `json:"processed"`
	PendingReview int    `json:"pendingReview"`
	Applied       int    `json:"applied"`
	Failed        int    `json:"failed"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}
type BookOrganizationItem struct {
	BookID   string            `json:"bookId"`
	Title    string            `json:"title"`
	Status   string            `json:"status"`
	Revision int               `json:"revision"`
	Before   BookMetadataState `json:"before"`
	Metadata BookMetadata      `json:"metadata"`
	Reason   string            `json:"reason"`
}
type BookOrganizationReview struct {
	BookID   string `json:"bookId"`
	Revision int    `json:"revision"`
	Decision string `json:"decision"`
}
