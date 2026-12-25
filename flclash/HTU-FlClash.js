// FlClash 0.9.5 · 配置 → 当前订阅 → 扩展 → 前往配置脚本 → ＋ → 通过文件导入
// 选中本扩展后立即应用。在「代理 → 河师大」切换。首次默认 DIRECT。
// 先启动 htu-vpn，等它监听 127.0.0.1:1080 后再选 HTU-VPN。退出前切回 DIRECT。
function main(config) {
  const group = "河师大";
  const node = "HTU-VPN";
  const port = 1080;

  // 只想接管个别站点时，清空 suffixes，把完整域名填进 domains。
  const suffixes = ["htu.edu.cn"];
  const domains = [];
  // 仅填已确认的校内 IPv4 网段，单个地址加 /32。不要笼统接管 10.0.0.0/8。
  // HPC 只匹配该主机。客户端需拿到真实 IPv4 地址才能匹配学校下发的网段。
  const hpcIp = "59.70.85.7";
  const cidrs = [hpcIp + "/32"];
  // 若客户端回退到系统 DNS 并拿到虚拟 IP，只在此填可由现有 DNS 解析的完整域名。
  // 仅学校 VPN 下发解析的域名请保持 Fake-IP，否则应用可能在连接前就解析失败。
  const realDns = ["vpn.htu.edu.cn", "hpc.htu.edu.cn"];

  // 只有 VPN 登录网关绕开 TUN。若校方更改这两个地址，请核对 DNS 和证书后更新。
  const gatewayIp = "210.42.249.138";
  config.hosts = Object.assign({}, config.hosts, { "vpn.htu.edu.cn": gatewayIp, "hpc.htu.edu.cn": hpcIp });
  const tun = config.tun || (config.tun = {});
  tun["route-exclude-address"] = [...new Set((tun["route-exclude-address"] || []).concat(gatewayIp + "/32"))];

  const proxies = config.proxies || [];
  const groups = config["proxy-groups"] || [];
  const rules = config.rules || [];
  const proxy = { name: node, type: "socks5", server: "127.0.0.1", port, udp: false };
  const selector = { name: group, type: "select", proxies: ["DIRECT", node] };

  // 同名时只复用本脚本生成的定义，避免覆盖订阅节点或把流量送错出口。
  const names = proxies.concat(groups);
  for (const [list, entry] of [[proxies, proxy], [groups, selector]]) {
    const found = names.filter(x => x.name === entry.name);
    if (!found.length) {
      list.push(entry);
    } else if (found.length !== 1 || !list.includes(found[0]) ||
               JSON.stringify(found[0]) !== JSON.stringify(entry)) {
      throw new Error("订阅中已有同名节点或策略组，请修改脚本内的名称：" + entry.name);
    }
  }

  const first = [
    "DOMAIN,vpn.htu.edu.cn,DIRECT",
    "IP-CIDR," + gatewayIp + "/32,DIRECT,no-resolve",
    "PROCESS-NAME,easierconnect,DIRECT"
  ];
  function campus(matcher, options) {
    first.push(matcher + "," + group + options);
    // SOCKS5 仅支持 TCP。选它时内核跳过上条 UDP 匹配，在这里阻止 UDP 落回普通直连。
    // 选 DIRECT 时上条已处理 UDP。浏览器通常会从 QUIC 回退到 TCP。
    first.push("AND,((NETWORK,UDP),(" + matcher + options + ")),REJECT");
  }
  for (const d of domains) campus("DOMAIN," + d, "");
  for (const s of suffixes) campus("DOMAIN-SUFFIX," + s, "");
  for (const c of cidrs) campus("IP-CIDR," + c, ",no-resolve");

  config.proxies = proxies;
  config["proxy-groups"] = groups;
  const prefix = [...new Set(first)];
  config.rules = prefix.concat(rules.filter(r => !prefix.includes(r)));

  const dns = config.dns;
  if (realDns.length && dns && dns["enhanced-mode"] === "fake-ip") {
    const mode = dns["fake-ip-filter-mode"] || "blacklist";
    if (mode !== "blacklist" && mode !== "rule") {
      throw new Error("当前 Fake-IP 过滤模式不适用 realDns，请清空该列表。");
    }
    const entries = realDns.map(d => mode === "rule" ? "DOMAIN," + d + ",real-ip" : d);
    dns["fake-ip-filter"] = [...new Set(entries.concat(dns["fake-ip-filter"] || []))];
  }
  return config;
}
