package db

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type migration struct {
	version int
	up      string
	down    string
}

func Up(ctx context.Context, pool *pgxpool.Pool) error {
	if err := ensureSchemaTable(ctx, pool); err != nil {
		return err
	}

	migrations, err := loadMigrations()
	if err != nil {
		return err
	}

	for _, item := range migrations {
		applied, err := isApplied(ctx, pool, item.version)
		if err != nil {
			return err
		}
		if applied {
			continue
		}
		if err := apply(ctx, pool, item.version, item.up, true); err != nil {
			return fmt.Errorf("apply migration %d: %w", item.version, err)
		}
	}

	return nil
}

func Down(ctx context.Context, pool *pgxpool.Pool) error {
	if err := ensureSchemaTable(ctx, pool); err != nil {
		return err
	}

	migrations, err := loadMigrations()
	if err != nil {
		return err
	}

	for index := len(migrations) - 1; index >= 0; index-- {
		item := migrations[index]
		applied, err := isApplied(ctx, pool, item.version)
		if err != nil {
			return err
		}
		if !applied {
			continue
		}
		if err := apply(ctx, pool, item.version, item.down, false); err != nil {
			return fmt.Errorf("revert migration %d: %w", item.version, err)
		}
	}

	return nil
}

func ensureSchemaTable(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)

	return err
}

func loadMigrations() ([]migration, error) {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, err
	}

	byVersion := map[int]*migration{}
	for _, entry := range entries {
		name := entry.Name()
		parts := strings.SplitN(name, "_", 2)
		version, err := strconv.Atoi(parts[0])
		if err != nil || len(parts) != 2 {
			return nil, fmt.Errorf("invalid migration name %q", name)
		}

		body, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}

		item := byVersion[version]
		if item == nil {
			item = &migration{version: version}
			byVersion[version] = item
		}
		switch {
		case strings.HasSuffix(name, ".up.sql"):
			item.up = string(body)
		case strings.HasSuffix(name, ".down.sql"):
			item.down = string(body)
		default:
			return nil, fmt.Errorf("invalid migration name %q", name)
		}
	}

	result := make([]migration, 0, len(byVersion))
	for _, item := range byVersion {
		if item.up == "" || item.down == "" {
			return nil, fmt.Errorf("migration %d needs up and down files", item.version)
		}
		result = append(result, *item)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].version < result[j].version
	})

	return result, nil
}

func isApplied(ctx context.Context, pool *pgxpool.Pool, version int) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&exists)

	return exists, err
}

func apply(ctx context.Context, pool *pgxpool.Pool, version int, sql string, up bool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := execScript(ctx, tx, sql); err != nil {
		return err
	}
	if up {
		_, err = tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version)
	} else {
		_, err = tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, version)
	}
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func execScript(ctx context.Context, tx pgx.Tx, script string) error {
	for _, statement := range strings.Split(script, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}

	return nil
}
