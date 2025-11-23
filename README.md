# PR Reviewer Assignment Service

Микросервис для автоматического назначения ревьюеров на Pull Request'ы и управления командами.

## Описание

Сервис предоставляет HTTP API для:
- Создания и управления командами и участниками
- Автоматического назначения ревьюеров на PR (до 2 активных ревьюверов из команды автора)
- Переназначения ревьюверов
- Получения списка PR'ов, назначенных конкретному пользователю
- Управления активностью пользователей


## Быстрый старт

### Запуск через Docker Compose

Самый простой способ запустить сервис:

Создать файл `.env` на основе `.env.example` и запустить команду:

```bash
docker-compose up --build
```

Сервис будет доступен на порту 8080, база данных на порту 5432.

**Запуск с тестовыми данными:**

Для автоматической генерации тестовых данных при запуске:

```bash
SEED_DATA=true docker-compose up
# или
make docker-up-seed
```

Это создаст:
- 3 команды (backend, frontend, devops) с участниками
- 5 Pull Request'ов с автоматически назначенными ревьюверами
- 1 мерженный PR
- 1 деактивированного пользователя

### Локальный запуск

1. Установите зависимости:
```bash
make deps
# или
go mod download
```

2. Запустите PostgreSQL (или используйте docker-compose только для БД):
```bash
docker-compose up db -d
```

3. Настройте переменные окружения (опционально, значения по умолчанию):
```bash
export PORT=8080
export DB_HOST=localhost
export DB_PORT=5432
export DB_USER=postgres
export DB_PASSWORD=postgres
export DB_NAME=avito
export LOG_LEVEL=info
```

4. Запустите миграции (если не используются через docker-compose):
```bash
make migrate-up
```

5. Запустите сервис:
```bash
make run
# или
go run ./cmd/main.go
```

**Запуск с тестовыми данными:**

```bash
make run-seed
# или
SEED_DATA=true go run ./cmd/main.go
```

## API Endpoints

### Команды

- `POST /team/add` - Создать команду с участниками
- `GET /team/get?team_name=<name>` - Получить команду с участниками

### Пользователи

- `POST /users/setIsActive` - Установить флаг активности пользователя
- `GET /users/getReview?user_id=<id>` - Получить PR'ы, где пользователь назначен ревьювером

### Pull Requests

- `POST /pullRequest/create` - Создать PR и автоматически назначить ревьюверов
- `POST /pullRequest/merge` - Пометить PR как MERGED (идемпотентная операция)
- `POST /pullRequest/reassign` - Переназначить ревьювера

### Health Check

- `GET /health` - Проверка здоровья сервиса

Подробная спецификация API доступна в файле `openapi.yaml`.

## Команды Makefile

- `make build` - Собрать приложение
- `make run` - Запустить приложение локально
- `make test` - Запустить тесты
- `make clean` - Удалить артефакты сборки
- `make docker-build` - Собрать Docker образ
- `make docker-up` - Запустить сервисы через Docker Compose
- `make docker-up-seed` - Запустить сервисы с тестовыми данными
- `make docker-down` - Остановить сервисы
- `make run-seed` - Запустить приложение локально с тестовыми данными
- `make migrate-up` - Применить миграции
- `make migrate-down` - Откатить миграции
- `make deps` - Установить зависимости
- `make fmt` - Форматировать код
- `make lint` - Запустить линтер
- `make check` - Запустить все проверки

