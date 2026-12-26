// App web do Tossbox: pareia com um aparelho pelo QR ou código, envia e recebe
// arquivos e textos pelo servidor (WebRTC). Sem framework.
"use strict";

import { forgetIdentity, idOfPub, kvGet, kvSet, loadIdentity, sign, supported, verify } from "./identity.js";
import { ServerError, Signaling } from "./signaling.js";
import {
  allFingerprints, Canceled, Channel, Declined, dtlsFingerprint, gathered, newPC, outItems, pathOf, receive,
  rtcPayload, send,
} from "./transfer.js";

const VERSION = "0.3.0-alpha";

// ---- textos (português do Brasil e inglês) ----
const STR = {
  tagline: ["Envie arquivos para os seus aparelhos.", "Send files to your devices."],
  connecting: ["Conectando…", "Connecting…"],
  connected: ["Conectado", "Connected"],
  disconnected: ["Sem conexão", "Offline"],
  unsupported: [
    "Este navegador não tem o que o Tossbox precisa (WebRTC e chaves Ed25519). Use um Chrome, Edge, Firefox ou Safari recente.",
    "This browser lacks what Tossbox needs (WebRTC and Ed25519 keys). Use a recent Chrome, Edge, Firefox or Safari.",
  ],
  pair_title: ["Parear este navegador", "Pair this browser"],
  pair_intro: [
    "No Tossbox do computador, abra Ajustes → Servidor Tossbox → Mostrar código. Aponte a câmera do celular para o QR ou digite o código aqui.",
    "In Tossbox on the computer, open Settings → Tossbox server → Show code. Point your phone camera at the QR code or enter the code here.",
  ],
  code_placeholder: ["000 000", "000 000"],
  pair: ["Parear", "Pair"],
  pairing: ["Pareando…", "Pairing…"],
  paired_with: ["Pareado com {name}", "Paired with {name}"],
  six_digits: ["O código tem 6 números.", "The code has 6 digits."],
  err_bad_code: ["Código errado ou vencido.", "Wrong or expired code."],
  err_too_many: ["Muitas tentativas. Espere alguns minutos.", "Too many attempts. Wait a few minutes."],
  err_not_member: ["Este navegador ainda não entrou no servidor: pareie com um aparelho primeiro.", "This browser has not joined the server yet: pair with a device first."],
  err_key: ["O aparelho do código não é o do QR. Pareamento desfeito.", "The device behind the code is not the one in the QR code. Pairing undone."],
  devices: ["Seus aparelhos", "Your devices"],
  online: ["conectado", "online"],
  offline: ["desconectado", "offline"],
  send_files: ["Arquivos", "Files"],
  send_text: ["Texto", "Text"],
  drop_here: ["Solte para enviar", "Drop to send"],
  transfers: ["Transferências", "Transfers"],
  received: ["Recebidos", "Received"],
  save: ["Salvar", "Save"],
  copy: ["Copiar", "Copy"],
  copied: ["Copiado", "Copied"],
  close: ["Fechar", "Close"],
  cancel: ["Cancelar", "Cancel"],
  accept: ["Aceitar", "Accept"],
  decline: ["Recusar", "Decline"],
  send: ["Enviar", "Send"],
  wants_to_send: ["{name} quer enviar {what}", "{name} wants to send {what}"],
  message_from: ["Mensagem de {name}", "Message from {name}"],
  text_to: ["Texto para {name}", "Text to {name}"],
  text_placeholder: ["Escreva um texto ou cole um link", "Type some text or paste a link"],
  n_files: ["{n} arquivos", "{n} files"],
  one_file: ["1 arquivo", "1 file"],
  st_connecting: ["Ligando para {name}…", "Connecting to {name}…"],
  st_waiting: ["Esperando {name} aceitar…", "Waiting for {name} to accept…"],
  st_sending: ["Enviando para {name}", "Sending to {name}"],
  st_receiving: ["Recebendo de {name}", "Receiving from {name}"],
  st_done_out: ["Enviado para {name}", "Sent to {name}"],
  st_done_in: ["Recebido de {name}", "Received from {name}"],
  st_delivered: ["Texto entregue a {name}", "Text delivered to {name}"],
  st_declined: ["{name} recusou", "{name} declined"],
  st_canceled: ["Cancelado", "Canceled"],
  st_failed: ["Não deu certo: {error}", "Failed: {error}"],
  st_offline: ["{name} não está conectado", "{name} is not online"],
  path_direct: ["direto", "direct"],
  path_relay: ["retransmitido", "relayed"],
  settings: ["Ajustes", "Settings"],
  this_device: ["Este navegador", "This browser"],
  name: ["Nome", "Name"],
  name_hint: ["Como os outros aparelhos veem este navegador.", "How other devices see this browser."],
  language: ["Idioma", "Language"],
  theme: ["Tema", "Theme"],
  theme_auto: ["Automático", "Automatic"],
  theme_light: ["Claro", "Light"],
  theme_dark: ["Escuro", "Dark"],
  pair_another: ["Parear outro aparelho", "Pair another device"],
  show_code: ["Mostrar código", "Show code"],
  enter_code: ["Digitar código", "Enter code"],
  code_title: ["Código de pareamento", "Pairing code"],
  code_hint: ["No outro aparelho, digite este código no Tossbox ou aponte a câmera para o QR.", "On the other device, enter this code in Tossbox or point the camera at the QR code."],
  valid_for: ["Vale por mais {m}:{s}", "Valid for {m}:{s} more"],
  expired: ["O código venceu.", "The code expired."],
  paired_devices: ["Aparelhos pareados", "Paired devices"],
  remove: ["Remover", "Remove"],
  forget: ["Esquecer este navegador", "Forget this browser"],
  forget_confirm: ["Apagar a identidade e os pareamentos deste navegador?", "Delete this browser's identity and pairings?"],
  install: ["Instalar app", "Install app"],
  share_pick: ["Escolha para quem enviar {what}", "Choose who gets {what}"],
  about: ["Tossbox {v} · software livre (Apache 2.0)", "Tossbox {v} · free software (Apache 2.0)"],
  keep_open: ["Deixe esta página aberta para receber.", "Keep this page open to receive."],
};

