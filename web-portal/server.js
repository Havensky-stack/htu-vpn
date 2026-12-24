#!/usr/bin/env node
'use strict';
/**
 * 校园 VPN 轻门户 —— 本地反向代理 + 重做后的登录界面
 *
 * 思路：
 *   在手机本机起一个 HTTP 服务，把 vpn.htu.edu.cn 的 /por /portal /public /com
 *   透传过来，并替浏览器保管会话 Cookie（TWFID）。前端只跟 127.0.0.1 同源通信，
 *   没有跨域问题，也不依赖任何第三方库。
 *
 * 用法：
 *   node server.js            # 默认 http://127.0.0.1:8787
 *   PORT=9000 node server.js
 */

const http = require('node:http');
const https = require('node:https');
const fs = require('node:fs');
const path = require('node:path');

const ORIGIN = 'vpn.htu.edu.cn';
const PORT = Number(process.env.PORT || 8787);
const PUBLIC_DIR = path.join(__dirname, 'public');
const UA = 'Mozilla/5.0 (Linux; Android 13; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Mobile Safari/537.36';

/* ------------------------------------------------------------------ *
 * 会话 Cookie 罐子（只在内存里，退出即丢）
 * ------------------------------------------------------------------ */
const jar = new Map();

function cookieHeader() {
  return [...jar].map(([k, v]) => `${k}=${v}`).join('; ');
}

function absorbCookies(res) {
  const list = res.headers && res.headers['set-cookie'];
  if (!list) return;
  for (const line of list) {
    const pair = String(line).split(';')[0];
    const i = pair.indexOf('=');
    if (i > 0) jar.set(pair.slice(0, i).trim(), pair.slice(i + 1).trim());
  }
}

/* ------------------------------------------------------------------ *
 * 向学校网关发请求
 * ------------------------------------------------------------------ */
function originRequest(method, pathname, opts = {}) {
  const { body, headers = {} } = opts;
  return new Promise((resolve, reject) => {
    const baseHeaders = {
      'User-Agent': UA,
      'Accept': '*/*',
      'Accept-Language': 'zh-CN,zh;q=0.9',
      'Referer': `https://${ORIGIN}/portal/`,
    };
    const cookie = cookieHeader();
    if (cookie) baseHeaders['Cookie'] = cookie;
    if (body != null) {
      baseHeaders['Content-Type'] = 'application/x-www-form-urlencoded; charset=UTF-8';
      baseHeaders['Content-Length'] = Buffer.byteLength(body);
    }
    const req = https.request(
      { host: ORIGIN, port: 443, method, path: pathname, headers: { ...baseHeaders, ...headers } },
      (res) => {
        const chunks = [];
        res.on('data', (c) => chunks.push(c));
        res.on('end', () => {
          absorbCookies(res);
          resolve({ status: res.statusCode, headers: res.headers, body: Buffer.concat(chunks) });
        });
      }
    );
    req.on('error', reject);
    req.setTimeout(25000, () => req.destroy(new Error('上游请求超时')));
    if (body != null) req.write(body);
    req.end();
  });
}

/** 拿到一个未登录会话：GET /por/login_psw.csp 会 302 并 Set-Cookie TWFID */
async function handshake(force = false) {
  if (!force && jar.has('TWFID')) return;
  await originRequest('GET', '/por/login_psw.csp');
}

/* ------------------------------------------------------------------ *
 * XML 小工具（Sangfor 的响应基本是简单 XML，带 CDATA）
 * ------------------------------------------------------------------ */
function stripCdata(s) {
  return s.replace(/<!\[CDATA\[([\s\S]*?)\]\]>/g, '$1');
}
function xmlField(xml, tag) {
  const m = xml.match(new RegExp(`<${tag}>([\\s\\S]*?)<\\/${tag}>`));
  return m ? stripCdata(m[1]).trim() : '';
}

/* ------------------------------------------------------------------ *
 * 小工具
 * ------------------------------------------------------------------ */
function readBody(req) {
  return new Promise((resolve) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
  });
}
function sendJson(res, obj, code = 200) {
  const buf = Buffer.from(JSON.stringify(obj), 'utf8');
  res.writeHead(code, { 'Content-Type': 'application/json; charset=utf-8', 'Content-Length': buf.length, 'Cache-Control': 'no-store' });
  res.end(buf);
}
const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
  '.woff2': 'font/woff2',
};

/* ------------------------------------------------------------------ *
 * API
 * ------------------------------------------------------------------ */
