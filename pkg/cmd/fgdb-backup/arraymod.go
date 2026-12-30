// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package main

import (
	"fmt"
	"strings"
)

// oldArrayCastWarnings names array columns whose recorded cast has no width
// where IMPORT needs one. Backups taken before the array type-modifier fix
// recorded CHAR[] for every CHAR(n)[] column and bit[] for every BIT(n)[]
// column. A bare CHAR[] is CHAR(1)[], so IMPORT cuts longer values without an
// error, and a bare BIT[] is BIT(1)[], so IMPORT rejects longer values. The
// fixed tool writes CHAR(1)[] and bit(1)[] even for width 1. It still writes
// CHAR[] for a BPCHAR[] column, which has no width, and IMPORT cuts those
// values too, so that report is correct.
//
// The manifest does not hold the declared width, so an old backup of a real
// CHAR(1)[] or BIT(1)[] column is reported too, although it restores
// correctly. Other types are not reported: without a modifier they accept any
// width, and the column applies its own.
//
// Tables with no rows are skipped because nothing is imported for them. A nil
// selected map means every database.
func oldArrayCastWarnings(manifest Manifest, selected map[string]bool) []string {
	var warnings []string
	for _, table := range manifest.Tables {
		if table.RowCount == 0 || (selected != nil && !selected[table.Database]) {
			continue
		}
		for i, cast := range table.ArraySQL {
			effect := bareCastEffect(cast)
			if effect == "" {
				continue
			}
			column := fmt.Sprintf("#%d", i+1)
			if i < len(table.Columns) {
				column = table.Columns[i]
			}
			warnings = append(warnings, fmt.Sprintf(
				"%s column %s: the backup records the array cast %s without a width, as backups taken before the array type-modifier fix do. %s. A column declared with width 1 is not affected. Take a new backup with this version if the source still exists, and check this column after a restore",
				table.qualified(), column, cast, effect))
		}
	}
	return warnings
}

// bareCastEffect says what IMPORT does with a cast that lost its width, or
// returns "" when the cast is safe.
func bareCastEffect(cast string) string {
	switch strings.ToUpper(cast) {
	case "CHAR[]":
		return "IMPORT cuts CHAR(n)[] values to one character without an error"
	case "BIT[]":
		return "IMPORT rejects BIT(n)[] values when n is greater than 1"
	default:
		return ""
	}
}
