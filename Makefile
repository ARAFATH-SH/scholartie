# ScholarTie: project commands. Run `make help` to list them.
# Recipe lines in a Makefile must start with a TAB character, not spaces.

SHELL := /bin/bash

# Load settings from .env when it exists, and pass them to every command.
-include .env
export

POSTGRES_USER ?= researchsphere
POSTGRES_DB   ?= researchsphere
MINIO_API_PORT ?= 9000
S3_BUCKET     ?= researchsphere
DATABASE_URL  ?= postgres://researchsphere:devpassword@localhost:5433/researchsphere?sslmode=disable
# Tests use their own database and Redis DB, never the development ones. The tests empty
# them, so they refuse a database name that does not end in _test and Redis DB 0.
TEST_POSTGRES_DB  ?= researchsphere_test
TEST_DATABASE_URL ?= postgres://researchsphere:devpassword@localhost:5433/researchsphere_test?sslmode=disable
TEST_REDIS_URL    ?= redis://localhost:6379/15
AI_SERVICE_PORT   ?= 8090
# The compile sandbox image (slice 23); make compile-image builds it under this name.
COMPILE_IMAGE     ?= researchsphere-compile:dev
MIGRATIONS_DIR := backend/db/migrations

.DEFAULT_GOAL := help
.PHONY: help up down logs ps psql check migrate migrate-down migrate-new admin unadmin seed-ui-compare seed-dev sample-data sample-purge sample-venues-purge purge-unverified send-digests venue-sync calibrate-recs eval-recs bench-recs calibrate-venues eval-venues eval-search bench-search eval eval-judge eval-judge-ai eval-judge-score embed-backfill backfill-main-tex purge-compile-output backup restore-test update-disposable-domains api web stop web-clean ai-build ai-up ai-fetch-model ai-logs sync sync-build sync-load loadtest compile-image compile-worker bench-compile compile-trace generate check-generated test test-prepare test-db test-go test-integration test-one cover cover-integration test-web test-ai test-sync test-compile test-compile-sandbox lint lint-go lint-web lint-ai lint-sync lint-compile audit audit-go audit-web audit-ai audit-sync audit-compile

help: ## List the available commands
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(firstword $(MAKEFILE_LIST)) | awk 'BEGIN {FS = ":.*## "} {printf "  make %-16s %s\n", $$1, $$2}'

up: ## Start PostgreSQL, Redis, Mailpit and MinIO, wait until healthy, create the bucket; start ClamAV and the AI service without waiting (CLAMAV=0, AI=0 leave them out)
	docker compose up -d --wait postgres redis mailpit minio
	docker compose run --rm minio-init
ifneq ($(CLAMAV),0)
	docker compose up -d clamav
endif
ifneq ($(AI),0)
	docker compose up -d ai
endif

down: ## Stop the containers (data, including stored files, is kept)
	docker compose down

logs: ## Follow the container logs (Ctrl+C to stop)
	docker compose logs -f

ps: ## Show the status of the containers
	docker compose ps

psql: ## Open a psql prompt in the database
	docker compose exec postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB)

