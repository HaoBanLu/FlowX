# Backend Instructions

- Keep commands under `cmd/`, reusable code under `pkg/`, and service-private code under the matching `internal/` package.
- `traffic-gateway` hot paths must not query PostgreSQL or ClickHouse.
- Use context-aware APIs, structured `slog`, UTC timestamps, UUIDv7 identifiers, parameterized SQL, and explicit timeouts.
- Goose migrations are the only database initialization source; do not maintain a separate `init.sql` or use production AutoMigrate.
- Every table, column, index, constraint, view, or seed-structure change must be delivered as a new PostgreSQL or ClickHouse migration. Never edit, rename, or reuse a migration version after it has entered a shared environment.
- A schema change is not complete until both an existing database upgrade and a clean empty-database migration have passed. Update `docs/database-design.md` when the persisted model or migration procedure changes.
- Run focused Go tests and static checks before marking a backend task done.
