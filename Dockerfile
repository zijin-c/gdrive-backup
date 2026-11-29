# ---------- build ----------
FROM golang:1.25-alpine AS build
WORKDIR /src
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY cmd ./cmd
ENV CGO_ENABLED=0
RUN for arch in amd64 arm64; do \
      GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" \
        -o cmd/server/dist/gbackup-agent-linux-$arch ./cmd/agent || exit 1; \
    done && \
    go build -trimpath -ldflags="-s -w" -o /out/gbackup-server ./cmd/server

# ---------- runtime ----------
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata rclone
COPY --from=build /out/gbackup-server /usr/local/bin/gbackup-server
ENV GB_DATA=/data GB_ADDR=:8080 TZ=Asia/Shanghai
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gbackup-server"]
