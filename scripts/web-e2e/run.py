"""Teste de ponta a ponta do app web num Chrome sem tela (via CDP).

Sobe um tossbox-server local, um tossboxd pareado e dois navegadores, e confere pareamento, arquivos e textos
nos dois sentidos, entre navegadores e a recusa. Precisa de google-chrome e python3-websocket.
Uso: make build build-server && python3 scripts/web-e2e/run.py [pasta-das-telas]
"""
import hashlib, os, shutil, subprocess, sys, tempfile, time

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, os.path.join(ROOT, "ui"))
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from tossbox import api  # noqa: E402
from cdp import Page  # noqa: E402

W = tempfile.mkdtemp(prefix="tossbox-web-e2e-")
HERE = sys.argv[1] if len(sys.argv) > 1 else W
DIST = os.path.join(ROOT, "dist")
os.makedirs(HERE, exist_ok=True)
PORT = 18480
BASE = f"http://127.0.0.1:{PORT}"
procs = []
def start(args, log, env=None):
    p = subprocess.Popen(args, stdout=open(os.path.join(W, log), "w"), stderr=subprocess.STDOUT, env={**os.environ, **(env or {})})
    procs.append(p); return p
def cleanup():
    for p in procs:
        p.terminate()
    for p in procs:
        try: p.wait(5)
        except Exception: p.kill()
    time.sleep(1)  # o Chrome ainda grava o perfil ao sair
    if HERE != W:
        shutil.rmtree(W, ignore_errors=True)
    else:
        shutil.rmtree(os.path.join(W, "chrome"), ignore_errors=True)
import atexit; atexit.register(cleanup)

# servidor
os.makedirs(f"{W}/srv")
open(f"{W}/server.toml", "w").write(f'''[server]
mode = "plain"
listen = "127.0.0.1:{PORT}"
public_url = "{BASE}"
data_dir = "{W}/srv"
''')
start([f"{DIST}/tossbox-server", "-config", f"{W}/server.toml"], "server.log")
time.sleep(0.5)
invite = subprocess.check_output([f"{DIST}/tossbox-server", "invite", "-config", f"{W}/server.toml"], stderr=subprocess.DEVNULL).decode().strip()

# núcleo do computador, sem rede local
D = f"{W}/desk"; os.makedirs(f"{D}/cfg"); os.makedirs(f"{D}/run", mode=0o700); os.makedirs(f"{D}/recv")
open(f"{D}/cfg/tossbox.toml", "w").write(f'''[device]
name = "Computador de testes"
[receive]
folder = "{D}/recv"
auto_accept = true
[network]
localsend = false
port = 53394
multicast_port = 53394
[server]
enabled = true
address = "{BASE}"
''')
start([f"{DIST}/tossboxd", "--config-dir", f"{D}/cfg", "--data-dir", f"{D}/data", "--runtime-dir", f"{D}/run"], "desk.log")
dc = api.ControlClient(f"{D}/run")
for _ in range(50):
    if dc.alive(): break
    time.sleep(0.1)
dc.server_join(BASE, invite)
for _ in range(50):
    st = dc.server_status()
    if st["state"] == "connected" and st["member"]: break
    time.sleep(0.1)
assert st["member"], st

# Chrome sem tela
prof = f"{W}/chrome"
chrome = start(["google-chrome", "--headless=new", "--remote-debugging-port=9333", f"--user-data-dir={prof}", "--no-first-run",
                "--no-default-browser-check", "--disable-gpu", "about:blank"], "chrome.log")
time.sleep(2)

ok = lambda msg: print("PASS", msg, flush=True)

# 1) pareamento pelo link do QR
pc = dc.pair_create()
assert len(pc["qr"]) >= 21
A = Page(9333, pc["link"])
A.wait("window.tossbox && Object.keys(tossbox.S.paired).length === 1", 20, "browser A paired")
assert A.js("location.hash") == "", "fragment not cleared"
for _ in range(50):
    st = dc.server_status()
    if st["paired"] and st["paired"][0]["online"]: break
    time.sleep(0.1)
