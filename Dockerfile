# syntax=docker/dockerfile:1
# ---------- build ----------
FROM golang:1.25-alpine AS build
WORKDIR /src
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY internal ./internal
COPY cmd/agent ./cmd/agent
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p cmd/server/dist && \
    for arch in amd64 arm64; do \
      GOOS=linux GOARCH=$arch go build -trimpath -buildvcs=false -ldflags="-s -w" \
        -o cmd/server/dist/gbackup-agent-linux-$arch ./cmd/agent || exit 1; \
    done
COPY cmd/server ./cmd/server
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/gbackup-server ./cmd/server

# ---------- runtime ----------
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata rclone
COPY --from=build /out/gbackup-server /usr/local/bin/gbackup-server
ENV GB_DATA=/data GB_ADDR=:8080 TZ=Asia/Shanghai
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gbackup-server"]
