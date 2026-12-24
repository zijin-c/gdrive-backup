#!/usr/bin/env bash
# 不用 Docker 时的构建脚本：产出 dist/ 下的服务端二进制（已内嵌 Agent）
set -euo pipefail
cd "$(dirname "$0")"
export CGO_ENABLED=0
LDFLAGS="-s -w"

echo "› 构建 Agent"
for arch in amd64 arm64; do
  GOOS=linux GOARCH=$arch go build -trimpath -buildvcs=false -ldflags="$LDFLAGS" -o cmd/server/dist/gbackup-agent-linux-$arch ./cmd/agent
done

# 干净的提交才带版本信息，面板据此支持在界面里更新
if [[ -z "$(git status --porcelain --untracked-files=no 2>/dev/null || echo x)" ]]; then
  STAMP="-X main.buildCommit=$(git rev-parse HEAD) -X main.buildStamp=$(git log -1 --format=%ct)"
fi
echo "› 构建服务端"
mkdir -p dist
for arch in amd64 arm64; do
  GOOS=linux GOARCH=$arch go build -trimpath -ldflags="$LDFLAGS ${STAMP:-}" -o dist/gbackup-server-linux-$arch ./cmd/server
done
ls -lh dist/
echo "✔ 完成。把 dist/gbackup-server-linux-<架构> 传到 VPS 即可运行"
