# Nalar CBT — semua perintah dijalankan DI DALAM container (PLAN §2.2a).
# Host hanya butuh docker + make.
SHELL := /bin/bash
COMPOSE := docker compose -f compose.yml
TOOLS := $(COMPOSE) run --rm --no-deps tools

.DEFAULT_GOAL := help

.PHONY: help up down dev sh check fmt vet lint test test-integration build sqlc templ css assets goose migrate image reset ps logs seed-demo

help: ## Tampilkan daftar target
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

up: ## Nyalakan semua service dev
	$(COMPOSE) up -d --build

down: ## Matikan semua service dev
	$(COMPOSE) down

dev: up ## Nyalakan lalu ikuti log app
	$(COMPOSE) logs -f app

sh: ## Shell di container tools
	$(COMPOSE) run --rm tools bash

ps: ## Status container
	$(COMPOSE) ps

logs: ## Ikuti log semua service
	$(COMPOSE) logs -f

build: ## go build ./...
	$(TOOLS) go build ./...

fmt: ## gofmt seluruh kode
	$(TOOLS) gofmt -l -w .

vet: ## go vet ./...
	$(TOOLS) go vet ./...

lint: ## golangci-lint
	$(TOOLS) golangci-lint run ./...

test: ## go test ./...
	$(TOOLS) go test ./...

test-integration: ## go test dengan test integrasi (butuh postgres+redis compose)
	$(COMPOSE) run --rm --no-deps -e NALAR_TEST_INTEGRATION=1 tools go test ./... -count=1

check: ## go vet + golangci-lint + go test (wajib hijau sebelum merge)
	$(TOOLS) go vet ./...
	$(TOOLS) golangci-lint run ./...
	$(TOOLS) go test ./...

sqlc: ## Generate kode sqlc
	$(TOOLS) sqlc generate

templ: ## Generate kode templ
	$(TOOLS) templ generate

css: ## Build CSS Tailwind (standalone, tanpa Node)
	$(TOOLS) tailwindcss -i assets/css/input.css -o internal/web/static/app.css --minify

assets: templ css ## Generate templ + CSS

goose: ## Jalankan migrasi goose (up)
	$(TOOLS) goose -dir internal/db/migrations postgres "$${DATABASE_URL:-postgres://nalar:nalar@postgres:5432/nalar?sslmode=disable}" up

migrate: goose ## Alias goose

seed-demo: ## Isi data contoh ujian untuk akun DEMO001 (bisa diulang)
	$(COMPOSE) exec -T postgres psql -U nalar -d nalar -v ON_ERROR_STOP=1 -q -f - < scripts/seed-demo.sql

image: ## Build image produksi (distroless)
	docker build -f deploy/Dockerfile -t nalar/server:dev .

reset: ## Hapus semua data dev (volume)
	$(COMPOSE) down -v
