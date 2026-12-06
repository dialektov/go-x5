package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestUserAndTaskFlow(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	email := fmt.Sprintf("user-%d@campus.local", time.Now().UnixNano())

	created, err := st.CreateUser(ctx, email, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != "active" || created.Email != email {
		t.Fatalf("user = %+v", created)
	}

	if _, err := st.CreateUser(ctx, "  "+email+"  ", "Again"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate err = %v", err)
	}
	if _, err := st.GetUser(ctx, created.ID+1000); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing user err = %v", err)
	}

	task, err := st.CreateTask(ctx, created.ID, "  Prepare defense  ")
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != TaskOpen || task.Title != "Prepare defense" || task.UserID != created.ID {
		t.Fatalf("task = %+v", task)
	}
	if _, err := st.CreateTask(ctx, created.ID+1000, "orphan"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orphan task err = %v", err)
	}

	updated, err := st.UpdateTask(ctx, task.ID, "", TaskDone)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != TaskDone || updated.Title != task.Title {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := st.UpdateTask(ctx, task.ID, "x", "later"); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("bad status err = %v", err)
	}

	tasks, err := st.ListTasks(ctx, created.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != task.ID {
		t.Fatalf("tasks = %+v", tasks)
	}

	users, err := st.ListUsers(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) == 0 {
		t.Fatal("user list is empty")
	}

	if err := st.DeleteTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetTask(ctx, task.ID); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("deleted task err = %v", err)
	}
	if err := st.DeleteTask(ctx, task.ID); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("second delete err = %v", err)
	}
}

func TestMigrationsCanBeReapplied(t *testing.T) {
	st := openTestStore(t)
	if err := Down(st.SQL()); err != nil {
		t.Fatal(err)
	}
	if err := Up(st.SQL()); err != nil {
		t.Fatal(err)
	}
	if err := Up(st.SQL()); err != nil {
		t.Fatal(err)
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)

	st, err := Open(ctx, databaseURL)
	if err != nil {
		t.Skipf("postgres is unavailable: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := Up(st.SQL()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SQL().ExecContext(ctx, `TRUNCATE tasks, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	return st
}
