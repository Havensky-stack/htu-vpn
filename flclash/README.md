# 用 FlClash 访问河师大校园网

[查看扩展脚本](HTU-FlClash.js) · [下载 JS 原文件](https://raw.githubusercontent.com/Havensky-stack/htu-vpn/main/flclash/HTU-FlClash.js) · [下载 htu-vpn 客户端](https://github.com/Havensky-stack/htu-vpn/releases/latest)

扩展在 FlClash 现有订阅里添加「河师大」策略组。校外访问[云超算](https://hpc.htu.edu.cn/)时选 `HTU-VPN`，回到校内后选 `DIRECT`。其他网站继续使用原订阅规则。

**扩展只负责分流。** htu-vpn 负责登录学校 VPN 并提供本地 SOCKS5 服务。每次需要 VPN 时仍要启动客户端，账号和密码只在客户端输入。

以下步骤已在 macOS Apple Silicon、FlClash 0.9.5、TUN 和 Fake-IP 模式下验证。

## 首次配置

1. 下载上面的 JS 原文件。如果浏览器直接显示代码，将它保存为 `HTU-FlClash.js`。也可以复制下方地址，在 FlClash 中通过 URL 导入。
2. 打开 FlClash → **配置**，右键当前订阅，选择 **扩展 → 前往配置脚本 → ＋**。选择 **通过文件导入** 或 **通过 URL 导入**。
3. **返回「扩展」页，将「扩展脚本」从「无」改为 `HTU-FlClash`，点击「立即应用」。** 只导入文件不会启用脚本。如果订阅已经绑定其他脚本，请先备份并合并所需逻辑，直接切换会停用原脚本。
4. 使用 **规则** 模式并开启 **TUN**。在「代理」页找到 **河师大**。如果策略组较多，可点右侧下拉箭头查看全部。首次默认选中 `DIRECT`。

用于 URL 导入的地址指向本仓库的 `main` 分支。需要固定版本时，建议下载并检查文件后本地导入。

```text
https://raw.githubusercontent.com/Havensky-stack/htu-vpn/main/flclash/HTU-FlClash.js
```

## 每次连接

1. 保持 FlClash 运行。解压对应平台的 [Release](https://github.com/Havensky-stack/htu-vpn/releases/latest)，macOS 双击 `htu-connect.command`，其他平台见[客户端说明](../README.md#1-启动客户端)。使用学号或工号和学校统一身份认证密码登录。
2. 等到终端出现以下监听提示，再把 **代理 → 河师大** 切换到 `HTU-VPN`。保持终端窗口打开。

   ```text
   >>>SOCKS5 SERVER listening on<<<: 127.0.0.1:1080
   ```

3. 打开 [河南师范大学高性能计算平台](https://hpc.htu.edu.cn/)。能看到平台登录页，说明已经可以访问站点。平台自身仍需登录。可在 FlClash 的「请求」页查看新连接命中的规则和出口。
4. 用完后先切回 `DIRECT`，再在客户端终端按 `Ctrl+C` 断开。切换后如仍在使用旧连接，请重新加载页面。

> 扩展不会自动检测 VPN 是否在线。选中 `HTU-VPN` 时，如果客户端已退出，匹配校园规则的连接会失败。VPN 登录网关始终直连，只打开网关页面无法验证校内访问。

## 分流和 DNS

| 目标 | 扩展的处理方式 |
| --- | --- |
| `vpn.htu.edu.cn` | 指向 `210.42.249.138`。该地址按 `/32` 排除在 TUN 之外，登录请求直连。 |
| `easierconnect` 进程 | FlClash 能识别进程时走直连，避免客户端的连接绕回自身。 |
| `hpc.htu.edu.cn` | 指向 `59.70.85.7`。域名和单个 IP 均交给「河师大」策略组，保留 TUN 接管。 |
| 其余 `htu.edu.cn` 域名 | 交给「河师大」策略组，保留原有 DNS 行为。 |
| 其他网站及私网地址 | 沿用订阅规则，不把整个 `10.0.0.0/8` 交给校园 VPN。 |

[客户端](../client/core/socks.go)先查学校下发的域名映射，未命中时调用系统解析。若系统返回 Fake-IP，客户端可能无法匹配学校下发的真实网段，转而直连。扩展为上表两个域名设置了 `hosts` 和 Fake-IP 例外。**两处地址均为固定值**，若学校调整地址，请核实新 DNS 记录与 HTTPS 证书后更新脚本中的 `gatewayIp` 或 `hpcIp`。

校园 SOCKS5 出口仅支持 TCP。选中 `HTU-VPN` 时，匹配校园规则的 UDP 请求会被拒绝，避免落入后续直连规则。浏览器通常会从 QUIC 回退到 TCP。

## 常见问题

| 现象 | 处理方法 |
| --- | --- |
| 找不到「河师大」 | 确认在**当前订阅**中选中了扩展脚本并点击「立即应用」。 |
| 已显示 `Login success`，随后出现 `address already in use` | 登录成功后客户端未能占用本地端口。macOS 可用 `lsof -nP -iTCP:1080 -sTCP:LISTEN` 查看占用者。已有可用的 `easierconnect` 时无需重复启动。如果旧会话已断开，先确认端口释放再重连。 |
| 登录时出现 `lookup vpn.htu.edu.cn` 超时 | 确认 FlClash 已启用该扩展和 TUN，检查运行配置中网关的 `hosts` 与 `route-exclude-address` 是否生效。 |
| 返回 `20004` | 学校服务器拒绝了用户名或密码。请通过学校官方渠道核实统一身份认证账号，避免连续重试。 |
| VPN 已连接但云超算打不开 | 确认策略组选中 `HTU-VPN`，并检查 HPC 域名是否仍返回虚拟地址。只为需要真实 IP 的域名添加例外，不要对整个校园域名关闭 Fake-IP。 |

排查时可分别测试本地 SOCKS5 和系统路径。两条命令都请求云超算首页，不发送登录凭据。

```sh
curl -q --noproxy '' --socks5-hostname 127.0.0.1:1080 --max-time 15 -sS -o /dev/null -w 'SOCKS5 HTTP %{http_code}\n' https://hpc.htu.edu.cn/
curl -q --noproxy '*' --max-time 15 -sS -o /dev/null -w 'TUN HTTP %{http_code}\n' https://hpc.htu.edu.cn/
```

如果第一条成功、第二条失败，重点检查 FlClash 的 TUN、策略组和规则顺序。如果第一条也失败，先检查客户端监听状态、学校下发的资源权限和目标地址解析。

## 修改和撤销

- 如需**只代理云超算**，将 `suffixes` 设为 `[]`，将 `domains` 设为 `["hpc.htu.edu.cn"]`，保留 HPC 的 `/32` 规则。
- 如需**更改端口**，在解压目录运行 `sh htu-connect.sh 1081`，同时把扩展里的 `port` 改为 `1081`。客户端和扩展的端口必须一致。
- 本地导入后 FlClash 保存的是副本。要**更新脚本**，请在 FlClash 的脚本编辑器里修改并重新应用。订阅更新时，仍会应用已绑定的扩展。
- 要**撤销扩展**，在当前订阅的「扩展」中选「无」或恢复原脚本，再点击「立即应用」。这也会撤销扩展设置的网关路由和域名映射。

> **安全提醒**　当前[客户端登录代码](../client/core/web_login.go)跳过服务器证书校验，日志还可能包含会话标识。不要把密码写入扩展、订阅或命令行参数。反馈问题时只附已脱敏的错误信息，不要公开完整终端日志。
