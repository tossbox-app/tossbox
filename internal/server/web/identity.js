// Identidade do navegador: chave Ed25519 (WebCrypto) guardada no IndexedDB,
// com a parte privada não exportável. O id é o mesmo cálculo do servidor:
// hex dos 16 primeiros bytes do SHA-256 da chave pública.
"use strict";

const DB = "tossbox", STORE = "kv";

function db() {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open(DB, 1);
    r.onupgradeneeded = () => r.result.createObjectStore(STORE);
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
  });
}

export async function kvGet(key) {
  const d = await db();
  return new Promise((resolve, reject) => {
    const r = d.transaction(STORE).objectStore(STORE).get(key);
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
  });
}

export async function kvSet(key, value) {
  const d = await db();
  return new Promise((resolve, reject) => {
    const t = d.transaction(STORE, "readwrite");
    if (value === undefined) t.objectStore(STORE).delete(key);
    else t.objectStore(STORE).put(value, key);
    t.oncomplete = () => resolve();
    t.onerror = () => reject(t.error);
  });
}

export function b64url(bytes) {
  let s = "";
  for (const b of new Uint8Array(bytes)) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function unb64url(s) {
  s = s.replace(/-/g, "+").replace(/_/g, "/");
  while (s.length % 4) s += "=";
  const bin = atob(s);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

const enc = new TextEncoder();

export async function deviceID(pubRaw) {
  const h = new Uint8Array(await crypto.subtle.digest("SHA-256", pubRaw));
  return [...h.subarray(0, 16)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

export async function supported() {
  try {
    await crypto.subtle.generateKey({ name: "Ed25519" }, false, ["sign", "verify"]);
    return !!window.RTCPeerConnection;
  } catch (e) {
    return false;
  }
}

// loadIdentity devolve {priv, pub (base64url), id}, criando a chave na primeira vez.
export async function loadIdentity() {
  let kp = await kvGet("identity");
  if (!kp) {
    kp = await crypto.subtle.generateKey({ name: "Ed25519" }, false, ["sign", "verify"]);
    await kvSet("identity", kp);
  }
  const raw = new Uint8Array(await crypto.subtle.exportKey("raw", kp.publicKey));
  return { priv: kp.privateKey, pub: b64url(raw), id: await deviceID(raw) };
}

export async function forgetIdentity() {
  await kvSet("identity", undefined);
  await kvSet("paired", undefined);
}

export async function sign(priv, text) {
  return b64url(await crypto.subtle.sign({ name: "Ed25519" }, priv, enc.encode(text)));
}

export async function verify(pubB64, text, sigB64) {
  try {
    const key = await crypto.subtle.importKey("raw", unb64url(pubB64), { name: "Ed25519" }, false, ["verify"]);
    return await crypto.subtle.verify({ name: "Ed25519" }, key, unb64url(sigB64), enc.encode(text));
  } catch (e) {
    return false;
  }
}

export async function idOfPub(pubB64) {
  return deviceID(unb64url(pubB64));
}
