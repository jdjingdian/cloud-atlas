package migrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Migration struct {
	Version int
	Name    string
	SQL     string
}

type SQLExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (any, error)
}

func LoadFromDir(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migration dir: %w", err)
	}

	migrations := make([]Migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if filepath.Ext(entry.Name()) != ".sql" {
			continue
		}

		version, err := parseVersion(entry.Name())
		if err != nil {
			return nil, err
		}

		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", entry.Name(), err)
		}

		migrations = append(migrations, Migration{
			Version: version,
			Name:    entry.Name(),
			SQL:     string(content),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})

	for i := 1; i < len(migrations); i++ {
		if migrations[i].Version == migrations[i-1].Version {
			return nil, fmt.Errorf("duplicate migration version: %d", migrations[i].Version)
		}
	}

	return migrations, nil
}

func Apply(ctx context.Context, exec SQLExecutor, migrations []Migration) error {
	if exec == nil {
		return fmt.Errorf("sql executor is required")
	}

	for _, migration := range migrations {
		if strings.TrimSpace(migration.SQL) == "" {
			return fmt.Errorf("migration %q is empty", migration.Name)
		}

		if _, err := exec.ExecContext(ctx, migration.SQL); err != nil {
			return fmt.Errorf("apply migration %q: %w", migration.Name, err)
		}
	}

	return nil
}

func parseVersion(filename string) (int, error) {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))
	parts := strings.SplitN(base, "_", 2)
	if len(parts) < 2 {
		return 0, fmt.Errorf("migration filename %q must be <version>_<name>.sql", filename)
	}

	version, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, fmt.Errorf("invalid migration version in %q: %w", filename, err)
	}
	if version <= 0 {
		return 0, fmt.Errorf("migration version must be > 0 in %q", filename)
	}

	return version, nil
}