check: ## Check that PostgreSQL, pgvector, Redis and storage respond, the bucket is private and takes uploads from the web client, and the compile sandbox's Landlock works (when its image is built); show whether ClamAV answers
	@docker compose exec -T postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB) -tAc "SELECT 'postgres ok: ' || current_setting('server_version')"
	@docker compose exec -T postgres psql -U $(POSTGRES_USER) -d $(POSTGRES_DB) -tAc "SELECT 'pgvector available: ' || default_version FROM pg_available_extensions WHERE name = 'vector'"
	@echo "redis: $$(docker compose exec -T redis redis-cli ping)"
	@curl -fsS -o /dev/null "http://127.0.0.1:$(MINIO_API_PORT)/minio/health/live" || (echo "storage: not responding" && exit 1)
	@status=$$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$(MINIO_API_PORT)/$(S3_BUCKET)/"); \
	if [[ "$$status" != 403 ]]; then echo "storage: anonymous listing of $(S3_BUCKET) returned $$status, want 403 (bucket must be private)"; exit 1; fi
	@echo "storage ok (bucket $(S3_BUCKET) is private)"
	@cors=$$(curl -s -o /dev/null -D - -X OPTIONS "http://127.0.0.1:$(MINIO_API_PORT)/$(S3_BUCKET)/" -H "Origin: http://localhost:3000" \
		-H "Access-Control-Request-Method: POST" -H "Access-Control-Request-Headers: content-type" | tr -d '\r' | grep -i '^access-control-allow-origin:'); \
	if [[ "$$cors" != *"http://localhost:3000"* ]]; then echo "storage: the web client (http://localhost:3000) may not upload figures (CORS); run make up again"; exit 1; fi
	@echo "storage CORS ok (the web client may upload figures)"
	@echo "clamav: $$(docker compose exec -T clamav clamdscan --ping 1 >/dev/null 2>&1 && echo ready || echo 'not ready yet (attachments stay pending until it answers)')"
	@echo "ai: $$(curl -fsS -o /dev/null "http://127.0.0.1:$(AI_SERVICE_PORT)/ready" 2>/dev/null && echo ready || echo 'not ready yet (loading or downloading its model, or not started; GET /health says degraded)')"
	@if docker image inspect "$(COMPILE_IMAGE)" >/dev/null 2>&1; then \
		out=$$(docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --user 10001:10001 \
			--tmpfs /work:rw,size=1m,mode=0700,uid=10001,gid=10001 --tmpfs /tmp:rw,size=1m,mode=1777 \
			--entrypoint /usr/local/bin/rs-landlock "$(COMPILE_IMAGE)" --probe 2>&1); \
		if [[ "$$out" != "landlock abi="*" ok" ]]; then echo "compile sandbox: $$out"; echo "compile sandbox: this kernel cannot enforce the sandbox's file rules (Landlock ABI 8 needed, docs/deploy.md); no compile will run"; exit 1; fi; \
		echo "compile sandbox ok ($$out)"; \
	else echo "compile sandbox: image $(COMPILE_IMAGE) not built (make compile-image); Landlock not checked"; fi

migrate: ## Apply all database migrations
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" up

migrate-down: ## Undo the most recent migration
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" down 1

migrate-new: ## Create a migration pair: make migrate-new name=add_users
	@test -n "$(name)" || (echo "Usage: make migrate-new name=add_users" && exit 1)
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

# The address reaches the command through the environment (every variable is exported
# above), never pasted into the shell command, so no character in it can change the command.
admin: ## Make an account an administrator: make admin email=ada@example.org
	@test -n "$$email" || (echo "Usage: make admin email=ada@example.org" && exit 1)
	@cd backend && go run ./cmd/setrole -role admin -email "$$email"

unadmin: ## Make an administrator a researcher again: make unadmin email=ada@example.org
	@test -n "$$email" || (echo "Usage: make unadmin email=ada@example.org" && exit 1)
	@cd backend && go run ./cmd/setrole -role researcher -email "$$email"

seed-ui-compare: ## Fill the local dev database with the fake accounts ui:compare signs in with (needs make migrate and UI_COMPARE_PASSWORD)
	@cd backend && go run ./cmd/seedcompare

seed-dev: ## Create or repair the dev accounts test1..test4@example.com and admin@example.com (needs make migrate and DEV_SEED_PASSWORD)
	@cd backend && go run ./cmd/seeddev

# Sample profiles for development (slice 16): n is how many there should be (default 1000; a
# second run tops up), wait=1 waits until the running API has embedded them, projects=1 also
# makes one sample project per 10 profiles (slice 19), posts=1 gives each profile 0 to 3 posts
# (slice 29.4, for make loadtest). Never in production.
sample-data: ## Load deterministic sample profiles into the dev database: make sample-data [n=10000] [wait=1] [projects=1] [posts=1] [venues=1] (needs make migrate and SAMPLE_PASSWORD)
	@cd backend && go run ./cmd/seedsample -n "$(or $(n),1000)" $(if $(filter 1 true yes,$(wait)),-wait) $(if $(filter 1 true yes,$(projects)),-projects) $(if $(filter 1 true yes,$(posts)),-posts) $(if $(filter 1 true yes,$(venues)),-venues)

