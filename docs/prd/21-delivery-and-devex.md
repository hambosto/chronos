## 19. Delivery and DevEx

- `docker compose up` starts Postgres, the server with demo data, and example workers. UI and API at `http://localhost:8080`.
- `make dev` runs the server with reload, the Vite dev server with proxy, and Postgres. `make generate` regenerates the `api/` bindings and sqlc queries (removing `api/chronos/` first, section 17.3). `make test`, `make conformance`, `make torture`, `make bench`, `make lint`.
- **Dev setup (no Nix — Windows-first):** `scripts/setup.ps1` (PowerShell, Windows) and `scripts/setup.sh` (POSIX) install the toolchain into gitignored `.tools/bin`: Go tools via `go install <pkg>@latest` (never `go get -tool`, never pinned), `protoc` from its latest release archive, Node/Playwright at current versions. `make tools` re-runs the same `@latest` installs; CI does the same. GoReleaser cross-builds the binary (no `nix build`).
- **CI:** per-module jobs with `GOWORK=off` (build + test for the root module, the SDK module, every nested module, `examples` and `deploy/controller`, so no broken satellite hides behind the workspace); golangci-lint (root `.golangci.yml`, per module), eslint and `tsc --noEmit`, `protoc` compilation of all `.proto` files, generated-code diff check (including untracked generated files), `go fix -diff ./...` modernization check, naming check, `govulncheck`, unit and integration tests (full suite on Postgres 17 per PR; 15/16 nightly smoke), conformance suite, replay corpus, per-module `apidiff`, web UI tests, Playwright smoke, Docker build. Nightly jobs run torture, replication, timed fuzz and benchmark (`benchstat`) suites.
- **Release (rolling, no versions or tags):** every merge to `main` triggers GoReleaser snapshot builds for linux and darwin on amd64 and arm64 plus a GHCR image tagged `latest` and by commit SHA, with an SBOM; binaries and `chronos version` identify the build by VCS revision only. There are no versioned releases, tags or changelog file — M12/M13/M14 are tier gates on `main` (all rows green), not releases.
- **Live demo:** deploy to Fly.io or Render with managed Postgres in demo mode and a read-only API key shown on the login page. Put the URL at the top of the README.

---