let lang = localStorage.getItem("lang") || ((navigator.language || "").toLowerCase().startsWith("pt") ? "pt-BR" : "en");

function t(key, vars) {
  const pair = STR[key];
  let s = pair ? pair[lang === "en" ? 1 : 0] : key;
  for (const [k, v] of Object.entries(vars || {})) s = s.replaceAll("{" + k + "}", v);
  return s;
}

function fmtSize(n) {
  const u = lang === "en" ? ["B", "KB", "MB", "GB"] : ["B", "KB", "MB", "GB"];
  let i = 0;
  n = n || 0;
  while (n >= 1000 && i < u.length - 1) { n /= 1000; i++; }
  const s = i === 0 ? String(n) : n.toFixed(n < 10 ? 1 : 0);
  return (lang === "en" ? s : s.replace(".", ",")) + " " + u[i];
}

function countFiles(n) {
  return n === 1 ? t("one_file") : t("n_files", { n });
}

// ---- estado ----
const S = {
  me: null,
  sig: null,
  name: "",
  paired: {},     // id -> {id, pub, name, kind, lan_fp}
  online: {},     // id -> bool
  transfers: [],  // {id, dir, peer, state, bytes, total, files, path, error, canceled}
  received: [],   // {name, size, url, peer, text}
  share: null,    // File[] vindos do "Compartilhar" do sistema
  pending: null,  // {code, k} do link do QR
  relayOnly: new URLSearchParams(location.search).get("relay") === "1",
  installPrompt: null,
};

function defaultName() {
  const ua = navigator.userAgent;
  const os = /Android/.test(ua) ? "Android" : /iPhone/.test(ua) ? "iPhone" : /iPad/.test(ua) ? "iPad" : /Mac/.test(ua) ? "Mac"
    : /Windows/.test(ua) ? "Windows" : /Linux/.test(ua) ? "Linux" : "";
  const br = /Edg\//.test(ua) ? "Edge" : /Firefox\//.test(ua) ? "Firefox" : /Chrome\//.test(ua) ? "Chrome" : /Safari\//.test(ua) ? "Safari" : (lang === "en" ? "Browser" : "Navegador");
  return os ? (lang === "en" ? `${br} on ${os}` : `${br} no ${os}`) : br;
}

async function savePaired() {
  await kvSet("paired", S.paired);
}

// ---- interface: utilidades ----
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const k of kids.flat()) if (k != null && k !== false) el.append(k.nodeType ? k : String(k));
  return el;
}

const $ = (sel) => document.querySelector(sel);

