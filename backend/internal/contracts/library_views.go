package contracts

type LibraryViewSource struct {
	MediaType string `json:"mediaType"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	Path      string `json:"path"`
	Owner     string `json:"owner,omitempty"`
}

type LibraryViewInput struct {
	Name    string   `json:"name"`
	Sources []string `json:"sources"`
}

type LibraryView struct {
	ID string `json:"id"`
	LibraryViewInput
}

type LibraryViewCatalog struct {
	Paths []LibraryViewSource `json:"paths"`
	Items []LibraryView       `json:"items"`
}
