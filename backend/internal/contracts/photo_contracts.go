package contracts

// ReplacePhotoTagsRequest replaces the complete user-managed photo tag list.
type ReplacePhotoTagsRequest struct {
	Tags *[]string `json:"tags"`
}

type PhotoLibraryPathDTO struct {
	ID                      string `json:"id"`
	Path                    string `json:"path"`
	Title                   string `json:"title"`
	FirstLibraryScanPending bool   `json:"firstLibraryScanPending"`
}

type AddPhotoLibraryPathRequest struct {
	Path  string `json:"path"`
	Title string `json:"title,omitempty"`
}

type AddPhotoLibraryPathResponse struct {
	PhotoLibraryPathDTO
	ScanTask *TaskDTO `json:"scanTask,omitempty"`
}

type UpdatePhotoLibraryPathRequest struct {
	Title string `json:"title"`
}

type PhotoBookListItemDTO struct {
	OriginalTitle    string       `json:"originalTitle"`
	Metadata         BookMetadata `json:"metadata"`
	ID               string       `json:"id"`
	Title            string       `json:"title"`
	Tags             []string     `json:"tags"`
	Rating           *float64     `json:"rating,omitempty"`
	IsFavorite       bool         `json:"isFavorite"`
	PageCount        int          `json:"pageCount"`
	CurrentPageIndex int          `json:"currentPageIndex"`
	CoverURL         string       `json:"coverUrl,omitempty"`
	SourceFileName   string       `json:"sourceFileName"`
	Location         string       `json:"location"`
	AddedAt          string       `json:"addedAt"`
	UpdatedAt        string       `json:"updatedAt"`
	LastViewedAt     string       `json:"lastViewedAt,omitempty"`
	CompletedAt      string       `json:"completedAt,omitempty"`
}

type PhotoBookDetailDTO struct {
	PhotoBookListItemDTO
	ModelActorMatches map[string]string `json:"modelActorMatches,omitempty"`
	Pages             []PhotoPageDTO    `json:"pages"`
}

type ListPhotoBooksRequest struct {
	ActorID string `json:"actorId,omitempty"`
	Query    string `json:"query,omitempty"`
	Tag      string `json:"tag,omitempty"`
	Favorite *bool  `json:"favorite,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Offset   int    `json:"offset,omitempty"`
}

type PhotoBooksPageDTO struct {
	Items  []PhotoBookListItemDTO `json:"items"`
	Total  int                    `json:"total"`
	Limit  int                    `json:"limit"`
	Offset int                    `json:"offset"`
}

type PhotoPageDTO struct {
	PhotoID   string `json:"photoId"`
	Index     int    `json:"index"`
	EntryPath string `json:"entryPath"`
	FileName  string `json:"fileName"`
	ImageExt  string `json:"imageExt,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	ImageURL  string `json:"imageUrl,omitempty"`
	ThumbURL  string `json:"thumbUrl,omitempty"`
}

type PhotoViewerSettingsDTO struct {
	Mode      string `json:"mode"`
	Fit       string `json:"fit"`
	Direction string `json:"direction"`
}

type PhotoCacheSettingsDTO struct {
	MaxBytes int64 `json:"maxBytes"`
}

// PhotoCommentDTO is the personal note for one photo book.
type PhotoCommentDTO struct {
	Body      string `json:"body"`
	UpdatedAt string `json:"updatedAt"`
}

// PutPhotoCommentRequest is the JSON body for PUT /api/library/photos/books/{photoId}/comment.
type PutPhotoCommentRequest struct {
	Body string `json:"body"`
}

// PatchPhotoBookRequest updates writable photo-book fields. Rating uses the same set/clear flags as comics.
type PatchPhotoBookRequest struct {
	Title       *string  `json:"title,omitempty"`
	Favorite    *bool    `json:"favorite,omitempty"`
	RatingSet   bool     `json:"ratingSet,omitempty"`
	RatingClear bool     `json:"ratingClear,omitempty"`
	Rating      *float64 `json:"rating,omitempty"`
	// ExpectedTitle is the display title observed in an Agent preview; HTTP clients omit it.
	ExpectedTitle *string `json:"-"`
}