function toast(text, error) {
  const el = h("div", { class: "toast" + (error ? " error" : ""), role: "status" }, text);
  $("#toasts").append(el);
  setTimeout(() => el.remove(), 4000);
}

function avatarColor(id) {
  const colors = ["#3891F6", "#F08A24", "#2FB36B", "#8E5BE8", "#E5487A", "#4B5563", "#0EA5A4"];
  let n = 0;
  for (const c of id || "") n = (n * 31 + c.charCodeAt(0)) >>> 0;
  return colors[n % colors.length];
}

function avatar(peer) {
  const glyph = peer.kind === "mobile" ? "📱" : peer.kind === "web" ? "🌐" : "💻";
  return h("div", { class: "avatar", style: `background:${avatarColor(peer.id)}`, "aria-hidden": "true" }, glyph);
}

function modal(title, body, buttons) {
  const box = h("div", { class: "modal", role: "dialog", "aria-modal": "true", "aria-label": title },
    h("h2", {}, title), body, h("div", { class: "buttons" }, buttons));
  const back = h("div", { class: "backdrop" }, box);
  $("#modals").append(back);
  const first = box.querySelector("input, textarea, button.primary");
  if (first) setTimeout(() => first.focus(), 30);
  return { close: () => back.remove(), el: box };
}

function applyTheme() {
  const th = localStorage.getItem("theme") || "auto";
  if (th === "auto") document.documentElement.removeAttribute("data-theme");
  else document.documentElement.setAttribute("data-theme", th);
  document.documentElement.lang = lang;
}

// ---- interface: tela principal ----
function render() {
  applyTheme();
  const st = S.sig ? S.sig.state : "connecting";
  $("#status").className = "status " + st;
  $("#status-text").textContent = t(st);
  $("#tagline").textContent = t("tagline");
  $("#settings-btn").setAttribute("aria-label", t("settings"));
  $("#settings-btn").title = t("settings");
  const ib = $("#install-btn");
  ib.hidden = !S.installPrompt;
  ib.textContent = t("install");

  const main = $("#main");
  main.replaceChildren();
  const peers = Object.values(S.paired).sort((a, b) => ((S.online[b.id] ? 1 : 0) - (S.online[a.id] ? 1 : 0)) || a.name.localeCompare(b.name));

  if (S.share && peers.length) {
    const what = S.share.length ? countFiles(S.share.length) : (lang === "en" ? "the text" : "o texto");
    main.append(h("div", { class: "banner" }, t("share_pick", { what }),
      h("button", { class: "plain", onclick: () => { S.share = null; S.shareText = null; render(); } }, t("cancel"))));
  }

  if (!peers.length) {
    main.append(pairCard());
  } else {
    main.append(h("h3", {}, t("devices")));
    const grid = h("div", { class: "devices" });
    for (const p of peers) grid.append(deviceCard(p));
    main.append(grid);
    main.append(h("p", { class: "hint" }, t("keep_open")));
  }

  const trs = S.transfers.filter((x) => x.dir).slice(0, 8);
  if (trs.length) {
    main.append(h("h3", {}, t("transfers")));
    main.append(h("div", { class: "list" }, trs.map(transferRow)));
  }
  if (S.received.length) {
    main.append(h("h3", {}, t("received")));
    main.append(h("div", { class: "list" }, S.received.slice(0, 30).map(receivedRow)));
  }
  $("#foot").textContent = t("about", { v: VERSION });
}

function pairCard() {
  const input = h("input", { id: "code", inputmode: "numeric", autocomplete: "one-time-code", maxlength: "7", placeholder: t("code_placeholder"), "aria-label": t("code_placeholder") });
  const info = h("p", { class: "info", "aria-live": "polite" });
  const go = async () => {
    const code = input.value.replace(/\D/g, "");
    if (code.length !== 6) { info.textContent = t("six_digits"); info.className = "info error"; return; }
    info.textContent = t("pairing"); info.className = "info";
    try {
      await claim(code, null);
    } catch (e) {
      info.textContent = pairError(e); info.className = "info error";
    }
  };
  input.addEventListener("keydown", (e) => e.key === "Enter" && go());
  return h("section", { class: "card pair" },
    h("h2", {}, t("pair_title")),
    h("p", {}, t("pair_intro")),
    h("div", { class: "row" }, input, h("button", { class: "primary", onclick: go }, t("pair"))),
    info);
}

