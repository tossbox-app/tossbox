// WebRTC e o protocolo do canal de dados, igual ao do núcleo em Go
// (internal/rtc). Mensagens de texto: JSON com "t"; binárias: pedaços do
// arquivo anunciado por último.
"use strict";

import { SHA256 } from "./sha256.js";

export const CHUNK = 64 * 1024;
const HIGH = 4 * 1024 * 1024, LOW = 1024 * 1024;

export function dtlsFingerprint(sdp) {
  const m = /^a=fingerprint:(\S+) ([0-9A-Fa-f:]+)\s*$/m.exec(sdp.replace(/\r\n/g, "\n"));
  return m ? m[1].toLowerCase() + " " + m[2].toUpperCase() : "";
}

export function allFingerprints(sdp) {
  const out = new Set();
  for (const m of sdp.replace(/\r\n/g, "\n").matchAll(/^a=fingerprint:(\S+) ([0-9A-Fa-f:]+)\s*$/gm)) {
    out.add(m[1].toLowerCase() + " " + m[2].toUpperCase());
  }
  return [...out];
}

export function rtcPayload(kind, session, from, to, fp) {
  return "tossbox-webrtc-v1\n" + kind + "\n" + session + "\n" + from + "\n" + to + "\n" + fp;
}

export function newPC(iceServers, relayOnly) {
  return new RTCPeerConnection({ iceServers: iceServers || [], iceTransportPolicy: relayOnly ? "relay" : "all" });
}

// Sem trickle: espera juntar os candidatos e manda o SDP completo.
export function gathered(pc, ms = 8000) {
  if (pc.iceGatheringState === "complete") return Promise.resolve();
  return new Promise((resolve) => {
    const t = setTimeout(resolve, ms);
    pc.addEventListener("icegatheringstatechange", () => {
      if (pc.iceGatheringState === "complete") {
        clearTimeout(t);
        resolve();
      }
    });
  });
}

// path diz se a ligação é direta ou pelo relay (TURN).
export async function pathOf(pc) {
  try {
    const stats = await pc.getStats();
    let pair = null;
    stats.forEach((s) => {
      if (s.type === "transport" && s.selectedCandidatePairId) pair = stats.get(s.selectedCandidatePairId);
    });
    if (!pair) stats.forEach((s) => { if (s.type === "candidate-pair" && s.nominated && s.state === "succeeded") pair = s; });
    if (!pair) return "";
    const l = stats.get(pair.localCandidateId), r = stats.get(pair.remoteCandidateId);
    return (l && l.candidateType === "relay") || (r && r.candidateType === "relay") ? "relay" : "direct";
  } catch (e) {
    return "";
  }
}

// Channel: recv() em ordem, envio com controle de fluxo.
export class Channel {
  constructor(dc) {
    this.dc = dc;
    dc.binaryType = "arraybuffer";
    dc.bufferedAmountLowThreshold = LOW;
    this.queue = [];
    this.waiters = [];
    this.closed = false;
    dc.onmessage = (ev) => this._push(typeof ev.data === "string" ? JSON.parse(ev.data) : ev.data);
    dc.onclose = () => { this.closed = true; this._push(null); };
  }

  open(ms = 30000) {
    if (this.dc.readyState === "open") return Promise.resolve();
    return new Promise((resolve, reject) => {
      const t = setTimeout(() => reject(new Error("timeout")), ms);
      this.dc.addEventListener("open", () => { clearTimeout(t); resolve(); });
      this.dc.addEventListener("close", () => { clearTimeout(t); reject(new Error("closed")); });
    });
  }

  _push(x) {
    const w = this.waiters.shift();
    if (w) w(x);
    else this.queue.push(x);
  }

  recv() {
    if (this.queue.length) return Promise.resolve(this.queue.shift());
    if (this.closed) return Promise.resolve(null);
    return new Promise((resolve) => this.waiters.push(resolve));
  }

  async ctl() {
    for (;;) {
      const m = await this.recv();
      if (m === null) throw new Error("a ligação caiu");
      if (!(m instanceof ArrayBuffer)) return m;
    }
  }

