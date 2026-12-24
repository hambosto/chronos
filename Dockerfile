# syntax=docker/dockerfile:1
FROM golang:1.27.5-alpine AS build
WORKDIR /src
# The root module consumes the api module via a committed local replace
# (DECISIONS section 55), so both module files must be present before
# `go mod download`.
COPY go.mod go.sum ./
COPY sdk/go.mod sdk/go.sum ./sdk/
COPY api/go.mod api/go.sum ./api/
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY sdk ./sdk
COPY api ./api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/chronos ./cmd/chronos

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/chronos /chronos
ENTRYPOINT ["/chronos"]
