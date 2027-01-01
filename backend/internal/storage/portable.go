package storage

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
)

// PortablePath 指向一个已索引文件或目录。行号仅在同一迁移快照内使用。
type PortablePath struct {
	Table string `json:"table"`
	Row   int64  `json:"row"`
	Path  string `json:"path"`
	ID    string `json:"id"`
}

// 导出和接入共用字段白名单。分片先于主文件投影更新。
var portableFields = []struct{ table, column, id string }{
	{"library_paths", "path", "id"}, {"comic_library_paths", "path", "id"}, {"photo_library_paths", "path", "id"},
	{"movie_files", "location", "id"}, {"movies", "location", "id"}, {"comic_books", "location", "id"}, {"photo_books", "location", "id"},
	{"media_assets", "local_path", "id"}, {"actors", "avatar_local_path", "id"}, {"curated_frame_motions", "artifact_name", "frame_id"},
}

// PortablePaths 读取所有受支持的库根、媒体与盘外资产记录。
func (s *SQLiteStore) PortablePaths(ctx context.Context) ([]PortablePath, error) {
	var result []PortablePath
	for _, f := range portableFields {
		rows, err := s.db.QueryContext(ctx, fmt.Sprintf("SELECT rowid,%s,%s FROM %s WHERE %s<>'' ORDER BY rowid", f.column, f.id, f.table, f.column))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			p := PortablePath{Table: f.table}
			if err = rows.Scan(&p.Row, &p.Path, &p.ID); err != nil {
				rows.Close()
				return nil, err
			}
			result = append(result, p)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// PreparePortableSnapshot 只清理尚未导出的副本，避免携带会话、设备凭据与可执行的旧任务。
func (s *SQLiteStore) PreparePortableSnapshot(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `PRAGMA secure_delete=ON;
 DELETE FROM auth_sessions; DELETE FROM app_security_settings; DELETE FROM wishlist_tokens;
 DELETE FROM agent_selection_items; DELETE FROM agent_selections;
 DELETE FROM movie_transfer_guards; DELETE FROM movie_transfer_items; DELETE FROM movie_transfers;
 UPDATE agent_selection_scope SET id=lower(hex(randomblob(16)));
 DELETE FROM ai_apply_receipts; DELETE FROM movie_import_upload_sessions; DELETE FROM movie_import_receipts;
 DELETE FROM library_path_storage_bindings; DELETE FROM app_update_status;
 DELETE FROM comic_cache_entries; DELETE FROM photo_cache_entries; DELETE FROM media_probe_cache;
 UPDATE movie_metadata_scrape_attempts SET status='failed',error_message='Interrupted by library migration' WHERE status='running';
 UPDATE library_health_repair_runs SET status='cancelled' WHERE status IN ('pending','running');
 UPDATE library_health_repair_items SET status='cancelled' WHERE status IN ('pending','queued');
 UPDATE wishlist_items SET state='failed',error='Interrupted by library migration' WHERE state IN ('queued','running');
 DELETE FROM wishlist_jobs;
 UPDATE scan_jobs SET status='cancelled' WHERE status IN ('pending','queued','running');
 UPDATE scan_jobs SET import_manifest='' WHERE import_manifest<>'';
 UPDATE ai_tag_organization_jobs SET status='cancelled' WHERE status IN ('queued','running');
 UPDATE ai_book_organization_jobs SET status='cancelled' WHERE status IN ('queued','running');
 UPDATE subtitle_jobs SET state='cancelled',payload=json_set(payload,'$.job.state','cancelled') WHERE state IN ('queued','running');
 UPDATE library_paths SET first_library_scan_pending=0; UPDATE comic_library_paths SET first_library_scan_pending=0; UPDATE photo_library_paths SET first_library_scan_pending=0;`)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "VACUUM")
	return err
}

type PortableRevision struct{ FileID, From, To string }

// BindPortablePaths 根据原始快照一次改绑全部媒体根及其文件；任何冲突撤回整笔事务。
func (s *SQLiteStore) BindPortablePaths(ctx context.Context, refs []PortablePath, targets []string, revisions ...PortableRevision) error {
	if len(refs) != len(targets) {
		return errors.New("incomplete portable bindings")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "CREATE TEMP TABLE portable_changes (kind TEXT, rid INTEGER, old TEXT, new TEXT, PRIMARY KEY(kind,rid))"); err != nil {
		return err
	}
	counts := map[string]int64{}
	for i, r := range refs {
		if r.Path != targets[i] {
			counts[r.Table]++
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO portable_changes VALUES(?,?,?,?)", r.Table, r.Row, r.Path, targets[i]); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `CREATE INDEX portable_old ON portable_changes(kind,old);
 UPDATE scan_items SET path=(SELECT new FROM portable_changes WHERE kind='movie_files' AND old=scan_items.path) WHERE path IN (SELECT old FROM portable_changes WHERE kind='movie_files');`); err != nil {
		return err
	}
	for _, f := range portableFields {
		q := fmt.Sprintf("UPDATE %s AS t SET %s=c.new FROM portable_changes c WHERE c.kind=? AND t.rowid=c.rid AND t.%s=c.old AND c.old<>c.new", f.table, f.column, f.column)
		result, e := tx.ExecContext(ctx, q, f.table)
		if e != nil {
			return fmt.Errorf("bind %s: %w", f.table, e)
		}
		n, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if n != counts[f.table] {
			return fmt.Errorf("%s changed during migration", f.table)
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE subtitle_jobs SET payload=json_set(payload,'$.sourcePath',c.new) FROM portable_changes c JOIN movie_files f ON f.rowid=c.rid WHERE c.kind='movie_files' AND subtitle_jobs.file_id=f.id; DROP TABLE portable_changes;`); err != nil {
		return err
	}
	for _, r := range revisions {
		if _, err = tx.ExecContext(ctx, "UPDATE subtitle_jobs SET payload=json_set(payload,'$.revision',?) WHERE file_id=? AND json_extract(payload,'$.revision')=?", r.To, r.FileID, r.From); err != nil {
			return err
		}
	}
	if err = verifyForeignKeysQuery(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// UseHostSecurity 将目标机器当前的访问策略带入候选库，同时撤销跨库会话。
func (s *SQLiteStore) UseHostSecurity(ctx context.Context, previousDB string) error {
	old, err := NewSQLiteStore(previousDB)
	if err != nil {
		return err
	}
	defer old.Close()
	settings, err := old.GetAppSecuritySettings(ctx)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM auth_sessions; DELETE FROM app_security_settings"); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO app_security_settings(id,pin_enabled,pin_hash,pin_salt,pin_kdf,pin_length,session_ttl_minutes,lan_requires_pin,lock_on_restart) VALUES(1,?,?,?,?,?,?,?,?)`, settings.PINEnabled, settings.PINHash, settings.PINSalt, settings.PINKDF, settings.PINLength, settings.SessionTTLMinutes, settings.LANRequiresPIN, settings.LockOnRestart)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// PortableDBPath 返回当前 SQLite 主库的真实路径，适配自定义数据目录。
func (s *SQLiteStore) PortableDBPath(ctx context.Context) (string, error) {
	var path string
	err := s.db.QueryRowContext(ctx, "SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(path)
}

// PortableMovieCount returns the current catalog size for the switch confirmation.
func (s *SQLiteStore) PortableMovieCount(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM movies").Scan(&count)
	return count, err
}
