#!/usr/bin/env bash
# GBackup Agent 一键安装脚本（由面板动态生成）
#   curl -fsSL __SERVER_URL__/install.sh | sudo bash -s -- --token <TOKEN>
set -euo pipefail

SERVER="__SERVER_URL__"
TOKEN=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --token)  TOKEN="$2"; shift 2 ;;
    --server) SERVER="$2"; shift 2 ;;
    *) echo "未知参数: $1"; exit 1 ;;
  esac
done

c_ok()  { printf '\033[32m✔\033[0m %s\n' "$*"; }
c_inf() { printf '\033[36m➜\033[0m %s\n' "$*"; }
c_err() { printf '\033[31m✖\033[0m %s\n' "$*" >&2; }

[[ -n "$TOKEN" ]] || { c_err "缺少 --token"; exit 1; }
[[ $EUID -eq 0 ]] || { c_err "请用 root 运行（加 sudo）"; exit 1; }
command -v systemctl >/dev/null || { c_err "需要 systemd"; exit 1; }

case "$(uname -m)" in
  x86_64|amd64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) c_err "不支持的架构: $(uname -m)"; exit 1 ;;
esac

echo
echo "  ╭──────────────────────────────╮"
echo "  │   GBackup Agent 安装程序     │"
echo "  ╰──────────────────────────────╯"
echo

pkg_install() {
  if command -v apt-get >/dev/null; then
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$@" >/dev/null 2>&1 || { apt-get update -qq >/dev/null 2>&1; DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$@" >/dev/null 2>&1; }
  elif command -v dnf >/dev/null; then dnf install -y -q "$@" >/dev/null 2>&1
  elif command -v yum >/dev/null; then yum install -y -q "$@" >/dev/null 2>&1
  elif command -v apk >/dev/null; then apk add -q "$@" >/dev/null 2>&1
  fi
}

c_inf "检查依赖"
for bin in curl tar unzip; do
  command -v $bin >/dev/null || pkg_install $bin || true
done
command -v zstd >/dev/null || pkg_install zstd || true
command -v openssl >/dev/null || pkg_install openssl || true
if ! command -v rclone >/dev/null; then
  c_inf "安装 rclone"
  curl -fsSL https://rclone.org/install.sh | bash >/dev/null 2>&1 || { c_err "rclone 安装失败，请手动安装后重试"; exit 1; }
fi
c_ok "rclone $(rclone version 2>/dev/null | head -1 | awk '{print $2}')"

c_inf "下载 Agent ($ARCH)"
TMP="$(mktemp)"
curl -fsSL "$SERVER/dl/gbackup-agent-linux-$ARCH" -o "$TMP"
install -m 755 "$TMP" /usr/local/bin/gbackup-agent
rm -f "$TMP"
c_ok "已安装到 /usr/local/bin/gbackup-agent"

/usr/local/bin/gbackup-agent install --server "$SERVER" --token "$TOKEN"

echo
c_ok "完成！回到面板，这台服务器会在几秒内显示为在线。"
echo "   查看日志：journalctl -u gbackup-agent -f"
echo "   卸载：    gbackup-agent uninstall"