function deviceCard(p) {
  const on = !!S.online[p.id];
  const fileInput = h("input", { type: "file", multiple: true, hidden: true, onchange: (e) => { if (e.target.files.length) sendTo(p, [...e.target.files], null); e.target.value = ""; } });
  const card = h("div", { class: "device" + (on ? "" : " off"), tabindex: "0", "aria-label": p.name },
    avatar(p),
    h("div", { class: "who" }, h("strong", {}, p.name), h("span", { class: "sub" }, on ? t("online") : t("offline"))),
    h("div", { class: "actions" },
      S.share
        ? h("button", { class: "primary", disabled: !on, onclick: () => {
          const f = S.share, txt = S.shareText;
          S.share = null; S.shareText = null;
          if (f.length) sendTo(p, f, null);
          if (txt) sendTo(p, [], txt);
        } }, t("send"))
        : [h("button", { class: "primary", disabled: !on, onclick: () => fileInput.click() }, t("send_files")),
          h("button", { disabled: !on, onclick: () => askText(p) }, t("send_text"))]),
    fileInput);
  card.addEventListener("dragover", (e) => { if (on) { e.preventDefault(); card.classList.add("drop"); } });
  card.addEventListener("dragleave", () => card.classList.remove("drop"));
  card.addEventListener("drop", (e) => {
    e.preventDefault();
    card.classList.remove("drop");
    const files = [...(e.dataTransfer.files || [])];
    if (on && files.length) sendTo(p, files, null);
  });
  return card;
}

function transferTitle(x) {
  const name = x.peer.name;
  switch (x.state) {
    case "connecting": return t("st_connecting", { name });
    case "waiting": return t("st_waiting", { name });
    case "running": return t(x.dir === "out" ? "st_sending" : "st_receiving", { name });
    case "done": return x.delivered ? t("st_delivered", { name }) : t(x.dir === "out" ? "st_done_out" : "st_done_in", { name });
    case "declined": return t("st_declined", { name });
    case "canceled": return t("st_canceled");
    case "offline": return t("st_offline", { name });
    default: return t("st_failed", { error: x.error || "?" });
  }
}

function transferRow(x) {
  const frac = x.total ? Math.min(1, x.bytes / x.total) : (x.state === "done" ? 1 : 0);
  const detail = [];
  if (x.total && !x.delivered) detail.push(`${fmtSize(x.bytes)} / ${fmtSize(x.total)}`);
  if (x.path) detail.push(t("path_" + x.path));
  const active = ["connecting", "waiting", "running"].includes(x.state);
  return h("div", { class: "transfer " + x.state },
    h("div", { class: "line" }, h("span", {}, transferTitle(x)),
      active ? h("button", { class: "plain small", onclick: () => { x.canceled = true; if (x.abort) x.abort(); } }, t("cancel")) : null),
    h("div", { class: "bar" }, h("div", { style: `width:${(frac * 100).toFixed(1)}%` })),
    detail.length ? h("div", { class: "sub" }, detail.join(" · ")) : null);
}

function receivedRow(r) {
  if (r.text != null) {
    return h("div", { class: "received" }, h("span", { class: "name" }, r.text.length > 80 ? r.text.slice(0, 80) + "…" : r.text),
      h("button", { class: "small", onclick: () => copy(r.text) }, t("copy")));
  }
  return h("div", { class: "received" },
    h("span", { class: "name" }, r.name), h("span", { class: "sub" }, fmtSize(r.size) + " · " + r.peer),
    h("a", { class: "button small", href: r.url, download: r.name }, t("save")));
}

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast(t("copied"));
  } catch (e) { /* sem permissão: o texto continua visível */ }
}

function askText(p) {
  const ta = h("textarea", { rows: "5", placeholder: t("text_placeholder") });
  const m = modal(t("text_to", { name: p.name }), ta, [
    h("button", { onclick: () => m.close() }, t("cancel")),
    h("button", { class: "primary", onclick: () => { const v = ta.value; m.close(); if (v.trim()) sendTo(p, [], v); } }, t("send")),
  ]);
}

function pairError(e) {
  const code = e && e.code;
  if (code === "bad_code") return t("err_bad_code");
  if (code === "too_many") return t("err_too_many");
  if (code === "not_member") return t("err_not_member");
  return (e && e.message) || String(e);
}

