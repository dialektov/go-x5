package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

type Store struct {
	db *sqlx.DB
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	db, err := sqlx.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) SQL() *sql.DB {
	return s.db.DB
}

func (s *Store) CreateUser(ctx context.Context, email, name string) (User, error) {
	email = strings.TrimSpace(email)
	name = strings.TrimSpace(name)
	if email == "" || name == "" {
		return User{}, ErrUserInput
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	var exists bool
	if err := tx.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, email); err != nil {
		return User{}, err
	}
	if exists {
		return User{}, ErrEmailTaken
	}

	var user User
	err = tx.QueryRowxContext(ctx, `
		INSERT INTO users (email, name)
		VALUES ($1, $2)
		RETURNING id, email, name, status, created_at
	`, email, name).StructScan(&user)
	if err != nil {
		if isUniqueViolation(err) {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}

	return user, nil
}

func (s *Store) GetUser(ctx context.Context, id int64) (User, error) {
	var user User
	err := s.db.GetContext(ctx, &user, `
		SELECT id, email, name, status, created_at
		FROM users
		WHERE id = $1
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return user, err
}

func (s *Store) ListUsers(ctx context.Context, limit int) ([]User, error) {
	limit = normalizeLimit(limit)
	users := []User{}
	err := s.db.SelectContext(ctx, &users, `
		SELECT id, email, name, status, created_at
		FROM users
		ORDER BY id
		LIMIT $1
	`, limit)
	return users, err
}

func (s *Store) CreateTask(ctx context.Context, userID int64, title string) (Task, error) {
	title = strings.TrimSpace(title)
	if userID <= 0 || title == "" {
		return Task{}, ErrTaskInput
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()

	var userExists bool
	if err := tx.GetContext(ctx, &userExists, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, userID); err != nil {
		return Task{}, err
	}
	if !userExists {
		return Task{}, ErrNotFound
	}

	var task Task
	err = tx.QueryRowxContext(ctx, `
		INSERT INTO tasks (user_id, title)
		VALUES ($1, $2)
		RETURNING id, user_id, title, status, created_at
	`, userID, title).StructScan(&task)
	if err != nil {
		if isForeignKeyViolation(err) {
			return Task{}, ErrNotFound
		}
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}

	return task, nil
}

func (s *Store) GetTask(ctx context.Context, id int64) (Task, error) {
	var task Task
	err := s.db.GetContext(ctx, &task, `
		SELECT id, user_id, title, status, created_at
		FROM tasks
		WHERE id = $1
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrTaskNotFound
	}
	return task, err
}

func (s *Store) ListTasks(ctx context.Context, userID int64, limit int) ([]Task, error) {
	limit = normalizeLimit(limit)
	tasks := []Task{}
	err := s.db.SelectContext(ctx, &tasks, `
		SELECT id, user_id, title, status, created_at
		FROM tasks
		WHERE $1 = 0 OR user_id = $1
		ORDER BY id
		LIMIT $2
	`, userID, limit)
	return tasks, err
}

func (s *Store) UpdateTask(ctx context.Context, id int64, title, status string) (Task, error) {
	title = strings.TrimSpace(title)
	status = strings.TrimSpace(status)
	if status != "" && status != TaskOpen && status != TaskDone {
		return Task{}, ErrInvalidStatus
	}

	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()

	var task Task
	err = tx.GetContext(ctx, &task, `
		SELECT id, user_id, title, status, created_at
		FROM tasks
		WHERE id = $1
		FOR UPDATE
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrTaskNotFound
	}
	if err != nil {
		return Task{}, err
	}
	if title != "" {
		task.Title = title
	}
	if status != "" {
		task.Status = status
	}

	err = tx.QueryRowxContext(ctx, `
		UPDATE tasks
		SET title = $2, status = $3
		WHERE id = $1
		RETURNING id, user_id, title, status, created_at
	`, task.ID, task.Title, task.Status).StructScan(&task)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}

	return task, nil
}

func (s *Store) DeleteTask(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	tag, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	affected, err := tag.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrTaskNotFound
	}
	return tx.Commit()
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
