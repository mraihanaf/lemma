---
name: feature-map
description: Use when you need to find which lemma backend operation or feature the user means ("the signup endpoint", "the thing that shows finished tasks"), to share vocabulary with the user, or after adding/renaming operations. Regenerates and reads FEATURES.md (generated from the registered Huma operations).
---

# Feature map

`FEATURES.md` is generated from the operations registered through `httpx.Register`: tag, then
operation ID, method, path, summary and declared error statuses. Never edit it by hand.

## Use it

1. `make generate` (or `go run ./cmd/api features`; it needs no infrastructure).
2. Read `FEATURES.md` and match the user's words against tags and summaries.
3. Answer in both vocabularies: "the finished-tasks view (`list-todos?status=done`, `GET /todo`, in `internal/features/todo`)".
   The tag is the feature directory name.

## Keep it useful

- The `Summary` is what people will search for: write it as a short user-facing action ("Archive an order").
- One `Tag` per feature, equal to the package name.
- `make check-generated` fails when FEATURES.md is stale: commit it with the code.