  json(m) {
    if (this.dc.readyState !== "open") throw new Error("a ligação caiu");
    this.dc.send(JSON.stringify(m));
  }

  async bin(buf) {
    if (this.dc.bufferedAmount > HIGH) {
      await new Promise((resolve) => {
        const done = () => { this.dc.removeEventListener("bufferedamountlow", done); this.dc.removeEventListener("close", done); resolve(); };
        this.dc.addEventListener("bufferedamountlow", done);
        this.dc.addEventListener("close", done);
      });
    }
    if (this.dc.readyState !== "open") throw new Error("a ligação caiu");
    this.dc.send(buf);
  }

  async drain(ms = 10000) {
    const end = Date.now() + ms;
    while (this.dc.readyState === "open" && this.dc.bufferedAmount > 0 && Date.now() < end) {
      await new Promise((r) => setTimeout(r, 50));
    }
  }

  // finalWord: manda a última mensagem e espera o outro lado fechar.
  async finalWord(m) {
    this.json(m);
    await this.drain();
    const end = Date.now() + 3000;
    while (!this.closed && Date.now() < end) await new Promise((r) => setTimeout(r, 50));
  }
}

export class Declined extends Error {
  constructor(code) {
    super("recusado");
    this.code = code;
  }
}

export class Canceled extends Error {}

function randomId() {
  return crypto.randomUUID ? crypto.randomUUID() : String(Math.random()).slice(2);
}

// outItems transforma File/texto no que vai na oferta.
export function outItems(files, text) {
  const out = [];
  for (const f of files || []) {
    out.push({ dto: { id: randomId(), fileName: f.name, size: f.size, fileType: f.type || "application/octet-stream" }, file: f });
  }
  if (text != null) {
    const bytes = new TextEncoder().encode(text);
    out.push({ dto: { id: randomId(), fileName: randomId() + ".txt", size: bytes.length, fileType: "text/plain", preview: text }, file: new Blob([bytes]) });
  }
  return out;
}

async function hashRange(file, end) {
  const h = new SHA256();
  for (let o = 0; o < end; o += 1 << 20) h.update(new Uint8Array(await file.slice(o, Math.min(end, o + (1 << 20))).arrayBuffer()));
  return h;
}

// send: o lado que envia. progress({bytes, total, file, filesDone, files, delivered}).
export async function send(ch, session, alias, items, progress, isCanceled) {
  const total = items.reduce((a, x) => a + x.dto.size, 0);
  ch.json({ t: "offer", session, alias, files: items.map((x) => x.dto) });
  const ans = await ch.ctl();
  if (ans.t === "delivered") {
    progress({ bytes: total, total, delivered: true, filesDone: items.length, files: items.length });
    return;
  }
  if (ans.t === "decline") throw new Declined(ans.code || 403);
  if (ans.t === "cancel") throw new Canceled(ans.reason || "");
  if (ans.t !== "accept") throw new Error("resposta inesperada: " + ans.t);
  const accepted = items.filter((x) => (ans.ids || []).includes(x.dto.id));
  const sum = accepted.reduce((a, x) => a + x.dto.size, 0);
  let sent = 0, done = 0;
  for (const it of accepted) {
    if (isCanceled && isCanceled()) {
      ch.json({ t: "cancel", reason: "sender" });
      throw new Canceled("sender");
    }
    const f = it.file, size = it.dto.size;
    ch.json({ t: "ask", id: it.dto.id });
    const have = await ch.ctl();
    if (have.t === "cancel") throw new Canceled(have.reason || "");
    let offset = 0, h = new SHA256();
    if (have.t === "have" && have.offset > 0 && have.offset <= size) {
      const prefix = await hashRange(f, have.offset);
      if (prefix.hex() === have.sha256) {
        offset = have.offset;
        h = prefix;
      }
    }
    ch.json({ t: "file", id: it.dto.id, offset });
    sent += offset;
    for (let o = offset; o < size; o += 1 << 20) {
      const block = new Uint8Array(await f.slice(o, Math.min(size, o + (1 << 20))).arrayBuffer());
      h.update(block);
      for (let i = 0; i < block.length; i += CHUNK) {
        await ch.bin(block.subarray(i, Math.min(block.length, i + CHUNK)));
      }
      sent += block.length;
      progress({ bytes: sent, total: sum, file: it.dto.fileName, filesDone: done, files: accepted.length });
      if (isCanceled && isCanceled()) {
        ch.json({ t: "cancel", reason: "sender" });
        throw new Canceled("sender");
      }
    }
    ch.json({ t: "end", id: it.dto.id, sha256: h.hex() });
    const r = await ch.ctl();
    if (r.t === "cancel") throw new Canceled(r.reason || "");
    if (r.t !== "ok") throw new Error(r.error || "o outro aparelho não aceitou o arquivo");
    done++;
    progress({ bytes: sent, total: sum, file: it.dto.fileName, filesDone: done, files: accepted.length });
  }
  ch.json({ t: "done" });
  await ch.drain();
}

