# Compose

Both files below expect a `.env` next to them, made from [`.env.example`](../../.env.example), with a `POSTGRES_PASSWORD` added for the bundled database. Put a TLS proxy in front of port 8000.

## One Container

```yaml
services:
  hectic:
    image: ghcr.io/dvjn/hectic:latest
    restart: unless-stopped
    env_file: .env
    environment:
      DATABASE_URL: postgres://hectic:${POSTGRES_PASSWORD}@db:5432/hectic
    ports:
      - "8000:8000"
    depends_on:
      db:
        condition: service_healthy

  db:
    image: docker.io/library/postgres:18
    restart: unless-stopped
    environment:
      POSTGRES_USER: hectic
      POSTGRES_DB: hectic
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
    volumes:
      - db:/var/lib/postgresql
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "hectic"]
      interval: 5s
      retries: 10

volumes:
  db:
```

```sh
docker compose up -d
```

To upgrade: `docker compose pull && docker compose up -d`. Migrations run on start.

## A Container per Role

One service per role, sharing their settings:

```yaml
x-hectic: &hectic
  image: ghcr.io/dvjn/hectic:latest
  restart: unless-stopped
  env_file: .env
  environment:
    DATABASE_URL: postgres://hectic:${POSTGRES_PASSWORD}@db:5432/hectic
  depends_on:
    migrate:
      condition: service_completed_successfully

services:
  migrate:
    image: ghcr.io/dvjn/hectic:latest
    command: ["migrate", "--force"]
    env_file: .env
    environment:
      DATABASE_URL: postgres://hectic:${POSTGRES_PASSWORD}@db:5432/hectic
    depends_on:
      db:
        condition: service_healthy

  web:
    <<: *hectic
    command: ["serve"]
    ports:
      - "8000:8000"

  worker:
    <<: *hectic
    command: ["queue:work"]

  scheduler:
    <<: *hectic
    command: ["schedule:work"]

  db:
    image: docker.io/library/postgres:18
    restart: unless-stopped
    environment:
      POSTGRES_USER: hectic
      POSTGRES_DB: hectic
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
    volumes:
      - db:/var/lib/postgresql
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "hectic"]
      interval: 5s
      retries: 10

volumes:
  db:
```

```sh
docker compose up -d --scale worker=3
```
