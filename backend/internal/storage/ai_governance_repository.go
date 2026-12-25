package storage

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"curated-backend/internal/contracts"
)

func (s *SQLiteStore) InsertAIRun(ctx context.Context, r contracts.AIRunDTO) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ai_runs VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, r.ID, r.StartedAt, r.Channel, r.Action, r.SessionID, r.Provider, r.Model, r.PromptVersion, r.Status, r.ErrorCode, r.DurationMs, r.FirstTextMs, r.ModelCalls, r.UsageCalls, r.ToolCalls, r.PromptTokens, r.CompletionTokens, r.TotalTokens)
	return err
}

// aiReportWhere 为用量、分组及审计复用相同的起点与筛选条件。
func aiReportWhere(q contracts.AIReportQuery, audit bool) (string, []any) {
	timeColumn := "started_at"
	statusColumn := "status"
	if audit {
		timeColumn = "created_at"
		statusColumn = "result"
	}
	where := timeColumn + " >= ?"
	since := q.Since
	if since == "" {
		since = time.Now().UTC().AddDate(0, 0, -q.Days).Format(time.RFC3339Nano)
	}
	// RFC3339Nano 省略整秒的小数，按文本比较时 .123Z 排在 Z 之前。
	args := []any{since}
	if len(since) == len("2006-01-02T15:04:05Z") && strings.HasSuffix(since, "Z") {
		args[0] = strings.TrimSuffix(since, "Z")
	}
	if q.Channel != "" {
		where += " AND channel = ?"
		args = append(args, q.Channel)
	}
	if q.Status != "" {
		if audit && q.Status == "failed" {
			where += " AND result IN ('error','rejected')"
		} else {
			where += " AND " + statusColumn + " = ?"
			args = append(args, q.Status)
		}
	}
	return where, args
}