sample-purge: ## Delete every sample account (@sample.researchsphere.local) through the account deletion, and every sample venue
	@cd backend && go run ./cmd/seedsample -purge

sample-venues-purge: ## Delete only the sample venues (sample_venues), with their embeddings and jobs; keeps sample accounts and projects
	@cd backend && go run ./cmd/seedsample -purge-venues

purge-unverified: ## Run the FR-17.4 purge of old unverified accounts once, now (settings from .env), then exit
	cd backend && go run ./cmd/api -purge-unverified

send-digests: ## Send the FR-16.11 unread message digests now due once (settings from .env), then exit
	cd backend && go run ./cmd/api -send-digests

# The source names reach the command through the environment, never pasted into its text.
venue-sync: ## Run the FR-14.5 automatic venue import once now and print each source's counts: dry=1 writes nothing, sources=ccfddl,openalex limits it
	cd backend && go run ./cmd/api -venue-sync $(if $(filter 1,$(dry)),-dry-run) -sources "$$sources"

calibrate-recs: ## Fit the AI-2.2 score map on the sample TUNING split and print RECS_SCORE_*, then check it on profile-project pairs and print RECS_PROJECT_SCORE_* (dev sample data)
	@cd backend && go run ./cmd/recseval calibrate

eval-recs: ## Measure NFR-6 collaborator matching and project matching both ways (recall@10, precision@10) on the held-out sample TEST split
	@cd backend && go run ./cmd/recseval eval

bench-recs: ## Measure NFR-1: people, project and venue recommendations for 200 random sample users and projects (p50, p95, max) and EXPLAIN ANALYZE
	@cd backend && go run ./cmd/recseval bench

# The venue measurements (slice 25) put their labelled sample venues in the TEST database only
# (development holds real venues) and read the sample projects from development, read only.
# They empty the test database's venues: do not run them while make test runs.
calibrate-venues: test-prepare ## Check the project score map on project-venue pairs of the sample TUNING split and print RECS_VENUE_SCORE_* (sample venues in the test database; needs the AI service)
	@cd backend && go run ./cmd/seedsample -test-venues && go run ./cmd/recseval calibrate-venues

eval-venues: test-prepare ## Measure NFR-6 venue top-5 accuracy (95% Wilson interval) and precision@5 on the sample TEST split; writes docs/evaluation.md (sample venues in the test database; needs the AI service)
	@cd backend && go run ./cmd/seedsample -test-venues && go run ./cmd/recseval -write ../docs/evaluation.md eval-venues

eval-search: ## Measure AI-5.2: hybrid vs keyword researcher search precision@10 on the sample TEST split (needs the AI service)
	@cd backend && go run ./cmd/recseval eval-search

bench-search: ## Measure NFR-1: hybrid researcher search p50, p95, max with a cold and a cached query vector (needs the AI service)
	@cd backend && go run ./cmd/recseval bench-search

