package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
)

// During the additive library steps, compare all existing business tables
// before and after, including writes from triggers on migration receipts.
// Both passes use the same transaction and full table traversal, so we can
// stream even large binary assets without buffering the entire collection.
type catalogDigests map[string][sha256.Size]byte

func captureCatalog(ctx context.Context, tx *sql.Tx) (catalogDigests, error) {
	rows, err := tx.QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name<>'schema_migrations'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	digests := catalogDigests{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		digests[name] = [sha256.Size]byte{}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for name := range digests {
		sum, err := catalogTableDigest(ctx, tx, name)
		if err != nil {
			return nil, err
		}
		digests[name] = sum
	}
	return digests, nil
}
func (d catalogDigests) verify(ctx context.Context, tx *sql.Tx) error {
	for name, before := range d {
		after, err := catalogTableDigest(ctx, tx, name)
		if err != nil {
			return err
		}
		if before != after {
			return fmt.Errorf("library migration changed existing table %q", name)
		}
	}
	return nil
}
func catalogTableDigest(ctx context.Context, tx *sql.Tx, table string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	rows, err := tx.QueryContext(ctx, `SELECT * FROM "`+strings.ReplaceAll(table, `"`, `""`)+`" NOT INDEXED`)
	if err != nil {
		return sum, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return sum, err
	}
	hash := sha256.New()
	values := make([]any, len(cols))
	dest := make([]any, len(cols))
	var header [9]byte
	field := func(kind byte, value uint64) {
		header[0] = kind
		binary.LittleEndian.PutUint64(header[1:], value)
		hash.Write(header[:])
	}
	for i, name := range cols {
		dest[i] = &values[i]
		field('c', uint64(len(name)))
		hash.Write([]byte(name))
	}
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return sum, err
		}
		for _, v := range values {
			switch x := v.(type) {
			case nil:
				field('n', 0)
			case bool:
				if x {
					field('t', 1)
				} else {
					field('t', 0)
				}
			case int64:
				field('i', uint64(x))
			case float64:
				field('f', math.Float64bits(x))
			case string:
				field('s', uint64(len(x)))
				hash.Write([]byte(x))
			case []byte:
				field('b', uint64(len(x)))
				hash.Write(x)
			case time.Time:
				text := x.Format(time.RFC3339Nano)
				field('d', uint64(len(text)))
				hash.Write([]byte(text))
			default:
				return sum, fmt.Errorf("unknown column type %T in %q", v, table)
			}
		}
	}
	hash.Sum(sum[:0])
	return sum, rows.Err()
}
