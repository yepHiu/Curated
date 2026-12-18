package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
)

// ExportChatArchive streams readable transcripts without tool arguments, hidden
// checkpoints or confirmation tokens. Preserve empty sessions and stable order.
func (s *SQLiteStore) ExportChatArchive(ctx context.Context, w io.Writer) error {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id,s.title,s.created_at,m.seq,m.role,m.content,m.created_at
 FROM ai_chat_sessions s LEFT JOIN ai_chat_messages m ON m.session_id=s.id AND m.role IN ('user','assistant')
 ORDER BY s.created_at,s.id,m.seq,m.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	enc := json.NewEncoder(w)
	for rows.Next() {
		var session, title, created string
		var seq sql.NullInt64
		var role, text, at sql.NullString
		if err := rows.Scan(&session, &title, &created, &seq, &role, &text, &at); err != nil {
			return err
		}
		record := map[string]any{"sessionId": session, "title": title, "sessionCreatedAt": created}
		if seq.Valid {
			record["seq"], record["role"], record["content"], record["createdAt"] = seq.Int64, role.String, text.String, at.String
		}
		if err := enc.Encode(record); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ClearChatArchive is used only by confirmed offline maintenance. SQLite cascades
// messages and checkpoints. Independent action receipts must remain replayable.
func (s *SQLiteStore) ClearChatArchive(ctx context.Context) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ai_apply_receipts WHERE session_id IN (SELECT id FROM ai_chat_sessions)`); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM ai_chat_sessions`)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