// ---- ajustes ----
function openSettings() {
  const name = h("input", { value: S.name, maxlength: "64" });
  name.addEventListener("change", () => {
    const v = name.value.trim();
    if (v && v !== S.name) {
      S.name = v;
      localStorage.setItem("name", v);
      try { S.sig.send({ type: "rename", name: v }); } catch (e) { /* manda no próximo hello */ }
    }
  });
  const langSel = h("select", { onchange: (e) => { lang = e.target.value; localStorage.setItem("lang", lang); m.close(); render(); openSettings(); } },
    h("option", { value: "pt-BR", selected: lang !== "en" }, "Português"), h("option", { value: "en", selected: lang === "en" }, "English"));
  const th = localStorage.getItem("theme") || "auto";
  const themeSel = h("select", { onchange: (e) => { localStorage.setItem("theme", e.target.value); applyTheme(); } },
    ["auto", "light", "dark"].map((v) => h("option", { value: v, selected: th === v }, t("theme_" + v))));
  const list = h("div", { class: "list" });
  for (const p of Object.values(S.paired)) {
    list.append(h("div", { class: "received" }, h("span", { class: "name" }, p.name),
      h("button", { class: "small", onclick: async () => { await unpair(p.id); m.close(); openSettings(); } }, t("remove"))));
  }
  const body = h("div", { class: "settings" },
    h("h3", {}, t("this_device")),
    h("label", {}, t("name"), name), h("p", { class: "hint" }, t("name_hint")),
    h("label", {}, t("language"), langSel),
    h("label", {}, t("theme"), themeSel),
    h("h3", {}, t("pair_another")),
    h("div", { class: "row" },
      h("button", { disabled: !S.sig.member, onclick: () => { m.close(); showCode(); } }, t("show_code")),
      h("button", { onclick: () => { m.close(); enterCode(); } }, t("enter_code"))),
    Object.keys(S.paired).length ? [h("h3", {}, t("paired_devices")), list] : null,
    h("button", { class: "danger", onclick: async () => {
      if (!confirm(t("forget_confirm"))) return;
      await forgetIdentity();
      location.reload();
    } }, t("forget")));
  const m = modal(t("settings"), body, [h("button", { class: "primary", onclick: () => m.close() }, t("close"))]);
}

async function showCode() {
  let r;
  try {
    r = await S.sig.request({ type: "pair_create" });
  } catch (e) {
    toast(pairError(e), true);
    return;
  }
  const link = location.origin + "/#pair=" + r.code + "&k=" + S.me.pub;
  const info = h("p", { class: "info" });
  const body = h("div", { class: "code" },
    h("p", { class: "hint" }, t("code_hint")),
    h("img", { class: "qr", alt: "QR", src: "/v1/qr?text=" + encodeURIComponent(link) }),
    h("div", { class: "big" }, r.code.slice(0, 3) + " " + r.code.slice(3)),
    info);
  const m = modal(t("code_title"), body, [h("button", { class: "primary", onclick: () => { clearInterval(tick); m.close(); } }, t("close"))]);
  S.codeModal = m;
  const tick = setInterval(() => {
    const left = Math.floor(r.expires - Date.now() / 1000);
    if (left <= 0) { info.textContent = t("expired"); clearInterval(tick); return; }
    info.textContent = t("valid_for", { m: Math.floor(left / 60), s: String(left % 60).padStart(2, "0") });
  }, 1000);
}

function enterCode() {
  const input = h("input", { inputmode: "numeric", maxlength: "7", placeholder: t("code_placeholder"), class: "codein" });
  const info = h("p", { class: "info" });
  const go = async () => {
    const code = input.value.replace(/\D/g, "");
    if (code.length !== 6) { info.textContent = t("six_digits"); return; }
    try {
      await claim(code, null);
      m.close();
    } catch (e) {
      info.textContent = pairError(e);
    }
  };
  input.addEventListener("keydown", (e) => e.key === "Enter" && go());
  const m = modal(t("enter_code"), h("div", {}, input, info), [
    h("button", { onclick: () => m.close() }, t("cancel")), h("button", { class: "primary", onclick: go }, t("pair"))]);
}

// ---- pareamento ----
async function addPaired(p) {
  if (!p || !p.pub || (await idOfPub(p.pub)) !== p.id) return false;
  S.paired[p.id] = { id: p.id, pub: p.pub, name: p.name || "?", kind: p.kind || "", lan_fp: p.lan_fp || "" };
  S.online[p.id] = !!p.online;
  await savePaired();
  toast(t("paired_with", { name: p.name || "?" }));
  if (S.codeModal) { S.codeModal.close(); S.codeModal = null; }
  render();
  return true;
}

