.PHONY: up down logs infra api web lint reset-db test simulate dataset parity train export-model observability test-integration test-failure e2e load bench

up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f api

infra:
	docker compose up -d postgres valkey nats

api:
	cd apps/api && go run ./cmd/api

web:
	cd apps/web && npm run dev

lint:
	cd apps/api && go vet ./...
	cd apps/web && npm run lint

reset-db:
	docker compose down -v

test:
	docker run --rm -v "$(CURDIR):/repo" -w /repo/apps/api golang:1.26-bookworm go test ./...

simulate:
	cd ml && python -m simulator.simulate_traffic --sessions 1000

dataset:
	cd ml && python -m src.dataset

parity:
	cd ml && python -m src.parity

train:
	cd ml && python -m training.train

export-model:
	cd ml && python -m export.export_onnx

observability:
	docker compose up -d prometheus grafana

test-integration:
	cd tests/integration && go test -count=1 -v ./...

test-failure:
	cd tests/integration && MIRA_FAILURE_TESTS=1 go test -count=1 -run Failure -v ./...

e2e:
	cd tests/e2e && npx playwright test

load:
	docker compose --profile load run --rm k6

bench:
	docker run --rm -v "$(CURDIR):/repo" -w /repo/apps/api golang:1.26-bookworm go test -run xxx -bench=. -benchmem ./internal/features ./internal/policy ./internal/inference
