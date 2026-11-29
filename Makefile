# Local development, and what CI runs (.github/workflows/ci.yml calls
# generate, check, migrate and test). Needs Docker for PostgreSQL.
include dev.env
export

.PHONY: db generate migrate seed serve check test

db:
	docker compose up -d

# Every go:generate directive: main.go's templ then genx, and
# internal/api's oapi-codegen, which genx doesn't run (F44).
generate:
	go generate ./...

check:
	go tool templ generate
	go tool genx check
	go tool handlers vet -strict ./...
	go vet ./...

migrate:
	go run . migrate

seed:
	go run . seed

serve:
	go run . serve

# CI adds TESTFLAGS='-race -count=1'.
test:
	go test $(TESTFLAGS) ./...
