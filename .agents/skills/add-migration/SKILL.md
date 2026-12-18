---
name: add-migration
description: Use when changing the database schema in the lemma Go backend (add/alter/drop a table, column, index, constraint or enum). Edit db/schema.sql, generate an Atlas migration, regenerate sqlc. Not for application logic or endpoint changes (use add-endpoint).
---

# Change the database schema

`db/schema.sql` is the source of truth. `db/migrations` and `internal/db` are generated.

## Steps

1. Edit **`db/schema.sql`** to the desired end state (not an ALTER script).
2. `make infra-up` (Atlas also needs Docker for its dev database).
3. `make migrate-diff name=<short_snake_case_change>`. Open the new file in `db/migrations` and
   check that the SQL makes sense.
4. `make migrate-lint`: validates the directory, flags destructive changes, and fails if schema.sql is ahead.
5. Update `db/queries/*.sql` if the change affects them, then `make generate`.
6. Fix the Go code that no longer compiles and update the tests.
7. `make migrate-up` to confirm it applies to your local DB.

## Safety rules

- Adding a NOT NULL column to a populated table needs a DEFAULT (or a staged migration).
- Dropping or renaming a column breaks running code: ship the code change first and the schema change after.
- Enums: adding a value is safe; removing one is not.
- Name constraints explicitly; keep emails lowercased with `CHECK (email = lower(email))`.
- Commit `schema.sql`, the new migration, `atlas.sum` and `internal/db` together.

## Finish

Run `make check` and `make migrate-lint`.
