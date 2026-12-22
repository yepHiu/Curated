package contracts

// Indexing stays offline and read-only. The manual lookup grant is separate.
type LocalLibraryInput struct {
	RootCategories map[string]string `json:"rootCategories,omitempty"`
	Category       string            `json:"category,omitempty"`
	Name           string            `json:"name"`
	Profile        string            `json:"profile"`
	Roots          []string          `json:"roots"`
	AllowWikidata  bool              `json:"allowWikidata"`
	ReadSidecars   bool              `json:"readSidecars"`
	ReadNFO        bool              `json:"readNfo"`
	AutoScan       bool              `json:"autoScan"`
}

type LocalLibrary struct {
	LocalLibraryInput
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Total    int    `json:"total"`
}

type LocalMovie struct {
	ID                  string  `json:"id"`
	LibraryID           string  `json:"libraryId"`
	Title               string  `json:"title"`
	ExternalID          string  `json:"externalId,omitempty"`
	AllowWikidata       bool    `json:"allowWikidata,omitempty"`
	WikidataID          string  `json:"wikidataId,omitempty"`
	WikidataTitle       string  `json:"wikidataTitle,omitempty"`
	WikidataDescription string  `json:"wikidataDescription,omitempty"`
	HasPoster           bool    `json:"hasPoster,omitempty"`
	HasSubtitle         bool    `json:"hasSubtitle,omitempty"`
	HasNFO              bool    `json:"hasNfo,omitempty"`
	Year                int     `json:"year,omitempty"`
	Favorite            bool    `json:"isFavorite"`
	Rating              float64 `json:"userRating"`
	Position            float64 `json:"positionSec"`
	Duration            float64 `json:"durationSec"`
}

type LocalMoviePatch struct {
	Title    *string  `json:"title,omitempty"`
	Favorite *bool    `json:"isFavorite,omitempty"`
	Rating   *float64 `json:"userRating,omitempty"`
	Position *float64 `json:"positionSec,omitempty"`
	Duration *float64 `json:"durationSec,omitempty"`
}

// An empty confirmation requests a preview. The client resubmits its token
// only after showing the user both paths and explaining the index merge.
type LocalRelinkRequest struct {
	Path         string `json:"path"`
	Confirmation string `json:"confirmation,omitempty"`
}
type LocalRelinkPreview struct {
	From         string `json:"from"`
	To           string `json:"to"`
	Confirmation string `json:"confirmation"`
}

// Sequence entries are navigation hints. Each movie keeps its playback state.
type LocalSeries struct {
	ID        string `json:"id"`
	LibraryID string `json:"libraryId"`
	Title     string `json:"title"`
	Seasons   int    `json:"seasons"`
	Total     int    `json:"total"`
	Completed int    `json:"completed"`
	ResumeID  string `json:"resumeId,omitempty"`
}
type LocalSequenceItem struct {
	Title     string  `json:"title"`
	Position  float64 `json:"positionSec"`
	Duration  float64 `json:"durationSec"`
	ID        string  `json:"id"`
	FileName  string  `json:"fileName"`
	PartIndex int     `json:"partIndex,omitempty"`
	Season    int     `json:"season,omitempty"`
	Episode   int     `json:"episode,omitempty"`
}

type LocalWikidataRequest struct {
	EntityID string `json:"entityId"`
	Language string `json:"language"`
}

// Roots maps each disconnected source directory to its new absolute path.
type LocalRelocateRequest struct {
	Roots        map[string]string `json:"roots"`
	Confirmation string            `json:"confirmation,omitempty"`
}
type LocalRelocatePreview struct {
	Total        int    `json:"total"`
	Confirmation string `json:"confirmation"`
}

type LocalSubtitle struct {
	Format   string `json:"format"`
	Language string `json:"language"`
	Text     string `json:"text"`
}
