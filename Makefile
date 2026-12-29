COMPOSE_PROJECT_NAME ?= animal-sos
COMPOSE = docker compose --project-name $(COMPOSE_PROJECT_NAME) --file infra/compose.dev.yaml

.PHONY: dev-up dev-down db-migrate db-seed test-backend admin-check sqlc-generate contract-check test-mobile-auth test-staff-auth

dev-up:
	$(COMPOSE) up --build --wait --wait-timeout 120

dev-down:
	$(COMPOSE) down

db-migrate:
	$(COMPOSE) run --rm migrate

db-seed:
	$(COMPOSE) run --rm seed

.PHONY: test-backend-race

test-backend-race:
	$(COMPOSE) run --rm --build -e CGO_ENABLED=1 backend-test go test -race ./...

test-backend:
	$(COMPOSE) run --rm --build backend-test

test-mobile-auth:
	$(COMPOSE) up --build --wait --wait-timeout 120 api
	$(COMPOSE) run --rm --no-deps --build mobile-auth-test

test-staff-auth:
	$(COMPOSE) up --build --wait --wait-timeout 120 admin api
	$(COMPOSE) run --rm --no-deps --build staff-auth-test

admin-check:
	$(COMPOSE) run --rm --build admin-check

sqlc-generate:
	$(COMPOSE) run --rm sqlc

.PHONY: admin-wire-check admin-wire-generate

admin-wire-check:
	$(COMPOSE) run --rm --build -v "$(CURDIR)/admin/src/cases:/cases:ro" admin-wire

admin-wire-generate:
	$(COMPOSE) run --rm --build --user "$$(id -u):$$(id -g)" -v "$(CURDIR)/admin/src/cases:/cases:rw" admin-wire generate

contract-check: admin-wire-check
	$(COMPOSE) run --rm --build contract-check

.PHONY: lint backend-lint test-integration sqlc-check secret-check dependency-check workflow-check ci-server

lint: backend-lint sql-lint mocks-check shell-check workflow-check
	$(COMPOSE) run --rm --build admin-check npm run lint

backend-lint:
	$(COMPOSE) run --rm --build backend-lint

test-integration:
	scripts/ci-integration.sh

sqlc-check:
	scripts/ci-sqlc.sh

secret-check:
	scripts/ci-scan.sh secrets

dependency-check:
	scripts/ci-scan.sh dependencies

workflow-check:
	. infra/ci-tools.env; docker run --rm --network none --read-only --volume "$(CURDIR):/repo:ro" --workdir /repo "$$ACTIONLINT_IMAGE" -color

ci-server: lint test-backend contract-check sqlc-check admin-check test-integration

.PHONY: shell-check mobile-check ios-check test-restore test-pilot-load test-pilot-failures

shell-check:
	. infra/ci-tools.env; docker run --rm --network none --read-only --entrypoint shellcheck --volume "$(CURDIR):/repo:ro" --workdir /repo "$$ACTIONLINT_IMAGE" -x .githooks/* scripts/*.sh infra/scripts/*.sh infra/scripts/backup/*.sh infra/scripts/restore/*.sh infra/scripts/migrate/*.sh infra/backup/*.sh

mobile-check:
	scripts/ci-mobile.sh

ios-check:
	scripts/ci-ios.sh

test-restore:
	scripts/restore-drill.sh

.PHONY: test-public-deletion
test-public-deletion:
	scripts/public-deletion-drill.sh

test-pilot-load:
	scripts/pilot-load.sh

test-pilot-failures:
	scripts/pilot-failures.sh

.PHONY: sql-lint mocks mocks-check commit-check hooks-install hooks-check

sql-lint:
	. infra/ci-tools.env; docker run --rm --network none --read-only --tmpfs /tmp -e HOME=/tmp \
		--volume "$(CURDIR)/backend/.sqlfluff:/sql/.sqlfluff:ro" \
		--volume "$(CURDIR)/backend/db/migrations:/sql/migrations:ro" \
		"$$SQLFLUFF_IMAGE" lint --disable-progress-bar migrations
	$(COMPOSE) run --rm --no-deps -T sqlc vet

mocks:
	scripts/backend-mocks.sh generate

mocks-check:
	scripts/backend-mocks.sh check

# Read one message from stdin. Git also provides its own message file to the hook.
commit-check:
	@. infra/ci-tools.env; docker run --rm -i --network none --read-only --tmpfs /tmp -e HOME=/tmp \
		--volume "$(CURDIR)/commitlint.config.mjs:/commitlint.config.mjs:ro" \
		"$$COMMITLINT_IMAGE" --config /commitlint.config.mjs

hooks-install:
	scripts/install-hooks.sh

hooks-check:
	.githooks/pre-commit

.PHONY: pr-check test-pr-check

pr-check:
	scripts/pr-check.sh

test-pr-check:
	scripts/test-pr-check.sh

.PHONY: test-backend-tools

test-backend-tools:
	scripts/test-backend-tools.sh
