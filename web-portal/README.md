# 校园 VPN 轻门户

对 `https://vpn.htu.edu.cn/por/phone_index.csp`（深信服 SSL VPN 手机门户）做的本地复刻：
不再被“下载客户端”页拦路，直接在本机起一个反向代理 + 重做的移动端登录/资源页面。

```
htu-vpn/
├── server.js        本地 HTTP 服务：静态页 + 反向代理 + 会话 Cookie 罐子
└── public/
    ├── index.html   重做的登录页 / 资源页
    ├── style.css    移动端深色样式
    ├── app.js       登录、XML 解析、资源渲染
    └── rsa.js       零依赖 RSA PKCS#1 v1.5（BigInt）
```

## 运行

需要 Node 18+（本机已装 v24）。

```bash
cd htu-vpn
node server.js
# 校园 VPN 轻门户已启动： http://127.0.0.1:8787
```

手机浏览器打开 `http://127.0.0.1:8787`，输入学号/工号与密码即可登录。
换端口：`PORT=9000 node server.js`。

## 它是怎么工作的（逆向结论）

1. **入口** `/por/phone_index.csp` 只是客户端下载引导页（EasyConnect / aWork），
   真正网页入口是 `/portal/`。
2. **拿会话**：`GET /por/login_psw.csp` 会 302 并下发 `TWFID` Cookie。
3. **拿加密配置**：`GET /public/psw_config`（需带 `TWFID`）返回
   `RSA_ENCRYPT_KEY`（十六进制模数）、`RSA_ENCRYPT_EXP`、`CSRF_RAND_CODE`、
   `N_INPUTNAME` / `N_INPUTPASS` 等字段。
4. **加密口令**：门户 `encryptID({id: 密码, type: PSW, extraCode: csrf})`
   实际是 RSA PKCS#1 v1.5 加密字符串 `密码 + "_" + CSRF_RAND_CODE`，
   公钥为上面的模数，输出偶数长度 hex（jsbn 行为）。
5. **登录**：`POST /por/login_psw.csp?anti_replay=1&encrypt=1`，
   表单字段 `svpn_name`、`svpn_password`、`svpn_req_randcode`、
   `svpn_rand_code`（无验证码时为空）、`mitm_result`（空）。
   响应 XML 的 `ErrorCode == 1` 为成功，其余见 `Message`。
6. **资源列表**：登录后 `GET /por/rclist.csp` 返回资源 XML；
   本复刻用容错的 XML 解析提取资源名与跳转地址。

## 已验证

- `/api/session` 能从真实网关拿到公钥与 CSRF 码。
- 用 openssl 生成密钥对验证：`rsa.js` 的加密结果可被
  `openssl pkeyutl -decrypt -pkeyopt rsa_padding_mode:pkcs1` 正确解出。
- 用一个不存在的测试账号走通登录接口，网关返回 `20004 Invalid username or password`，
  说明字段与加密格式被服务端接受。
- `/portal/` 及其静态脚本可经由本地代理正常取回。

## 未验证 / 后续

- 真实账号登录成功后的资源 XML 结构尚未验证：解析器做了容错，
  拿不到资源时会给出「打开完整门户」入口。
- EasyConnect 的 L3 隧道协议（TUN 虚拟网卡、私有加密协议）没有复刻；
  这个版本走的是 Web 门户通道。
- `TWFID` 会随服务重启清空；多设备不要同时登录同一会话。