# make eval (slice 28) runs every measurement above but the calibrations, in a fixed order
# with fixed seeds, after a preflight check of the sample data: NFR-3 first when the compile
# image exists, then the test database's sample venues, then recseval all. It writes
# docs/evaluation/results-<date>.json and the generated blocks of docs/evaluation.md, and
# fails when a target is missed or a quality metric falls more than tolerance (default 0.02)
# below docs/evaluation/baseline.json; baseline=1 keeps the run as the new baseline. It
# empties the test database's venues: do not run it while make test runs.
eval: test-prepare ## Run every AI evaluation and benchmark (NFR-6, AI-5.2, NFR-1, NFR-3 when the compile image exists), print one summary, write docs/evaluation; fails on a missed target or a drop below the baseline: make eval [tolerance=0.02] [baseline=1]
	@cd backend && go run ./cmd/recseval preflight
	@set -o pipefail; compile=(-compile-status "no image"); \
	if docker image inspect "$(COMPILE_IMAGE)" >/dev/null 2>&1; then \
		result=$$(mktemp); trap 'rm -f "$$result"' EXIT; \
		echo "=== NFR-3: 10-page compile in the sandbox (make bench-compile) ==="; \
		if (cd compile && go run ./cmd/bench -runs 5 -image "$(COMPILE_IMAGE)" -json "$$result"); then compile=(-compile-result "$$result"); \
		else compile=(-compile-status failed); fi; \
	else echo "NFR-3 skipped: no compile image $(COMPILE_IMAGE) (make compile-image)"; fi; \
	dirty=(); if [ -n "$$(git status --porcelain)" ]; then dirty=(-dirty); fi; \
	cd backend && go run ./cmd/seedsample -test-venues && \
	go run ./cmd/recseval -results-dir ../docs/evaluation -write ../docs/evaluation.md -judgements ../docs/evaluation/judgements.csv \
		-commit "$$(git rev-parse HEAD)" "$${dirty[@]}" -tolerance "$(or $(tolerance),0.02)" $(if $(filter 1 true yes,$(baseline)),-baseline) "$${compile[@]}" all

eval-judge: ## Export a blank human judgement sheet (docs/evaluation/judgements.csv) from the hand-written queries and projects against the dev data; fictional accounts only; force=1 replaces a judged sheet
	@cd backend && go run ./cmd/recseval -out ../docs/evaluation/judgements.csv -commit "$$(git rev-parse HEAD)" $(if $(filter 1 true yes,$(force)),-force) judge-export

eval-judge-ai: ## Optional AI judge: fill the sheet's ai_relevant column with the assistant's model (one call per list, temperature 0, EVAL_JUDGE_DAILY_LIMIT a day), never relevant; sample=50 first marks whole lists for a person to judge (seed 17); dry_one=1 judges only q01 and prints it; force=1 redraws or re-judges
	@cd backend && go run ./cmd/recseval -judgements ../docs/evaluation/judgements.csv $(if $(sample),-sample "$(sample)") $(if $(filter 1 true yes,$(force)),-force) $(if $(filter 1 true yes,$(dry_one)),-dry-one) judge-ai

eval-judge-score: ## Report the judged search P@10 and venue P@5, human and AI apart, and Cohen's kappa between them; writes the judged block of docs/evaluation.md
	@cd backend && go run ./cmd/recseval -judgements ../docs/evaluation/judgements.csv -write ../docs/evaluation.md -results-dir ../docs/evaluation judge-score

backfill-main-tex: ## Give the starting main.tex to every project without files (FR-10.4); once after migration 000035, idempotent
	cd backend && go run ./cmd/backfillmaintex

purge-compile-output: ## Delete PDFs and logs of compiles that started before=<RFC 3339 time> (after a sandbox fix); lists only unless apply=1
	@test -n "$(before)" || { echo "Usage: make purge-compile-output before=2026-11-23T21:10:27+06:00 [apply=1]"; exit 1; }
	cd backend && go run ./cmd/purgecompileoutput -before "$(before)" $(if $(filter 1,$(apply)),-apply,)

embed-backfill: ## Queue every verified, not suspended profile, every project, every venue and every live post for its AI embedding once (AI-1.5); the running API embeds them
	cd backend && go run ./cmd/api -embed-backfill

backup: ## Back up the database (pg_dump) and the bucket (mc mirror) into backups/<UTC time>/ with a manifest of row counts (NFR-14; refuses production; docs/deploy.md)
	@scripts/backup.sh

restore-test: ## Restore the newest backup (or dir=backups/<time>) into a scratch database and compare it with its manifest; drops it after (NFR-14)
	@scripts/restore-test.sh $(dir)

# The list of disposable email domains (FR-17.2), CC0, from github.com/disposable-email-domains.
# The download goes to a .download file and replaces the list only when it looks whole.
DISPOSABLE_DOMAINS_URL := https://raw.githubusercontent.com/disposable-email-domains/disposable-email-domains/main/disposable_email_blocklist.conf
DISPOSABLE_DOMAINS_FILE := backend/internal/auth/adapter/emaildomain/disposable_domains.txt

