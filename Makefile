# Chronos build targets (PRD sections 19/21). Recipes are single commands
# so they run identically under GNU make on Windows (cmd) and POSIX shells.

.PHONY: dev generate test conformance timerlatency torture bench lint deadcode tools

dev:
	docker compose up

generate:
	python scripts/setup.py generate

test:
	go test -shuffle=on -race -count=1 ./...

conformance:
	go test -tags=integration -shuffle=on -race -count=1 ./...

timerlatency: export CHRONOS_TIMER_LATENCY = 1
timerlatency:
	go test -tags=integration -count=1 -run "^TestConformance_W07_latency$$" ./test/conformance/

torture:
	go test -tags=integration -count=1 -run "^TestTorture" ./...

bench:
	go test -run "^$$" -bench . -benchmem ./...

lint:
	golangci-lint run ./...
	python scripts/check-naming.py

deadcode:
	deadcode -test ./...

tools:
	python scripts/setup.py
