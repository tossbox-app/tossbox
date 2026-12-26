// Service worker do Tossbox: guarda a casca do app para abrir sem rede e
// recebe arquivos do "Compartilhar" do sistema (Web Share Target).
const CACHE = "tossbox-0.3.0-alpha-1";
const SHELL = ["/", "/index.html", "/style.css", "/app.js", "/identity.js", "/signaling.js", "/transfer.js", "/sha256.js",
  "/manifest.webmanifest", "/icons/icon-192.png", "/icons/icon-512.png", "/icons/favicon-32.png"];

self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(caches.keys().then((keys) => Promise.all(keys.filter((k) => k.startsWith("tossbox-") && k !== CACHE && k !== "tossbox-share").map((k) => caches.delete(k))))
    .then(() => self.clients.claim()));
});

async function shareTarget(req) {
  const form = await req.formData();
  const cache = await caches.open("tossbox-share");
  let i = 0;
  for (const f of form.getAll("files")) {
    if (!(f instanceof File)) continue;
    await cache.put("/shared/" + i++, new Response(f, { headers: { "content-type": f.type || "application/octet-stream", "x-name": encodeURIComponent(f.name) } }));
  }
  const text = [form.get("title"), form.get("text"), form.get("url")].filter(Boolean).join("\n");
  if (text) {
    await cache.put("/shared/" + i++, new Response(text, { headers: { "content-type": "text/plain", "x-text": "1" } }));
  }
  return Response.redirect("/?share=1", 303);
}

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== location.origin) return;
  if (url.pathname === "/share-target" && e.request.method === "POST") {
    e.respondWith(shareTarget(e.request));
    return;
  }
  if (e.request.method !== "GET" || url.pathname.startsWith("/v1/") || url.pathname === "/healthz") return;
  // Rede primeiro (o app sempre atualizado); sem rede, a cópia guardada.
  e.respondWith(fetch(e.request).then((r) => {
    if (r.ok && SHELL.includes(url.pathname)) {
      const copy = r.clone();
      caches.open(CACHE).then((c) => c.put(e.request, copy));
    }
    return r;
  }).catch(() => caches.match(e.request).then((r) => r || caches.match("/"))));
});
