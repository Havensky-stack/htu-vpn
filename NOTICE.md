# NOTICE

## 上游

`client/` 目录基于 **TeamSUEP/EasierConnect**：

- 仓库：https://github.com/TeamSUEP/EasierConnect
- 许可证：GNU Affero General Public License v3.0（见仓库根目录 `LICENSE`）
- 版权归其作者所有

本仓库在该项目基础上的修改：

1. `client/main.go`
   - 支持 `EC_USER` / `EC_PASS` 环境变量传入账号密码，避免凭据出现在进程参数中；
   - `-socks-bind` 默认值改为 `127.0.0.1:1080`（只监听本机）。
2. 新增 `scripts/`（各平台一键启动脚本）、`.github/workflows/build.yml`（多平台构建）。
3. 新增 `web-portal/`（本地反向代理 + 重做的登录/资源页面，本仓库原创）。
4. 更新 Go 客户端的隧道重连、会话清理、网关解析和日志处理。macOS 版本通过 `github.com/keybase/go-keychain` 使用本机钥匙串。

二进制发布物同样遵循 AGPL-3.0。

## 与厂商的关系

本项目与深信服（Sangfor）、河南师范大学均无关联，未获其背书。
`EasyConnect` 等名称的权利归其各自所有者。
