# No target here erases data.

DB_SERVER    := postgres://financial:financial@localhost:55432
DATABASE_URL ?= $(DB_SERVER)/financial_manager?sslmode=disable
# The tests create and drop their own databases on this server.
TEST_DATABASE_URL ?= $(DB_SERVER)/postgres?sslmode=disable
# For the Pluggy sandbox: make run-devauth OPENFINANCE_PROVIDER=pluggy, with
# PLUGGY_CLIENT_ID and PLUGGY_CLIENT_SECRET exported in the shell.
OPENFINANCE_PROVIDER ?= mock

export DATABASE_URL TEST_DATABASE_URL OPENFINANCE_PROVIDER

.PHONY: db-up db-down migrate run run-devauth test fuzz check

db-up:
	docker compose up -d --wait postgres

db-down:
	docker compose stop postgres

migrate: db-up
	go run ./cmd/migrate

run: db-up
	go run ./cmd/api

# The token is an e-mail: Authorization: Bearer voce@example.com
run-devauth: db-up
	GOOGLE_CLIENT_ID=not-used-by-devauth go run -tags devauth ./cmd/api

test: db-up
	go test -race ./...
	go test -race -tags devauth ./...

fuzz:
	go test -run '^$$' -fuzz FuzzCents -fuzztime 30s ./internal/pluggy
	go test -run '^$$' -fuzz FuzzRoundedCents -fuzztime 30s ./internal/pluggy

check: test
	test -z "$$(gofmt -l . | tee /dev/stderr)"
	go vet ./...
	go vet -tags devauth ./...
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
