/* RSA PKCS#1 v1.5 加密（BigInt 实现，零依赖）
 * 与 Sangfor 门户 front-end 的 jsbn RSAKey.encrypt() 输出保持一致：
 * 明文 -> [0x00,0x02,非零随机填充,0x00,UTF-8 明文] -> m^e mod n -> 偶数长度 hex
 */
(function (root) {
  'use strict';

  function bigFromBytes(bytes) {
    let n = 0n;
    for (let i = 0; i < bytes.length; i++) n = (n << 8n) | BigInt(bytes[i]);
    return n;
  }

  function modPow(base, exp, mod) {
    let result = 1n;
    base %= mod;
    while (exp > 0n) {
      if (exp & 1n) result = (result * base) % mod;
      base = (base * base) % mod;
      exp >>= 1n;
    }
    return result;
  }

  function pkcs1Pad2(text, k, randomBytes) {
    const msg = new TextEncoder().encode(text);
    if (msg.length > k - 11) throw new Error('明文过长，无法做 PKCS#1 v1.5 填充');
    const block = new Uint8Array(k);
    block[0] = 0x00;
    block[1] = 0x02;
    const psLen = k - 3 - msg.length;
    const ps = randomBytes(psLen);
    for (let i = 0; i < psLen; i++) {
      // PKCS#1 v1.5: 填充字节必须非零
      block[2 + i] = ps[i] === 0 ? 0x01 : ps[i];
    }
    block[2 + psLen] = 0x00;
    block.set(msg, 3 + psLen);
    return bigFromBytes(block);
  }

  function encryptWithKey(text, keyHex, expStr, randomBytes) {
    if (!keyHex) throw new Error('缺少公钥');
    const n = BigInt('0x' + keyHex);
    const e = BigInt(expStr || '65537');
    const k = Math.ceil(keyHex.length / 2);
    const m = pkcs1Pad2(String(text), k, randomBytes);
    const c = modPow(m, e, n);
    let hex = c.toString(16);
    if (hex.length & 1) hex = '0' + hex; // 与 jsbn 行为一致：偶数长度，不强制 2k
    return hex;
  }

  const api = { encryptWithKey, pkcs1Pad2, modPow };

  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  root.VPNRSA = api;
})(typeof window !== 'undefined' ? window : globalThis);
