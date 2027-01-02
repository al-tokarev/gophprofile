# GophProfile

Сервис для загрузки и получения аватаров пользователей

## Запуск

```bash
docker compose up --build
```

Остановить:

```bash
docker compose down
```

Остановить и удалить данные:

```bash
docker compose down -v
```

## Проверка

```bash
# health
curl -s http://localhost:8080/health | jq

# загрузка
curl -s https://img.pravda.ru/image/preview/article/2/5/2/2143252_five.jpeg -o /tmp/t.jpeg
curl -i -X POST http://localhost:8080/api/v1/avatars \
  -H "X-User-ID: user1" \
  -F "image=@/tmp/t.jpeg"

# метаданные
curl -s http://localhost:8080/api/v1/avatars/<id>/metadata | jq

# файл
curl -i http://localhost:8080/api/v1/avatars/<id> -o /tmp/out.jpg

# по user_id
curl -i http://localhost:8080/api/v1/users/user1/avatar -o /tmp/out2.jpg

# список
curl -s http://localhost:8080/api/v1/users/user1/avatars | jq

# удаление
curl -i -X DELETE http://localhost:8080/api/v1/avatars/<id> -H "X-User-ID: user1"
```

Веб-форма: `http://localhost:8080/web/upload`.

## API

| Метод | Путь | Описание |
|---|---|---|
| POST | `/api/v1/avatars` | загрузка (`X-User-ID`, `image`) |
| GET | `/api/v1/avatars/{avatar_id}` | файл |
| GET | `/api/v1/users/{user_id}/avatar` | текущая аватарка пользователя |
| GET | `/api/v1/avatars/{avatar_id}/metadata` | метаданные |
| GET | `/api/v1/users/{user_id}/avatars` | список аватарок |
| DELETE | `/api/v1/avatars/{avatar_id}` | удаление (`X-User-ID`) |
| DELETE | `/api/v1/users/{user_id}/avatar` | удаление текущей |
| GET | `/health` | healthcheck (postgres, s3, rabbitmq) |
| GET | `/web/upload` | веб-форма |

## Переменные окружения

**server / worker** (в `docker-compose.yml`):

| Переменная | Описание |
|---|---|
| `DATABASE_DSN` | DSN PostgreSQL |
| `S3_ENDPOINT` | `http://silo:9000` |
| `S3_BUCKET` | `avatars` |
| `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` | `siloadmin`/`siloadmin` |
| `S3_USE_SSL` | `false` |
| `RABBIT_URL` | `amqp://gophprofile:gophprofile@rabbitmq:5672/` |
| `HTTP_ADDR` | адрес HTTP-сервера; обязателен для server (используется в валидации конфига) |
| `MAX_UPLOAD_BYTE_SIZE` | `10485760` (10 MiB) |
| `OTLP_LOGS_ENDPOINT` | otel-collector:4317 (gRPC) |
| `OTLP_TRACES_ENDPOINT` | otel-collector:4317 (gRPC) |
| `OTLP_METRICS_ENDPOINT` | otel-collector:4318 (HTTP) |
| `LOG_LEVEL` | уровень логирования: `debug`, `info`, `warn`, `error` (по умолчанию `info`) |
| `TRACE_SAMPLING_RATIO` | доля сэмплируемых трейсов, по умолчанию 1.0 (всё); в Docker — 0.1 |

## Наблюдаемость

Стек: OpenTelemetry Collector, Jaeger, Prometheus, Grafana, Loki.

Поток: `server`/`worker` → OTLP → `otel-collector` → Jaeger (traces), Prometheus (metrics, `:8889`), Loki (logs).

### Где смотреть

- **Jaeger (трейсы):** `http://localhost:16686` — Service `gophprofile-server` / `gophprofile-worker`. Сквозной трейс `POST /api/v1/avatars` → RabbitMQ → worker (спаны `s3.put_object`, `db.create_avatar`, `rabbitmq.publish`, `rabbitmq.consume`, `db.update_processing_status`).
- **Prometheus (метрики):** `http://localhost:9090` — Targets (`otel-collector` UP), Graph (PromQL).
- **Grafana (дашборды/логи):** `http://localhost:3000` (`admin`/`admin`) — Explore → Loki → `{service_name="gophprofile-server"}` (логи с `trace_id`).
- **Loki (логи):** через Grafana Explore (`{service_name="gophprofile-server"}`, `trace_id` совпадает с Jaeger).

### Метрики

- Бизнес: `avatars_uploads_total{status}`, `avatars_upload_duration_seconds{status}`, `avatars_storage_bytes`.
- HTTP: `http_server_request_duration_seconds{http_method,http_route,http_response_status_code}` (автоматически `otelhttp`).
- Инфраструктурные: `db_connections{state}`, `rabbitmq_queue_messages{queue}`.

Проверка метрик collector'а:

```bash
curl -s http://localhost:8889/metrics | grep avatars_
```

### Логи

`slog` → `otelslog` → Collector → Loki (native OTLP ingestion, не JSON в теле).
логи дублируются в stderr (JSON) как fallback при недоступном collector

В Loki:
- **тело лога** — только текст сообщения (`Request is finish`, `worker started`, `handle upload`);
- **index labels** — `service_name`, `severity_text`;
- **structured metadata** — `trace_id`, `span_id`, `flags` и атрибуты (`method`, `uri`, `status_code`, `duration`, `queue` и т.д.).

### Трейсы

`otelhttp` (HTTP), спаны в репозитории (pgx), S3 (`S3Manager`), брокере (`Publish`/`Consume`), `traceparent` через RabbitMQ (context propagation server → worker).