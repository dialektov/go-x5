package docs

import "github.com/swaggo/swag"

const docTemplate = `{
    "schemes": {{ marshal .Schemes }},
    "swagger": "2.0",
    "info": {
        "description": "{{escape .Description}}",
        "title": "{{.Title}}",
        "version": "{{.Version}}"
    },
    "host": "{{.Host}}",
    "basePath": "{{.BasePath}}",
    "paths": {
        "/health": {"get": {"summary": "Проверка сервиса", "responses": {"200": {"description": "OK"}}}},
        "/users": {
            "get": {"summary": "Список пользователей", "responses": {"200": {"description": "OK"}}},
            "post": {"summary": "Создать пользователя", "parameters": [{"in": "body", "name": "body", "schema": {"type": "object", "properties": {"email": {"type": "string"}, "name": {"type": "string"}}}}], "responses": {"201": {"description": "Created"}, "400": {"description": "Bad request"}, "409": {"description": "Email taken"}}}
        },
        "/users/{id}": {"get": {"summary": "Пользователь по id", "parameters": [{"in": "path", "name": "id", "type": "integer", "required": true}], "responses": {"200": {"description": "OK"}, "404": {"description": "Not found"}}}},
        "/tasks": {
            "get": {"summary": "Список задач", "parameters": [{"in": "query", "name": "user_id", "type": "integer"}, {"in": "query", "name": "limit", "type": "integer"}], "responses": {"200": {"description": "OK"}}},
            "post": {"summary": "Создать задачу", "parameters": [{"in": "body", "name": "body", "schema": {"type": "object", "properties": {"user_id": {"type": "integer"}, "title": {"type": "string"}}}}], "responses": {"201": {"description": "Created"}, "404": {"description": "User not found"}}}
        },
        "/tasks/{id}": {
            "get": {"summary": "Задача по id", "parameters": [{"in": "path", "name": "id", "type": "integer", "required": true}], "responses": {"200": {"description": "OK"}, "404": {"description": "Not found"}}},
            "patch": {"summary": "Изменить задачу", "parameters": [{"in": "path", "name": "id", "type": "integer", "required": true}, {"in": "body", "name": "body", "schema": {"type": "object", "properties": {"title": {"type": "string"}, "status": {"type": "string"}}}}], "responses": {"200": {"description": "OK"}}},
            "delete": {"summary": "Удалить задачу", "parameters": [{"in": "path", "name": "id", "type": "integer", "required": true}], "responses": {"204": {"description": "No content"}, "404": {"description": "Not found"}}}
        }
    }
}`

var SwaggerInfo = &swag.Spec{
	Version:          "1.0",
	Host:             "",
	BasePath:         "/",
	Schemes:          []string{},
	Title:            "Users and tasks",
	Description:      "Пользователи и задачи в PostgreSQL.",
	InfoInstanceName: "swagger",
	SwaggerTemplate:  docTemplate,
	LeftDelim:        "{{",
	RightDelim:       "}}",
}

func init() {
	swag.Register(SwaggerInfo.InstanceName(), SwaggerInfo)
}
