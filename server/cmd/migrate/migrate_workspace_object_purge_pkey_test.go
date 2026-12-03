package main

import (
	"os"
	"strings"
	"testing"
)

func TestWorkspaceObjectPurgePrimaryKeySurvivesInline763(t *testing.T) {
	up766 := readMigrationSource(t, "766_workspace_object_purge_pkey_index.up.sql")
	up767 := readMigrationSource(t, "767_workspace_object_purge_pkey.up.sql")
	down767 := readMigrationSource(t, "767_workspace_object_purge_pkey.down.sql")
	const marker = "promoted from workspace_object_purge_pkey_idx"

	if _, ok := upMigrationConditions["766_workspace_object_purge_pkey_index"]; !ok {
		t.Fatal("766 must be skipped when workspace_object_purge already has a primary key")
	}
	if strings.Contains(stripSQLComments(up766), "CREATE UNIQUE INDEX CONCURRENTLY") &&
		strings.Count(stripSQLComments(up766), ";") != 1 {
		t.Fatal("766 must stay a single CREATE UNIQUE INDEX CONCURRENTLY statement")
	}
	if !strings.Contains(up767, "contype = 'p'") || !strings.Contains(up767, marker) {
		t.Fatal("767 must leave an existing primary key in place and mark only the key it attaches")
	}
	if !strings.Contains(up767, "DROP INDEX IF EXISTS workspace_object_purge_pkey_idx") {
		t.Fatal("767 must drop the extra unique index when the inline primary key is already present")
	}
	if !strings.Contains(down767, marker) {
		t.Fatal("767 down must not drop the inline primary key from the first published 763")
	}
}

func readMigrationSource(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile("../../migrations/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func stripSQLComments(sql string) string {
	var kept []string
	for _, line := range strings.Split(sql, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
