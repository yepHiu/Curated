package contracts

// A subject is either an actor's tags or one model credit on a photo book.
type CurationSubject struct {
	Name    string `json:"name,omitempty"`
	PhotoID string `json:"photoId,omitempty"`
	Model   string `json:"model,omitempty"`
}

type CurationValue struct {
	Tags      []string `json:"tags,omitempty"`
	ActorID   string   `json:"actorId,omitempty"`
	ActorName string   `json:"actorName,omitempty"`
}

type CurationChange struct {
	ID        int64         `json:"id"`
	Source    string        `json:"source"`
	CreatedAt string        `json:"createdAt"`
	Before    CurationValue `json:"before"`
	After     CurationValue `json:"after"`
}

type CurationHistory struct {
	Current CurationValue    `json:"current"`
	Head    int64            `json:"head"`
	Changes []CurationChange `json:"changes"`
}

type CurationEdit struct {
	CurationSubject
	Head      *int64    `json:"head"`
	Tags      *[]string `json:"tags,omitempty"`
	ActorID   *string   `json:"actorId,omitempty"`
	RestoreID int64     `json:"restoreId,omitempty"`
	Side      string    `json:"side,omitempty"`
}

type PhotoLinkBatch struct {
	Next    string `json:"next"`
	Checked int    `json:"checked"`
	Linked  int    `json:"linked"`
}

type ActorTagOption struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}
