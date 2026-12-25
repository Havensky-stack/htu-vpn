<h1 align="center">htu-vpn</h1>

<p align="center">
  <b>用户态 SOCKS5 校园 VPN 客户端</b><br>
  不建虚拟网卡，不占系统 VPN 槽位，和已有的 VPN / 代理和平共处
</p>

<p align="center">
  <img src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux%20%7C%20Android-00b4f0?style=flat-square" alt="platforms">
  <a href="https://github.com/Havensky-stack/htu-vpn/releases/latest"><img src="https://img.shields.io/github/v/release/Havensky-stack/htu-vpn?style=flat-square" alt="release"></a>
  <img src="https://img.shields.io/badge/license-AGPL--3.0-blue?style=flat-square" alt="license">
  <img src="https://img.shields.io/badge/tested-real%20account-brightgreen?style=flat-square" alt="tested">
</p>

> 面向 `vpn.htu.edu.cn`（河南师范大学）验证。同为深信服 SSL VPN 的其它学校，
> 把脚本里的服务器地址改掉即可尝试。

---

## 为什么做这个

官方 EasyConnect 有三个绕不开的毛病：

- **抢 VPN 槽位**：它会申请系统 VPN 权限（Android 的 `VpnService` / 桌面的虚拟网卡）并改写全局路由。
  系统里只有一个 VPN 槽位，用了它，别的 VPN 和代理软件就起不来。
- **全局接管**：只想上教务系统，结果所有流量都绕学校一圈，访问外网反而变慢。
- **难用**：网页门户只会把你拦去下载客户端，界面还停留在十年前。

**htu-vpn 换个思路**：不碰系统网络栈，只在本地开一个 SOCKS5 端口
（`127.0.0.1:1080`）。代理协议跑在用户态，系统 VPN 槽位留给别的软件，两边互不干扰。

## 特性

- 🟢 **不冲突**：纯用户态 SOCKS5，不创建 TUN，不申请 VPN 权限
- 🖥️ **全平台**：Windows / macOS (Intel + Apple Silicon) / Linux / Android arm64
- 🔀 **可分流**：只让学校域名或内网网段走它，其余流量直连
- 📱 **网页门户复刻**：本地反向代理 + 重新设计的移动端登录/资源页面
- 🔐 **日志脱敏**：不打印明文密码（v1.0.1 起）
- 🧩 **一键启动**：每个平台一个脚本，输入学号和密码就行

## 下载

