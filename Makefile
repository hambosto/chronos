# Chronos build targets (PRD sections 19/21). Recipes are single commands
# so they run identically under GNU make on Windows (cmd) and POSIX shells.

.PHONY: dev generate test conformance timerlatency torture bench lint lint-fix fmt explode deadcode tools

dev:
	docker compose up

generate:
	python scripts/setup.py generate

test:
	go test -shuffle=on -race -count=1 ./...
	cd sdk && go test -shuffle=on -race -count=1 ./...

conformance:
	go test -tags=integration -shuffle=on -race -count=1 ./...
	cd sdk && go test -shuffle=on -race -count=1 ./...

timerlatency: export CHRONOS_TIMER_LATENCY = 1
timerlatency:
	go test -tags=integration -count=1 -run "^TestConformance_W07_latency$$" ./test/conformance/

torture:
	go test -tags=integration -count=1 -run "^TestTorture" ./...

bench:
	go test -run "^$$" -bench . -benchmem ./...

lint:
	golangci-lint run ./...
	cd api && golangci-lint run ./...
	cd sdk && golangci-lint run ./...
	python scripts/check-naming.py

lint-fix:
	golangci-lint run --fix ./...
	cd api && golangci-lint run --fix ./...
	cd sdk && golangci-lint run --fix ./...

fmt:
	golangci-lint fmt ./...
	cd api && golangci-lint fmt ./...
	cd sdk && golangci-lint fmt ./...

explode:
	go run scripts/explode.go

deadcode:
	deadcode ./cmd/chronos

tools:
	python scripts/setup.py
