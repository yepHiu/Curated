package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"curated-backend/internal/contracts"
	"github.com/google/uuid"
)

func (s *SQLiteStore) LibraryViews(ctx context.Context) (contracts.LibraryViewCatalog, error) {
	out := contracts.LibraryViewCatalog{Paths: []contracts.LibraryViewSource{}, Items: []contracts.LibraryView{}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	paths, err := tx.QueryContext(ctx, `SELECT v.source_key,v.title,v.path,v.owner,
        CASE WHEN v.owner<>'' THEN coalesce(r.category,c.category,'video')
             WHEN v.source_key LIKE 'comic:%' THEN 'comic'
             WHEN v.source_key LIKE 'photo:%' THEN 'photo' ELSE 'video' END
        FROM library_view_sources v
        LEFT JOIN local_source_categories c ON c.library_id=v.owner
        LEFT JOIN local_root_categories r ON r.root_id=substr(v.source_key,length('local:')+1) AND v.owner<>''
        ORDER BY v.title COLLATE NOCASE,v.path`)
	if err != nil {
		return out, err
	}
	defer paths.Close()
	for paths.Next() {
		var p contracts.LibraryViewSource
		if err := paths.Scan(&p.Key, &p.Title, &p.Path, &p.Owner, &p.MediaType); err != nil {
			return out, err
		}
		out.Paths = append(out.Paths, p)
	}
	if err := paths.Err(); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT v.id,v.name,coalesce(p.source_key,'') FROM library_views v
        LEFT JOIN library_view_paths p ON p.view_id=v.id ORDER BY v.rowid,p.source_key`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, key string
		if err := rows.Scan(&id, &name, &key); err != nil {
			return out, err
		}
		if len(out.Items) == 0 || out.Items[len(out.Items)-1].ID != id {
			out.Items = append(out.Items, contracts.LibraryView{ID: id, LibraryViewInput: contracts.LibraryViewInput{Name: name, Sources: []string{}}})
		}
		if key != "" {
			v := &out.Items[len(out.Items)-1]
			v.Sources = append(v.Sources, key)
		}
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SaveLibraryView(ctx context.Context, id string, input contracts.LibraryViewInput) (string, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || strings.EqualFold(name, "All library") || utf8.RuneCountInString(name) > 80 || strings.ContainsRune(name, 0) || len(input.Sources) == 0 {
		return "", ErrLibraryInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var conflict bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM library_views WHERE name=? AND id<>?)`, name, id).Scan(&conflict); err != nil {
		return "", err
	}
	if conflict {
		return "", ErrLibraryConflict
	}
	if id == "" {
		id = uuid.NewString()
		if _, err = tx.ExecContext(ctx, `INSERT INTO library_views(id,name) VALUES(?,?)`, id, name); err != nil {
			return "", err
		}
	} else {
		if err = tx.QueryRowContext(ctx, `UPDATE library_views SET name=? WHERE id=? RETURNING id`, name, id).Scan(&id); err != nil {
			return "", err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM library_view_paths WHERE view_id=?`, id); err != nil {
			return "", err
		}
	}
	for _, key := range input.Sources {
		res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO library_view_paths(view_id,source_key) SELECT ?,source_key FROM library_view_sources WHERE source_key=?`, id, key)
		if err != nil {
			return "", err
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return "", ErrLibraryInvalid
		}
	}
	return id, tx.Commit()
}

func (s *SQLiteStore) DeleteLibraryView(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM library_views WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

// A title spanning several drives belongs to every matching source, once.
func movieSourcePathIDs(roots []contracts.LibraryPathDTO, primary string, parts []string) []string {
	if len(parts) == 0 {
		parts = []string{primary}
	}
	var ids []string
	for _, root := range roots {
		for _, location := range parts {
			if location == "" || root.Path == "" {
				continue
			}
			rel, err := filepath.Rel(root.Path, location)
			if err == nil && filepath.IsLocal(rel) {
				ids = append(ids, root.ID)
				break
			}
		}
	}
	return ids
}
