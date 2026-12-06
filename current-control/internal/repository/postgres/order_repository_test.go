package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"example.com/order-service/internal/db"
	"example.com/order-service/internal/order"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestPostgresOrderFlow(t *testing.T) {
	pool := openTestDB(t)
	ctx := context.Background()
	repository := NewOrderRepository(pool)
	createdAt := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	_, err := repository.Create(ctx, order.Order{
		Items:      []order.Item{{Name: "", Quantity: 1, Price: 100}},
		TotalPrice: 100,
		Status:     order.StatusNew,
		CreatedAt:  createdAt,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: createdAt}},
	})
	require.Error(t, err)
	require.Equal(t, 0, countRows(t, pool, "orders"))

	created, err := repository.Create(ctx, order.Order{
		Items: []order.Item{
			{Name: "Keyboard", Quantity: 1, Price: 500000},
			{Name: "Mouse", Quantity: 2, Price: 150000},
		},
		TotalPrice: 800000,
		Status:     order.StatusNew,
		CreatedAt:  createdAt,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: createdAt}},
	})
	require.NoError(t, err)
	require.Positive(t, created.ID)
	require.Len(t, created.Items, 2)
	require.Equal(t, []order.Status{order.StatusNew}, statuses(created.History))

	created.Status = order.StatusProcessing
	created.History = append(created.History, order.StatusChange{
		Status:    order.StatusProcessing,
		ChangedAt: createdAt.Add(time.Minute),
	})
	updated, err := repository.Update(ctx, created, order.StatusNew)
	require.NoError(t, err)
	require.Equal(t, order.StatusProcessing, updated.Status)
	require.Equal(t, []order.Status{order.StatusNew, order.StatusProcessing}, statuses(updated.History))

	updated.Status = order.StatusCancelled
	_, err = repository.Update(ctx, updated, order.StatusNew)
	require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
	stored, err := repository.GetByID(ctx, updated.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusProcessing, stored.Status)
	require.Len(t, stored.History, 2)

	orders, err := repository.List(ctx)
	require.NoError(t, err)
	require.Len(t, orders, 1)
}

func TestMigrationsCanBeReapplied(t *testing.T) {
	pool := openTestDB(t)
	ctx := context.Background()

	databaseURL := os.Getenv("DATABASE_URL")
	require.NoError(t, db.Down(ctx, databaseURL))
	require.NoError(t, db.Up(ctx, databaseURL))
	require.NoError(t, db.Up(ctx, databaseURL))

	var tableName string
	err := pool.QueryRow(ctx, `SELECT to_regclass('public.orders')::text`).Scan(&tableName)
	require.NoError(t, err)
	require.Equal(t, "orders", tableName)
}

func openTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	pool, err := NewPool(ctx, databaseURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.Equal(t, int32(10), pool.Stat().MaxConns())
	require.NoError(t, db.Up(ctx, databaseURL))
	_, err = pool.Exec(ctx, `TRUNCATE orders RESTART IDENTITY CASCADE`)
	require.NoError(t, err)

	return pool
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var count int
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&count))

	return count
}

func statuses(history []order.StatusChange) []order.Status {
	result := make([]order.Status, len(history))
	for index, change := range history {
		result[index] = change.Status
	}

	return result
}
