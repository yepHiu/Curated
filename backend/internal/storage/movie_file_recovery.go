package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"curated-backend/internal/contracts"
	"curated-backend/internal/library/moviecode"
)

var (
	// ErrRecoveryCandidateNotFound is returned when a recovery candidate id does not exist.
	ErrRecoveryCandidateNotFound = errors.New("file recovery candidate not found")
	// ErrRecoveryCandidateInvalid is returned when a candidate is no longer pending or fails recheck.
	ErrRecoveryCandidateInvalid = errors.New("file recovery candidate is invalid or stale")
)

// ScannedFileIdentity supplies filesystem identity and optional bounded fingerprint during scan ingestion.
type ScannedFileIdentity struct {
	Size        int64
	MtimeNS     int64
	OSFileID    string
	PartialHash string
	DurationSec float64
	Resolution  string
	// VolumeVerified is true only when the backing volume identity matched the stored binding.
	VolumeVerified bool
}

// ScanReconcileOutcome extends ScanPersistOutcome with relocation / candidate creation details.
type ScanReconcileOutcome struct {
	ScanPersistOutcome
	FileID         string
	RelocatedFrom  string
	RestoredInSitu bool
	CandidateCount int
}

// PersistScanMovieWithIdentity ingests a scanned file while honoring vanished-file identity recovery:
// 1. Existing present path -> refresh identity/last_seen_at.
// 2. Existing vanished path with matching identity -> restore in place keeping original file_id.
// 3. Existing vanished path with different content -> archive vanished row under original_location and create new file + pending candidate.
// 4. New path uniquely matching ONE vanished file by (same verified volume + os_file_id) or (size + partial_hash) -> relocate keeping file_id.
// 5. Otherwise insert new file and create pending recovery candidate(s) for any ambiguous/same-code vanished file (never auto-linking by code/path alone).
func (s *SQLiteStore) PersistScanMovieWithIdentity(
	ctx context.Context,
	result contracts.ScanFileResultDTO,
	ident ScannedFileIdentity,
) (ScanReconcileOutcome, error) {
	if protected, e := s.TransferProtected(ctx, result.Path); e != nil || protected {
		return ScanReconcileOutcome{ScanPersistOutcome: ScanPersistOutcome{Status: "skipped", Reason: "transfer_copy"}}, e
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ScanReconcileOutcome{}, err
	}
	defer func() { _ = tx.Rollback() }()

	ts := nowUTC()
	cleanPath := filepath.Clean(result.Path)

	// Step 1: check exact existing location in movie_files.
	var existFileID, existMovieID, existStatus, existOSID, existHash, existTrashed string
	var existSize int64
	var existCode string
	pathErr := tx.QueryRowContext(ctx, `
		SELECT mf.id, mf.movie_id, mf.status, mf.os_file_id, mf.partial_hash, mf.file_size,
			m.code, COALESCE(NULLIF(mf.trashed_at,''),m.trashed_at,'')
		FROM movie_files mf
		JOIN movies m ON m.id = mf.movie_id
		WHERE mf.location = ?
		LIMIT 1`, cleanPath).
		Scan(&existFileID, &existMovieID, &existStatus, &existOSID, &existHash, &existSize, &existCode, &existTrashed)

	switch {
	case pathErr == nil:
		if movieRowIsTrashed(existTrashed) {
			if err := tx.Commit(); err != nil {
				return ScanReconcileOutcome{}, err
			}
			reason := "trashed_path_indexed"
			if normalizedScanCode(existCode) == normalizedScanCode(result.Number) {
				reason = "trashed_already_indexed"
			}
			return ScanReconcileOutcome{
				ScanPersistOutcome: ScanPersistOutcome{MovieID: existMovieID, Status: "skipped", Reason: reason},
				FileID:             existFileID,
			}, nil
		}

		if existStatus == "present" {
			// 确定内容被替换时清除旧版本的手动来源。仅路径或修改时间变化不足以判断替换。
			changedHash := existHash != "" && ident.PartialHash != "" && existHash != ident.PartialHash
			changedIdentity := ident.VolumeVerified && existOSID != "" && ident.OSFileID != "" && existOSID != ident.OSFileID && existSize > 0 && ident.Size > 0 && existSize != ident.Size
			if changedHash || changedIdentity {
				if _, err := tx.ExecContext(ctx, `UPDATE movie_files SET ltx_manual=0,ltx_auto=? WHERE id=?`, moviecode.IsLTX(cleanPath), existFileID); err != nil {
					return ScanReconcileOutcome{}, err
				}
			}
			if err := updateFileIdentityTx(ctx, tx, existFileID, ident, ts); err != nil {
				return ScanReconcileOutcome{}, err
			}
			if normalizedScanCode(existCode) == normalizedScanCode(result.Number) {
				if _, err := tx.ExecContext(ctx, `UPDATE movie_files SET part_index=? WHERE id=?`, moviecode.ExtractPartIndex(cleanPath, result.Number), existFileID); err != nil {
					return ScanReconcileOutcome{}, err
				}
			}
			if err := tx.Commit(); err != nil {
				return ScanReconcileOutcome{}, err
			}
			reason := "path_already_indexed"
			if normalizedScanCode(existCode) == normalizedScanCode(result.Number) {
				reason = "already_indexed"
			}
			return ScanReconcileOutcome{
				ScanPersistOutcome: ScanPersistOutcome{MovieID: existMovieID, Status: "skipped", Reason: reason},
				FileID:             existFileID,
			}, nil
		}

		// Existing row at this exact path is VANISHED. Decide: same file returned, or different cut replaced it!
		if identitiesMatch(existOSID, existSize, existHash, ident) {
			if _, err := tx.ExecContext(ctx, `
				UPDATE movie_files
				SET status='present', vanished_at='', vanished_reason='', original_location='',
					last_seen_at=?, file_size=CASE WHEN ?>0 THEN ? ELSE file_size END,
					file_mtime_ns=CASE WHEN ?>0 THEN ? ELSE file_mtime_ns END,
					os_file_id=CASE WHEN ?!='' THEN ? ELSE os_file_id END,
					partial_hash=CASE WHEN ?!='' THEN ? ELSE partial_hash END,
					duration_sec=CASE WHEN ?>0 THEN ? ELSE duration_sec END,
					resolution=CASE WHEN ?!='' THEN ? ELSE resolution END
				WHERE id=?`,
				ts, ident.Size, ident.Size, ident.MtimeNS, ident.MtimeNS,
				ident.OSFileID, ident.OSFileID, ident.PartialHash, ident.PartialHash,
				ident.DurationSec, ident.DurationSec, ident.Resolution, ident.Resolution, existFileID); err != nil {
				return ScanReconcileOutcome{}, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE movie_file_recovery_candidates SET status='expired', updated_at=?, resolved_at=? WHERE vanished_file_id=? AND status='pending'`, ts, ts, existFileID); err != nil {
				return ScanReconcileOutcome{}, err
			}
			if err := updateMoviePrimaryLocationTx(ctx, tx, existMovieID); err != nil {
				return ScanReconcileOutcome{}, err
			}
			if err := tx.Commit(); err != nil {
				return ScanReconcileOutcome{}, err
			}
			s.InvalidateStreamPathCache()
			return ScanReconcileOutcome{
				ScanPersistOutcome: ScanPersistOutcome{MovieID: existMovieID, Status: "updated", Reason: "file_restored"},
				FileID:             existFileID,
				RestoredInSitu:     true,
			}, nil
		}

		// Different file/cut replaced the vanished path! Archive old vanished record without dropping FK rows.
		parkedLoc := "vanished://" + existFileID + "/" + cleanPath
		if _, err := tx.ExecContext(ctx, `
			UPDATE movie_files
			SET original_location = CASE WHEN original_location='' THEN location ELSE original_location END,
				location = ?
			WHERE id = ?`, parkedLoc, existFileID); err != nil {
			return ScanReconcileOutcome{}, err
		}
		newFileID := newDistinctFileID(existMovieID, cleanPath, ident)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO movie_files (id, movie_id, location, part_index, status, last_seen_at, file_size, file_mtime_ns, os_file_id, partial_hash, duration_sec, resolution)
			VALUES (?, ?, ?, ?, 'present', ?, ?, ?, ?, ?, ?, ?)`,
			newFileID, existMovieID, cleanPath, moviecode.ExtractPartIndex(cleanPath, result.Number), ts,
			ident.Size, ident.MtimeNS, ident.OSFileID, ident.PartialHash, ident.DurationSec, ident.Resolution); err != nil {
			return ScanReconcileOutcome{}, err
		}
		created, err := upsertRecoveryCandidateTx(ctx, tx, existFileID, cleanPath, newFileID, ident, "same_path_changed", ts)
		if err != nil {
			return ScanReconcileOutcome{}, err
		}
		if err := updateMoviePrimaryLocationTx(ctx, tx, existMovieID); err != nil {
			return ScanReconcileOutcome{}, err
		}
		if err := tx.Commit(); err != nil {
			return ScanReconcileOutcome{}, err
		}
		s.InvalidateStreamPathCache()
		return ScanReconcileOutcome{
			ScanPersistOutcome: ScanPersistOutcome{MovieID: existMovieID, Status: "updated", Reason: "path_replaced_candidate"},
			FileID:             newFileID,
			CandidateCount:     created,
		}, nil

	case !errors.Is(pathErr, sql.ErrNoRows):
		return ScanReconcileOutcome{}, pathErr
	}

	// Step 2: New path — attempt strict 1-to-1 identity match against vanished non-trashed files!
	type vanishedRow struct {
		id, movieID, loc, origLoc, osID, hash string
		size                                  int64
	}
	loadVanished := func(where string, args ...any) ([]vanishedRow, error) {
		rows, err := tx.QueryContext(ctx, `
			SELECT mf.id, mf.movie_id, mf.location, mf.original_location, mf.os_file_id, mf.partial_hash, mf.file_size
			FROM movie_files mf
			JOIN movies m ON m.id = mf.movie_id
			WHERE mf.trashed_at='' AND mf.status='vanished' AND (m.trashed_at IS NULL OR TRIM(m.trashed_at)='') AND `+where, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []vanishedRow
		for rows.Next() {
			var v vanishedRow
			if err := rows.Scan(&v.id, &v.movieID, &v.loc, &v.origLoc, &v.osID, &v.hash, &v.size); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}

	var autoMatches []vanishedRow
	if ident.VolumeVerified && ident.OSFileID != "" {
		matches, err := loadVanished(`mf.os_file_id = ?`, ident.OSFileID)
		if err != nil {
			return ScanReconcileOutcome{}, err
		}
		autoMatches = matches
	}
	if len(autoMatches) == 0 && ident.VolumeVerified && ident.Size > 0 && ident.PartialHash != "" {
		matches, err := loadVanished(`mf.file_size = ? AND mf.partial_hash = ?`, ident.Size, ident.PartialHash)
		if err != nil {
			return ScanReconcileOutcome{}, err
		}
		autoMatches = matches
	}

	if len(autoMatches) == 1 {
		v := autoMatches[0]
		oldDisplay := v.loc
		if v.origLoc != "" {
			oldDisplay = v.origLoc
		}
		// Skip auto-relink if the user explicitly rejected this exact pair previously.
		var rejected int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM movie_file_recovery_candidates WHERE vanished_file_id=? AND candidate_path=? AND status='rejected'`, v.id, cleanPath).Scan(&rejected)
		if rejected == 0 {
			if _, err := tx.ExecContext(ctx, `
				UPDATE movie_files
				SET location=?, original_location='', part_index=?, status='present',
					vanished_at='', vanished_reason='', last_seen_at=?,
					file_size=CASE WHEN ?>0 THEN ? ELSE file_size END,
					file_mtime_ns=CASE WHEN ?>0 THEN ? ELSE file_mtime_ns END,
					os_file_id=CASE WHEN ?!='' THEN ? ELSE os_file_id END,
					partial_hash=CASE WHEN ?!='' THEN ? ELSE partial_hash END,
					duration_sec=CASE WHEN ?>0 THEN ? ELSE duration_sec END,
					resolution=CASE WHEN ?!='' THEN ? ELSE resolution END
				WHERE id=?`,
				cleanPath, moviecode.ExtractPartIndex(cleanPath, result.Number), ts,
				ident.Size, ident.Size, ident.MtimeNS, ident.MtimeNS,
				ident.OSFileID, ident.OSFileID, ident.PartialHash, ident.PartialHash,
				ident.DurationSec, ident.DurationSec, ident.Resolution, ident.Resolution, v.id); err != nil {
				return ScanReconcileOutcome{}, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE movie_file_recovery_candidates SET status='expired', updated_at=?, resolved_at=? WHERE vanished_file_id=? AND status='pending'`, ts, ts, v.id); err != nil {
				return ScanReconcileOutcome{}, err
			}
			if err := updateMoviePrimaryLocationTx(ctx, tx, v.movieID); err != nil {
				return ScanReconcileOutcome{}, err
			}
			if err := tx.Commit(); err != nil {
				return ScanReconcileOutcome{}, err
			}
			s.InvalidateStreamPathCache()
			return ScanReconcileOutcome{
				ScanPersistOutcome: ScanPersistOutcome{MovieID: v.movieID, Status: "updated", Reason: "file_relocated"},
				FileID:             v.id,
				RelocatedFrom:      oldDisplay,
			}, nil
		}
	}

	// Step 3: No unique automatic match. Insert normal movie/file record (never auto-linking vanished rows).
	identity := normalizedScanCode(result.Number)
	matched, queryErr := lookupScanMovie(ctx, tx, `REPLACE(REPLACE(REPLACE(REPLACE(UPPER(code), '-', ''), '_', ''), ' ', ''), 'FC2PPV', 'FC2') = ?`, identity)

	var movieID string
	var status, reason string
	switch {
	case errors.Is(queryErr, sql.ErrNoRows):
		movieID = moviecode.NormalizeForStorageID(result.Number)
		_, err = tx.ExecContext(ctx, `
			INSERT INTO movies (
				id, title, code, studio, summary, runtime_minutes, rating, is_favorite, added_at, location, resolution, year, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			movieID, result.Number, result.Number, "Unknown", "Metadata pending scrape.",
			0, 0, 0, ts, cleanPath,
			strings.TrimPrefix(strings.ToLower(filepath.Ext(cleanPath)), "."), 0, ts, ts)
		if isSQLiteUniqueConstraint(err) {
			if err := tx.Commit(); err != nil {
				return ScanReconcileOutcome{}, err
			}
			return ScanReconcileOutcome{
				ScanPersistOutcome: ScanPersistOutcome{MovieID: movieID, Status: "skipped", Reason: "unique_constraint"},
			}, nil
		}
		if err != nil {
			return ScanReconcileOutcome{}, err
		}
		status = "imported"
	case queryErr != nil:
		return ScanReconcileOutcome{}, queryErr
	default:
		if movieRowIsTrashed(matched.trashedAt) {
			if err := tx.Commit(); err != nil {
				return ScanReconcileOutcome{}, err
			}
			return ScanReconcileOutcome{
				ScanPersistOutcome: ScanPersistOutcome{MovieID: matched.id, Status: "skipped", Reason: "trashed_code_indexed"},
			}, nil
		}
		movieID = matched.id
		status = "updated"
		reason = "file_added"
	}

	newFileID := newDistinctFileID(movieID, cleanPath, ident)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO movie_files (id, movie_id, location, part_index, status, last_seen_at, file_size, file_mtime_ns, os_file_id, partial_hash, duration_sec, resolution)
		VALUES (?, ?, ?, ?, 'present', ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(location) DO UPDATE SET
			part_index = excluded.part_index,
			status = 'present',
			last_seen_at = excluded.last_seen_at,
			file_size = CASE WHEN excluded.file_size > 0 THEN excluded.file_size ELSE movie_files.file_size END,
			file_mtime_ns = CASE WHEN excluded.file_mtime_ns > 0 THEN excluded.file_mtime_ns ELSE movie_files.file_mtime_ns END,
			os_file_id = CASE WHEN excluded.os_file_id != '' THEN excluded.os_file_id ELSE movie_files.os_file_id END,
			partial_hash = CASE WHEN excluded.partial_hash != '' THEN excluded.partial_hash ELSE movie_files.partial_hash END,
			duration_sec = CASE WHEN excluded.duration_sec > 0 THEN excluded.duration_sec ELSE movie_files.duration_sec END,
			resolution = CASE WHEN excluded.resolution != '' THEN excluded.resolution ELSE movie_files.resolution END`,
		newFileID, movieID, cleanPath, moviecode.ExtractPartIndex(cleanPath, result.Number), ts,
		ident.Size, ident.MtimeNS, ident.OSFileID, ident.PartialHash, ident.DurationSec, ident.Resolution); err != nil {
		return ScanReconcileOutcome{}, err
	}
	// Resolve the canonical stored file ID (e.g. legacy trigger may have inserted '<movieID>:primary').
	_ = tx.QueryRowContext(ctx, `SELECT id FROM movie_files WHERE location = ? LIMIT 1`, cleanPath).Scan(&newFileID)
	if err := updateMoviePrimaryLocationTx(ctx, tx, movieID); err != nil {
		return ScanReconcileOutcome{}, err
	}

	// Step 4: Create pending recovery candidates for ambiguous hash matches or same-movie vanished files.
	candCount := 0
	if len(autoMatches) > 1 {
		for _, v := range autoMatches {
			n, err := upsertRecoveryCandidateTx(ctx, tx, v.id, cleanPath, newFileID, ident, "ambiguous_multi", ts)
			if err != nil {
				return ScanReconcileOutcome{}, err
			}
			candCount += n
		}
	} else {
		// Cross-volume hash match -> needs manual confirmation (never auto-relink without verified volume identity).
		if !ident.VolumeVerified && ident.Size > 0 && ident.PartialHash != "" {
			hashMatches, err := loadVanished(`mf.file_size = ? AND mf.partial_hash = ?`, ident.Size, ident.PartialHash)
			if err != nil {
				return ScanReconcileOutcome{}, err
			}
			for _, v := range hashMatches {
				n, err := upsertRecoveryCandidateTx(ctx, tx, v.id, cleanPath, newFileID, ident, "cross_volume_hash", ts)
				if err != nil {
					return ScanReconcileOutcome{}, err
				}
				candCount += n
			}
		}
		// Same-movie vanished part(s) without matching identity -> code candidate for manual review.
		sameMovieVanished, err := loadVanished(`mf.movie_id = ?`, movieID)
		if err != nil {
			return ScanReconcileOutcome{}, err
		}
		for _, v := range sameMovieVanished {
			n, err := upsertRecoveryCandidateTx(ctx, tx, v.id, cleanPath, newFileID, ident, "code_candidate", ts)
			if err != nil {
				return ScanReconcileOutcome{}, err
			}
			candCount += n
		}
	}

	if err := tx.Commit(); err != nil {
		return ScanReconcileOutcome{}, err
	}
	s.notifyWishlistLinksChanged()
	return ScanReconcileOutcome{
		ScanPersistOutcome: ScanPersistOutcome{MovieID: movieID, Status: status, Reason: reason},
		FileID:             newFileID,
		CandidateCount:     candCount,
	}, nil
}

func identitiesMatch(existOSID string, existSize int64, existHash string, incoming ScannedFileIdentity) bool {
	if incoming.VolumeVerified && existOSID != "" && incoming.OSFileID != "" && existOSID == incoming.OSFileID {
		if existSize == 0 || incoming.Size == 0 || existSize == incoming.Size {
			return true
		}
	}
	if existSize > 0 && existHash != "" && incoming.Size > 0 && incoming.PartialHash != "" {
		return existSize == incoming.Size && existHash == incoming.PartialHash
	}
	return false
}

func newDistinctFileID(movieID, path string, ident ScannedFileIdentity) string {
	sum := sha256.Sum256([]byte(movieID + "\x00" + path + "\x00" + ident.OSFileID + "\x00" + ident.PartialHash + "\x00" + newOpaqueMetadataID("v")))
	return fmt.Sprintf("file-%x", sum[:12])
}

func updateFileIdentityTx(ctx context.Context, tx *sql.Tx, fileID string, ident ScannedFileIdentity, ts string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE movie_files SET
			last_seen_at = ?,
			file_size = CASE WHEN ? > 0 THEN ? ELSE file_size END,
			file_mtime_ns = CASE WHEN ? > 0 THEN ? ELSE file_mtime_ns END,
			os_file_id = CASE WHEN ? != '' THEN ? ELSE os_file_id END,
			partial_hash = CASE WHEN ? != '' THEN ? ELSE partial_hash END,
			duration_sec = CASE WHEN ? > 0 THEN ? ELSE duration_sec END,
			resolution = CASE WHEN ? != '' THEN ? ELSE resolution END
		WHERE id = ?`,
		ts,
		ident.Size, ident.Size,
		ident.MtimeNS, ident.MtimeNS,
		ident.OSFileID, ident.OSFileID,
		ident.PartialHash, ident.PartialHash,
		ident.DurationSec, ident.DurationSec,
		ident.Resolution, ident.Resolution,
		fileID)
	return err
}

func upsertRecoveryCandidateTx(
	ctx context.Context,
	tx *sql.Tx,
	vanishedFileID, candPath, candFileID string,
	ident ScannedFileIdentity,
	matchKind, ts string,
) (int, error) {
	var existingStatus string
	err := tx.QueryRowContext(ctx, `
		SELECT status FROM movie_file_recovery_candidates
		WHERE vanished_file_id = ? AND candidate_path = ?
		ORDER BY created_at DESC LIMIT 1`, vanishedFileID, candPath).Scan(&existingStatus)
	if err == nil {
		// Never resurrect a rejected pair or duplicate a pending one.
		return 0, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO movie_file_recovery_candidates (
			id, vanished_file_id, candidate_path, candidate_file_id,
			candidate_size, candidate_os_file_id, candidate_partial_hash,
			candidate_duration_sec, candidate_resolution, match_kind, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?)`,
		newOpaqueMetadataID("rcand"), vanishedFileID, candPath, candFileID,
		ident.Size, ident.OSFileID, ident.PartialHash,
		ident.DurationSec, ident.Resolution, matchKind, ts, ts)
	if err != nil {
		return 0, err
	}
	return 1, nil
}

// ReconcileMissingFilesUnderRoot marks unseen active present movie_files under rootPath as vanished
// ONLY when rootOnline && volumeVerified && walkCompleteWithoutErrors and a second os.Stat returns os.ErrNotExist.
func (s *SQLiteStore) ReconcileMissingFilesUnderRoot(
	ctx context.Context,
	rootPath string,
	seenPaths map[string]struct{},
	rootOnline bool,
	volumeVerified bool,
	walkCompleteWithoutErrors bool,
) (int, error) {
	if !rootOnline || !volumeVerified || !walkCompleteWithoutErrors {
		return 0, nil
	}
	cleanRoot := filepath.Clean(strings.TrimSpace(rootPath))
	if cleanRoot == "" || cleanRoot == "." {
		return 0, nil
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT mf.id, mf.movie_id, mf.location
		FROM movie_files mf
		JOIN movies m ON m.id = mf.movie_id
		WHERE mf.trashed_at='' AND mf.status = 'present' AND (m.trashed_at IS NULL OR TRIM(m.trashed_at) = '')`)
	if err != nil {
		return 0, err
	}
	type candidate struct {
		id, movieID, loc string
	}
	var toCheck []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.movieID, &c.loc); err != nil {
			_ = rows.Close()
			return 0, err
		}
		if pathWithinRoot(c.loc, cleanRoot) {
			if _, ok := seenPaths[filepath.Clean(c.loc)]; !ok {
				toCheck = append(toCheck, c)
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	_ = rows.Close()

	ts := nowUTC()
	marked := 0
	affectedMovies := make(map[string]struct{})
	for _, c := range toCheck {
		_, statErr := os.Stat(c.loc)
		// Strict rule: ONLY explicit os.ErrNotExist on an online verified root establishes absence.
		if !errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		res, err := s.db.ExecContext(ctx, `
			UPDATE movie_files
			SET status = 'vanished', vanished_at = ?, vanished_reason = 'missing_on_online_storage'
			WHERE id = ? AND trashed_at='' AND status = 'present'`, ts, c.id)
		if err != nil {
			return marked, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			marked++
			affectedMovies[c.movieID] = struct{}{}
		}
	}

	if len(affectedMovies) > 0 {
		tx, err := s.db.BeginTx(ctx, nil)
		if err == nil {
			for movieID := range affectedMovies {
				_ = updateMoviePrimaryLocationTx(ctx, tx, movieID)
			}
			_ = tx.Commit()
		}
		s.InvalidateStreamPathCache()
	}
	return marked, nil
}

func pathWithinRoot(path, root string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// GetFileRecoverySnapshot returns vanished movie files and recovery candidates for read-only Library Health review.
func (s *SQLiteStore) GetFileRecoverySnapshot(ctx context.Context) (contracts.FileRecoverySnapshotDTO, error) {
	out := contracts.FileRecoverySnapshotDTO{
		VanishedFiles: make([]contracts.MovieFileDTO, 0),
		Candidates:    make([]contracts.MovieFileRecoveryCandidateDTO, 0),
	}

	vRows, err := s.db.QueryContext(ctx, `
		SELECT mf.id, mf.part_index, COALESCE(NULLIF(mf.original_location, ''), mf.location),
			mf.status, mf.vanished_at, mf.vanished_reason, mf.file_size, mf.duration_sec, mf.resolution
		FROM movie_files mf
		JOIN movies m ON m.id = mf.movie_id
		WHERE mf.trashed_at='' AND mf.status = 'vanished' AND (m.trashed_at IS NULL OR TRIM(m.trashed_at) = '')
		ORDER BY mf.vanished_at DESC, mf.id ASC`)
	if err != nil {
		return out, err
	}
	for vRows.Next() {
		var f contracts.MovieFileDTO
		if err := vRows.Scan(&f.ID, &f.PartIndex, &f.Location, &f.Status, &f.VanishedAt, &f.VanishedReason, &f.FileSize, &f.DurationSec, &f.Resolution); err != nil {
			_ = vRows.Close()
			return out, err
		}
		f.FileName = filepath.Base(f.Location)
		out.VanishedFiles = append(out.VanishedFiles, f)
	}
	if err := vRows.Err(); err != nil {
		_ = vRows.Close()
		return out, err
	}
	_ = vRows.Close()

	cRows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.vanished_file_id, mf.movie_id, m.code,
			COALESCE(NULLIF(TRIM(m.user_title), ''), m.title),
			COALESCE(NULLIF(mf.original_location, ''), mf.location),
			mf.part_index, mf.file_size, mf.duration_sec, mf.resolution, mf.vanished_at,
			c.candidate_path, c.candidate_file_id, c.candidate_size, c.candidate_duration_sec, c.candidate_resolution,
			c.match_kind, c.status, c.created_at, c.resolved_at
		FROM movie_file_recovery_candidates c
		JOIN movie_files mf ON mf.id = c.vanished_file_id
		JOIN movies m ON m.id = mf.movie_id
		WHERE mf.trashed_at='' AND c.status IN ('pending', 'accepted', 'rejected')
		ORDER BY CASE WHEN c.status = 'pending' THEN 0 ELSE 1 END, c.created_at DESC`)
	if err != nil {
		return out, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var dto contracts.MovieFileRecoveryCandidateDTO
		if err := cRows.Scan(
			&dto.ID, &dto.VanishedFileID, &dto.MovieID, &dto.MovieCode, &dto.MovieTitle,
			&dto.VanishedPath, &dto.VanishedPartIndex, &dto.VanishedSize, &dto.VanishedDurationSec, &dto.VanishedResolution, &dto.VanishedAt,
			&dto.CandidatePath, &dto.CandidateFileID, &dto.CandidateSize, &dto.CandidateDurationSec, &dto.CandidateResolution,
			&dto.MatchKind, &dto.Status, &dto.CreatedAt, &dto.ResolvedAt,
		); err != nil {
			return out, err
		}
		out.Candidates = append(out.Candidates, dto)
	}
	return out, cRows.Err()
}

// ConfirmFileRecoveryCandidate verifies the candidate still exists on disk with matching size/identity,
// frees the path if indexed as a separate file row, and relinks the vanished file row keeping its original file_id.
func (s *SQLiteStore) ConfirmFileRecoveryCandidate(ctx context.Context, candidateID string) (contracts.MovieFileRecoveryCandidateDTO, error) {
	candidateID = strings.TrimSpace(candidateID)
	if candidateID == "" {
		return contracts.MovieFileRecoveryCandidateDTO{}, ErrRecoveryCandidateNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return contracts.MovieFileRecoveryCandidateDTO{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var vanishedID, movieID, candPath, candFileID, candOSID, candHash, candResolution, status, trashedAt string
	var candSize int64
	var candDurationSec float64
	err = tx.QueryRowContext(ctx, `
		SELECT c.vanished_file_id, mf.movie_id, c.candidate_path, c.candidate_file_id,
			c.candidate_size, c.candidate_os_file_id, c.candidate_partial_hash,
			c.candidate_duration_sec, c.candidate_resolution, c.status, IFNULL(m.trashed_at, '')
		FROM movie_file_recovery_candidates c
		JOIN movie_files mf ON mf.id = c.vanished_file_id
		JOIN movies m ON m.id = mf.movie_id
		WHERE mf.trashed_at='' AND c.id = ? AND NOT EXISTS(SELECT 1 FROM movie_files candidate WHERE candidate.id=c.candidate_file_id AND candidate.trashed_at<>'')`, candidateID).
		Scan(&vanishedID, &movieID, &candPath, &candFileID, &candSize, &candOSID, &candHash, &candDurationSec, &candResolution, &status, &trashedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.MovieFileRecoveryCandidateDTO{}, ErrRecoveryCandidateNotFound
	}
	if err != nil {
		return contracts.MovieFileRecoveryCandidateDTO{}, err
	}
	if status != "pending" || movieRowIsTrashed(trashedAt) {
		return contracts.MovieFileRecoveryCandidateDTO{}, ErrRecoveryCandidateInvalid
	}

	// Live re-check that candidate still exists on disk before mutating DB!
	info, statErr := os.Stat(candPath)
	if statErr != nil || !info.Mode().IsRegular() {
		return contracts.MovieFileRecoveryCandidateDTO{}, fmt.Errorf("%w: candidate file no longer accessible", ErrRecoveryCandidateInvalid)
	}
	if candSize > 0 && info.Size() != candSize {
		return contracts.MovieFileRecoveryCandidateDTO{}, fmt.Errorf("%w: candidate file size changed", ErrRecoveryCandidateInvalid)
	}

	ts := nowUTC()
	if candFileID != "" && candFileID != vanishedID {
		// Remove the duplicate newly-indexed row ONLY if it has no user frames/subtitles attached to avoid data loss.
		var frameCount, subCount int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM curated_frames WHERE file_id = ?`, candFileID).Scan(&frameCount)
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM subtitle_jobs WHERE file_id = ?`, candFileID).Scan(&subCount)
		if frameCount > 0 || subCount > 0 {
			return contracts.MovieFileRecoveryCandidateDTO{}, fmt.Errorf("%w: candidate file already has user frames or subtitles", ErrRecoveryCandidateInvalid)
		}
		// 人工确认属于同一文件后再合并两个来源，未确认的候选不能串标。
		if _, err := tx.ExecContext(ctx, `UPDATE movie_files SET
   ltx_manual=ltx_manual OR EXISTS(SELECT 1 FROM movie_files WHERE id=? AND ltx_manual=1),
   ltx_auto=ltx_auto OR EXISTS(SELECT 1 FROM movie_files WHERE id=? AND ltx_auto=1)
   WHERE id=?`, candFileID, candFileID, vanishedID); err != nil {
			return contracts.MovieFileRecoveryCandidateDTO{}, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM movie_files WHERE id = ?`, candFileID); err != nil {
			return contracts.MovieFileRecoveryCandidateDTO{}, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE movie_files
		SET location = ?, original_location = '', status = 'present', vanished_at = '', vanished_reason = '',
			last_seen_at = ?, file_size = ?,
			os_file_id = CASE WHEN ? != '' THEN ? ELSE os_file_id END,
			partial_hash = CASE WHEN ? != '' THEN ? ELSE partial_hash END,
			duration_sec = CASE WHEN ? > 0 THEN ? ELSE duration_sec END,
			resolution = CASE WHEN ? != '' THEN ? ELSE resolution END
		WHERE id = ?`,
		candPath, ts, info.Size(), candOSID, candOSID, candHash, candHash,
		candDurationSec, candDurationSec, candResolution, candResolution, vanishedID); err != nil {
		return contracts.MovieFileRecoveryCandidateDTO{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE movie_file_recovery_candidates SET status='accepted', updated_at=?, resolved_at=? WHERE id=?`, ts, ts, candidateID); err != nil {
		return contracts.MovieFileRecoveryCandidateDTO{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE movie_file_recovery_candidates
		SET status='expired', updated_at=?, resolved_at=?
		WHERE status='pending' AND id != ? AND (vanished_file_id = ? OR candidate_path = ?)`,
		ts, ts, candidateID, vanishedID, candPath); err != nil {
		return contracts.MovieFileRecoveryCandidateDTO{}, err
	}
	if err := updateMoviePrimaryLocationTx(ctx, tx, movieID); err != nil {
		return contracts.MovieFileRecoveryCandidateDTO{}, err
	}
	if err := tx.Commit(); err != nil {
		return contracts.MovieFileRecoveryCandidateDTO{}, err
	}
	s.InvalidateStreamPathCache()
	return contracts.MovieFileRecoveryCandidateDTO{
		ID: candidateID, VanishedFileID: vanishedID, MovieID: movieID,
		CandidatePath: candPath, Status: "accepted", ResolvedAt: ts,
	}, nil
}

// RejectFileRecoveryCandidate marks a candidate rejected and preserves both records separately.
func (s *SQLiteStore) RejectFileRecoveryCandidate(ctx context.Context, candidateID string) error {
	candidateID = strings.TrimSpace(candidateID)
	if candidateID == "" {
		return ErrRecoveryCandidateNotFound
	}
	ts := nowUTC()
	res, err := s.db.ExecContext(ctx, `
		UPDATE movie_file_recovery_candidates
		SET status = 'rejected', updated_at = ?, resolved_at = ?
		WHERE id = ? AND status = 'pending'`, ts, ts, candidateID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrRecoveryCandidateNotFound
	}
	return nil
}

// HasVanishedFileWithSize checks lazily whether any vanished file matches size (used for remote drives).
func (s *SQLiteStore) HasVanishedFileWithSize(ctx context.Context, size int64) (bool, error) {
	if size <= 0 {
		return false, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM movie_files WHERE trashed_at='' AND status = 'vanished' AND file_size = ?`, size).Scan(&count)
	return count > 0, err
}

// LookupCachedFilePartialHash returns the cached partial hash when path, size, and mtime match.
func (s *SQLiteStore) LookupCachedFilePartialHash(ctx context.Context, cleanPath string, size, mtimeNS int64) (string, bool) {
	if size <= 0 || mtimeNS == 0 {
		return "", false
	}
	var h string
	err := s.db.QueryRowContext(ctx, `
		SELECT partial_hash FROM movie_files
		WHERE location = ? AND status = 'present' AND file_size = ? AND file_mtime_ns = ? AND partial_hash != ''
		LIMIT 1`, cleanPath, size, mtimeNS).Scan(&h)
	if err != nil || h == "" {
		return "", false
	}
	return h, true
}
