package contracts

import (
	"context"
	"errors"
	"strings"
)

// ErrMovieFileVanished is returned when attempting to play or access a movie file marked vanished.
var ErrMovieFileVanished = errors.New("movie file is vanished")

// ErrorCodeMovieFileVanished is the stable API error code for vanished movie files.
const ErrorCodeMovieFileVanished = "MOVIE_FILE_VANISHED"

// MovieFileDTO 是同一作品的一个视频分片，ID 不随分片显示顺序变化。
type MovieFileDTO struct {
	LtxAuto        bool    `json:"ltxAuto"`
	LtxManual      bool    `json:"ltxManual"`
	ID             string  `json:"id"`
	PartIndex      int     `json:"partIndex"`
	FileName       string  `json:"fileName"`
	Location       string  `json:"location"`
	Status         string  `json:"status,omitempty"` // present | vanished
	VanishedAt     string  `json:"vanishedAt,omitempty"`
	VanishedReason string  `json:"vanishedReason,omitempty"`
	FileSize       int64   `json:"fileSize,omitempty"`
	DurationSec    float64 `json:"durationSec,omitempty"`
	Resolution     string  `json:"resolution,omitempty"`
}

// MovieFileRecoveryCandidateDTO describes a vanished movie file and a potential replacement/relocation candidate.
type MovieFileRecoveryCandidateDTO struct {
	ID                   string  `json:"id"`
	VanishedFileID       string  `json:"vanishedFileId"`
	MovieID              string  `json:"movieId"`
	MovieCode            string  `json:"movieCode,omitempty"`
	MovieTitle           string  `json:"movieTitle,omitempty"`
	VanishedPath         string  `json:"vanishedPath"`
	VanishedPartIndex    int     `json:"vanishedPartIndex"`
	VanishedSize         int64   `json:"vanishedSize"`
	VanishedDurationSec  float64 `json:"vanishedDurationSec,omitempty"`
	VanishedResolution   string  `json:"vanishedResolution,omitempty"`
	VanishedAt           string  `json:"vanishedAt,omitempty"`
	CandidatePath        string  `json:"candidatePath"`
	CandidateFileID      string  `json:"candidateFileId,omitempty"`
	CandidateSize        int64   `json:"candidateSize"`
	CandidateDurationSec float64 `json:"candidateDurationSec,omitempty"`
	CandidateResolution  string  `json:"candidateResolution,omitempty"`
	MatchKind            string  `json:"matchKind"` // same_path_changed | cross_volume_hash | code_candidate | ambiguous_multi
	Status               string  `json:"status"`    // pending | accepted | rejected | expired
	CreatedAt            string  `json:"createdAt"`
	ResolvedAt           string  `json:"resolvedAt,omitempty"`
}

// FileRecoverySnapshotDTO lists vanished files and recovery candidates for Library Health review.
type FileRecoverySnapshotDTO struct {
	VanishedFiles []MovieFileDTO                  `json:"vanishedFiles"`
	Candidates    []MovieFileRecoveryCandidateDTO `json:"candidates"`
}

type movieFileContextKey struct{}

// WithMovieFileSelection 将可选视频文件选择传给播放、进度及媒体处理服务。
func WithMovieFileSelection(ctx context.Context, fileID string) context.Context {
	return context.WithValue(ctx, movieFileContextKey{}, strings.TrimSpace(fileID))
}

// MovieFileSelection 读取当前操作的分片；空值保留旧客户端默认播放行为。
func MovieFileSelection(ctx context.Context) string {
	id, _ := ctx.Value(movieFileContextKey{}).(string)
	return id
}

// TrashedMovieFileDTO 包含回收操作的时间戳，防止旧确认框处理再次回收的文件。
type TrashedMovieFileDTO struct {
	MovieFileDTO
	MovieID      string `json:"movieId"`
	Code         string `json:"code"`
	TrashedAt    string `json:"trashedAt"`
	MovieTrashed bool   `json:"movieTrashed"`
	PurgePending bool   `json:"purgePending"`
}

// MovieFileLTXDTO 返回标记来源及所属作品的最新汇总，免除客户端二次查询。
type MovieFileLTXDTO struct {
	MovieID   string `json:"movieId"`
	FileID    string `json:"fileId"`
	LtxAuto   bool   `json:"ltxAuto"`
	LtxManual bool   `json:"ltxManual"`
	HasLtx    bool   `json:"hasLtx"`
}
