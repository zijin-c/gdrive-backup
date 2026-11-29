#!/usr/bin/env bash
# 不用 Docker 时的构建脚本：产出 dist/ 下的服务端二进制（已内嵌 Agent）
set -euo pipefail
cd "$(dirname "$0")"
export CGO_ENABLED=0
LDFLAGS="-s -w"

echo "› 构建 Agent"
for arch in amd64 arm64; do
  GOOS=linux GOARCH=$arch go build -trimpath -ldflags="$LDFLAGS" -o cmd/server/dist/gbackup-agent-linux-$arch ./cmd/agent
done

echo "› 构建服务端"
mkdir -p dist
for arch in amd64 arm64; do
  GOOS=linux GOARCH=$arch go build -trimpath -ldflags="$LDFLAGS" -o dist/gbackup-server-linux-$arch ./cmd/server
done
ls -lh dist/
echo "✔ 完成。把 dist/gbackup-server-linux-<架构> 传到 VPS 即可运行"