// Arquivos recebidos pela metade, por sessão e arquivo: se a ligação cai, o
// remetente volta e continua de onde parou (enquanto a página estiver aberta).
const partial = new Map();

// receive: o lado que recebe. h.decide(offer) → {accept: [ids]} | {status};
// h.message(text); h.progress({bytes,total,file}); h.file(dto, blob).
export async function receive(ch, h) {
  const offer = await ch.ctl();
  if (offer.t !== "offer" || !offer.files || !offer.files.length) throw new Error("oferta inválida");
  const files = new Map(offer.files.map((f) => [f.id, f]));
  const only = offer.files.length === 1 ? offer.files[0] : null;
  if (only && only.preview != null && (only.fileType || "").startsWith("text/plain")) {
    await h.message(only.preview, offer);
    await ch.finalWord({ t: "delivered" });
    return { message: true };
  }
  const dec = await h.decide(offer);
  if (!dec.accept) {
    await ch.finalWord({ t: "decline", code: dec.status || 403 });
    return { declined: true };
  }
  ch.json({ t: "accept", ids: dec.accept });
  const total = dec.accept.reduce((a, id) => a + ((files.get(id) || {}).size || 0), 0);
  let bytes = 0, cur = null;
  for (;;) {
    const m = await ch.recv();
    if (m === null) throw new Error("a ligação caiu");
    if (m instanceof ArrayBuffer) {
      if (!cur) continue;
      const b = new Uint8Array(m);
      cur.parts.push(b);
      cur.hash.update(b);
      cur.got += b.length;
      bytes += b.length;
      if (cur.got > cur.dto.size) {
        ch.json({ t: "fail", id: cur.dto.id, error: "arquivo maior que o anunciado" });
        throw new Error("arquivo maior que o anunciado");
      }
      h.progress({ bytes, total, file: cur.dto.fileName });
      continue;
    }
    switch (m.t) {
      case "ask": {
        const key = offer.session + "/" + m.id;
        const p = partial.get(key);
        ch.json(p ? { t: "have", id: m.id, offset: p.got, sha256: p.hash.hex() } : { t: "have", id: m.id, offset: 0, sha256: "" });
        break;
      }
      case "file": {
        const dto = files.get(m.id);
        if (!dto || !dec.accept.includes(m.id)) {
          ch.json({ t: "fail", id: m.id, error: "arquivo não aceito" });
          break;
        }
        const key = offer.session + "/" + m.id;
        let p = partial.get(key);
        if (!p || p.got !== (m.offset || 0)) p = { dto, parts: [], hash: new SHA256(), got: 0 };
        partial.set(key, p);
        bytes += p.got;
        cur = p;
        break;
      }
      case "end": {
        if (!cur || cur.dto.id !== m.id) break;
        const key = offer.session + "/" + m.id;
        if (cur.got !== cur.dto.size || cur.hash.hex() !== m.sha256) {
          partial.delete(key);
          ch.json({ t: "fail", id: m.id, error: "checksum" });
          cur = null;
          break;
        }
        partial.delete(key);
        h.file(cur.dto, new Blob(cur.parts, { type: cur.dto.fileType || "application/octet-stream" }));
        ch.json({ t: "ok", id: m.id });
        cur = null;
        break;
      }
      case "done":
        return { done: true };
      case "cancel":
        throw new Canceled(m.reason || "sender");
      default:
        break;
    }
  }
}
