#!/usr/bin/env bash
# GBackup 面板一键部署脚本
# 用法:
#   curl -fsSL https://raw.githubusercontent.com/zijin-c/gdrive-backup/main/deploy.sh | sudo bash
# 可选参数:
#   --port 28473          指定端口（默认自动随机一个 20000-59999 空闲端口）
#   --bind 127.0.0.1      仅监听本机（推荐配合 Cloudflare Tunnel / Caddy 使用）
#   --password xxx        指定初始管理员密码（默认自动生成 16 位随机密码）
#   --url https://...     预设面板对外地址（GB_PUBLIC_URL）
#   --dir /opt/gbackup    安装目录（默认 /opt/gbackup）
#   --build               在本机编译，不下载 GitHub 编译好的版本
#   --cn                  国内 VPS 本机编译时使用 goproxy.cn 加速
# 高可用（多台面板，在「设置 → 高可用」里可以生成命令；已有的面板也可以直接加这些参数重新运行）:
#   --role primary        primary = 现有主面板，standby = 备用面板
#   --node-url https://a  这台面板自己的地址，其他面板和服务器要能访问
#   --peers https://b     其他面板的地址，多个用逗号分隔
#   --cluster-secret xxx  集群密钥（至少 16 位，所有面板一致）
set -euo pipefail

REPO="https://github.com/zijin-c/gdrive-backup.git"
DIR="/opt/gbackup"
PORT=""
BIND=""
PASSWORD=""
PUBLIC_URL=""
USE_CN=0
LOCAL_BUILD=0
ROLE=""
NODE_URL=""
PEERS=""
SECRET=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --port)     PORT="$2"; shift 2 ;;
    --bind)     BIND="$2"; shift 2 ;;
    --password) PASSWORD="$2"; shift 2 ;;
    --url)      PUBLIC_URL="$2"; shift 2 ;;
    --dir)      DIR="$2"; shift 2 ;;
    --cn)       USE_CN=1; shift ;;
    --build)    LOCAL_BUILD=1; shift ;;
    --role)     ROLE="$2"; shift 2 ;;
    --node-url) NODE_URL="$2"; shift 2 ;;
    --peers)    PEERS="$2"; shift 2 ;;
    --cluster-secret) SECRET="$2"; shift 2 ;;
    *) echo "未知参数: $1"; exit 1 ;;
  esac
done

c_ok()  { printf '\033[32m✔\033[0m %s\n' "$*"; }
c_inf() { printf '\033[36m➜\033[0m %s\n' "$*"; }
c_err() { printf '\033[31m✖\033[0m %s\n' "$*" >&2; }

