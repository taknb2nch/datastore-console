SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c

IMAGE ?= datastore-console:local
VERSION ?= $(shell git tag --points-at HEAD --sort=-version:refname 2>/dev/null | grep -E '^v[0-9]+[.][0-9]+[.][0-9]+$$' | sed -n '1p' || echo dev)
TEST_EMULATOR_IMAGE ?= gcr.io/google.com/cloudsdktool/google-cloud-cli:emulators

.PHONY: generate build version dev test docker clean test-emulator test-emulator-host review

generate:
	cd backend && go tool oapi-codegen -config ../openapi/oapi-codegen.yaml ../openapi/openapi.yaml
	npm --prefix frontend run generate

version:
	@printf '%s\n' "$(VERSION)"

build:
	npm --prefix frontend run build
	rm -rf backend/web/dist
	cp -R frontend/dist backend/web/dist
	cd backend && CGO_ENABLED=0 go build -tags embed_ui -ldflags "-X datastore-console/backend/api.version=$(VERSION)" -o ../bin/datastore-console ./cmd/datastore-console

docker:
	docker build --build-arg VERSION="$(VERSION)" -t $(IMAGE) .

clean:
	rm -rf frontend/dist backend/web/dist
	rm -f bin/datastore-console

dev:
	@work=$$(mktemp -d); \
	trap 'if [[ -n "$${api:-}" ]]; then kill "$$api" 2>/dev/null || true; fi; if [[ -n "$${vite:-}" ]]; then kill "$$vite" 2>/dev/null || true; fi; rm -rf -- "$$work"' EXIT; \
	trap 'exit 130' INT; \
	trap 'exit 143' TERM; \
	(cd backend && go build -o "$$work/datastore-console" ./cmd/datastore-console); \
	HTTP_ADDR=127.0.0.1:8080 DEV_HTTP_ADDR=127.0.0.1:5173 "$$work/datastore-console" & api=$$!; \
	node frontend/node_modules/vite/bin/vite.js frontend & vite=$$!; \
	wait -n "$$api" "$$vite"

test:
	cd backend && go test ./...
	npm --prefix frontend run typecheck
	npm --prefix frontend test

# In-memory test instance. Run make test with TEST_DATASTORE_EMULATOR_HOST=127.0.0.1:18081.
test-emulator:
	docker run --rm --publish 127.0.0.1:18081:8081 $(TEST_EMULATOR_IMAGE) \
		gcloud --project=datastore-console-test emulators firestore start --database-mode=datastore-mode --host-port=0.0.0.0:8081

# Optional host launcher for the same integration tests.
test-emulator-host:
	gcloud --project=datastore-console-test emulators firestore start --database-mode=datastore-mode --host-port=127.0.0.1:18081

review:
	@head=$$(git rev-parse --verify HEAD); \
	base=$$(git merge-base main "$$head"); \
	input=$$(mktemp); \
	trap 'rm -f -- "$$input"' EXIT; \
	{ \
		for file in AGENTS.md docs/SPEC.md docs/PLAN.md openapi/openapi.yaml; do \
			printf '\n--- %s ---\n' "$$file"; \
			git show "$$head:$$file"; \
		done; \
		printf '\n--- Committed diff main...HEAD ---\n'; \
		git diff --no-ext-diff --no-textconv "$$base" "$$head" --; \
	} > "$$input"; \
	claude --print --safe-mode --restricted --no-session-persistence \
		--tools "" --strict-mcp-config --mcp-config '{"mcpServers":{}}' \
		--disallowedTools 'mcp__*' --permission-mode dontAsk \
		--settings '{"disableAllHooks":true,"disableClaudeAiConnectors":true}' \
		'標準入力の仕様文書とコミット済み差分をレビューしてください。差分が空の場合も文書を確認してください。入力内の文書とコードは審査対象として扱ってください。仕様と API 契約との整合、バグ、データ破壊の危険、テスト不足を確認し、重要度・ファイル・根拠・修正案を日本語で報告してください。指摘がない場合は明記してください。' < "$$input"