prod-check: ## Run the production compose on this machine (scholartie.test, Caddy's local CA, ports 18080/18443) and check it from outside, then remove it: AI=1, CLAMAV=1 and COMPILE=1 add those services, SMALL=1 the 8 GB profile
	@scripts/prod-check.sh

prod-admin: ## On the production server: give an existing, verified account the admin role: make prod-admin email=you@example.org
	@test -n "$$email" || (echo "Usage: make prod-admin email=you@example.org" && exit 1)
	@deploy/deploy.sh admin "$$email"

update-disposable-domains: ## Download the latest list of disposable email domains into the backend (review and commit the result)
	curl -fsSL --max-time 60 -o "$(DISPOSABLE_DOMAINS_FILE).download" "$(DISPOSABLE_DOMAINS_URL)"
	@count=$$(grep -c . "$(DISPOSABLE_DOMAINS_FILE).download"); \
	if [[ "$$count" -lt 1000 ]]; then echo "the download has only $$count lines; the list was not replaced"; exit 1; fi
	mv "$(DISPOSABLE_DOMAINS_FILE).download" "$(DISPOSABLE_DOMAINS_FILE)"
	@echo "$$(grep -c . $(DISPOSABLE_DOMAINS_FILE)) domains in $(DISPOSABLE_DOMAINS_FILE)"

api: ## Run the API server (needs make up; settings from .env)
	cd backend && go run ./cmd/api

web: ## Run the web client dev server on port 3000 (needs npm ci in frontend/)
	cd frontend && npm run dev

stop: ## Stop this project's API (port 8080) and Next.js dev servers (3000-3002); leaves Docker running
	@scripts/stop-dev.sh

web-clean: ## Delete the web client build cache (frontend/.next); stop make web first
	rm -rf frontend/.next

# The AI service (ai/, AI-1). The image holds no model: the first start downloads it into the
# aimodels volume (about 1.1 GB, pinned revision), or ai-fetch-model does it ahead of time.
ai-build: ## Build the AI service image (CPU only, without the model)
	docker compose build ai

ai-up: ## Start the AI service and wait until its model is loaded (the first start downloads it)
	docker compose up -d --wait --wait-timeout 900 ai

ai-fetch-model: ## Download the AI model at its pinned revision into the aimodels volume, then exit
	docker compose run --rm --no-deps ai python -m ai_service fetch

ai-logs: ## Follow the AI service's log (Ctrl+C to stop)
	docker compose logs -f ai

# The sync server (sync/, slice 22, docs/sync.md). It needs its packages (cd sync && npm ci),
# Redis (make up) and the API's internal listener (make api with SYNC_SERVICE_TOKEN set).
sync: ## Run the real-time editing server on SYNC_PORT (8091); needs make up, make api and SYNC_SERVICE_TOKEN
	cd sync && node src/main.ts

sync-build: ## Build the sync server's image
	docker compose --profile sync build sync

seconds ?= 60
sync-load: ## Measure NFR-2, NFR-10.1, NFR-12: 10 files x 4 editors typing for seconds=60 against a fake API (empties TEST_REDIS_URL), or real=1: the running API (TRUSTED_PROXIES=127.0.0.1/32) and make sync with 40 sample accounts
	cd sync && LOAD_SECONDS="$(seconds)" LOAD_TARGET="$(if $(filter 1 true yes,$(real)),real,fake)" node scripts/load.ts

# HTTP load test of the real API (slice 29.4, docs/performance.md): k6 in Docker, pinned by digest
# (k6 v2.4.0). Each virtual user signs in as one sample account; the API must run with
# TRUSTED_PROXIES=127.0.0.1/32 so each can send its own X-Forwarded-For (NFR-8.3 counts per address).
K6_IMAGE ?= grafana/k6@sha256:3d8e5c7f1d53ec59408c2ffbd9943602a0985ffcbd4a2430ec00f3ffca89796e
# The stress profile's user counts (steps=...; a comma list cannot go through $(or)).
steps ?= 100,200,300,400,600