if [[ -n "$ROLE$NODE_URL$PEERS$SECRET" ]]; then
  [[ "$ROLE" == primary || "$ROLE" == standby ]] || { c_err "--role 只能是 primary 或 standby"; exit 1; }
  [[ -n "$NODE_URL" && -n "$PEERS" && ${#SECRET} -ge 16 ]] || { c_err "高可用需要同时提供 --node-url、--peers 和至少 16 位的 --cluster-secret"; exit 1; }
fi

[[ $EUID -eq 0 ]] || { c_err "请用 root 运行（加 sudo）"; exit 1; }

echo
echo "  ╭──────────────────────────────╮"
echo "  │    GBackup 面板一键部署      │"
echo "  ╰──────────────────────────────╯"
echo

# 1. 检查依赖
if ! command -v git >/dev/null; then
  c_inf "安装 git"
  if command -v apt-get >/dev/null; then apt-get update -qq && apt-get install -y -qq git >/dev/null
  elif command -v dnf >/dev/null; then dnf install -y -q git >/dev/null
  elif command -v yum >/dev/null; then yum install -y -q git >/dev/null
  fi
fi

if ! command -v docker >/dev/null; then
  c_inf "安装 Docker"
  curl -fsSL https://get.docker.com | sh
  systemctl enable --now docker >/dev/null 2>&1 || true
fi
docker compose version >/dev/null 2>&1 || { c_err "需要 Docker Compose v2（docker compose）"; exit 1; }
c_ok "Docker $(docker --version | awk '{print $3}' | tr -d ',')"

# 2. 拉取或更新代码
if [[ -d "$DIR/.git" ]]; then
  c_inf "更新代码 ($DIR)"
  git -C "$DIR" pull --ff-only
else
  c_inf "克隆仓库到 $DIR"
  git clone --depth 1 "$REPO" "$DIR"
fi
cd "$DIR"

# 3. 随机端口 & 密码（仅首次生成 .env）
pick_port() {
  local p
  for _ in $(seq 1 30); do
    p=$((20000 + RANDOM % 40000))
    if ! ss -ltn 2>/dev/null | grep ":$p " >/dev/null; then
      echo "$p"
      return
    fi
  done
  echo $((20000 + RANDOM % 40000))
}

gen_password() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 8
  else
    dd if=/dev/urandom bs=128 count=1 2>/dev/null | tr -dc 'A-Za-z0-9' | cut -c1-16
  fi
}

if [[ ! -f .env ]]; then
  [[ -n "$PORT" ]] || PORT="$(pick_port)"
  [[ -n "$PASSWORD" ]] || PASSWORD="$(gen_password)"
  PORT_BIND="$PORT"
  [[ -z "$BIND" ]] || PORT_BIND="${BIND}:${PORT}"
  cat > .env <<EOF
GB_ADMIN_PASSWORD=${PASSWORD}
TZ=Asia/Shanghai
GB_PORT_BIND=${PORT_BIND}
DOMAIN=backup.example.com
${PUBLIC_URL:+GB_PUBLIC_URL=${PUBLIC_URL}}
EOF
  chmod 600 .env
  c_ok "已生成 .env（端口: ${PORT_BIND}）"
else
  PORT_BIND="$(grep -E '^GB_PORT_BIND=' .env | cut -d= -f2- || echo 28473)"
  PASSWORD="$(grep -E '^GB_ADMIN_PASSWORD=' .env | cut -d= -f2- || echo '（沿用已有密码）')"
  c_ok "检测到已有 .env，保留原配置（端口: ${PORT_BIND}）"
fi

set_env() { # 覆盖或追加一项
  local tmp
  tmp="$(mktemp)"
  grep -v "^$1=" .env > "$tmp" || true
  printf '%s=%s\n' "$1" "$2" >> "$tmp"
  cat "$tmp" > .env
  rm -f "$tmp"
}
if [[ -n "$ROLE" ]]; then
  if [[ "$ROLE" == primary && ! -f data/state.json ]]; then
    c_err "$DIR 里没有现有面板的数据。如果面板装在别的目录，请加 --dir；全新安装请先不带高可用参数部署主面板"; exit 1
  fi
  set_env GB_CLUSTER_ROLE "$ROLE"
  set_env GB_NODE_URL "$NODE_URL"
  set_env GB_PEERS "$PEERS"
  set_env GB_CLUSTER_SECRET "$SECRET"
  c_ok "已写入高可用配置（${ROLE}）"
fi

# 4. 构建并启动
# 下载与当前提交对应的编译版到 prebuilt/，失败返回非 0
fetch_prebuilt() {
  local arch commit url code deadline
  case "$(uname -m)" in
    x86_64|amd64)  arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) return 1 ;;
  esac
  [[ -z "$(git status --porcelain --untracked-files=no)" ]] || { c_inf "代码有本地修改，不使用编译版"; return 1; }
  commit="$(git rev-parse HEAD)"
  url="${REPO%.git}/releases/download/build-${commit}"
  mkdir -p prebuilt
  # 刚推送的提交还在编译，等一会儿
  deadline=$(( $(git log -1 --format=%ct) + 600 ))
  while :; do
    code="$(curl -sSL --connect-timeout 15 --max-time 60 -o prebuilt/SHA256SUMS -w '%{http_code}' "$url/SHA256SUMS" || true)"
    [[ "$code" == 200 ]] && break
    [[ "$code" == 404 && $(date +%s) -lt $deadline ]] || return 1
    c_inf "GitHub 正在编译这个版本，15 秒后再试（Ctrl+C 可退出，稍后重新运行）"
    sleep 15
  done
  curl -fL --progress-bar --connect-timeout 15 --speed-limit 1024 --speed-time 30 --retry 2 \
    -o "prebuilt/gbackup-server-linux-$arch" "$url/gbackup-server-linux-$arch" || return 1
  (cd prebuilt && grep " gbackup-server-linux-$arch\$" SHA256SUMS | sha256sum -c - >/dev/null) || { c_err "下载的文件校验失败"; return 1; }
  mv "prebuilt/gbackup-server-linux-$arch" prebuilt/gbackup-server && chmod 755 prebuilt/gbackup-server
}

if [[ "$LOCAL_BUILD" -eq 0 ]]; then
  c_inf "下载编译好的版本"
fi
if [[ "$LOCAL_BUILD" -eq 0 ]] && fetch_prebuilt; then
  c_ok "已下载，启动容器"
  docker build -q -f Dockerfile.prebuilt -t gbackup:latest . >/dev/null
  docker compose up -d --no-build
  rm -f prebuilt/gbackup-server
elif [[ "$USE_CN" -eq 1 ]]; then
  c_inf "在本机编译并启动容器（配置低的 VPS 需要几分钟）"
  docker compose build --build-arg GOPROXY=https://goproxy.cn,direct
  docker compose up -d
else
  c_inf "在本机编译并启动容器（配置低的 VPS 需要几分钟）"
  docker compose up -d --build
fi

IP="$(curl -fsS --max-time 4 https://api.ipify.org 2>/dev/null || hostname -I | awk '{print $1}')"
PORT_NUM="${PORT_BIND##*:}"

echo
c_ok "部署完成！"
echo "  ┌────────────────────────────────────────────────"
if [[ -n "$PUBLIC_URL" ]]; then
  echo "  │ 访问地址：${PUBLIC_URL}"
elif [[ "$PORT_BIND" == 127.0.0.1:* ]]; then
  echo "  │ 本地地址：http://${PORT_BIND}（请通过 Cloudflare Tunnel / 反向代理访问）"
else
  echo "  │ 访问地址：http://${IP}:${PORT_NUM}"
fi
if [[ "$ROLE" == standby ]]; then
  echo "  │ 登录密码：与主面板相同（同步后生效）"
else
  echo "  │ 初始密码：${PASSWORD}"
fi
echo "  │ 数据目录：${DIR}/data"
echo "  │ 查看日志：cd ${DIR} && docker compose logs -f"
echo "  └────────────────────────────────────────────────"
echo
