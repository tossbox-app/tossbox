// Sinalização com o servidor Tossbox (WebSocket): entrada assinada, pedidos
// com "ref", reconexão com espera crescente. Protocolo em
// docs/PROTOCOLO-SERVIDOR.md.
"use strict";

import { sign } from "./identity.js";

export class ServerError extends Error {
  constructor(code, message) {
    super(message || code);
    this.code = code;
  }
}

export class Signaling {
  // hello() devolve {name, kind, invite}; onEvent(msg) recebe tudo que não é resposta.
  constructor(identity, hello, onEvent) {
    this.identity = identity;
    this.hello = hello;
    this.onEvent = onEvent;
    this.ws = null;
    this.state = "connecting";
    this.member = false;
    this.pending = new Map();
    this.seq = 0;
    this.backoff = 1000;
    this.stopped = false;
  }

  url() {
    return location.origin.replace(/^http/, "ws") + "/v1/ws";
  }

  start() {
    this.stopped = false;
    this._connect();
  }

  stop() {
    this.stopped = true;
    if (this.ws) this.ws.close();
  }

  // reconnect fecha e abre de novo (por exemplo, para mandar um convite).
  reconnect() {
    if (this.ws) this.ws.close();
    else this._connect();
  }

  _setState(s) {
    this.state = s;
    this.onEvent({ type: "state", state: s });
  }

  _connect() {
    this._setState("connecting");
    let ws;
    try {
      ws = new WebSocket(this.url());
    } catch (e) {
      this._retry();
      return;
    }
    this.ws = ws;
    ws.onmessage = (ev) => this._message(ev.data);
    ws.onclose = () => {
      if (this.ws !== ws) return;
      this.ws = null;
      clearInterval(this.ping);
      for (const [, p] of this.pending) p.reject(new ServerError("offline", "sem conexão"));
      this.pending.clear();
      this.member = false;
      this._setState("disconnected");
      this._retry();
    };
  }

  _retry() {
    if (this.stopped) return;
    const wait = this.backoff;
    this.backoff = Math.min(this.backoff * 2, 30000);
    setTimeout(() => !this.stopped && !this.ws && this._connect(), wait);
  }

  async _message(text) {
    let m;
    try {
      m = JSON.parse(text);
    } catch (e) {
      return;
    }
    if (m.type === "challenge") {
      const h = this.hello();
      const sig = await sign(this.identity.priv, "tossbox-hello-v1\n" + m.nonce);
      this._raw({ type: "hello", pub: this.identity.pub, sig, name: h.name, kind: h.kind || "web", invite: h.invite || undefined });
      return;
    }
    if (m.type === "welcome") {
      this.backoff = 1000;
      this.member = !!m.member;
      clearInterval(this.ping);
      this.ping = setInterval(() => this._raw({ type: "ping" }), 25000);
      this._setState("connected");
      this.onEvent(m);
      return;
    }
    if (m.type === "pong") return;
    if (m.ref && this.pending.has(m.ref)) {
      const p = this.pending.get(m.ref);
      this.pending.delete(m.ref);
      if (m.type === "error") p.reject(new ServerError(m.error, m.message));
      else p.resolve(m);
      return;
    }
    if (m.type === "paired" || m.type === "welcome") this.member = true;
    this.onEvent(m);
  }

  _raw(m) {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(m));
      return true;
    }
    return false;
  }

  send(m) {
    if (!this._raw(m)) throw new ServerError("offline", "sem conexão com o servidor");
  }

  request(m, timeout = 15000) {
    return new Promise((resolve, reject) => {
      const ref = "w" + ++this.seq;
      const timer = setTimeout(() => {
        this.pending.delete(ref);
        reject(new ServerError("timeout", "o servidor não respondeu"));
      }, timeout);
      this.pending.set(ref, {
        resolve: (x) => { clearTimeout(timer); resolve(x); },
        reject: (e) => { clearTimeout(timer); reject(e); },
      });
      try {
        this.send({ ...m, ref });
      } catch (e) {
        clearTimeout(timer);
        this.pending.delete(ref);
        reject(e);
      }
    });
  }
}