loadtest: ## Load the running API with users=200 sample accounts (profile=target|stress, steps=100,200,..., cold=0.3, hold=5m, base=http://localhost:8080, tag=name); writes docs/performance/results-<date>-<profile>[-<tag>].*
	@test "$(APP_ENV)" = development || { echo "make loadtest runs only with APP_ENV=development"; exit 1; }
	@test -n "$$SAMPLE_PASSWORD" || { echo "set SAMPLE_PASSWORD in .env (make sample-data)"; exit 1; }
	@curl -sf "$(or $(base),http://localhost:8080)/api/v1/health" >/dev/null || { echo "the API does not answer at $(or $(base),http://localhost:8080): start it with TRUSTED_PROXIES=127.0.0.1/32 make api"; exit 1; }
	@mkdir -p docs/performance
	@docker compose exec -T postgres psql -q -U $(POSTGRES_USER) -d $(POSTGRES_DB) -c "CREATE EXTENSION IF NOT EXISTS pg_stat_statements" -c "SELECT pg_stat_statements_reset()" >/dev/null \
		|| echo "pg_stat_statements is not loaded (docker compose up -d postgres): no query table this run"
	@out="docs/performance/results-$$(date +%Y-%m-%d)-$(or $(profile),target)$(if $(tag),-$(tag))"; status=0; \
	PASSWORD="$$SAMPLE_PASSWORD" docker run --rm --network host -u "$$(id -u):$$(id -g)" \
		-v "$(CURDIR)/loadtest:/loadtest:ro" -v "$(CURDIR)/backend/cmd/seedsample/content:/content:ro" \
		-v "$(CURDIR)/docs/performance:/out" \
		-e BASE="$(or $(base),http://localhost:8080)" -e PROFILE="$(or $(profile),target)" \
		-e USERS="$(or $(users),200)" -e HOLD="$(or $(hold),5m)" -e FIRST="$(or $(first),0)" -e PASSWORD \
		-e STEPS="$(steps)" -e STEP_RAMP="$(or $(ramp),30)" -e COLD="$(or $(cold),0.3)" \
		-e OUT="/out/$$(basename "$$out").json" \
		$(K6_IMAGE) run --quiet /loadtest/api.js || status=$$?; \
	reqs=$$(python3 -c "import json,sys; print(int(json.load(open(sys.argv[1]))['metrics']['http_reqs']['values']['count']))" "$$out.json" 2>/dev/null || echo 0); \
	docker compose exec -T postgres psql -q -U $(POSTGRES_USER) -d $(POSTGRES_DB) -v reqs=$$reqs -f - < loadtest/top-queries.sql > "$$out-queries.txt" 2>&1 \
		&& echo "Top queries: $$out-queries.txt"; \
	exit $$status

compile-image: ## Build the compile sandbox image (TeX Live full, pinned; about 9 GB on disk, the first pull downloads 2.8 GB)
	docker build -t "$(COMPILE_IMAGE)" compile/image
	@docker image inspect "$(COMPILE_IMAGE)" --format 'Built $(COMPILE_IMAGE): {{.Id}}, {{.Size}} bytes'

compile-worker: ## Run the compile worker on this host with your Docker (needs make compile-image, make api and COMPILE_SERVICE_TOKEN)
	cd compile && go run ./cmd/worker

compile-trace: ## Trace one project folder in the sandbox (dev only): every path refused, every write outside /work and /tmp; dir=<folder> [main=main.tex] [out=<folder>]
	@test -n "$(dir)" || { echo "Usage: make compile-trace dir=<project folder> [main=main.tex] [out=<folder for the raw trace>]"; exit 1; }
	docker build -q --build-arg BASE="$(COMPILE_IMAGE)" -t researchsphere-compile:debug compile/image/debug >/dev/null
	cd compile && go run ./cmd/trace -dir "$(abspath $(dir))" -main "$(or $(main),main.tex)" $(if $(out),-out "$(abspath $(out))",)

bench-compile: ## Measure NFR-3: compile the 10-page sample paper in the real sandbox runs=5 times (needs make compile-image)
	cd compile && go run ./cmd/bench -runs "$(or $(runs),5)"

