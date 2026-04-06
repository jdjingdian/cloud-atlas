package migrate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

type fakeExecutor struct {
	queries []string
}

func (f *fakeExecutor) ExecContext(_ context.Context, query string, _ ...any) (any, error) {
	f.queries = append(f.queries, query)
	return nil, nil
}

func TestLoadFromDirSortsByVersion(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"002_second.sql": "SELECT 2;",
		"001_first.sql":  "SELECT 1;",
	}

	for name, sql := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o644); err != nil {
			t.Fatalf("write file: %v", err)
		}
	}

	migrations, err := LoadFromDir(dir)
	if err != nil {
		t.Fatalf("LoadFromDir returned error: %v", err)
	}
	if len(migrations) != 2 {
		t.Fatalf("expected 2 migrations, got %d", len(migrations))
	}
	if migrations[0].Version != 1 || migrations[1].Version != 2 {
		t.Fatalf("expected versions [1,2], got [%d,%d]", migrations[0].Version, migrations[1].Version)
	}
}

func TestApplyRunsAllMigrations(t *testing.T) {
	exec := &fakeExecutor{}
	migrations := []Migration{
		{Version: 1, Name: "001_init.sql", SQL: "CREATE TABLE test_a(id INTEGER);"},
		{Version: 2, Name: "002_next.sql", SQL: "CREATE TABLE test_b(id INTEGER);"},
	}

	if err := Apply(context.Background(), exec, migrations); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	if len(exec.queries) != 2 {
		t.Fatalf("expected 2 queries, got %d", len(exec.queries))
	}
}
