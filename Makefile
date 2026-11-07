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

contract-check:
	$(COMPOSE) run --rm --build contract-check
