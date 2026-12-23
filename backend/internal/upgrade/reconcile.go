package upgrade

import (
	"fmt"
	"slices"
	"sort"
)

// ReconcileRules declares explicit, safe schema evolutions allowed during an upgrade.
type ReconcileRules struct {
	IgnoreTables          []string
	AllowAnyAddedTable    bool
	AllowAnyAddedColumn   bool
	AllowedAddedTables    []string
	AllowedAddedColumns   map[string][]string
	AllowedDroppedTables  []string
}

// ReconcileDifference describes one sanitized mismatch between pre- and post-upgrade snapshots.
type ReconcileDifference struct {
	Kind   string `json:"kind"` // integrity | foreign_key | missing_table | missing_column | row_count | missing_row | value_mismatch | config_mismatch
	Table  string `json:"table,omitempty"`
	Column string `json:"column,omitempty"`
	Detail string `json:"detail"`
}

// ReconcileReport summarizes full reconciliation without leaking sensitive user content.
type ReconcileReport struct {
	OK              bool                  `json:"ok"`
	TablesChecked   int                   `json:"tablesChecked"`
	RowsChecked     int                   `json:"rowsChecked"`
	ConfigsChecked  int                   `json:"configsChecked"`
	AddedTables     []string              `json:"addedTables,omitempty"`
	AddedColumns    map[string][]string   `json:"addedColumns,omitempty"`
	Differences     []ReconcileDifference `json:"differences,omitempty"`
}

// Reconcile compares every existing table, column, row, BLOB digest, and config hash between before and after.
func Reconcile(before, after Manifest, rules ReconcileRules) ReconcileReport {
	report := ReconcileReport{
		OK:           true,
		AddedColumns: make(map[string][]string),
	}
	addDiff := func(kind, table, col, detail string) {
		report.OK = false
		report.Differences = append(report.Differences, ReconcileDifference{
			Kind: kind, Table: table, Column: col, Detail: detail,
		})
	}

	if !after.QuickCheckOK {
		addDiff("integrity", "", "", "post-upgrade SQLite quick_check failed")
	}
	if after.ForeignKeyViolations > 0 {
		addDiff("foreign_key", "", "", fmt.Sprintf("post-upgrade foreign_key_check found %d violation(s)", after.ForeignKeyViolations))
	}

	ignoreSet := make(map[string]struct{}, len(rules.IgnoreTables)+1)
	ignoreSet["schema_migrations"] = struct{}{}
	for _, t := range rules.IgnoreTables {
		ignoreSet[t] = struct{}{}
	}

	// Sort table names for deterministic reports.
	beforeNames := make([]string, 0, len(before.Tables))
	for name := range before.Tables {
		beforeNames = append(beforeNames, name)
	}
	sort.Strings(beforeNames)

	for _, table := range beforeNames {
		if _, ignored := ignoreSet[table]; ignored {
			continue
		}
		bt := before.Tables[table]
		at, exists := after.Tables[table]
		if !exists {
			if slices.Contains(rules.AllowedDroppedTables, table) {
				continue
			}
			addDiff("missing_table", table, "", "table missing after upgrade")
			continue
		}
		report.TablesChecked++

		// Verify every original column still exists.
		afterColSet := make(map[string]struct{}, len(at.Columns))
		for _, c := range at.Columns {
			afterColSet[c] = struct{}{}
		}
		missingCol := false
		for _, c := range bt.Columns {
			if _, ok := afterColSet[c]; !ok {
				addDiff("missing_column", table, c, "original column missing after upgrade")
				missingCol = true
			}
		}
		if missingCol {
			continue
		}

		// Record newly added columns.
		beforeColSet := make(map[string]struct{}, len(bt.Columns))
		for _, c := range bt.Columns {
			beforeColSet[c] = struct{}{}
		}
		for _, c := range at.Columns {
			if _, ok := beforeColSet[c]; !ok {
				if !rules.AllowAnyAddedColumn && !slices.Contains(rules.AllowedAddedColumns[table], c) {
					addDiff("unexpected_column", table, c, "unexpected column added after upgrade")
				} else {
					report.AddedColumns[table] = append(report.AddedColumns[table], c)
				}
			}
		}

		if bt.RowCount != at.RowCount {
			addDiff("row_count", table, "", fmt.Sprintf("row count changed: before=%d after=%d", bt.RowCount, at.RowCount))
		}

		// Compare every original row by stable primary key and every original column hash.
		missingRows := 0
		mismatchedCells := 0
		for rowKey, beforeCols := range bt.RowCols {
			report.RowsChecked++
			afterCols, ok := at.RowCols[rowKey]
			if !ok {
				missingRows++
				continue
			}
			for _, col := range bt.Columns {
				if beforeCols[col] != afterCols[col] {
					mismatchedCells++
					if mismatchedCells <= 5 {
						addDiff("value_mismatch", table, col, "existing column value or BLOB digest changed")
					}
				}
			}
		}
		if missingRows > 0 {
			addDiff("missing_row", table, "", fmt.Sprintf("%d existing row(s) missing or key changed", missingRows))
		}
		if mismatchedCells > 5 {
			addDiff("value_mismatch", table, "", fmt.Sprintf("total mismatched cell digests: %d", mismatchedCells))
		}
	}

	// Track newly added tables.
	afterNames := make([]string, 0, len(after.Tables))
	for name := range after.Tables {
		afterNames = append(afterNames, name)
	}
	sort.Strings(afterNames)
	for _, table := range afterNames {
		if _, ignored := ignoreSet[table]; ignored {
			continue
		}
		if _, existed := before.Tables[table]; !existed {
			if !rules.AllowAnyAddedTable && !slices.Contains(rules.AllowedAddedTables, table) {
				addDiff("unexpected_table", table, "", "unexpected table added after upgrade")
			} else {
				report.AddedTables = append(report.AddedTables, table)
			}
		}
	}

	// Verify config file digests remained untouched.
	for name, bHash := range before.ConfigHashes {
		report.ConfigsChecked++
		aHash, ok := after.ConfigHashes[name]
		if !ok || aHash != bHash {
			addDiff("config_mismatch", "", name, "configuration file hash changed during upgrade")
		}
	}

	if len(report.AddedColumns) == 0 {
		report.AddedColumns = nil
	}
	return report
}