async function apiSession(res) {
  await handshake();
  const r = await originRequest('GET', '/public/psw_config');
  const xml = stripCdata(r.body.toString('utf8'));
  const errorCode = xmlField(xml, 'ErrorCode');
  if (errorCode !== '1') {
    return sendJson(res, {
      ok: false,
      errorCode,
      message: xmlField(xml, 'Message') || '读取网关配置失败',
    });
  }
  sendJson(res, {
    ok: true,
    publicKey: xmlField(xml, 'RSA_ENCRYPT_KEY'),
    exponent: xmlField(xml, 'RSA_ENCRYPT_EXP') || '65537',
    csrfRandCode: xmlField(xml, 'CSRF_RAND_CODE'),
    nameField: xmlField(xml, 'N_INPUTNAME') || 'svpn_name',
    passField: xmlField(xml, 'N_INPUTPASS') || 'svpn_password',
  });
}

async function apiLogin(req, res) {
  const raw = await readBody(req);
  let data;
  try {
    data = JSON.parse(raw || '{}');
  } catch {
    return sendJson(res, { ok: false, message: '请求格式错误' }, 400);
  }
  // 浏览器端已完成 RSA 加密；这里按 Sangfor 的字段名原样转发
  const form = new URLSearchParams({
    mitm_result: '',
    svpn_req_randcode: String(data.reqRandCode || ''),
    svpn_name: String(data.name || ''),
    svpn_password: String(data.password || ''),
    svpn_rand_code: '',
  }).toString();

  const r = await originRequest('POST', '/por/login_psw.csp?anti_replay=1&encrypt=1', { body: form });
  const xml = stripCdata(r.body.toString('utf8'));
  sendJson(res, {
    ok: xmlField(xml, 'ErrorCode') === '1',
    errorCode: xmlField(xml, 'ErrorCode'),
    message: xmlField(xml, 'Message'),
    xml,
  });
}

async function apiResources(res) {
  const r = await originRequest('GET', '/por/rclist.csp');
  const xml = stripCdata(r.body.toString('utf8'));
  sendJson(res, { ok: xmlField(xml, 'ErrorCode') === '1', xml });
}

/* ------------------------------------------------------------------ *
 * 静态文件 & 反向代理
 * ------------------------------------------------------------------ */
function serveStatic(res, pathname) {
  let rel = pathname === '/' ? '/index.html' : pathname;
  const filePath = path.join(PUBLIC_DIR, path.normalize(rel).replace(/^(\.\.[/\\])+/, ''));
  if (!filePath.startsWith(PUBLIC_DIR)) return false;
  if (!fs.existsSync(filePath) || !fs.statSync(filePath).isFile()) return false;
  const buf = fs.readFileSync(filePath);
  res.writeHead(200, {
    'Content-Type': MIME[path.extname(filePath)] || 'application/octet-stream',
    'Content-Length': buf.length,
    'Cache-Control': 'no-store',
  });
  res.end(buf);
  return true;
}

const PROXY_PREFIXES = ['/portal', '/por', '/public', '/com'];

async function proxyPass(req, res, pathname) {
  const chunks = [];
  for await (const c of req) chunks.push(c);
  const body = chunks.length ? Buffer.concat(chunks) : undefined;
  const upstream = await originRequest(req.method, req.url, {
    body: body ? body.toString('utf8') : undefined,
    headers: { 'Content-Type': req.headers['content-type'] || 'application/octet-stream' },
  });
  const out = upstream.body;
  const headers = { ...upstream.headers };
  delete headers['content-encoding'];
  delete headers['transfer-encoding'];
  delete headers['connection'];
  headers['content-length'] = out.length;
  res.writeHead(upstream.status, headers);
  res.end(out);
}

/* ------------------------------------------------------------------ *
 * 主服务
 * ------------------------------------------------------------------ */
const server = http.createServer(async (req, res) => {
  try {
    const pathname = new URL(req.url, 'http://127.0.0.1').pathname;

    if (pathname === '/api/session' && req.method === 'GET') return await apiSession(res);
    if (pathname === '/api/login' && req.method === 'POST') return await apiLogin(req, res);
    if (pathname === '/api/resources' && req.method === 'GET') return await apiResources(res);

    if (serveStatic(res, pathname)) return;

    if (PROXY_PREFIXES.some((p) => pathname === p || pathname.startsWith(p + '/'))) {
      return await proxyPass(req, res, pathname);
    }

    res.writeHead(404, { 'Content-Type': 'text/plain; charset=utf-8' });
    res.end('not found');
  } catch (err) {
    sendJson(res, { ok: false, message: err.message || '服务错误' }, 502);
  }
});

server.listen(PORT, '127.0.0.1', () => {
  console.log(`校园 VPN 轻门户已启动： http://127.0.0.1:${PORT}`);
});