async function claim(code, expectPub) {
  const r = await S.sig.request({ type: "pair_claim", code });
  if (!r.peer) throw new Error("?");
  if (expectPub && r.peer.pub !== expectPub) {
    try { S.sig.send({ type: "unpair", id: r.peer.id }); } catch (e) { /* nada */ }
    throw new Error(t("err_key"));
  }
  S.sig.member = true;
  await addPaired(r.peer);
}

async function unpair(id) {
  delete S.paired[id];
  delete S.online[id];
  await savePaired();
  try { S.sig.send({ type: "unpair", id }); } catch (e) { /* o servidor desfaz no próximo contato */ }
  render();
}

// ---- servidor ----
function onSignal(m) {
  switch (m.type) {
    case "state":
      render();
      if (m.state === "connected" && S.pending) {
        const p = S.pending;
        S.pending = null;
        claim(p.code, p.k).catch((e) => toast(pairError(e), true));
      }
      break;
    case "welcome":
      S.online = {};
      for (const p of m.peers || []) {
        const mine = S.paired[p.id];
        if (mine && mine.pub === p.pub) {
          mine.name = p.name; mine.kind = p.kind; mine.lan_fp = p.lan_fp;
          S.online[p.id] = !!p.online;
        }
      }
      savePaired();
      render();
      break;
    case "presence":
      if (m.peer && S.paired[m.peer.id] && S.paired[m.peer.id].pub === m.peer.pub) {
        Object.assign(S.paired[m.peer.id], { name: m.peer.name, kind: m.peer.kind });
        S.online[m.peer.id] = !!m.online;
        render();
      }
      break;
    case "paired":
      addPaired(m.peer);
      break;
    case "unpaired":
      if (m.peer && S.paired[m.peer.id]) { delete S.paired[m.peer.id]; savePaired(); render(); }
      break;
    case "error":
      toast(pairError({ code: m.error, message: m.message }), true);
      break;
    case "signal":
      onRTC(m.from, m.data || {});
      break;
    default:
      break;
  }
}

async function iceServers() {
  if (!S.sig.member) return [];
  try {
    const r = await S.sig.request({ type: "turn_request" });
    const turn = r.turn || {};
    const stun = (turn.urls || []).filter((u) => u.startsWith("stun:"));
    const relay = (turn.urls || []).filter((u) => u.startsWith("turn:") || u.startsWith("turns:"));
    const out = [];
    if (stun.length) out.push({ urls: stun });
    if (relay.length && turn.username) out.push({ urls: relay, username: turn.username, credential: turn.credential });
    return out;
  } catch (e) {
    return [];
  }
}

function hexId() {
  return [...crypto.getRandomValues(new Uint8Array(12))].map((b) => b.toString(16).padStart(2, "0")).join("");
}

const answers = new Map();

function timeout(p, ms, msg) {
  return Promise.race([p, new Promise((_, rej) => setTimeout(() => rej(new Error(msg || "timeout")), ms))]);
}

function checkSDP(peer, kind, session, from, to, x) {
  const fps = allFingerprints(x.sdp || "");
  if (fps.length !== 1) return Promise.resolve(false);
  return verify(peer.pub, rtcPayload(kind, session, from, to, fps[0]), x.sig || "");
}

async function dial(peer) {
  const ice = await iceServers();
  const pc = newPC(ice, S.relayOnly);
  try {
    const ch = new Channel(pc.createDataChannel("tossbox"));
    await pc.setLocalDescription(await pc.createOffer());
    await gathered(pc);
    const sdp = pc.localDescription.sdp;
    const session = hexId();
    const sig = await sign(S.me.priv, rtcPayload("offer", session, S.me.id, peer.id, dtlsFingerprint(sdp)));
    const wait = new Promise((resolve) => answers.set(session, { peer: peer.id, resolve }));
    S.sig.send({ type: "signal", to: peer.id, data: { kind: "offer", session, sdp, sig } });
    let ans;
    try {
      ans = await timeout(wait, 30000, t("st_offline", { name: peer.name }));
    } finally {
      answers.delete(session);
    }
    if (ans.kind === "bye") throw new Error(ans.reason || "bye");
    if (!(await checkSDP(peer, "answer", session, peer.id, S.me.id, ans))) throw new Error("assinatura inválida");
    await pc.setRemoteDescription({ type: "answer", sdp: ans.sdp });
    await ch.open(30000);
    return { pc, ch };
  } catch (e) {
    pc.close();
    throw e;
  }
}

