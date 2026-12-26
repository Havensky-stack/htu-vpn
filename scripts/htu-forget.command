#!/bin/bash
# 删除本机保存的 HTU VPN 凭据，不发起登录。
cd "$(dirname "$0")" || exit 1
exec ./easierconnect -forget-credentials
