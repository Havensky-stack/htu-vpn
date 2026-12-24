/* 校园 VPN 轻门户 —— 前端逻辑 */
(function () {
  'use strict';

  const $ = (sel) => document.querySelector(sel);
  const el = {
    loginView: $('#loginView'),
    homeView: $('#homeView'),
    form: $('#loginForm'),
    username: $('#username'),
    password: $('#password'),
    remember: $('#remember'),
    togglePw: $('#togglePw'),
    loginBtn: $('#loginBtn'),
    msg: $('#msg'),
    logoutBtn: $('#logoutBtn'),
    who: $('#who'),
    filter: $('#filter'),
    resList: $('#resList'),
    resCount: $('#resCount'),
  };

  const STORE_USER = 'htu.vpn.user';
  let config = null; // { publicKey, exponent, csrfRandCode, nameField, passField }
  let resources = [];

  /* ----------------------------- 工具 ----------------------------- */
  function setMsg(text, kind) {
    el.msg.textContent = text || '';
    el.msg.className = 'msg' + (kind ? ' ' + kind : '');
  }
  function setLoading(on) {
    el.loginBtn.disabled = on;
    el.loginBtn.innerHTML = on ? '<span class="spinner"></span>登录中…' : '登 录';
  }
  function localRandom(n) {
    const b = new Uint8Array(n);
    crypto.getRandomValues(b);
    return b;
  }
  function hostOf(url) {
    try {
      return new URL(url, location.href).host || url;
    } catch {
      return url;
    }
  }

  /* ---------------------------- 初始化 ---------------------------- */
  async function init() {
    const saved = localStorage.getItem(STORE_USER);
    if (saved) {
      el.username.value = saved;
      el.remember.checked = true;
      el.password.focus({ preventScroll: true });
    } else {
      el.username.focus({ preventScroll: true });
    }

    try {
      const r = await fetch('/api/session', { cache: 'no-store' }).then((x) => x.json());
      if (!r.ok) {
        setMsg(r.message || '读取网关配置失败', 'error');
        el.loginBtn.disabled = true;
        return;
      }
      config = r;
    } catch (e) {
      setMsg('连接本地代理失败：' + (e.message || e), 'error');
      el.loginBtn.disabled = true;
    }
  }

  /* ---------------------------- 登录 ---------------------------- */
  async function doLogin() {
    const username = el.username.value.trim();
    const password = el.password.value;
    if (!username) { setMsg('请填写账号', 'error'); el.username.focus(); return; }
    if (!password) { setMsg('请填写密码', 'error'); el.password.focus(); return; }
    if (!config) { setMsg('网关配置还没就绪，请刷新页面', 'error'); return; }

    let encrypted;
    try {
      // 与门户前端一致：RSA( password + "_" + csrfRandCode )
      encrypted = window.VPNRSA.encryptWithKey(
        password + '_' + (config.csrfRandCode || ''),
        config.publicKey,
        config.exponent,
        localRandom
      );
    } catch (e) {
      setMsg('密码加密失败：' + (e.message || e), 'error');
      return;
    }

    setLoading(true);
    setMsg('');
    try {
      const r = await fetch('/api/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: username, password: encrypted, reqRandCode: config.csrfRandCode || '' }),
      }).then((x) => x.json());

      // 网关每次响应都会带新的 CSRF_RAND_CODE，下一次登录要用它重新加密
      if (r.xml) {
        const m = r.xml.match(/<CSRF_RAND_CODE>\s*([^<]+?)\s*<\/CSRF_RAND_CODE>/);
        if (m && m[1]) config.csrfRandCode = m[1];
      }

      if (!r.ok) {
        const known = {
          '20004': '用户名或密码错误',
          '20026': '会话已过期，刷新页面后再试',
          '20018': '账号被锁定，请稍后再试',
        };
        const friendly = known[r.errorCode] || r.message || ('错误码 ' + r.errorCode);
        setMsg('登录失败：' + friendly, 'error');
        setLoading(false);
        return;
      }

      if (el.remember.checked) localStorage.setItem(STORE_USER, username);
      else localStorage.removeItem(STORE_USER);

      el.password.value = '';
      setLoading(false);
      await showHome(username);
    } catch (e) {
      setMsg('登录请求失败：' + (e.message || e), 'error');
      setLoading(false);
    }
  }

  /* --------------------------- 登录后界面 --------------------------- */
  async function showHome(username) {
    el.who.textContent = username;
    el.loginView.classList.add('hidden');
    el.homeView.classList.remove('hidden');
    el.logoutBtn.classList.remove('hidden');
    setMsg('');

    el.resList.innerHTML = '<div class="empty">正在读取资源列表…</div>';
    try {
      const r = await fetch('/api/resources', { cache: 'no-store' }).then((x) => x.json());
      resources = r.ok ? parseResources(r.xml) : [];
    } catch (e) {
      resources = [];
    }
    renderResources();
  }

  function backToLogin() {
    el.homeView.classList.add('hidden');
    el.loginView.classList.remove('hidden');
    el.logoutBtn.classList.add('hidden');
    resources = [];
    setMsg('');
  }

  /* --------------------------- XML 解析 --------------------------- */
  function parseXml(text) {
    try {
      const doc = new DOMParser().parseFromString(text, 'application/xml');
      if (doc.getElementsByTagName('parsererror').length) return null;
      return doc;
    } catch {
      return null;
    }
  }
  function textOf(el, tag) {
    const node = el.getElementsByTagName(tag)[0];
    return node ? node.textContent.trim() : '';
  }

  /** 把元素转成普通对象：属性 + 叶子子元素文本 */
  function elementToObject(node) {
    const o = {};
    for (const a of Array.from(node.attributes || [])) o[a.name] = a.value;
    for (const c of Array.from(node.children || [])) {
      const key = c.localName || c.nodeName;
      if (c.children && c.children.length) {
        if (!(key in o)) o[key] = elementToObject(c);
      } else if (!(key in o)) {
        o[key] = (c.textContent || '').trim();
      }
    }
    return o;
  }
  function normalize(obj) {
    const out = {};
    for (const k of Object.keys(obj)) {
      out[k.toLowerCase().replace(/[^a-z0-9]/g, '')] = String(obj[k] == null ? '' : obj[k]).trim();
    }
    return out;
  }

  const URL_KEYS = ['url', 'resurl', 'link', 'href', 'addr', 'address', 'resaddr', 'resourceurl', 'openurl', 'target'];
  const NAME_KEYS = ['name', 'resname', 'showname', 'title', 'displayname', 'cnname', 'resdesc', 'desc'];

  function pick(obj, keys) {
    for (const k of keys) if (obj[k]) return obj[k];
    return '';
  }

  function parseResources(xmlText) {
    if (!xmlText) return [];
    const doc = parseXml(xmlText);
    if (!doc) return [];

    let resEl = null;
    for (const node of Array.from(doc.getElementsByTagName('*'))) {
      if ((node.localName || '').toLowerCase() === 'resource') { resEl = node; break; }
    }
    if (!resEl) return [];

    // 有些版本把资源塞在 CDATA 的 JSON 里
    const text = (resEl.textContent || '').trim();
    if (!resEl.children.length && text.startsWith('[')) {
      try {
        const arr = JSON.parse(text);
        return arr.map(normalizeToItem).filter(Boolean);
      } catch { /* 忽略，按元素解析 */ }
    }

    const children = Array.from(resEl.children || []);
    const raws = children.length ? children.map(elementToObject) : [elementToObject(resEl)];

    const items = [];
    for (const raw of raws) {
      const o = normalize(raw);
      const url = pick(o, URL_KEYS);
      if (!url) continue;
      items.push({ name: pick(o, NAME_KEYS) || hostOf(url), url });
    }
    return items;
  }

  function normalizeToItem(raw) {
    const o = normalize(raw || {});
    const url = pick(o, URL_KEYS);
    if (!url) return null;
    return { name: pick(o, NAME_KEYS) || hostOf(url), url };
  }

  /* --------------------------- 渲染资源 --------------------------- */
  function renderResources() {
    const q = el.filter.value.trim().toLowerCase();
    const list = q ? resources.filter((r) => (r.name + ' ' + r.url).toLowerCase().includes(q)) : resources;
    el.resCount.textContent = resources.length ? `· ${list.length}` : '';
    el.resList.innerHTML = '';

    if (!list.length) {
      const d = document.createElement('div');
      d.className = 'empty';
      d.textContent = resources.length
        ? '没有匹配的资源'
        : '没有读到资源列表，直接去完整门户里看看吧。';
      el.resList.appendChild(d);
      return;
    }

    for (const item of list) {
      const a = document.createElement('a');
      a.className = 'res-item';
      a.href = item.url;
      a.target = '_blank';
      a.rel = 'noreferrer';

      const icon = document.createElement('span');
      icon.className = 'res-icon';
      icon.textContent = (item.name || '?').trim().charAt(0) || '?';

      const box = document.createElement('span');
      box.className = 'res-text';
      const name = document.createElement('span');
      name.className = 'res-name';
      name.textContent = item.name;
      const url = document.createElement('span');
      url.className = 'res-url';
      url.textContent = hostOf(item.url);
      box.append(name, url);

      const arrow = document.createElement('span');
      arrow.className = 'res-arrow';
      arrow.textContent = '↗';

      a.append(icon, box, arrow);
      el.resList.appendChild(a);
    }
  }

  /* ---------------------------- 事件绑定 ---------------------------- */
  el.form.addEventListener('submit', (e) => {
    e.preventDefault();
    doLogin();
  });
  el.togglePw.addEventListener('click', () => {
    const on = el.password.type === 'password';
    el.password.type = on ? 'text' : 'password';
    el.togglePw.textContent = on ? '隐藏' : '显示';
  });
  el.logoutBtn.addEventListener('click', backToLogin);
  el.filter.addEventListener('input', renderResources);

  init();
})();