web = st["paired"][0]
assert web["kind"] == "web", web
ok(f"QR link pairing: desktop sees {web['name']!r}")
devs = dc.call("GET", "/v1/devices")
fpA = [d for d in devs if d["alias"] == web["name"]][0]["fingerprint"]
assert fpA.startswith("SRV:"), fpA

def page_sha(page, idx=0):
    return page.js(f"tossbox.S.received[{idx}].blob.arrayBuffer().then(b => crypto.subtle.digest('SHA-256', b)).then(d => [...new Uint8Array(d)].map(x => x.toString(16).padStart(2,'0')).join(''))")

# 2) computador -> navegador (aceitar na janela)
data = os.urandom(2_500_000); open(f"{W}/para-navegador.bin", "wb").write(data)
tid = dc.send(fpA, [f"{W}/para-navegador.bin"])
try:
    A.wait("!!document.querySelector('.modal button.primary')", 20, "accept modal")
except TimeoutError as e:
    print("modals:", A.js("document.getElementById('modals').innerHTML.slice(0, 600)"))
    print("logs2:", A.logs[-6:])
    raise
title = A.js("document.querySelector('.modal h2').textContent")
A.js("document.querySelector('.modal button.primary').click()")
A.wait("tossbox.S.received.length >= 1 && !!tossbox.S.received[0].url", 30, "file received")
assert page_sha(A) == hashlib.sha256(data).hexdigest()
for _ in range(100):
    t = [x for x in dc.call("GET", "/v1/transfers") if x["id"] == tid][0]
    if t["state"] in ("done", "failed"): break
    time.sleep(0.1)
assert t["state"] == "done", t
ok(f"desktop -> browser 2.5 MB, sha ok, path {t.get('path')}, modal: {title!r}")

# 3) navegador -> computador (o computador aceita sozinho: pareado + auto_accept)
sha_in = A.js("""(async () => {
  const b = new Uint8Array(3_100_000); for (let i = 0; i < b.length; i += 65536) crypto.getRandomValues(b.subarray(i, i + 65536));
  const d = await crypto.subtle.digest('SHA-256', b);
  const peer = Object.values(tossbox.S.paired)[0];
  tossbox.sendTo(peer, [new File([b], 'do-navegador.bin')], null);
  return [...new Uint8Array(d)].map(x => x.toString(16).padStart(2,'0')).join('');
})()""")
A.wait("tossbox.S.transfers.some(x => x.dir === 'out' && ['done','failed','declined','offline','canceled'].includes(x.state))", 40, "browser send finished")
st_out = A.js("tossbox.S.transfers.find(x => x.dir === 'out').state + ' ' + tossbox.S.transfers.find(x => x.dir === 'out').path + ' ' + (tossbox.S.transfers.find(x => x.dir === 'out').error||'')")
assert st_out.startswith("done"), st_out
time.sleep(0.3)
got = hashlib.sha256(open(f"{D}/recv/do-navegador.bin", "rb").read()).hexdigest()
assert got == sha_in, (got, sha_in)
ok(f"browser -> desktop 3.1 MB, sha ok ({st_out.strip()})")

# 4) textos nos dois sentidos
dc.send(fpA, None, "Oi do computador")
A.wait("!!document.querySelector('.modal .message')", 20, "message modal")
assert A.js("document.querySelector('.modal .message').textContent") == "Oi do computador"
A.js("document.querySelector('.modal button.primary').click()")
A.js("tossbox.sendTo(Object.values(tossbox.S.paired)[0], [], 'Oi do navegador')")
A.wait("tossbox.S.transfers[0].state === 'done' && tossbox.S.transfers[0].delivered", 20, "text delivered")
hist = dc.history()
assert any(h.get("text") == "Oi do navegador" for h in hist), hist[:3]
ok("text messages both ways")

