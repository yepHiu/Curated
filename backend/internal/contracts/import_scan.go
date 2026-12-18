package contracts

// ImportScan identifies exactly the published files of a single import task.
// It is internal to Server and is never decoded from a public scan request.
type ImportScan struct {
	ImportTaskID string
	Type         string
	LibraryID    string
	Root         string
	Files        []string
}
