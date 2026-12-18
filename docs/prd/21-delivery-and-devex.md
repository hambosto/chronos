## 19. Delivery and DevEx

- `docker compose up` starts Postgres, the server with demo data, and example workers. UI and API at `http://localhost:8080`.
- `make dev` runs the server with reload, the Vite dev server with proxy, and Postgres. `make generate` runs buf and sqlc. `make test`, `make conformance`, `make torture`, `make bench`, `make lint`.
- `flake.nix` provides `nix develop` with Go, buf, sqlc, golang-migrate, Node and Playwright dependencies, and `nix build` for the binary.
- **CI:** golangci-lint, eslint and `tsc --noEmit`, `buf lint` and `buf breaking`, generated-code diff check, naming check, unit and integration tests on Postgres 15, 16 and 17, conformance suite, replay corpus, SDK API diff, web UI tests, Playwright smoke, Docker build. A nightly job runs the torture and replication tests.
- **Release:** tag `v*` triggers GoReleaser for linux and darwin on amd64 and arm64, a GHCR image and a changelog. Tag `v0.1.0` after M12, `v0.2.0` after M13, `v1.0.0` after M14.
- **Live demo:** deploy to Fly.io or Render with managed Postgres in demo mode and a read-only API key shown on the login page. Put the URL at the top of the README.

---

