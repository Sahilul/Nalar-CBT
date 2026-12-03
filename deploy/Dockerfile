# syntax=docker/dockerfile:1

# Build stage
FROM golang:1.23-bookworm AS build
WORKDIR /src

ENV CGO_ENABLED=0 GOOS=linux

# Cache modul dan cache kompilasi Go disimpan di mesin build (BuildKit), jadi
# deploy berikutnya hanya mengompilasi paket yang berubah.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/server ./cmd/server \
 && GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/worker ./cmd/worker \
 && GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/tool ./cmd/tool

# Folder media untuk STORAGE_DRIVER=local, milik user nonroot (65532) supaya
# volume yang dipasang di sana bisa ditulis.
RUN mkdir -p /out/data/media

# Runtime stage
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app

COPY --from=build /out/server /app/server
COPY --from=build /out/worker /app/worker
COPY --from=build /out/tool /app/tool
COPY --from=build --chown=65532:65532 /out/data /data

USER nonroot:nonroot
EXPOSE 9989

ENTRYPOINT ["/app/server"]
