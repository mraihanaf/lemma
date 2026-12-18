SHELL := /bin/bash
BIN := $(CURDIR)/bin
export PATH := $(BIN):$(PATH)

SQLC_VERSION          := v1.31.1
ATLAS_VERSION         := v1.3.0
GOLANGCI_LINT_VERSION := v2.16.0
NILAWAY_VERSION       := v0.0.0-20261207123437-be94db5d41cc
AIR_VERSION           := v1.67.7
TLA_JAR               := $(BIN)/tla2tools-1.7.4.jar

SQLC          := $(BIN)/sqlc
ATLAS         := $(BIN)/atlas
GOLANGCI_LINT := $(BIN)/golangci-lint
NILAWAY       := $(BIN)/nilaway
AIR           := $(BIN)/air

-include .env
export

.env:
	cp .env.example .env

.DEFAULT_GOAL := help

.PHONY: help
help: ## List targets
	@grep -hE '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  \033[36m%-16s\033[0m %s\n",$$1,$$2}'

.PHONY: tools
tools: ## Install pinned sqlc, atlas, golangci-lint, nilaway, air into ./bin
	@mkdir -p $(BIN)
	GOBIN=$(BIN) go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
	GOBIN=$(BIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	GOBIN=$(BIN) go install go.uber.org/nilaway/cmd/nilaway@$(NILAWAY_VERSION)
	GOBIN=$(BIN) go install github.com/air-verse/air@$(AIR_VERSION)
	curl -sSfL https://release.ariga.io/atlas/atlas-community-$$(go env GOOS)-$$(go env GOARCH)-$(ATLAS_VERSION) -o $(BIN)/atlas
	chmod +x $(BIN)/atlas

.PHONY: generate
generate: ## Regenerate internal/db, api/openapi.yaml and FEATURES.md
	$(SQLC) generate
	go run ./cmd/api openapi > api/openapi.yaml.tmp && mv api/openapi.yaml.tmp api/openapi.yaml
	go run ./cmd/api features > FEATURES.md.tmp && mv FEATURES.md.tmp FEATURES.md

.PHONY: check-generated
check-generated: ## Fail if generated files are stale (no git needed)
	@$(SQLC) diff || { echo "internal/db is stale: run make generate"; exit 1; }
	@go run ./cmd/api openapi | diff -u api/openapi.yaml - || { echo "api/openapi.yaml is stale: run make generate"; exit 1; }
	@go run ./cmd/api features | diff -u FEATURES.md - || { echo "FEATURES.md is stale: run make generate"; exit 1; }

.PHONY: lint
lint: ## golangci-lint + nilaway + go mod tidy check
	$(GOLANGCI_LINT) run ./...
	$(NILAWAY) -test=false -include-pkgs="github.com/raipod/lemma" -exclude-file-docstrings="Code generated" ./...
	@go mod tidy -diff || { echo "go.mod/go.sum are not tidy: run go mod tidy"; exit 1; }

.PHONY: test
test: ## go test -race ./... (needs Docker)
	@docker ps >/dev/null || { echo "Docker is not reachable (stopped or paused?): start or unpause Docker Desktop"; exit 1; }
	TESTCONTAINERS_RYUK_CONTAINER_PRIVILEGED=true go test -race ./...

.PHONY: check
check: lint check-generated test ## Full gate: done means this passes

.PHONY: tla
tla: ## Model-check specs/<Spec>.<name>.cfg: *.fail.cfg must find a violation, the rest must pass
	@java -version >/dev/null 2>&1 || { echo "java not found: install a JDK 11+ (e.g. brew install openjdk) and put it on PATH"; exit 1; }
	@for cfg in specs/*.cfg; do \
	  base=$$(basename $$cfg); spec=specs/$${base%%.*}.tla; \
	  out=$$(java -XX:+UseParallelGC -cp $(TLA_JAR) tlc2.TLC -deadlock -workers auto -metadir $$(mktemp -d) -config $$cfg $$spec 2>&1); \
	  if [[ $$cfg == *.fail.cfg ]]; then \
	    echo "$$out" | grep -q "is violated" || { echo "FAIL $$cfg: expected a violation"; exit 1; }; \
	  else \
	    echo "$$out" | grep -q "No error has been found" || { echo "$$out"; echo "FAIL $$cfg"; exit 1; }; \
	  fi; \
	  echo "ok   $$cfg"; \
	done

.PHONY: verify
verify: check tla ## check + model checking

.PHONY: infra-up
infra-up: ## Start local Postgres and Redis (compose.yaml)
	@docker ps >/dev/null || { echo "Docker is not reachable (stopped or paused?): start or unpause Docker Desktop"; exit 1; }
	docker compose up -d --wait

.PHONY: infra-down
infra-down: ## Stop local infra and drop its volumes
	docker compose down -v

# Run $(1) in the foreground; when it exits (Ctrl-C included) stop the compose services, keeping their data.
stop-infra-after = trap 'echo "stopping local infra"; docker compose stop' EXIT; trap : INT TERM; $(1)

.PHONY: dev
dev: infra-up migrate-up build ## Start infra, migrate and run the API once; Ctrl-C also stops infra
	@$(call stop-infra-after,$(BIN)/api serve)

.PHONY: watch
watch: infra-up migrate-up ## Start infra, migrate and run the API with hot reload (air); Ctrl-C also stops infra
	@test -x $(AIR) || { echo "air not found: run make tools"; exit 1; }
	@port=$${HTTP_ADDR##*:}; ! (exec 3<>/dev/tcp/127.0.0.1/$$port) 2>/dev/null || { echo "port $$port is already in use: stop the other server or run make watch HTTP_ADDR=:<port>"; exit 1; }
	@$(call stop-infra-after,$(AIR))

.PHONY: smoke
smoke: ## Drive a running API (BASE_URL) and save evidence to .evidence/
	scripts/smoke.sh

.PHONY: new-feature
new-feature: ## Scaffold a feature: make new-feature name=orders entity=Order (entity = sqlc model name)
	@[[ "$(name)" =~ ^[a-z][a-z0-9]*$$ && "$(entity)" =~ ^[A-Z][A-Za-z0-9]*$$ ]] || { echo "usage: make new-feature name=<lowercase table/package> entity=<PascalCase sqlc model>"; exit 1; }
	@test ! -e internal/features/$(name) || { echo "internal/features/$(name) already exists"; exit 1; }
	@test ! -e db/queries/$(name).sql || { echo "db/queries/$(name).sql already exists"; exit 1; }
	mkdir -p internal/features/$(name)
	for f in internal/features/_template/*.go; do sed 's/__name__/$(name)/g; s/__Entity__/$(entity)/g' "$$f" > internal/features/$(name)/$$(basename $$f); done
	sed 's/__name__/$(name)/g; s/__Entity__/$(entity)/g' internal/features/_template/query.sql.tmpl > db/queries/$(name).sql
	sed 's/__name__/$(name)/g' internal/features/_template/schema.sql.tmpl >> db/schema.sql
	@echo "Next (see the add-feature skill): make migrate-diff name=add_$(name); make generate;"
	@echo "  add $(name) to the services struct in internal/app/deps.go and $(name).Register to registerAPI in internal/app/server.go."

.PHONY: migrate-diff
migrate-diff: ## Create a migration from db/schema.sql: make migrate-diff name=add_x
	@test -n "$(name)" || { echo "usage: make migrate-diff name=<change>"; exit 1; }
	$(ATLAS) migrate diff $(name) --env local

.PHONY: migrate-up
migrate-up: ## Apply migrations to DATABASE_URL
	$(ATLAS) migrate apply --env local

.PHONY: migrate-lint
migrate-lint: ## Validate migrations and fail if schema.sql is ahead of them
	$(ATLAS) migrate validate --env local
	$(ATLAS) migrate lint --env local --latest 1
	@out=$$($(ATLAS) migrate diff __stale_check --env local 2>&1); \
	  if echo "$$out" | grep -q "synced with the desired state"; then exit 0; fi; \
	  rm -f db/migrations/*__stale_check.sql; $(ATLAS) migrate hash --env local >/dev/null 2>&1; \
	  echo "$$out"; echo "db/schema.sql is ahead of db/migrations: run make migrate-diff name=<change>"; exit 1

.PHONY: build
build: ## Compile the API binary to ./bin/api
	go build -o $(BIN)/api ./cmd/api

.PHONY: run
run: build ## Start the API
	$(BIN)/api serve
