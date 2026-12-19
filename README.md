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
| `APP_ENV` | режим логгера: `production` (по умолчанию `development`) |
| `DATABASE_DSN` | DSN PostgreSQL |
| `S3_ENDPOINT` | `http://silo:9000` |
| `S3_BUCKET` | `avatars` |
| `S3_ACCESS_KEY_ID` / `S3_SECRET_ACCESS_KEY` | `siloadmin`/`siloadmin` |
| `S3_USE_SSL` | `false` |
| `RABBIT_URL` | `amqp://gophprofile:gophprofile@rabbitmq:5672/` |
| `HTTP_ADDR` | адрес HTTP-сервера; обязателен для server и worker (используется в валидации конфига) |
| `MAX_UPLOAD_BYTE_SIZE` | `10485760` (10 MiB) |