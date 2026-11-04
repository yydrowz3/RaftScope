SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help
.NOTPARALLEL:
DEMO_DIR := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))

.PHONY: help dev deps test test-backend test-frontend test-browser test-e2e build smoke render-build validate-render
help:
	@echo 'make -C demo dev|test|build|smoke|render-build|validate-render'
deps:
	cd "$(DEMO_DIR)frontend" && pnpm install --frozen-lockfile
dev: deps
	cd "$(DEMO_DIR)" && python3 scripts/dev.py
test: test-backend test-frontend test-browser test-e2e
test-backend:
	cd "$(DEMO_DIR)backend" && go test -race -timeout=180s ./... && go vet ./... && go mod verify
test-frontend: deps
	cd "$(DEMO_DIR)frontend" && pnpm build
test-browser:
	cd "$(DEMO_DIR)frontend" && pnpm test:browser --run --browser.headless
test-e2e:
	cd "$(DEMO_DIR)frontend" && pnpm test:e2e
build: test-frontend
	mkdir -p "$(DEMO_DIR)build/web"
	cd "$(DEMO_DIR)backend" && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o ../build/demo ./cmd/demo
	find "$(DEMO_DIR)build/web" -mindepth 1 -delete
	cp -R "$(DEMO_DIR)frontend/dist/." "$(DEMO_DIR)build/web/"
smoke:
	cd "$(DEMO_DIR)" && python3 scripts/smoke.py --binary build/demo --static-dir build/web
render-build:
	bash "$(DEMO_DIR)scripts/render-build.sh"
validate-render:
	bash "$(DEMO_DIR)scripts/validate-render.sh"
