# Сервис заказов

HTTP-сервис заказов. Заказы, позиции и история статусов хранятся в PostgreSQL.

## Запуск

Нужны Go 1.22 или новее и PostgreSQL 16.

```bash
cp .env.example .env
```

Создайте базу и пользователя из `DATABASE_URL`, затем:

```bash
go run ./cmd/api
```

Адрес по умолчанию — `:8080`. При запуске goose применяет миграции из `internal/db/migrations`. Повторный запуск не меняет уже применённую схему. Пул держит от 2 до 10 соединений: каждое живёт не дольше 30 минут и закрывается после 5 минут простоя. Остановка по `SIGINT` или `SIGTERM` перестаёт принимать новые запросы, дожидается активных и закрывает соединения с базой.

Swagger UI: [http://localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html)

### Docker Compose

Необязательный способ запустить сервис вместе с PostgreSQL:

```bash
docker compose up --build
```

## Эндпоинты

| Метод | Путь | Успех |
|---|---|---:|
| GET | `/health` | 200 |
| POST | `/api/v1/orders` | 201 |
| GET | `/api/v1/orders` | 200 |
| GET | `/api/v1/orders/{id}` | 200 |
| PATCH | `/api/v1/orders/{id}/status` | 200 |
| GET | `/api/v1/orders/{id}/history` | 200 |

Создание заказа:

```bash
curl -X POST http://localhost:8080/api/v1/orders \
  -H "Content-Type: application/json" \
  -d '{"items":[{"name":"Keyboard","quantity":1,"price":500000}]}'
```

`price` — целое число в копейках. Новый заказ получает статус `new`. Создание заказа, позиций и первой записи истории выполняется одной транзакцией. Смена статуса обновляет заказ и добавляет запись истории тоже в одной транзакции.

Допустимые переходы: `new → processing`, `new → cancelled`, `processing → completed`, `processing → cancelled`. Статусы `completed` и `cancelled` конечные.

```json
{
  "error": "status transition is not allowed",
  "code": "INVALID_STATUS_TRANSITION"
}
```

## Структура

```text
cmd/api                         запуск, миграции и остановка
internal/handler                HTTP, JSON и middleware
internal/service                валидация, стоимость и правила статусов
internal/order                  модель и интерфейс репозитория
internal/repository/postgres    рабочее хранилище
internal/repository/memory      хранилище для модульных тестов сервиса
internal/db/migrations          миграции goose, up и down
```

Запрос проходит так: HTTP → handler → service → repository → PostgreSQL. `context.Context` передаётся первым аргументом на каждом слое.

## Проверка

Интеграционные тесты PostgreSQL запускаются, когда задан `DATABASE_URL`.

```bash
export DATABASE_URL=postgres://orders:orders@localhost:5432/orders?sslmode=disable
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

Swagger заново собирается так:

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.4 init -g cmd/api/main.go -o docs
```