function newTransfer(dir, peer, extra) {
  const x = { id: hexId(), dir, peer, state: "connecting", bytes: 0, total: 0, path: "", ...extra };
  S.transfers.unshift(x);
  S.transfers = S.transfers.slice(0, 30);
  render();
  return x;
}

let renderQueued = false;
function update() {
  if (renderQueued) return;
  renderQueued = true;
  requestAnimationFrame(() => { renderQueued = false; render(); });
}

async function sendTo(peer, files, text) {
  const items = outItems(files, text);
  if (!items.length) return;
  const x = newTransfer("out", peer, { total: items.reduce((a, i) => a + i.dto.size, 0) });
  const session = hexId();
  for (let attempt = 0; attempt < 4 && !x.canceled; attempt++) {
    if (attempt) await new Promise((r) => setTimeout(r, attempt * 2000));
    let link = null;
    try {
      x.state = "connecting"; update();
      link = await dial(peer);
      x.abort = () => link.pc.close();
      x.path = await pathOf(link.pc);
      x.state = "waiting"; update();
      await send(link.ch, session, S.name, items, (p) => {
        x.state = "running";
        x.bytes = p.bytes; x.total = p.total;
        if (p.delivered) x.delivered = true;
        update();
      }, () => x.canceled);
      x.state = "done";
      link.pc.close();
      update();
      return;
    } catch (e) {
      if (link) link.pc.close();
      if (e instanceof Declined) { x.state = "declined"; update(); return; }
      if (e instanceof Canceled || x.canceled) { x.state = "canceled"; update(); return; }
      console.warn("tossbox: send", e);
      x.error = e.message;
    }
  }
  x.state = x.canceled ? "canceled" : (S.online[peer.id] ? "failed" : "offline");
  update();
}

const acceptedSessions = new Map(); // sessão -> {ids, transfer}

async function onRTC(from, x) {
  if (x.kind === "answer" || x.kind === "bye") {
    const w = answers.get(x.session);
    if (w && w.peer === from) w.resolve(x);
    return;
  }
  if (x.kind !== "offer") return;
  const peer = S.paired[from];
  const bye = (reason) => { try { S.sig.send({ type: "signal", to: from, data: { kind: "bye", session: x.session, reason } }); } catch (e) { /* nada */ } };
  if (!peer) return bye("not paired");
  if (!(await checkSDP(peer, "offer", x.session, from, S.me.id, x))) return bye("bad signature");
  const ice = await iceServers();
  const pc = newPC(ice, S.relayOnly);
  let tr = null;
  try {
    const chP = new Promise((resolve) => { pc.ondatachannel = (ev) => resolve(new Channel(ev.channel)); });
    await pc.setRemoteDescription({ type: "offer", sdp: x.sdp });
    await pc.setLocalDescription(await pc.createAnswer());
    await gathered(pc);
    const sdp = pc.localDescription.sdp;
    const sig = await sign(S.me.priv, rtcPayload("answer", x.session, S.me.id, from, dtlsFingerprint(sdp)));
    S.sig.send({ type: "signal", to: from, data: { kind: "answer", session: x.session, sdp, sig } });
    const ch = await timeout(chP, 30000);
    await ch.open(30000);
    const path = await pathOf(pc);
    await receive(ch, {
      message: async (text) => {
        S.received.unshift({ text, peer: peer.name });
        showMessage(peer, text);
        render();
      },
      decide: async (offer) => {
        const prev = acceptedSessions.get(from + "/" + offer.session);
        if (prev) {
          tr = prev.transfer;
          tr.state = "running"; tr.path = path; update();
          return { accept: prev.ids };
        }
        const ok = await askAccept(peer, offer, () => ch.closed);
        if (!ok) return { status: 403 };
        const ids = offer.files.map((f) => f.id);
        tr = newTransfer("in", peer, { state: "running", total: offer.files.reduce((a, f) => a + f.size, 0), path });
        tr.abort = () => { ch.json({ t: "cancel", reason: "receiver" }); pc.close(); };
        acceptedSessions.set(from + "/" + offer.session, { ids, transfer: tr });
        return { accept: ids };
      },
      progress: (p) => { if (tr) { tr.bytes = p.bytes; tr.total = p.total; update(); } },
      file: (dto, blob) => {
        S.received.unshift({ name: dto.fileName, size: dto.size, url: URL.createObjectURL(blob), blob, peer: peer.name });
        update();
      },
    });
    if (tr) { tr.state = "done"; tr.bytes = tr.total; update(); }
  } catch (e) {
    console.warn("tossbox: receive", e);
    if (tr) {
      if (e instanceof Canceled || tr.canceled) tr.state = "canceled";
      else { tr.state = "waiting"; tr.error = e.message; setTimeout(() => { if (tr.state === "waiting") { tr.state = "failed"; update(); } }, 120000); }
      update();
    }
  } finally {
    pc.close();
  }
}

