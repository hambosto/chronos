# syntax=docker/dockerfile:1
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/chronos ./cmd/chronos

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/chronos /chronos
ENTRYPOINT ["/chronos"]
