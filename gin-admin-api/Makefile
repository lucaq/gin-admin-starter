SHELL := /bin/sh
.DEFAULT_GOAL := help
NICKNAME ?= Administrator
ENV ?=
ENV_FILE ?= $(if $(strip $(ENV)),.env.$(ENV),.env)
ENV_FILE_PATH := $(if $(filter /%,$(ENV_FILE)),$(ENV_FILE),./$(ENV_FILE))

.PHONY: help fmt fmt-check test test-race vet build run migrate-up migrate-status schema-review admin-bootstrap member-create init-project check

help:
	@printf '%s\n' \
	  'make run                      启动本机开发 API' \
	  'make migrate-up               初始化/升级数据库' \
	  'make migrate-status           查看迁移状态' \
	  'make admin-bootstrap USERNAME=admin NICKNAME=Administrator' \
	  'make member-create USERNAME=testmember   交互创建会员' \
	  'make schema-review            生成 SQL 总览（离线）' \
	  'make init-project MODULE=... NAME=... DATABASE_NAME=... REDIS_PREFIX=... DRY_RUN=1' \
	  'make check                    格式检查、vet、测试和编译（不修改源码）' \
	  'make fmt | test | test-race | vet | build' \
	  '配置：ENV=development 或 ENV_FILE=/absolute/path/.env（默认 .env）'

fmt:
	gofmt -w cmd internal

fmt-check:
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; printf '%s\n' '请先运行 make fmt' >&2; exit 1; }

test:
	go test -shuffle=on -count=1 ./...

test-race:
	go test -race -shuffle=on -count=1 ./...

vet:
	go vet ./...

build:
	go build ./cmd/api ./cmd/admin ./cmd/init-project ./cmd/member ./cmd/migrate ./cmd/schema-review ./cmd/worker

run:
	@if [ ! -f "$(ENV_FILE_PATH)" ]; then echo "配置文件不存在：$(ENV_FILE_PATH)" >&2; exit 1; fi; \
	set -a; . "$(ENV_FILE_PATH)"; set +a; \
	go run ./cmd/api

schema-review:
	go run ./cmd/schema-review

migrate-up:
	@if [ ! -f "$(ENV_FILE_PATH)" ]; then echo "配置文件不存在：$(ENV_FILE_PATH)" >&2; exit 1; fi; \
	set -a; . "$(ENV_FILE_PATH)"; set +a; \
	go run ./cmd/migrate up

migrate-status:
	@if [ ! -f "$(ENV_FILE_PATH)" ]; then echo "配置文件不存在：$(ENV_FILE_PATH)" >&2; exit 1; fi; \
	set -a; . "$(ENV_FILE_PATH)"; set +a; \
	go run ./cmd/migrate status

admin-bootstrap:
	@test -n "$(USERNAME)" || { echo "用法：make admin-bootstrap USERNAME=admin [NICKNAME=Administrator]" >&2; exit 1; }
	@if [ ! -f "$(ENV_FILE_PATH)" ]; then echo "配置文件不存在：$(ENV_FILE_PATH)" >&2; exit 1; fi; \
	set -a; . "$(ENV_FILE_PATH)"; set +a; \
	go run ./cmd/admin bootstrap --username "$(USERNAME)" --nickname "$(NICKNAME)"

member-create:
	@test -n "$(USERNAME)" || { echo "用法：make member-create USERNAME=testmember" >&2; exit 1; }
	@if [ ! -f "$(ENV_FILE_PATH)" ]; then echo "配置文件不存在：$(ENV_FILE_PATH)" >&2; exit 1; fi; \
	set -a; . "$(ENV_FILE_PATH)"; set +a; \
	go run ./cmd/member create --username "$(USERNAME)"

init-project:
	go run ./cmd/init-project --module "$(MODULE)" --name "$(NAME)" --database-name "$(DATABASE_NAME)" --redis-prefix "$(REDIS_PREFIX)" $(if $(filter 1 true yes,$(DRY_RUN)),--dry-run,)

check: fmt-check vet test build

.PHONY: run-worker
run-worker:
	@test -f "$(ENV_FILE_PATH)" || { echo 'Set ENV_FILE to the worker configuration'; exit 1; }
	@set -a; . "$(ENV_FILE_PATH)"; set +a; \
	d=$$(mktemp -d); trap 'rm -f "$$d/worker"; rmdir "$$d"' EXIT; \
	go build -o "$$d/worker" ./cmd/worker && "$$d/worker"
