SHELL := /bin/sh
.DEFAULT_GOAL := help

COMPOSE ?= docker compose
ENV_FILE ?= .env
WEB ?= both
WORKER ?= 0
REPLICAS ?= 1
EXTERNAL ?= 0
USERNAME ?=
WAIT_TIMEOUT ?= 420
NICKNAME ?= Administrator

.PHONY: help init upgrade-env init-native config-check test-env deps migrate-up migrate-status admin-bootstrap member-create up setup ps logs down check i18n-sync i18n-check theme-sync theme-check

# WEB chooses what to start; never implicitly stop the other front end.
ifeq ($(WEB),vue)
WEB_SERVICES := vue-web
else ifeq ($(WEB),react)
WEB_SERVICES := react-web
else ifeq ($(WEB),both)
WEB_SERVICES := vue-web react-web
else ifeq ($(WEB),none)
WEB_SERVICES :=
else
$(error WEB must be vue, react, both or none)
endif
ifeq ($(EXTERNAL),1)
NO_DEPS := --no-deps
else ifneq ($(EXTERNAL),0)
$(error EXTERNAL must be 0 or 1)
endif

ifeq ($(WORKER),1)
WORKER_SERVICE := worker
export JOBS_ENABLED := true
else ifneq ($(WORKER),0)
$(error WORKER must be 0 or 1)
endif

DC = $(COMPOSE) --env-file "$(ENV_FILE)"

help:
	@printf '%s\n' \
	  'New checkout: make setup WEB=vue (or react, both, none)' \
	  '  setup           Initialize config, start dependencies, migrate, create first admin interactively, start apps' \
	  '  init            Generate fresh local config (never overwrite)' \
	  '  upgrade-env     Fill only missing local Compose credentials (existing checkout)' \
	  '  init-native     Generate backend .env from local Compose config if absent' \
	  '  config-check    Validate Compose config without printing secrets' \
	  '  deps            Start and wait for MySQL + Redis' \
	  '  migrate-up      Apply pending Goose migrations' \
	  '  migrate-status  Show applied migration versions' \
	  '  admin-bootstrap Create first administrator (interactive, once per database)' \
	  '  member-create   Create member interactively: USERNAME=<name>' \
	  '  up              Start API plus WEB=vue|react|both|none (default both)' \
	  '  worker-up / worker-logs / worker-down   Independent worker (REPLICAS=1)' \
	 '  up WORKER=1        Start API with job submission and worker enabled' \
	 '  test-authz         Isolated multi-process authorization suite' \
	 '  test-worker        Isolated MySQL and Redis fault suite' \
	 '  ps / logs / down   Status / follow logs / stop without deleting volumes' \
	  '  check           Go tests/vet + selected UI tests/build (native tools required)' \
	  '  test-env        Test local config generation and preservation' \
	  '  i18n-sync / i18n-check   Sync or check the shared built-in label catalog' \
	  '  theme-sync / theme-check Sync or check shared color palettes' \
	  '  ENV_FILE=.env   Optional Compose environment file; EXTERNAL=1 skips built-in databases'

init:
	@./scripts/init-env.sh

upgrade-env:
	@python3 scripts/upgrade-env.py

init-native:
	@python3 scripts/upgrade-env.py --native

config-check:
	@$(DC) config --quiet
	@printf '%s\n' 'Compose configuration valid.'

test-env:
	@python3 -m unittest discover -s scripts -p 'test_*.py'

deps: config-check
ifeq ($(EXTERNAL),1)
	@printf '%s\n' 'External MySQL/Redis selected; built-in services not started.'
else
	$(DC) up -d --wait --wait-timeout $(WAIT_TIMEOUT) mysql redis
endif

migrate-up: config-check
	$(DC) run --rm --no-deps --build migrate

migrate-status: config-check
	$(DC) run --rm --no-deps --build migrate go run ./cmd/migrate status

admin-bootstrap: config-check
	$(DC) run --rm --no-deps --build api go run ./cmd/admin bootstrap --username "$(if $(strip $(USERNAME)),$(USERNAME),admin)" --nickname "$(NICKNAME)"

member-create: config-check
	@if [ -z "$(strip $(USERNAME))" ]; then printf '%s\n' 'Specify USERNAME=<member-name>.' >&2; exit 1; fi
	$(DC) run --rm --no-deps --build api go run ./cmd/member create --username "$(USERNAME)"

up: config-check
	$(DC) up -d --wait --wait-timeout $(WAIT_TIMEOUT) $(NO_DEPS) api $(WEB_SERVICES) $(WORKER_SERVICE)

setup:
	@if [ "$(ENV_FILE)" != ".env" ] || [ "$(EXTERNAL)" != "0" ]; then printf '%s\n' 'setup is only for a fresh built-in local environment; use individual commands for custom environments.' >&2; exit 1; fi
	@$(MAKE) init
	@$(MAKE) deps
	@$(MAKE) migrate-up
	@$(MAKE) admin-bootstrap
	@$(MAKE) up

ps: config-check
	$(DC) --profile worker ps

logs: config-check
	$(DC) logs -f api $(WEB_SERVICES) $(WORKER_SERVICE)

down: config-check
	$(DC) --profile worker down

i18n-sync:
	cp docs/i18n-seed-catalog.json react-admin-web/src/i18n/seeds.json
	cp docs/i18n-seed-catalog.json vue-admin-web/src/i18n/seeds.json

i18n-check:
	@cmp -s docs/i18n-seed-catalog.json react-admin-web/src/i18n/seeds.json && cmp -s docs/i18n-seed-catalog.json vue-admin-web/src/i18n/seeds.json || { printf '%s\n' 'Seed label catalogs differ; run make i18n-sync.' >&2; exit 1; }
	@printf '%s\n' 'Shared i18n catalog verified.'

theme-sync:
	cp docs/theme-palettes.json react-admin-web/src/styles/palettes.json
	cp docs/theme-palettes.json vue-admin-web/src/assets/styles/palettes.json

theme-check:
	@cmp -s docs/theme-palettes.json react-admin-web/src/styles/palettes.json && cmp -s docs/theme-palettes.json vue-admin-web/src/assets/styles/palettes.json || { printf '%s\n' 'Theme palettes differ; run make theme-sync.' >&2; exit 1; }
	@printf '%s\n' 'Shared theme palettes verified.'

check: i18n-check theme-check
	$(MAKE) -C gin-admin-api check
ifneq ($(filter react-web,$(WEB_SERVICES)),)
	cd react-admin-web && pnpm lint && pnpm test && pnpm build
endif
ifneq ($(filter vue-web,$(WEB_SERVICES)),)
	cd vue-admin-web && pnpm test && pnpm build
endif

.PHONY: worker-up worker-down worker-logs test-worker
WORKER_DC = $(DC) -f compose.worker.yaml
worker-up:
	$(WORKER_DC) up -d --wait --wait-timeout $(WAIT_TIMEOUT) --no-deps --scale worker=$(REPLICAS) worker

worker-down:
	$(WORKER_DC) stop worker

worker-logs:
	$(WORKER_DC) logs -f worker

test-worker:
	@bash scripts/worker-retest.sh

.PHONY: test-authz
test-authz:
	bash scripts/test-authz.sh