到 [Releases](https://github.com/Havensky-stack/htu-vpn/releases) 下载对应压缩包：

| 平台 | 文件 | 启动方式 |
| --- | --- | --- |
| Windows x64 | `htu-vpn-windows-amd64.zip` | 双击 `htu-connect.cmd` |
| macOS Apple Silicon | `htu-vpn-macos-arm64.zip` | 双击 `htu-connect.command` |
| macOS Intel | `htu-vpn-macos-amd64.zip` | 双击 `htu-connect.command` |
| Linux x64 | `htu-vpn-linux-amd64.zip` | `sh htu-connect.sh` |
| Android / arm64 Linux | `htu-vpn-android-arm64.zip` | `sh htu-connect.sh` |

## 使用

> **使用 FlClash？** 请先按[校园网分流指南](flclash/README.md)导入并启用 [HTU-FlClash.js](flclash/HTU-FlClash.js)，再启动下方客户端。扩展保留原订阅规则，并为 VPN 登录网关和[云超算](https://hpc.htu.edu.cn/)设置真实 IP，解决 Fake-IP 下的网段匹配问题。

### 1. 启动客户端

解压后运行对应脚本，按提示输入学号/工号和 VPN 密码。
密码输入时不显示字符，这是正常的。

```text
Windows ：  双击 htu-connect.cmd
macOS   ：  双击 htu-connect.command
Linux   ：  sh htu-connect.sh
Android ：  sh htu-connect.sh        # 在手机上的 Ubuntu / Termux 中
```

看到类似输出就说明已经连上：

```text
Login success, your IP: 10.x.x.x
>>>SOCKS5 SERVER listening on<<<: 127.0.0.1:1080
```

> ⚠️ 保持窗口打开。关掉窗口，代理就断了。

### 2. 让校内流量走这个代理

**方式 A：浏览器（以 Firefox 为例）**

1. 设置 → 网络设置 → 手动配置代理
2. SOCKS 主机 `127.0.0.1`，端口 `1080`
3. 勾选「使用 SOCKS v5 时代理 DNS」

**方式 B：FlClash 扩展**

在当前订阅的「扩展」中选中 `HTU-FlClash` 并点击「立即应用」。等客户端监听 `127.0.0.1:1080` 后，在「代理 → 河师大」选 `HTU-VPN`。退出客户端前切回 `DIRECT`。使用扩展后无需再添加下面的 YAML。

[导入步骤、验证方法和常见问题](flclash/README.md) · [下载 JS 原文件](https://raw.githubusercontent.com/Havensky-stack/htu-vpn/main/flclash/HTU-FlClash.js)

**方式 C：手动配置 Clash 等代理软件**

把 `127.0.0.1:1080` 当作一个 SOCKS5 出站，只让校内流量走它：

```yaml
proxies:
  - name: htu-vpn
    type: socks5
    server: 127.0.0.1
    port: 1080
    udp: false

rules:
  - DOMAIN-SUFFIX,htu.edu.cn,htu-vpn
  - IP-CIDR,10.0.0.0/8,htu-vpn     # 按学校实际内网网段调整
  - MATCH,DIRECT
```

**验证链路是否打通：**

```bash
curl --socks5-hostname 127.0.0.1:1080 -I https://vpn.htu.edu.cn
```

### 3. 手机说明

手机系统不会自动把所有 App 的流量交给 SOCKS。浏览器里手动设代理，
或把它登记成 Clash 的一个出站即可。如果只是看网页，也可以直接用
[`web-portal/`](web-portal/) 的网页版，同样不占 VPN 槽位。

## 已验证

> 2026-12-24 实测

- ✅ **真实账号登录成功**，拿到隧道 IP，SOCKS5 正常拉起
- ✅ 经 SOCKS5 访问学校门户返回 HTTP **200**，访问外网同样 200
- ✅ 测试结束已退出会话，无后台残留
- ✅ 五个平台二进制均编译通过
- ✅ 日志已确认不含明文密码

**说明**：协议实现支持 EasyConnect 7.6.x（门户提供的客户端为 7.6.7.1）。
若学校启用短信 / 动态口令 / 设备证书等二次验证，可能需要相应改用其它认证方式。

## 常见问题

<details>
<summary><b>会和我现有的 VPN 冲突吗？</b></summary>

不会。它不创建虚拟网卡，也不占用系统 VPN 槽位，只在本机监听一个端口。
</details>

<details>
<summary><b>为什么不能一键接管全部流量？</b></summary>

那正是原版的毛病。本项目的取舍是只提供 SOCKS5，由你决定哪些流量走它。
</details>

<details>
<summary><b>密码会被保存或打印吗？</b></summary>

不会写文件。v1.0.1 起日志里也不再输出密码，只输出长度。
</details>

<details>
<summary><b>支持别的学校吗？</b></summary>

协议层是通用的深信服 SSL VPN 实现；把脚本中的 `vpn.htu.edu.cn` 换成你的服务器即可尝试。
</details>

## 工作原理

```
 浏览器 / App
     │  SOCKS5  127.0.0.1:1080
     ▼
 easierconnect（用户态） ── 登录 API（/por/login_*.csp）──▶  vpn.htu.edu.cn
     │  用户态网络栈（gVisor netstack）
     ▼
 SSLVPN 隧道（TCP/UDP in TLS）──▶ 校园内网
```

- **登录**：`GET /por/login_psw.csp` 拿 `TWFID` 与加密配置，密码按
  `RSA_PKCS1(密码 + "_" + CSRF_RAND_CODE)` 加密后提交。
- **隧道**：由 [TeamSUEP/EasierConnect](https://github.com/TeamSUEP/EasierConnect)
  的协议实现承担，完全在用户态，不经过系统 TUN。
- **网页门户**：`web-portal/server.js` 把门户的 `/portal /por /public /com`
  反向代理到本机，并保管会话 Cookie，前端是重做的移动端页面。

## 从源码构建

需要 **Go 1.19.13**（依赖的旧版 gVisor 在 Go 1.22 下会编译失败）。

```bash
cd client
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o easierconnect .
```

其它平台改 `GOOS` / `GOARCH` 即可，`GOOS=linux GOARCH=arm64` 就是 Android 包。
打 `v*` tag 会触发 [CI](.github/workflows/build.yml) 自动构建五个平台。

## 目录结构

```text
.
├── client/          EasyConnect 协议实现（Go，源自 TeamSUEP/EasierConnect）
├── web-portal/      本地反向代理 + 重做的网页门户
├── scripts/         各平台一键启动脚本
├── flclash/         FlClash 校园网分流扩展与使用说明
└── .github/         CI：多平台构建与 Release
```

## Credits

- [TeamSUEP/EasierConnect](https://github.com/TeamSUEP/EasierConnect) —— 协议实现的来源
- 所有为深信服 SSL VPN 协议逆向做出贡献的人

## License

以 **AGPL-3.0** 发布，详见 [LICENSE](LICENSE) 与 [NOTICE](NOTICE.md)。

本项目与深信服、河南师范大学均无关联；仅用于本人账号正常接入校内资源，
不包含绕过流量审计或安全审查的功能。