generate: ## Regenerate Go code (oapi-codegen, sqlc) and TypeScript types
	cd backend && go generate ./...
	cd frontend && npm run generate

GENERATED := backend/internal/api backend/internal/compile/adapter/postgres/sqlcgen backend/internal/auth/adapter/postgres/sqlcgen backend/internal/profile/adapter/postgres/sqlcgen backend/internal/media/adapter/postgres/sqlcgen backend/internal/notification/adapter/postgres/sqlcgen backend/internal/moderation/adapter/postgres/sqlcgen backend/internal/event/adapter/postgres/sqlcgen frontend/src/lib/api

check-generated: generate ## Fail if generated code is out of date
	@if [[ -n "$$(git status --porcelain -- $(GENERATED))" ]]; then \
		git status --short -- $(GENERATED); \
		echo "Generated code is out of date: run make generate and commit the result."; \
		exit 1; \
	fi

test: test-prepare test-db test-go test-integration test-web test-ai test-sync test-compile ## Run all tests (needs make up)

# The database name reaches psql as a variable (:'db'), never pasted into the SQL.
test-prepare: ## Create the test database (TEST_POSTGRES_DB) if missing and apply all migrations to it
	@if [[ "$(TEST_POSTGRES_DB)" != *_test ]]; then echo "TEST_POSTGRES_DB=$(TEST_POSTGRES_DB) must end in _test"; exit 1; fi
	@exists=$$(echo "SELECT 1 FROM pg_database WHERE datname = :'db'" | \
		docker compose exec -T postgres psql -U $(POSTGRES_USER) -d postgres -X -tA -v ON_ERROR_STOP=1 -v db="$(TEST_POSTGRES_DB)"); \
	if [[ "$$exists" != 1 ]]; then \
		echo "Creating database $(TEST_POSTGRES_DB)"; \
		docker compose exec -T postgres createdb -U $(POSTGRES_USER) "$(TEST_POSTGRES_DB)"; \
	fi
	migrate -path $(MIGRATIONS_DIR) -database "$(TEST_DATABASE_URL)" up

test-db: test-prepare ## Run the database constraint tests on the test database (needs make up)
	docker compose exec -T postgres psql -U $(POSTGRES_USER) -d $(TEST_POSTGRES_DB) -X -v ON_ERROR_STOP=1 < backend/db/tests/constraints.sql

test-go: ## Run the backend Go tests
	cd backend && go test -race -count=1 ./...

# -p 1: the packages share the test database and each test empties it, so they run one
# package at a time.
test-integration: test-prepare ## Run the Go repository and end-to-end tests against the test database, test Redis DB and MinIO (needs make up)
	cd backend && go test -race -count=1 -p 1 -tags=integration ./internal/... ./cmd/...

# One integration test, set up as test-integration is. run is a go test -run pattern; pkg is
# relative to backend/, for example ./internal/messaging/adapter/postgres/.
count ?= 1
test-one: test-prepare ## Run one integration test: make test-one pkg=./internal/x/ run=TestName [count=1]
	@if [[ -z "$(pkg)" || -z "$(run)" ]]; then echo "usage: make test-one pkg=./internal/x/ run=TestName [count=1]" >&2; exit 2; fi
	cd backend && go test -race -count="$(count)" -p 1 -tags=integration -run "$(run)" "$(pkg)"

# NFR-11.2: statement coverage of the business logic, the usecase and domain packages of
# backend/internal (docs/hardening-audit.md, section 2). -coverpkg counts a package exercised
# by another package's tests. Profiles go to backend/coverage-*.out (ignored by git).
COVER_MIN ?= 70
COVER_PKGS = $$(go list ./internal/... | grep -E '/internal/[^/]+/(usecase|domain)$$' | paste -sd, -)

cover: ## Measure business-logic coverage with the unit tests and fail under COVER_MIN (70) percent (NFR-11.2)
	cd backend && go test -race -count=1 -covermode=atomic -coverpkg="$(COVER_PKGS)" -coverprofile=coverage-unit.out ./...
	cd backend && go run ./cmd/coverreport -min $(COVER_MIN) -title "Business-logic coverage, unit tests" -md coverage-unit.md coverage-unit.out

