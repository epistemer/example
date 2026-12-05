# Local development, and what CI runs (.github/workflows/ci.yml calls
# generate, check, migrate and test). Needs Docker for PostgreSQL.
include dev.env
export

.PHONY: db generate migrate seed serve check test e2e mail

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

# CI adds TESTFLAGS='-race -count=1'. The browser test in e2e skips itself
# unless CONFAB_E2E is set: make e2e.
test:
	go test $(TESTFLAGS) ./...

# The development mail, decoded: what outbox/*.eml says as a mail client
# shows it, with each link on a line of its own. The files themselves are
# quoted-printable: a link copied from one has "3D" in front of its token.
mail:
	go run ./tools/readmail outbox

# The browser test: builds the app, runs it against a throwaway database next
# to dev.env's, and drives Chrome (chromedp). Needs `make db` and Chrome.
e2e:
	CONFAB_E2E=1 go test -count=1 -v ./e2e/...