function askAccept(peer, offer, gone) {
  return new Promise((resolve) => {
    const total = offer.files.reduce((a, f) => a + f.size, 0);
    const what = `${countFiles(offer.files.length)} (${fmtSize(total)})`;
    const list = h("ul", { class: "files" }, offer.files.slice(0, 8).map((f) => h("li", {}, h("span", {}, f.fileName), h("span", { class: "sub" }, fmtSize(f.size)))));
    if (offer.files.length > 8) list.append(h("li", { class: "sub" }, "…"));
    const done = (v) => { clearInterval(watch); m.close(); resolve(v); };
    const m = modal(t("wants_to_send", { name: peer.name, what }), list, [
      h("button", { onclick: () => done(false) }, t("decline")),
      h("button", { class: "primary", onclick: () => done(true) }, t("accept"))]);
    const watch = setInterval(() => gone() && done(false), 500);
    notify(t("wants_to_send", { name: peer.name, what }));
  });
}

function showMessage(peer, text) {
  const pre = h("p", { class: "message" }, text);
  const m = modal(t("message_from", { name: peer.name }), pre, [
    h("button", { onclick: () => copy(text) }, t("copy")),
    h("button", { class: "primary", onclick: () => m.close() }, t("close"))]);
  notify(t("message_from", { name: peer.name }));
}

function notify(text) {
  if (document.visibilityState === "visible" || !("Notification" in window) || Notification.permission !== "granted") return;
  try { new Notification("Tossbox", { body: text, icon: "/icons/icon-192.png" }); } catch (e) { /* nada */ }
}

// ---- arquivos vindos do "Compartilhar" do sistema (Web Share Target) ----
async function loadShared() {
  if (!new URLSearchParams(location.search).has("share")) return;
  history.replaceState(null, "", "/");
  try {
    const cache = await caches.open("tossbox-share");
    const keys = await cache.keys();
    const files = [];
    for (const k of keys) {
      const r = await cache.match(k);
      if (r.headers.get("x-text")) S.shareText = await r.text();
      else files.push(new File([await r.blob()], decodeURIComponent(r.headers.get("x-name") || "arquivo"), { type: r.headers.get("content-type") || "" }));
      await cache.delete(k);
    }
    if (files.length || S.shareText) S.share = files;
  } catch (e) { /* sem cache: nada a fazer */ }
}

// ---- início ----
async function boot() {
  applyTheme();
  $("#settings-btn").addEventListener("click", () => S.sig && openSettings());
  window.addEventListener("beforeinstallprompt", (e) => { e.preventDefault(); S.installPrompt = e; render(); });
  $("#install-btn").addEventListener("click", async () => {
    if (!S.installPrompt) return;
    S.installPrompt.prompt();
    S.installPrompt = null;
    render();
  });
  if (!(await supported())) {
    $("#main").replaceChildren(h("section", { class: "card" }, h("p", {}, t("unsupported"))));
    return;
  }
  const frag = new URLSearchParams(location.hash.slice(1));
  if (frag.get("pair")) {
    S.pending = { code: frag.get("pair").replace(/\D/g, ""), k: frag.get("k") || null };
    history.replaceState(null, "", location.pathname + location.search);
  }
  S.me = await loadIdentity();
  S.paired = (await kvGet("paired")) || {};
  S.name = localStorage.getItem("name") || defaultName();
  await loadShared();
  S.sig = new Signaling(S.me, () => ({ name: S.name, kind: "web" }), onSignal);
  S.sig.start();
  render();
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
  if ("Notification" in window && Notification.permission === "default" && Object.keys(S.paired).length) {
    document.addEventListener("click", () => Notification.requestPermission().catch(() => {}), { once: true });
  }
  window.tossbox = { S, sendTo, claim, VERSION, ServerError }; // para testes
}

boot();
