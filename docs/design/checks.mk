# Makefile fragment (PRD section 18.13). Include from the root Makefile
# created in M0:  include docs/design/checks.mk
# Requires golangci-lint v2 on PATH (or `go tool golangci-lint` once the
# tool directive lands) and Python 3 for the script checks.

GOLANGCI_LINT ?= golangci-lint
SKETCHES_DIR := docs/design/sketches
LINT_CONFIG := docs/design/golangci.yml

.PHONY: lint-sketches test-sketches audit-checks

# Lint + vet + staticcheck-via-golangci over the design sketches.
lint-sketches:
	cd $(SKETCHES_DIR) && $(GOLANGCI_LINT) run -c ../golangci.yml ./...
	cd $(SKETCHES_DIR) && go vet ./...

# Build and test (Example functions compile and run) the sketches.
test-sketches:
	cd $(SKETCHES_DIR) && GOWORK=off go build ./... && GOWORK=off go test ./...

# Naming gate + lint-config validation (the PRD is docs/prd/*.md; no mirror).
audit-checks:
	python scripts/check-naming.py
	$(GOLANGCI_LINT) config verify -c $(LINT_CONFIG)
