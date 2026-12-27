package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storagehealth"
)

type RepairFile struct {
	ID, MovieID, Code, Location string
	Blocked                     bool
	Identity                    storagehealth.FileIdentity
	Images                      []string
}

// InspectRepairFile never treats a recycled or missing record as a new import.
func (s *SQLiteStore) InspectRepairFile(ctx context.Context, path, code string) (RepairFile, error) {
	var f RepairFile
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT f.id,f.movie_id,m.code,
        f.trashed_at<>'' OR f.status<>'present' OR f.purge_pending<>0 OR coalesce(m.trashed_at,'')<>'',
        f.os_file_id,f.file_size,f.file_mtime_ns FROM movie_files f JOIN movies m ON m.id=f.movie_id WHERE f.location=?`, path).
		Scan(&f.ID, &f.MovieID, &stored, &f.Blocked, &f.Identity.OSFileID, &f.Identity.Size, &f.Identity.MtimeNS)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movies WHERE coalesce(trashed_at,'')<>'' AND
        REPLACE(REPLACE(REPLACE(REPLACE(UPPER(code), '-', ''), '_', ''), ' ', ''), 'FC2PPV', 'FC2')=?)`, normalizedScanCode(code)).Scan(&f.Blocked)
		return f, err
	}
	if err != nil {
		return f, err
	}
	f.Blocked = f.Blocked || normalizedScanCode(stored) != normalizedScanCode(code)
	return s.loadRepairImages(ctx, f, filepath.Dir(path))
}

// ArchivedRepairFiles includes titles whose video already moved on a prior rescan.
func (s *SQLiteStore) ArchivedRepairFiles(ctx context.Context, root string) ([]RepairFile, error) {
	prefix := filepath.Clean(root)
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT m.id,m.code,m.location FROM movies m JOIN media_assets a ON a.movie_id=m.id
    WHERE coalesce(m.trashed_at,'')='' AND substr(a.local_path,1,length(?))=? AND instr(substr(a.local_path,length(?)+2),?)=0 AND
    EXISTS(SELECT 1 FROM movie_files f WHERE f.movie_id=m.id AND f.location=m.location AND f.trashed_at='' AND f.status='present')
    ORDER BY m.id`, prefix, prefix, prefix, string(filepath.Separator))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []RepairFile
	for rows.Next() {
		var f RepairFile
		if err := rows.Scan(&f.MovieID, &f.Code, &f.Location); err != nil {
			return nil, err
		}
		if filepath.IsLocal(f.Code) && filepath.Base(f.Code) == f.Code && filepath.Dir(f.Location) == filepath.Join(root, f.Code) {
			files = append(files, f)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []RepairFile
	for _, f := range files {
		f, err = s.loadRepairImages(ctx, f, root)
		if err != nil {
			return nil, err
		}
		if len(f.Images) > 0 {
			out = append(out, f)
		}
	}
	return out, nil
}

func (s *SQLiteStore) loadRepairImages(ctx context.Context, f RepairFile, root string) (RepairFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT local_path FROM media_assets WHERE movie_id=? AND local_path<>'' AND type IN ('cover','thumb','preview_image') ORDER BY local_path`, f.MovieID)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return f, err
		}
		if filepath.Dir(p) == root {
			f.Images = append(f.Images, filepath.Base(p))
		}
	}
	return f, rows.Err()
}

func (s *SQLiteStore) RepairPathReserved(ctx context.Context, path string) (bool, error) {
	var reserved bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movie_files WHERE location=?)`, path).Scan(&reserved)
	return reserved, err
}

// CommitRepairFile preserves registered file IDs. A previously unknown video goes
// through the normal scan persistence path without guessing a vanished file's ID.
func (s *SQLiteStore) CommitRepairFile(ctx context.Context, f RepairFile, src, dst, code string, id storagehealth.FileIdentity, images []string) error {
	if f.ID == "" {
		result, err := s.PersistScanMovieWithIdentity(ctx, contracts.ScanFileResultDTO{Number: code, Path: dst, FileName: filepath.Base(dst)}, ScannedFileIdentity{Size: id.Size, MtimeNS: id.MtimeNS, OSFileID: id.OSFileID})
		if err != nil {
			return err
		}
		if result.Status != "imported" && result.Reason != "file_added" {
			return contracts.ErrDirectoryChanged
		}
		s.InvalidateStreamPathCache()
		return nil
	}
	return s.relocateMovieFile(ctx, src, dst, f.ID, images)
}

func (s *SQLiteStore) RepairArchivedImages(ctx context.Context, root string, f RepairFile, images []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movies WHERE id=? AND location=? AND coalesce(trashed_at,'')='')`, f.MovieID, f.Location).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return contracts.ErrDirectoryChanged
	}
	if err := repairImagesTx(ctx, tx, f.MovieID, root, filepath.Dir(f.Location), images); err != nil {
		return err
	}
	return tx.Commit()
}

func repairImagesTx(ctx context.Context, tx *sql.Tx, movieID, oldDir, newDir string, images []string) error {
	for _, name := range images {
		res, err := tx.ExecContext(ctx, `UPDATE media_assets SET local_path=?,updated_at=? WHERE movie_id=? AND local_path=? AND type IN ('cover','thumb','preview_image')`,
			filepath.Join(newDir, name), nowUTC(), movieID, filepath.Join(oldDir, name))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return contracts.ErrDirectoryChanged
		}
	}
	return nil
}
