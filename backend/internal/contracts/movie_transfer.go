package contracts

// TransferRequest 只允许库根 ID 和服务端生成的回执，不接受文件名或磁盘路径。
type TransferRequest struct {
	Action   string `json:"action"`
	SourceID string `json:"sourceId,omitempty"`
	TargetID string `json:"targetId,omitempty"`
	Merge    bool   `json:"merge,omitempty"`
	JobID    string `json:"jobId,omitempty"`
	Token    string `json:"token,omitempty"`
	Confirm  bool   `json:"confirm,omitempty"`
}

type TransferIssue struct {
	Code   string `json:"code"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// TransferReport 为本机管理界面提供摘要，不暴露内部文件标识与校验状态。
type TransferReport struct {
	Originals  []string        `json:"originals,omitempty"`
	Processed  int             `json:"processed"`
	Planned    int             `json:"planned"`
	Operation  string          `json:"operation"`
	ID         string          `json:"id"`
	SourceID   string          `json:"sourceId"`
	TargetID   string          `json:"targetId"`
	Source     string          `json:"source"`
	Target     string          `json:"target"`
	Merge      bool            `json:"merge"`
	State      string          `json:"state"`
	Phase      string          `json:"phase"`
	Token      string          `json:"token,omitempty"`
	Backup     string          `json:"backup,omitempty"`
	Current    string          `json:"current,omitempty"`
	Problem    string          `json:"problem,omitempty"`
	Total      uint64          `json:"total"`
	Free       uint64          `json:"free"`
	Bytes      int64           `json:"bytes"`
	Copied     int64           `json:"copied"`
	Movies     int             `json:"movies"`
	Videos     int             `json:"videos"`
	Assets     int             `json:"assets"`
	Done       int             `json:"done"`
	Failed     int             `json:"failed"`
	Eligible   int             `json:"eligible"`
	CleanBytes int64           `json:"cleanBytes"`
	Cleaned    int             `json:"cleaned"`
	Retained   int             `json:"retained"`
	Issues     []TransferIssue `json:"issues"`
}