# The integration run adds its profile to the unit one, so run make cover first (CI downloads
# the backend job's). Without coverage-unit.out it reports the integration tests alone.
cover-integration: test-prepare ## Measure business-logic coverage with the integration tests added to make cover's and fail under COVER_MIN (needs make up)
	cd backend && go test -race -count=1 -p 1 -tags=integration -covermode=atomic -coverpkg="$(COVER_PKGS)" -coverprofile=coverage-integration.out ./internal/... ./cmd/...
	cd backend && go run ./cmd/coverreport -min $(COVER_MIN) -title "Business-logic coverage, unit and integration tests" -md coverage-combined.md \
		coverage-integration.out $$( [[ -f coverage-unit.out ]] && echo coverage-unit.out )

test-web: ## Run the frontend tests (Jest)
	cd frontend && npm test

lint: lint-go lint-web lint-ai lint-sync lint-compile ## Run all linters and the frontend and sync type checks

lint-go: ## Run golangci-lint for the backend
	cd backend && golangci-lint run ./...

lint-web: ## Run ESLint and the TypeScript type check for the frontend
	cd frontend && npm run lint && npm run typecheck

# The AI targets use the stub model: they install neither torch nor the model (needs uv).
test-ai: ## Run the AI service tests with a stub model (no download)
	cd ai && uv sync --locked && uv run pytest

lint-ai: ## Run ruff (lint and format check) for the AI service
	cd ai && uv sync --locked && uv run ruff check . && uv run ruff format --check .

# The sync tests run real Hocuspocus servers and clients against Redis DB TEST_REDIS_URL (never
# DB 0 or REDIS_URL's), which they empty, and a fake of the API's internal operations.
test-sync: ## Run the sync server tests (needs make up and cd sync && npm ci)
	cd sync && npm test

test-compile: ## Run the compile worker's tests (a fake Docker daemon; no image needed)
	cd compile && go test -race ./...

test-compile-sandbox: ## Run the compile sandbox tests against real Docker and the image (NFR-4, FR-13.5; needs make compile-image; about 90 seconds)
	cd compile && go test -race -count=1 -tags sandbox -timeout 10m ./internal/sandbox/

lint-compile: ## Run golangci-lint for the compile worker
	cd compile && golangci-lint run ./...

lint-sync: ## Run ESLint and the TypeScript type check for the sync server
	cd sync && npm run lint && npm run typecheck

# Vulnerability scans (slice 29.3, CI runs each in its folder's job): the Go standard library
# and modules that the code reaches (govulncheck), the production npm packages (high and
# critical fail) and the AI service's locked packages, the model's included (pip-audit; the
# CPU torch build is looked up as the PyPI release of the same version). The tools are pinned
# and run without being installed.
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.10.0
PIP_AUDIT := pip-audit==2.10.1

audit: audit-go audit-web audit-ai audit-sync audit-compile ## Run every vulnerability scan (Go, npm, pip)

audit-go: ## Scan the backend with govulncheck
	cd backend && go run $(GOVULNCHECK) ./...

audit-compile: ## Scan the compile worker with govulncheck
	cd compile && go run $(GOVULNCHECK) ./...

audit-web: ## Scan the frontend's production npm packages (high and critical fail)
	cd frontend && npm audit --omit=dev --audit-level=high

audit-sync: ## Scan the sync server's production npm packages (high and critical fail)
	cd sync && npm audit --omit=dev --audit-level=high

audit-ai: ## Scan the AI service's locked packages, the model's included, with pip-audit
	@req=$$(mktemp) && trap 'rm -f "$$req"' EXIT && \
	cd ai && uv export --locked --no-dev --extra model --no-emit-project --no-hashes --format requirements-txt \
		| sed 's/+cpu//' > "$$req" && \
	uvx --from $(PIP_AUDIT) pip-audit -r "$$req" --no-deps --disable-pip --progress-spinner off
