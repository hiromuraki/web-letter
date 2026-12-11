# ==========================================
# Stage 1: build the frontend
# ==========================================
FROM --platform=$BUILDPLATFORM node:26.15.0-alpine AS frontend

# Versions are injected when the template is generated
RUN npm install -g pnpm@12.28.0

WORKDIR /build/frontend

COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

COPY frontend/ ./
RUN pnpm build

# ==========================================
# Stage 2: build the Go binary
# ==========================================
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder

ARG TARGETOS
ARG TARGETARCH
# Version injected at build time, visible in the image's startup log and root metadata; defaults to dev
ARG VERSION=dev

# CGO_ENABLED=0: fully static linking, no libc needed at runtime
ENV CGO_ENABLED=0

# Go module proxy: uses a China mirror by default (builds abroad can override with --build-arg GOPROXY=https://proxy.golang.org,direct)
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}

WORKDIR /build

COPY go.* ./
RUN go mod download

COPY . .
COPY --from=frontend /build/frontend/dist ./frontend/dist

# -ldflags="-w -s": strips debug information and the symbol table, noticeably shrinking the binary
# -trimpath removes all local filesystem paths from the compiled executable for reproducible builds
RUN GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -ldflags="-w -s -X main.version=${VERSION}" -trimpath -o app.bin .

# ==========================================
# Stage 3: run
# ==========================================
# The runtime identity (uid/gid) is decided uniformly by the orchestration layer.
FROM gcr.io/distroless/static-debian13

COPY --from=builder /build/app.bin /app.bin

VOLUME ["/data"]
EXPOSE 8080
ENTRYPOINT ["/app.bin"]
