---
name: add-endpoint
description: Use when adding or changing a single HTTP endpoint in the lemma Go backend (new operation, new request/response field, new error response) inside an existing feature. For a whole new feature (new table + endpoints) use add-feature. For schema-only changes use add-migration.
---

# Add or change an endpoint

Never edit `internal/db`, `api/openapi.yaml`, `FEATURES.md` or `db/migrations` by hand.

## Steps

1. **New data?** Add a query to `db/queries/<feature>.sql` (schema changes: `add-migration`), then `make generate`.
2. **Service method** in `service.go`: `ctx` first; wrap errors with context
   (`fmt.Errorf("archive order %d: %w", id, ErrNotFound)`); map DB errors with
   `postgres.IsNotFound` / `postgres.IsUniqueViolation`. No HTTP types here.
3. **New domain error?** Add a sentinel to `errors.go`: `httpx.NewDomainError(httpx.KindConflict, "...")`.
4. **Handler** in `handler.go`: input/output structs with validation tags (`minLength`, `maxLength`,
   `format:"email"`, `enum`, `minimum`), then add an `httpx.Register` call to the feature's `Register`:
   ```go
   httpx.Register(api, log, httpx.Op{
       ID: "archive-order", Method: http.MethodPost, Path: "/orders/{id}/archive",
       Summary: "Archive an order", Tag: "orders", Status: http.StatusOK,
       Errors: []*httpx.DomainError{ErrNotFound},
   }, h.archive)
   ```
   `Errors` lists every sentinel the handler can return; their statuses go into OpenAPI. If you leave
   one out, it becomes a logged 500. Handlers just `return nil, err`.
5. **Cache?** Read through `cache.GetOrLoad(ctx, xKey(id), load)`, call `cache.Invalidate` after
   every write, and build keys only in `keys.go` with `redis.NewKey`.

## Tests (required)

- `service_test.go`: real containers, table-driven, `t.Parallel()`.
- HTTP tests with `humatest`: assert the status and problem+json shape for each declared error and for 422.

## Contract

Run `make generate`, then read the `api/openapi.yaml` and `FEATURES.md` diffs. Renaming or
removing an OperationID or a field is a breaking change: call it out.

## Finish

Run `make check` until it passes. Add the endpoint to `scripts/smoke.sh`, then run `make dev` + `make smoke`
(skill: `verify-change`) and report the evidence path.
