# Go User Service

Небольшой HTTP-сервис с CRUD-операциями, асинхронным аудитом в MinIO, метриками Prometheus и ограничением частоты запросов. Данные пользователей хранятся в памяти и очищаются при перезапуске.

## Запуск в Docker

Нужны Docker и Docker Compose:

```bash
docker compose up --build -d
```

Сервис будет доступен на `http://localhost:8080`, консоль MinIO — на `http://localhost:9001` (`minioadmin` / `minioadmin`). Образ MinIO собирается из официального исходного релиза `RELEASE.2025-09-07T16-13-09Z`, поэтому публичный реестр образов MinIO не требуется.

Проверка CRUD:

```bash
curl -i -X POST http://localhost:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ivan","email":"ivan@example.com"}'

curl http://localhost:8080/api/users
curl http://localhost:8080/api/users/1
curl -i -X PUT http://localhost:8080/api/users/1 \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ivan Ivanov","email":"ivanov@example.com"}'
curl -i -X DELETE http://localhost:8080/api/users/1
curl http://localhost:8080/api/integrations/audit
curl http://localhost:8080/metrics
```

`POST`, `PUT` и `DELETE` ставят события в очереди. Две goroutines обрабатывают аудит и уведомления, третья - асинхронные ошибки. Аудит сохраняется в bucket `audit` как JSON-объекты. Очереди ограничены, поэтому недоступность MinIO не приводит к неограниченному числу goroutines.

## Тесты

Для запуска без контейнеров нужен Go 1.26 или новее:

```bash
go test -race ./...
```

## Нагрузочное тестирование

Основной прогон (лимит в Compose по умолчанию равен 100000 запросов/с, burst — 200000):

```bash
wrk -t12 -c500 -d60s http://localhost:8080/api/users
```

Демонстрация срабатывания ограничителя на заданных 1000 запросах/с:

```bash
RATE_LIMIT=1000 RATE_BURST=1000 docker compose up -d --force-recreate go-microservice
wrk -t12 -c500 -d10s http://localhost:8080/api/users
```

Во втором прогоне ответы `429` ожидаемы. `wrk` считает их неуспешными ответами. Вернуть основную конфигурацию:

```bash
docker compose up -d --force-recreate go-microservice
```

Переменные `RATE_LIMIT` и `RATE_BURST` задаются в Compose, а при запуске вне Docker значения по умолчанию равны `1000` и `5000`. Лимит выше нагрузки нужен для измерения производительности самого сервиса без образования очереди на ограничителе.

Остановка:

```bash
docker compose down
```

Добавьте `-v`, если также нужно удалить данные MinIO.

## Локальный запуск Go-приложения

MinIO запускается в Docker, а Go-приложение — локально на порту 8080:

```bash
docker compose up --build -d --wait minio
go run .
```

Для проверки `/health` откройте второй терминал, не останавливая приложение:

```bash
curl http://localhost:8080/health
```

Ожидаемый ответ:

```json
{"status":"ok"}
```
