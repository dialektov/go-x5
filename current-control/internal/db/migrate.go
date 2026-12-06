package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func Up(ctx context.Context, databaseURL string) error {
	return apply(ctx, databaseURL, func(db *sql.DB) error {
		return goose.UpContext(ctx, db, "migrations")
	})
}

func Down(ctx context.Context, databaseURL string) error {
	return apply(ctx, databaseURL, func(db *sql.DB) error {
		return goose.DownContext(ctx, db, "migrations")
	})
}

func apply(ctx context.Context, databaseURL string, action func(*sql.DB) error) error {
	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer database.Close()

	if err := database.PingContext(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	goose.SetBaseFS(migrationFiles)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	return action(database)
}