// GetAIReport 从同一读事务获取全期总计、可选分组和当前页，避免并发写入造成差异。
func (s *SQLiteStore) GetAIReport(ctx context.Context, q contracts.AIReportQuery) (contracts.AIReportDTO, error) {
	out := contracts.AIReportDTO{Items: []contracts.AIRunDTO{}, Limit: q.Limit, Offset: q.Offset}
	where, args := aiReportWhere(q, false)
	v := &out.Summary
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(status='failed'),0), COALESCE(SUM(status='partial'),0), COALESCE(SUM(status='cancelled'),0), COALESCE(SUM(model_calls),0), COALESCE(SUM(usage_calls),0), COALESCE(SUM(tool_calls),0), COALESCE(SUM(prompt_tokens),0), COALESCE(SUM(completion_tokens),0), COALESCE(SUM(total_tokens),0), AVG(duration_ms), AVG(first_text_ms) FROM ai_runs WHERE `+where, args...).Scan(&v.Runs, &v.Failed, &v.Partial, &v.Cancelled, &v.ModelCalls, &v.UsageCalls, &v.ToolCalls, &v.PromptTokens, &v.CompletionTokens, &v.TotalTokens, &v.AvgDurationMs, &v.AvgFirstTextMs)
	if err != nil {
		return out, err
	}
	out.Total = v.Runs
	if q.Breakdown != "" && v.Runs > 0 {
		out.Breakdown, err = aiUsageBreakdown(ctx, tx, q, where, args)
		if err != nil {
			return out, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT * FROM ai_runs WHERE `+where+` ORDER BY started_at DESC,id DESC LIMIT ? OFFSET ?`, append(args, q.Limit, q.Offset)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r contracts.AIRunDTO
		if err := rows.Scan(&r.ID, &r.StartedAt, &r.Channel, &r.Action, &r.SessionID, &r.Provider, &r.Model, &r.PromptVersion, &r.Status, &r.ErrorCode, &r.DurationMs, &r.FirstTextMs, &r.ModelCalls, &r.UsageCalls, &r.ToolCalls, &r.PromptTokens, &r.CompletionTokens, &r.TotalTokens); err != nil {
			return out, err
		}
		out.Items = append(out.Items, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ListAIAudit(ctx context.Context, q contracts.AIReportQuery) (contracts.AIAuditPageDTO, error) {
	out := contracts.AIAuditPageDTO{Items: []contracts.AIAuditDTO{}, Limit: q.Limit, Offset: q.Offset}
	where, args := aiReportWhere(q, true)
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_tool_invocations WHERE `+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,created_at,channel,session_id,tool_name,permission,result,error_code,duration_ms FROM ai_tool_invocations WHERE `+where+` ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, append(args, q.Limit, q.Offset)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r contracts.AIAuditDTO
		if err := rows.Scan(&r.ID, &r.CreatedAt, &r.Channel, &r.SessionID, &r.Tool, &r.Permission, &r.Result, &r.ErrorCode, &r.DurationMs); err != nil {
			return out, err
		}
		out.Items = append(out.Items, r)
	}
	return out, rows.Err()
}

// Only expired metadata and orphaned action receipts are removed. Chat messages
// and their applied-state receipts remain managed by explicit session deletion.
func (s *SQLiteStore) CleanupAIRecords(ctx context.Context, before time.Time) (contracts.AICleanupDTO, error) {
	out := contracts.AICleanupDTO{}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	cutoff := before.UTC().Format(time.RFC3339Nano)
	for _, op := range []struct {
		query string
		count *int64
	}{
		{`DELETE FROM ai_runs WHERE started_at < ?`, &out.Runs},
		{`DELETE FROM ai_tool_invocations WHERE created_at < ?`, &out.Audit},
		{`DELETE FROM ai_apply_receipts WHERE created_at < ? AND NOT EXISTS (SELECT 1 FROM ai_chat_sessions WHERE id=ai_apply_receipts.session_id)`, &out.Receipts},
	} {
		result, err := tx.ExecContext(ctx, op.query, cutoff)
		if err != nil {
			return contracts.AICleanupDTO{}, fmt.Errorf("clean AI records: %w", err)
		}
		*op.count, _ = result.RowsAffected()
	}
	return out, tx.Commit()
}

// aiUsageBreakdown 只读取统计列，逐条按客户端时区归组，避免夏令时切换时整段使用固定偏移。
func aiUsageBreakdown(ctx context.Context, tx *sql.Tx, q contracts.AIReportQuery, where string, args []any) (*contracts.AIUsageBreakdownDTO, error) {
	rows, err := tx.QueryContext(ctx, `SELECT started_at, model, channel, model_calls, usage_calls, prompt_tokens, completion_tokens, total_tokens FROM ai_runs WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	location := q.Location
	if location == nil {
		location = time.UTC
	}
	layout := time.DateOnly
	if q.Breakdown == "hour" {
		layout = "2006-01-02T15"
	}
	trend, models, channels := usageGroups{}, usageGroups{}, usageGroups{}
	for rows.Next() {
		var started, model, channel string
		var value contracts.AIUsageGroupDTO
		if err := rows.Scan(&started, &model, &channel, &value.ModelCalls, &value.UsageCalls, &value.PromptTokens, &value.CompletionTokens, &value.TotalTokens); err != nil {
			return nil, err
		}
		at, err := time.Parse(time.RFC3339Nano, started)
		if err != nil {
			return nil, err
		}
		trend.add(at.In(location).Format(layout), value)
		models.add(model, value)
		channels.add(channel, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &contracts.AIUsageBreakdownDTO{Trend: trend.list(true), Models: models.list(false), Channels: channels.list(false)}, nil
}

type usageGroups map[string]contracts.AIUsageGroupDTO

// add 独立累计实际总量与输入输出，保留未返回用量的调用次数。
func (groups usageGroups) add(key string, row contracts.AIUsageGroupDTO) {
	group := groups[key]
	group.Key = key
	group.Runs++
	group.ModelCalls += row.ModelCalls
	group.UsageCalls += row.UsageCalls
	group.PromptTokens += row.PromptTokens
	group.CompletionTokens += row.CompletionTokens
	group.TotalTokens += row.TotalTokens
	groups[key] = group
}

// list 将时间组按时间升序、其余组按用量降序稳定输出。
func (groups usageGroups) list(chronological bool) []contracts.AIUsageGroupDTO {
	result := make([]contracts.AIUsageGroupDTO, 0, len(groups))
	for _, group := range groups {
		result = append(result, group)
	}
	// 用量相等时按键排序，保证刷新时顺序不变。
	sort.Slice(result, func(i, j int) bool {
		if !chronological && result[i].TotalTokens != result[j].TotalTokens {
			return result[i].TotalTokens > result[j].TotalTokens
		}
		return result[i].Key < result[j].Key
	})
	return result
}
