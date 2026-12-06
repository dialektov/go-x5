package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/order-service/internal/order"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	config.MaxConns = 10
	config.MinConns = 2
	config.MaxConnLifetime = 30 * time.Minute
	config.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	return pool, nil
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `
		INSERT INTO orders (total_price, status, created_at)
		VALUES ($1, $2, $3)
		RETURNING id
	`, value.TotalPrice, value.Status, value.CreatedAt).Scan(&value.ID)
	if err != nil {
		return order.Order{}, err
	}

	for _, item := range value.Items {
		_, err = tx.Exec(ctx, `
			INSERT INTO order_items (order_id, name, quantity, price)
			VALUES ($1, $2, $3, $4)
		`, value.ID, item.Name, item.Quantity, item.Price)
		if err != nil {
			return order.Order{}, err
		}
	}

	for _, change := range value.History {
		_, err = tx.Exec(ctx, `
			INSERT INTO order_status_history (order_id, status, changed_at)
			VALUES ($1, $2, $3)
		`, value.ID, change.Status, change.ChangedAt)
		if err != nil {
			return order.Order{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return order.Order{}, err
	}

	return r.GetByID(ctx, value.ID)
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	var found order.Order
	err := r.pool.QueryRow(ctx, `
		SELECT id, total_price, status, created_at
		FROM orders
		WHERE id = $1
	`, id).Scan(&found.ID, &found.TotalPrice, &found.Status, &found.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, err
	}

	found.Items, err = r.items(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	found.History, err = r.history(ctx, id)
	if err != nil {
		return order.Order{}, err
	}

	return found, nil
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, total_price, status, created_at
		FROM orders
		ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]order.Order, 0)
	for rows.Next() {
		var item order.Order
		if err := rows.Scan(&item.ID, &item.TotalPrice, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for index := range result {
		result[index].Items, err = r.items(ctx, result[index].ID)
		if err != nil {
			return nil, err
		}
		result[index].History, err = r.history(ctx, result[index].ID)
		if err != nil {
			return nil, err
		}
	}

	return result, nil
}

func (r *OrderRepository) Update(ctx context.Context, value order.Order, expectedStatus order.Status) (order.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE orders
		SET status = $1
		WHERE id = $2 AND status = $3
	`, value.Status, value.ID, expectedStatus)
	if err != nil {
		return order.Order{}, err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1)`, value.ID).Scan(&exists)
		if err != nil {
			return order.Order{}, err
		}
		if !exists {
			return order.Order{}, order.ErrOrderNotFound
		}

		return order.Order{}, fmt.Errorf("%w: status changed concurrently", order.ErrInvalidStatusTransition)
	}

	if len(value.History) == 0 {
		return order.Order{}, fmt.Errorf("order %d has no status history", value.ID)
	}
	change := value.History[len(value.History)-1]
	_, err = tx.Exec(ctx, `
		INSERT INTO order_status_history (order_id, status, changed_at)
		VALUES ($1, $2, $3)
	`, value.ID, change.Status, change.ChangedAt)
	if err != nil {
		return order.Order{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return order.Order{}, err
	}

	return r.GetByID(ctx, value.ID)
}

func (r *OrderRepository) items(ctx context.Context, orderID int64) ([]order.Item, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT name, quantity, price
		FROM order_items
		WHERE order_id = $1
		ORDER BY id
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]order.Item, 0)
	for rows.Next() {
		var item order.Item
		if err := rows.Scan(&item.Name, &item.Quantity, &item.Price); err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, rows.Err()
}

func (r *OrderRepository) history(ctx context.Context, orderID int64) ([]order.StatusChange, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT status, changed_at
		FROM order_status_history
		WHERE order_id = $1
		ORDER BY changed_at, id
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	history := make([]order.StatusChange, 0)
	for rows.Next() {
		var change order.StatusChange
		if err := rows.Scan(&change.Status, &change.ChangedAt); err != nil {
			return nil, err
		}
		history = append(history, change)
	}

	return history, rows.Err()
}
