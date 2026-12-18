---
name: add-lint-rule
description: Use when the same review comment or mistake keeps coming back in the lemma backend, or when asked to "enforce", "ban" or "prevent" a pattern. Turns it into an API change or a golangci-lint rule (forbidigo, depguard, sloglint, exhaustruct_v5, godox) whose message carries the fix, then cleans up existing occurrences.
---

# Turn a recurring mistake into a check

Order matters (see AGENTS.md "Self-healing loop").

## 1. Can the API make it impossible?

Prefer changing a `platform` API so the wrong thing can't be written: an opaque type (`redis.Key`),
a constructor that validates (`redis.NewCache` with TTL), or a wrapper that does the step for you
(`httpx.Register` maps errors). If that works, do it and skip to step 3.

## 2. Otherwise add a rule in `.golangci.yml`

| Mistake shape | Linter |
|---|---|
| Calling a function or method | `forbidigo` (`analyze-types: true`, set `pkg:` so a local variable named `log` doesn't match) |
| Importing a package from the wrong place | `depguard` rule with `files:` globs |
| A struct literal that must set every field | `exhaustruct_v5` `enforce-patterns` |
| Comment markers | `godox` keywords |
| Logging shape | `sloglint` |

The `msg`/`desc` is the diagnostic an agent will read when it breaks the rule. Write the fix in it,
not the reason ("use httpx.Register(api, log, httpx.Op{...}, fn)"). Allow legitimate places with an
`exclusions.rules` entry (path + linter + text), never `//nolint`.

## 3. Clean up existing occurrences in the same change

Run `golangci-lint run ./...`: every hit is an example someone will copy. Fix them all, including in
`internal/features/_template`.

## 4. Prove the rule fires

Write a throwaway file that breaks it, run the linter, check that the message shows up, then delete the file.
Remove any AGENTS.md prose the rule now covers and add a row to its "What enforces what" table.
