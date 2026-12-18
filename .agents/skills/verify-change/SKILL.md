---
name: verify-change
description: Use after changing lemma backend behavior to prove it works at runtime, or when asked to "verify", "prove", "smoke test" or "show evidence". Runs the server against local infra, drives it with scripts/smoke.sh and reports the evidence; escalates to TLA+ model checking (make tla) for concurrency, caching or multi-step flows.
---

# Verify a change

Tests passing is the floor. Show the change working in the running app.

## Runtime loop

1. `make check` must pass first.
2. `make watch` (compose infra, migrate, hot-reloading server on `HTTP_ADDR`); run it in the background.
   It rebuilds on every `.go` change, so keep it running while you iterate. If the port is taken,
   use `make watch HTTP_ADDR=:8081` together with `BASE_URL=http://localhost:8081 make smoke`.
3. Wait for `GET /healthz` to return 204, then run `make smoke` (`BASE_URL` overrides the target).
   Smoke first checks that the server's `/openapi.yaml` matches `api/openapi.yaml`. If it fails with
   "runs different code", a stale server holds the port, or you forgot `make generate`.
4. Read `.evidence/<timestamp>/summary.txt` and the per-step `NN-<op>.txt` files (request, status, body).
5. If the change adds or alters behavior, add steps to `scripts/smoke.sh` *before* running it:
   `step <name> <want-status> <METHOD> <path> [json-body]`; `$LAST` holds the last response body
   for `jq` assertions.
6. Report the evidence directory path and any FAIL lines. Stop the air process you started (send it SIGINT), then run `make infra-down` if you started the infra.

## When one run is not enough: TLA+

Use it for caches, retries, idempotency, concurrent writers, or multi-step and distributed flows.
Any of these can pass a test on one interleaving and still be wrong on another.

1. Copy `specs/CacheAside.tla` as a template: model each actor as a few atomic steps that share variables.
2. Write the property as an invariant (e.g. `NoStaleCache`).
3. Add `specs/<Spec>.<variant>.cfg`. Name a config that models the buggy design `*.fail.cfg`:
   `make tla` requires it to find a violation, which proves the invariant can catch the bug.
4. `make tla`. Keep the state space small (2 actors, 2 operations) so it finishes in seconds.
5. Turn the counterexample trace into a deterministic test (see `TestStaleFillIsRejected` in
   `internal/platform/redis/cache_test.go`).
