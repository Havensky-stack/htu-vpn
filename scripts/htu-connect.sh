#!/usr/bin/env sh
# 深信服 EasyConnect 替代客户端：用户态 SOCKS5，不占系统 VPN 槽位
# 用法: sh htu-connect.sh [端口，默认1080]
set -e
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$DIR"
PORT="${1:-1080}"
BIN=./easierconnect
[ -x "$BIN" ] || { echo "找不到可执行文件 easierconnect，请确认下载的平台包完整"; exit 1; }

# macOS 由客户端直接读取密码，不通过命令行或环境变量传递。
if [ "$(uname -s)" = Darwin ] && [ "${HTU_NO_KEYCHAIN:-0}" != 1 ] && [ -z "$EC_USER$EC_PASS" ]; then
  exec "$BIN" -server vpn.htu.edu.cn -port 443 -socks-bind "127.0.0.1:$PORT" -keychain
fi

if [ -z "$EC_USER" ]; then printf '学号/工号: '; read -r EC_USER; fi
if [ -z "$EC_PASS" ]; then
  printf 'VPN 密码: '
  command -v stty >/dev/null 2>&1 && stty -echo 2>/dev/null || true
  read -r EC_PASS
  command -v stty >/dev/null 2>&1 && stty echo 2>/dev/null || true
  printf '\n'
fi
export EC_USER EC_PASS
exec "$BIN" -server vpn.htu.edu.cn -port 443 -socks-bind "127.0.0.1:$PORT"
