---
name: add-feature
description: Use when adding a new resource/feature to the lemma Go backend (new table plus its endpoints, e.g. "add orders"). Scaffolds internal/features/<name> from the template, then schema, queries, wiring, tests and evidence. For one endpoint in an existing feature use add-endpoint.
---

# Add a feature

## Steps

1. `make new-feature name=<plural_lowercase> entity=<SqlcModel>`
   (e.g. `name=orders entity=Order`; `entity` is the singular struct sqlc generates for the table).
   It creates `internal/features/<name>/`, `db/queries/<name>.sql`, and appends a table to `db/schema.sql`.
2. Shape the table in `db/schema.sql` and the queries for the real feature. Then
   `make infra-up && make migrate-diff name=add_<name> && make generate`.
3. Wire it in `internal/app`:
   - `deps.go`: add a field to the `services` struct, and build it in `newDeps` with
     `<name>.NewService(db.New(pool), cache)`. Create the cache with
     `rediscache.NewCache[db.<Entity>](rdb, CacheConfig{...})`, only if the feature caches.
   - `server.go`: add `wrap("<name>", <name>.Register(api, s.<name>, log))` to `registerAPI`.
     `specAPI` passes an empty `services{}`, and that has to keep working.
4. Change the template code to fit the domain (`internal/features/todo` is the fuller example: list filters, partial update, cache). Delete
   whatever the template generated that you don't need: dead scaffolding becomes a pattern people copy.
5. Endpoint details: follow `add-endpoint`.

## Finish

Run `make check`, add steps for the feature to `scripts/smoke.sh`, run `make dev` + `make smoke`, and report the evidence path.