# 5) navegador B (outra origem = outra identidade) pareia com o navegador A pelo código
B = Page(9333, f"http://localhost:{PORT}/")
B.wait("window.tossbox && tossbox.S.sig && tossbox.S.sig.state === 'connected'", 20, "browser B connected")
code = A.js("tossbox.S.sig.request({type: 'pair_create'}).then(r => r.code)")
B.js(f"tossbox.claim('{code}', null)")
B.wait("Object.keys(tossbox.S.paired).length === 1", 10, "B paired")
A.wait("Object.keys(tossbox.S.paired).length === 2", 10, "A has 2 paired")
ok("browser-to-browser pairing by code")

# 6) navegador A -> navegador B
sha_ab = A.js("""(async () => {
  const b = new Uint8Array(1_500_000); for (let i = 0; i < b.length; i += 65536) crypto.getRandomValues(b.subarray(i, i + 65536));
  const d = await crypto.subtle.digest('SHA-256', b);
  const peer = Object.values(tossbox.S.paired).find(p => p.kind === 'web');
  tossbox.sendTo(peer, [new File([b], 'entre-navegadores.bin')], null);
  return [...new Uint8Array(d)].map(x => x.toString(16).padStart(2,'0')).join('');
})()""")
B.wait("!!document.querySelector('.modal button.primary')", 20, "B accept modal")
B.js("document.querySelector('.modal button.primary').click()")
B.wait("tossbox.S.received.length >= 1 && !!tossbox.S.received[0].url", 30, "B received")
assert page_sha(B) == sha_ab
ok("browser A -> browser B 1.5 MB, sha ok")

# 7) recusar
dc.send(fpA, [f"{W}/para-navegador.bin"])
A.wait("!!document.querySelector('.modal button.primary')", 20, "accept modal 2")
A.js("document.querySelectorAll('.modal .buttons button')[0].click()")
for _ in range(100):
    t = dc.call("GET", "/v1/transfers")[0]
    if t["state"] in ("declined", "done", "failed"): break
    time.sleep(0.1)
assert t["state"] == "declined", t
ok("browser declines")

# telas (pt-BR, claro e escuro)
def scheme(page, v):
    page.call("Emulation.setEmulatedMedia", features=[{"name": "prefers-color-scheme", "value": v}])
A.js("document.querySelectorAll('.modal').forEach(m => m.parentNode.remove())")
A.js("localStorage.setItem('lang','pt-BR'); localStorage.setItem('theme','auto'); localStorage.setItem('name','Celular da Maria')")
A.call("Page.reload"); time.sleep(2.5)
A.wait("window.tossbox && tossbox.S.sig.state === 'connected'", 15, "A reloaded")
dc.send(fpA, None, "https://example.com/fotos-da-viagem")
A.wait("!!document.querySelector('.modal .message')", 20, "msg")
A.js("document.querySelector('.modal button.primary').click()")
scheme(A, "light"); A.screenshot(f"{HERE}/web-principal-claro.png")
scheme(A, "dark"); A.screenshot(f"{HERE}/web-principal-escuro.png")
B.js("localStorage.setItem('lang','pt-BR'); indexedDB.deleteDatabase('tossbox')")
B.call("Page.reload"); time.sleep(2.5)
scheme(B, "light"); B.screenshot(f"{HERE}/web-parear-claro.png")
scheme(B, "dark"); B.screenshot(f"{HERE}/web-parear-escuro.png")
A.screenshot(f"{HERE}/web-claro.png")
A.js("localStorage.setItem('theme','dark'); document.documentElement.setAttribute('data-theme','dark')")
A.screenshot(f"{HERE}/web-escuro.png")
A.js("document.getElementById('settings-btn').click()")
A.screenshot(f"{HERE}/web-ajustes.png")
A.js("document.querySelectorAll('.modal').forEach(m => m.parentNode.remove()); localStorage.setItem('theme','auto')")
errs = [l for l in A.logs + B.logs if l.startswith("EXC")]
print("page exceptions:", errs[:5])
print("ALL PASS; telas em", HERE)
