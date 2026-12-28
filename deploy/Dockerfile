# syntax=docker/dockerfile:1

# Build stage. Berjalan di platform mesin build; Go mengompilasi silang ke
# TARGETOS/TARGETARCH, jadi image arm64 bisa dibangun di mesin amd64 tanpa
# emulasi QEMU.
FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS build
WORKDIR /src

ENV CGO_ENABLED=0 GOOS=linux

# Cache modul dan cache kompilasi Go disimpan di mesin build (BuildKit), jadi
# deploy berikutnya hanya mengompilasi paket yang berubah.
COPY go.mod go.sum ./

# Tanda | membuat Go beralih ke repo asal modul saat koneksi ke proxy putus;
# tanda koma hanya beralih pada 404 dan 410.
ENV GOPROXY="https://proxy.golang.org|direct"

# Modul yang sudah terunduh tetap di cache, jadi percobaan ulang hanya
# mengambil sisanya.
RUN --mount=type=cache,target=/go/pkg/mod \
    for jeda in 5 15 30 60; do \
      go mod download && exit 0; \
      echo "Unduhan modul gagal, diulang dalam ${jeda} detik"; \
      sleep "$jeda"; \
    done; \
    go mod download

COPY . .

# Tanpa nilai bawaan: nilai bawaan mengalahkan isian BuildKit, sehingga image
# arm64 berisi binary amd64.
ARG TARGETOS
ARG TARGETARCH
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
# Dipakai pasang.sh dan `nalar update` di VPS.
COPY installer/compose.yml installer/nalar /app/installer/

ARG VERSION=dev
LABEL org.opencontainers.image.version=${VERSION}

USER nonroot:nonroot
EXPOSE 9989

ENTRYPOINT ["/app/server"]
