# Todo GraphQL Service Notes

## 1. The Seed Script Bug
I found the bug in `cmd/seed/main.go`. The `INSERT` query was using MySQL-style backticks around column names, which Postgres rejects. I removed the backticks to use standard Postgres syntax. To make sure the script is fully deterministic and doesn't crash on subsequent runs, I wrapped the table truncation and data insertion into a single transaction.

## 2. Library & Structure Choices
I went with `graphql-go/graphql` because I prefer a straightforward, code-first approach. For a simple CRUD app, I wanted to avoid the overhead and "magic" of heavy code generation tools. 

For the project layout, I kept it flat and pragmatic (`cmd/server` for the entry point, `graph/` for the resolvers). I stuck to the standard library (`net/http`, `database/sql`) instead of bringing in complex routing frameworks to keep the code easy to read and maintain.

## 3. The New Field
I chose to implement `taskCount`. 
*Rationale:* I wanted to tackle something a bit more complex. Writing a custom SQL aggregation and wiring it up as a computed field felt like a much better way to demonstrate full-stack data flow than just exposing a simple string like a due date.

## 4. Tradeoffs & What I Skipped
If I had a few more hours, I would:
- Focus heavily on testing. I'd add integration tests for the API and unit tests around the resolvers using a mocked database.
- Add pagination to the tasks array so the UI and payload don't blow up as the dataset grows.
- Write a multi-stage `Dockerfile` for the Go backend and wire it into the `docker-compose.yml` so the whole stack spins up at once.

## 5. How to Run Everything
From a fresh clone, just run these commands in order:

```bash
# 1. Start the PostgreSQL database
docker compose up -d

# 2. Seed the database (can be run multiple times safely)
go run ./cmd/seed

# 3. Start the GraphQL server (listens on :8080/graphql)
go run ./cmd/server

# 4. Open the UI in a modern browser (in a separate terminal)
open web/index.html
```

Reviewed by: SM
