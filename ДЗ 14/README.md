# ДЗ 14

Пользователи и задачи в PostgreSQL. Схема в goose-миграциях: `users` и `tasks` со внешним ключом на пользователя. Создание пользователя и операции с задачами идут в транзакциях.

```bash
export DATABASE_URL=postgres://orders:orders@localhost:5432/lesson14?sslmode=disable
go run ./cmd/api
```

При старте миграции применяются сами. Отдельный запуск: `go run ./cmd/migrate -up` или `-down`.

| Метод | Путь | Успех |
|---|---|---|
| POST | `/users` | 201 |
| GET | `/users` | 200 |
| GET | `/users/{id}` | 200 |
| POST | `/tasks` | 201 |
| GET | `/tasks` | 200 |
| GET | `/tasks/{id}` | 200 |
| PATCH | `/tasks/{id}` | 200 |
| DELETE | `/tasks/{id}` | 204 |

Swagger UI: http://localhost:8080/swagger/index.html

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```
