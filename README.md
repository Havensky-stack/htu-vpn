# htu-vpn

用**用户态 SOCKS5 客户端**替代深信服 EasyConnect 客户端，并附带一个重做的网页门户。
面向 `vpn.htu.edu.cn`（河南师范大学 SSL VPN）；其它同为深信服 SSL VPN 的学校也可通用。

## 为什么

原版 EasyConnect 有很多毛病，其中和你最相关的两条：

- **占用系统唯一的 VPN 槽位**：Android 上它会申请 `VpnService`、桌面端会创建虚拟网卡并改全局路由，
  所以其它 VPN / 代理软件就跟它抢不过来。
- **难用**：手机网页只往客户端下载页引、界面老旧、后台常驻。

本仓库的做法：

1. 不创建虚拟网卡、不申请 VPN 权限，只在 `127.0.0.1:1080` 开一个 **SOCKS5** 端口。
   想用哪个 App 走 VPN，就把哪个 App 的代理指过去；系统里其它 VPN 照常运行。
2. 网页入口用本地反向代理 + 重做的移动端界面，不用再装客户端。

## 两个部件

| 目录 | 内容 |
| --- | --- |
| `client/` | EasyConnect 协议的开源实现（Go）。基于 [TeamSUEP/EasierConnect](https://github.com/TeamSUEP/EasierConnect)，支持 7.6.x。 |
| `web-portal/` | 本地 Node 反向代理 + 重做的登录/资源页面（不占 VPN 槽位，走 Web 门户）。 |
| `scripts/` | 各平台一键启动脚本。 |

## 下载

到 [Releases](../../releases) 按平台下载：

| 平台 | 文件 |
| --- | --- |
| Windows x64 | `htu-vpn-windows-amd64.zip` |
| macOS (Apple Silicon) | `htu-vpn-macos-arm64.zip` |
| macOS (Intel) | `htu-vpn-macos-amd64.zip` |
| Linux x64 | `htu-vpn-linux-amd64.zip` |
| Android / arm64 Linux | `htu-vpn-android-arm64.zip` |

## 使用（笔记本）

1. 解压对应压缩包。
2. 启动：
   - Windows：双击 `htu-connect.cmd`（会弹出 PowerShell 提示输入）
   - macOS：双击 `htu-connect.command`（首次可能要先右键 → 打开）
   - Linux：终端执行 `sh htu-connect.sh`
3. 输入学号/工号和 VPN 密码。密码输入时不回显是正常的。看到监听 `127.0.0.1:1080` 的日志后，
   **窗口保持打开**。
4. 让校内流量走它：
   - **Firefox**（最简单）：设置 → 网络设置 → 手动配置代理 → SOCKS 主机 `127.0.0.1`、端口 `1080`，
     勾选“使用 SOCKS v5 时代理 DNS”。
   - **Clash / sing-box**：作为 socks5 出站，仅让学校域名走它：

```yaml
proxies:
  - name: htu-vpn
    type: socks5
    server: 127.0.0.1
    port: 1080
    udp: false

rules:
  - DOMAIN-SUFFIX,htu.edu.cn,htu-vpn
  - IP-CIDR,10.0.0.0/8,htu-vpn     # 按学校实际网段调整
  - MATCH,DIRECT
```

验证：

```bash
curl --socks5-hostname 127.0.0.1:1080 -I https://vpn.htu.edu.cn
```

## 使用（手机）

`android-arm64` 包：在手机上的 Ubuntu/Termux 里运行 `sh htu-connect.sh`，同样是本地 1080 端口。
手机系统不会自动把所有 App 流量交给 SOCKS：浏览器手动设代理、或把它登记成 Clash 的出站即可。
只逛网页的话，也可以直接用网页版 `web-portal/`。

## 原理

- **门户登录**：`GET /por/login_psw.csp` 拿 `TWFID`；`GET /public/psw_config` 拿 RSA 公钥与 CSRF 码；
  密码按 `RSA_PKCS1(密码 + "_" + CSRF_RAND_CODE)` 加密后 POST `login_psw.csp?anti_replay=1&encrypt=1`；
  登录后 `GET /por/rclist.csp` 拿资源列表。
- **隧道**：由 `client/` 内的协议实现处理，SOCKS5 → 用户态网络栈 → SSLVPN 隧道，
  不经过系统 TUN，因此不冲突。
- `web-portal/server.js` 只是把 `vpn.htu.edu.cn` 的 `/portal /por /public /com` 透传并保管会话 Cookie。

## 从源码构建

需要 **Go 1.19.13**（依赖的旧版 gvisor 在 Go 1.22 下会编译失败）。

```bash
cd client
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o easierconnect .
```

其它平台改 `GOOS/GOARCH` 即可；`GOOS=linux GOARCH=arm64` 即 Android 包。
CI 见 `.github/workflows/build.yml`。

额外的两处本地修改（相对上游）：

- `EC_USER` / `EC_PASS` 环境变量传入凭据，避免出现在进程参数里；
- SOCKS 默认监听 `127.0.0.1:1080`。

## 已验证 / 未验证

- 各平台二进制可成功交叉编译。
- 用不存在的测试账号请求过：已走到 `login_auth.csp` / `login_psw.csp`，网关返回
  `20004 Invalid username or password`，协议握手与加密格式没问题。
- 真实账号登录成功的隧道与 SOCKS 转发 **未实测**（仓库未携带任何账号）。
- 若学校启用了短信/动态口令/设备证书等二次校验，可能不适用。

## 许可与声明

- 本仓库以 **AGPL-3.0** 发布；`client/` 来自 TeamSUEP/EasierConnect（同为 AGPL-3.0），
  详见 [NOTICE.md](NOTICE.md) 与 [LICENSE](LICENSE)。
- 本项目与深信服、河南师范大学均无关联。
- 仅用于本人账号正常接入校内资源，不含绕过流量审计或安全审查的功能。
