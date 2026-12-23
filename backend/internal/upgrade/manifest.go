// Package upgrade implements copy-based lossless SQLite upgrades, full row/BLOB reconciliation,
// fault recovery, and post-upgrade write rollback protection (REQ-0068).
package upgrade

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "github.com/glebarez/go-sqlite"
)

// TableManifest holds a sanitized snapshot of one table's schema and deterministic per-row hashes.
// No raw user content, media titles, or paths are stored in Manifest.
type TableManifest struct {
	Name       string            `json:"name"`
	Columns    []string          `json:"columns"`
	PrimaryKey []string          `json:"primaryKey"`
	RowCount   int               `json:"rowCount"`
	Rows       map[string]string `json:"-"` // rowKeyHash -> map[col]valHash encoded as JSON digest
	RowCols    map[string]map[string]string `json:"-"`
}

// Manifest captures a complete, sanitized database and config fingerprint for reconciliation.
type Manifest struct {
	QuickCheckOK         bool                     `json:"quickCheckOk"`
	ForeignKeyViolations int                      `json:"foreignKeyViolations"`
	Tables               map[string]TableManifest `json:"tables"`
	ConfigHashes         map[string]string        `json:"configHashes"`
}

// OpenReadOnlySQLite opens a SQLite database strictly in read-only mode.
func openReadOnlySQLite(path string) (*sql.DB, error) {
	q := url.Values{}
	q.Add("mode", "ro")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "foreign_keys(ON)")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// CaptureManifest inspects dbPath read-only and hashes every user table row column-by-column
// (including BLOB byte digests) plus any existing config files.
func CaptureManifest(ctx context.Context, dbPath string, configPaths []string) (Manifest, error) {
	m := Manifest{
		Tables:       make(map[string]TableManifest),
		ConfigHashes: make(map[string]string),
	}

	db, err := openReadOnlySQLite(dbPath)
	if err != nil {
		return m, fmt.Errorf("open db read-only: %w", err)
	}
	defer func() { _ = db.Close() }()

	var quick string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&quick); err != nil {
		return m, fmt.Errorf("quick_check: %w", err)
	}
	m.QuickCheckOK = strings.EqualFold(strings.TrimSpace(quick), "ok")

	fkRows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return m, fmt.Errorf("foreign_key_check: %w", err)
	}
	for fkRows.Next() {
		m.ForeignKeyViolations++
	}
	if err := fkRows.Err(); err != nil {
		_ = fkRows.Close()
		return m, err
	}
	_ = fkRows.Close()

	tableNames, err := listUserTables(ctx, db)
	if err != nil {
		return m, err
	}

	for _, table := range tableNames {
		tm, err := captureTableManifest(ctx, db, table)
		if err != nil {
			return m, fmt.Errorf("capture table %s: %w", table, err)
		}
		m.Tables[table] = tm
	}

	for _, cfgPath := range configPaths {
		if strings.TrimSpace(cfgPath) == "" {
			continue
		}
		h, err := hashFileSHA256(cfgPath)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return m, fmt.Errorf("hash config file: %w", err)
		}
		m.ConfigHashes[filepath.Base(cfgPath)] = h
	}
	return m, nil
}

func listUserTables(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT name FROM sqlite_master
		WHERE type='table' AND name NOT LIKE 'sqlite_%'
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func captureTableManifest(ctx context.Context, db *sql.DB, table string) (TableManifest, error) {
	tm := TableManifest{
		Name:    table,
		RowCols: make(map[string]map[string]string),
	}

	type colMeta struct {
		name string
		pk   int
	}
	infoRows, err := db.QueryContext(ctx, `PRAGMA table_info(`+quoteIdent(table)+`)`)
	if err != nil {
		return tm, err
	}
	var cols []colMeta
	for infoRows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := infoRows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			_ = infoRows.Close()
			return tm, err
		}
		cols = append(cols, colMeta{name: name, pk: pk})
		tm.Columns = append(tm.Columns, name)
	}
	if err := infoRows.Err(); err != nil {
		_ = infoRows.Close()
		return tm, err
	}
	_ = infoRows.Close()

	// Build PK column ordering.
	pkCols := make([]colMeta, 0)
	for _, c := range cols {
		if c.pk > 0 {
			pkCols = append(pkCols, c)
		}
	}
	sort.Slice(pkCols, func(i, j int) bool { return pkCols[i].pk < pkCols[j].pk })
	for _, c := range pkCols {
		tm.PrimaryKey = append(tm.PrimaryKey, c.name)
	}

	selectCols := make([]string, len(tm.Columns))
	colIdx := make(map[string]int, len(tm.Columns))
	for i, c := range tm.Columns {
		selectCols[i] = quoteIdent(c)
		colIdx[c] = i
	}

	orderBy := ""
	if len(tm.PrimaryKey) > 0 {
		quotedPK := make([]string, len(tm.PrimaryKey))
		for i, k := range tm.PrimaryKey {
			quotedPK[i] = quoteIdent(k)
		}
		orderBy = " ORDER BY " + strings.Join(quotedPK, ", ")
	}

	rows, err := db.QueryContext(ctx, `SELECT `+strings.Join(selectCols, ", ")+` FROM `+quoteIdent(table)+orderBy)
	if err != nil {
		return tm, err
	}
	defer rows.Close()

	rawVals := make([]any, len(tm.Columns))
	ptrs := make([]any, len(tm.Columns))
	for i := range rawVals {
		ptrs[i] = &rawVals[i]
	}

	seq := 0
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return tm, err
		}
		colHashes := make(map[string]string, len(tm.Columns))
		for i, c := range tm.Columns {
			colHashes[c] = hashSQLValue(rawVals[i])
		}

		var rowKey string
		if len(tm.PrimaryKey) > 0 {
			parts := make([]string, len(tm.PrimaryKey))
			for i, pkName := range tm.PrimaryKey {
				parts[i] = colHashes[pkName]
			}
			rowKey = hashString(strings.Join(parts, "|"))
		} else {
			// Tables without explicit PK fall back to full column digest + ordinal.
			raw, _ := json.Marshal(colHashes)
			rowKey = fmt.Sprintf("seq:%d:%s", seq, hashString(string(raw)))
		}
		seq++
		tm.RowCols[rowKey] = colHashes
	}
	if err := rows.Err(); err != nil {
		return tm, err
	}
	tm.RowCount = seq
	return tm, nil
}

func hashSQLValue(v any) string {
	h := sha256.New()
	switch x := v.(type) {
	case nil:
		_, _ = h.Write([]byte("N:"))
	case int64:
		_, _ = fmt.Fprintf(h, "I:%d", x)
	case float64:
		_, _ = fmt.Fprintf(h, "F:%.17g", x)
	case string:
		_, _ = h.Write([]byte("S:"))
		_, _ = h.Write([]byte(x))
	case []byte:
		_, _ = h.Write([]byte("B:"))
		_, _ = h.Write(x)
	default:
		_, _ = fmt.Fprintf(h, "U:%T:%v", x, x)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func hashFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
