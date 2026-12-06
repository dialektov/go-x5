package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dialektov/go-x5/hw14/internal/store"
)

func TestUserAndTaskRoutes(t *testing.T) {
	fake := &memoryStore{}
	router := NewRouter(fake)

	response := request(t, router, http.MethodPost, "/users", `{"email":"","name":"A"}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("empty email = %d", response.Code)
	}

	response = request(t, router, http.MethodPost, "/users", `{"email":"a@b.local","name":"Alice"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create user = %d %s", response.Code, response.Body.String())
	}

	response = request(t, router, http.MethodPost, "/users", `{"email":"a@b.local","name":"Alice"}`)
	if response.Code != http.StatusConflict {
		t.Fatalf("duplicate = %d", response.Code)
	}

	response = request(t, router, http.MethodGet, "/users/1", "")
	if response.Code != http.StatusOK {
		t.Fatalf("get user = %d", response.Code)
	}
	response = request(t, router, http.MethodGet, "/users/9", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("missing user = %d", response.Code)
	}
	response = request(t, router, http.MethodGet, "/users/0", "")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d", response.Code)
	}

	response = request(t, router, http.MethodPost, "/tasks", `{"user_id":1,"title":"Read"}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("create task = %d %s", response.Code, response.Body.String())
	}
	response = request(t, router, http.MethodPatch, "/tasks/1", `{"status":"done"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("update task = %d %s", response.Code, response.Body.String())
	}
	var task store.Task
	if err := json.Unmarshal(response.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	if task.Status != store.TaskDone {
		t.Fatalf("status = %s", task.Status)
	}

	response = request(t, router, http.MethodGet, "/tasks?user_id=1", "")
	if response.Code != http.StatusOK {
		t.Fatalf("list tasks = %d", response.Code)
	}
	response = request(t, router, http.MethodDelete, "/tasks/1", "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", response.Code)
	}
	response = request(t, router, http.MethodGet, "/tasks/1", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("deleted task = %d", response.Code)
	}

	response = request(t, router, http.MethodGet, "/health", "")
	if response.Code != http.StatusOK {
		t.Fatalf("health = %d", response.Code)
	}
	response = request(t, router, http.MethodPost, "/users", "{")
	if response.Code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", response.Code)
	}
}

func request(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

type memoryStore struct {
	users    []store.User
	tasks    []store.Task
	nextUser int64
	nextTask int64
}

func (m *memoryStore) CreateUser(_ context.Context, email, name string) (store.User, error) {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(name) == "" {
		return store.User{}, store.ErrUserInput
	}
	for _, user := range m.users {
		if user.Email == email {
			return store.User{}, store.ErrEmailTaken
		}
	}
	m.nextUser++
	user := store.User{ID: m.nextUser, Email: email, Name: name, Status: "active", CreatedAt: time.Unix(0, 0).UTC()}
	m.users = append(m.users, user)
	return user, nil
}

func (m *memoryStore) GetUser(_ context.Context, id int64) (store.User, error) {
	for _, user := range m.users {
		if user.ID == id {
			return user, nil
		}
	}
	return store.User{}, store.ErrNotFound
}

func (m *memoryStore) ListUsers(context.Context, int) ([]store.User, error) {
	if m.users == nil {
		return []store.User{}, nil
	}
	return m.users, nil
}

func (m *memoryStore) CreateTask(_ context.Context, userID int64, title string) (store.Task, error) {
	if userID <= 0 || strings.TrimSpace(title) == "" {
		return store.Task{}, store.ErrTaskInput
	}
	if _, err := m.GetUser(context.Background(), userID); err != nil {
		return store.Task{}, err
	}
	m.nextTask++
	task := store.Task{ID: m.nextTask, UserID: userID, Title: strings.TrimSpace(title), Status: store.TaskOpen, CreatedAt: time.Unix(0, 0).UTC()}
	m.tasks = append(m.tasks, task)
	return task, nil
}

func (m *memoryStore) GetTask(_ context.Context, id int64) (store.Task, error) {
	for _, task := range m.tasks {
		if task.ID == id {
			return task, nil
		}
	}
	return store.Task{}, store.ErrTaskNotFound
}

func (m *memoryStore) ListTasks(_ context.Context, userID int64, _ int) ([]store.Task, error) {
	out := []store.Task{}
	for _, task := range m.tasks {
		if userID == 0 || task.UserID == userID {
			out = append(out, task)
		}
	}
	return out, nil
}

func (m *memoryStore) UpdateTask(_ context.Context, id int64, title, status string) (store.Task, error) {
	if status != "" && status != store.TaskOpen && status != store.TaskDone {
		return store.Task{}, store.ErrInvalidStatus
	}
	for index, task := range m.tasks {
		if task.ID != id {
			continue
		}
		if title != "" {
			task.Title = title
		}
		if status != "" {
			task.Status = status
		}
		m.tasks[index] = task
		return task, nil
	}
	return store.Task{}, store.ErrTaskNotFound
}

func (m *memoryStore) DeleteTask(_ context.Context, id int64) error {
	for index, task := range m.tasks {
		if task.ID == id {
			m.tasks = append(m.tasks[:index], m.tasks[index+1:]...)
			return nil
		}
	}
	return store.ErrTaskNotFound
}
