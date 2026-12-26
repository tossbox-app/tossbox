"""Conversa com o núcleo (tossboxd) pela API local: HTTP num soquete unix."""

import http.client
import json
import os
import shutil
import socket
import subprocess
import time

try:  # a linha de comando (tossbox --receiving) funciona sem o Qt
    from PyQt5.QtCore import QThread, pyqtSignal
except ImportError:  # pragma: no cover
    QThread = None

    def pyqtSignal(*_):
        return None


def runtime_dir():
    d = os.environ.get("TOSSBOX_RUNTIME_DIR")
    if d:
        return d
    x = os.environ.get("XDG_RUNTIME_DIR")
    if x and os.path.isabs(x):
        return os.path.join(x, "tossbox")
    return os.path.join("/tmp", "tossbox-%d" % os.getuid())


class _UnixConnection(http.client.HTTPConnection):
    def __init__(self, path, timeout=10):
        super().__init__("tossbox", timeout=timeout)
        self._path = path

    def connect(self):
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        s.settimeout(self.timeout)
        s.connect(self._path)
        self.sock = s


class ApiError(Exception):
    def __init__(self, status, message, code=""):
        super().__init__(message)
        self.status = status
        self.code = code  # código do servidor Tossbox (bad_code, too_many…), quando houver
        self.message = message


class ControlClient:
    """Chamadas síncronas e curtas; o fluxo de eventos fica em EventStream."""

    def __init__(self, directory=None):
        self.dir = directory or runtime_dir()

    @property
    def socket_path(self):
        return os.path.join(self.dir, "control.sock")

    def token(self):
        with open(os.path.join(self.dir, "token")) as f:
            return f.read().strip()

    def alive(self):
        try:
            self.call("GET", "/v1/status", timeout=2)
            return True
        except (OSError, ApiError, ValueError):
            return False

    def call(self, method, path, body=None, timeout=10):
        conn = _UnixConnection(self.socket_path, timeout=timeout)
        try:
            data = json.dumps(body).encode() if body is not None else None
            headers = {"Authorization": "Bearer " + self.token()}
            if data is not None:
                headers["Content-Type"] = "application/json"
            conn.request(method, path, body=data, headers=headers)
            resp = conn.getresponse()
            raw = resp.read()
            payload = json.loads(raw) if raw else None
            if resp.status >= 400:
                msg = (payload or {}).get("error") if isinstance(payload, dict) else None
                code = (payload or {}).get("code", "") if isinstance(payload, dict) else ""
                raise ApiError(resp.status, msg or ("HTTP %d" % resp.status), code)
            return payload
        finally:
            conn.close()

    # atalhos
    def status(self):
        return self.call("GET", "/v1/status")

    def config(self):
        return self.call("GET", "/v1/config")

    def update_config(self, partial):
        return self.call("PUT", "/v1/config", partial)

    def refresh(self):
        return self.call("POST", "/v1/devices/refresh")

    def probe(self, address):
        return self.call("POST", "/v1/devices/probe", {"address": address}, timeout=10)

    def set_favorite(self, fp, favorite, auto_accept):
        return self.call("PUT", "/v1/devices/%s/favorite" % fp, {"favorite": favorite, "auto_accept": auto_accept})

    def send(self, fp, files=None, text=None, pin=""):
        body = {"device": fp, "files": list(files or []), "pin": pin or ""}
        if text is not None:
            body["text"] = text
        return self.call("POST", "/v1/send", body)["id"]

    def cancel(self, tid):
        return self.call("POST", "/v1/transfers/%s/cancel" % tid)

    def decide(self, rid, accept, always=False, files=None):
        return self.call("POST", "/v1/requests/%s/decision" % rid, {"accept": accept, "always": always, "files": files or []})

    def retry_pin(self, tid, pin):
        """Repete um envio que parou pedindo PIN (mesmo se outro programa o começou)."""
        return self.call("POST", "/v1/transfers/%s/pin" % tid, {"pin": pin})["id"]

    def receiving(self):
        return self.call("GET", "/v1/receiving")

    def set_receiving(self, on):
        return self.call("PUT", "/v1/receiving", {"enabled": bool(on)})

    def server_status(self):
        return self.call("GET", "/v1/server")

    def server_join(self, address, invite=""):
        return self.call("POST", "/v1/server/join", {"address": address, "invite": invite or ""})

    def pair_create(self):
        return self.call("POST", "/v1/pair/create", timeout=15)

    def pair_claim(self, code):
        return self.call("POST", "/v1/pair/claim", {"code": code}, timeout=15)

    def unpair(self, peer_id):
        return self.call("DELETE", "/v1/paired/%s" % peer_id)

    def history(self):
        return self.call("GET", "/v1/history") or []

    def clear_history(self):
        return self.call("DELETE", "/v1/history")

    def quit(self):
        try:
            return self.call("POST", "/v1/quit", timeout=3)
        except (OSError, ApiError, ValueError):
            return None


def find_daemon():
    """Procura o tossboxd: variável, ao lado da instalação, ou no PATH."""
    env = os.environ.get("TOSSBOX_DAEMON")
    if env and os.access(env, os.X_OK):
        return env
    here = os.path.dirname(os.path.abspath(__file__))
    candidates = [
        os.path.join(here, "..", "..", "bin", "tossboxd"),          # ~/.local/lib/tossbox/ui/tossbox -> ~/.local/lib/tossbox/bin
        os.path.join(here, "..", "..", "dist", "tossboxd"),         # pasta do projeto
        os.path.expanduser("~/.local/lib/tossbox/bin/tossboxd"),
    ]
    for c in candidates:
        c = os.path.normpath(c)
        if os.access(c, os.X_OK):
            return c
    return shutil.which("tossboxd")


def state_dir():
    x = os.environ.get("XDG_STATE_HOME")
    base = x if x and os.path.isabs(x) else os.path.expanduser("~/.local/state")
    return os.path.join(base, "tossbox")


def start_daemon(client, timeout=8.0):
    """Garante um tossboxd rodando. Retorna (ok, iniciado_por_nós)."""
    if client.alive():
        return True, False
    exe = find_daemon()
    if not exe:
        return False, False
    os.makedirs(state_dir(), exist_ok=True)
    log = open(os.path.join(state_dir(), "tossboxd.log"), "ab")
    subprocess.Popen([exe, "--runtime-dir", client.dir], stdout=log, stderr=log, stdin=subprocess.DEVNULL,
                     start_new_session=True, close_fds=True)
    log.close()
    deadline = time.time() + timeout
    while time.time() < deadline:
        if client.alive():
            return True, True
        time.sleep(0.1)
    return False, True


_StreamBase = QThread if QThread is not None else object


class EventStream(_StreamBase):
    """Lê /v1/events (SSE) e emite cada evento como sinal na thread da interface."""

    event = pyqtSignal(str, object)
    connected = pyqtSignal(bool)

    def __init__(self, client, parent=None):
        super().__init__(parent)
        self.client = client
        self._stop = False
        self._sock = None

    def stop(self):
        self._stop = True
        s = self._sock
        if s is not None:
            try:
                s.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass
        self.wait(2000)

    def run(self):
        while not self._stop:
            try:
                self._read_once()
            except (OSError, ValueError, http.client.HTTPException):
                pass
            if self._stop:
                break
            self.connected.emit(False)
            for _ in range(20):
                if self._stop:
                    return
                time.sleep(0.1)

    def _read_once(self):
        s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        s.settimeout(60)
        s.connect(self.client.socket_path)
        self._sock = s
        req = ("GET /v1/events HTTP/1.1\r\nHost: tossbox\r\nAuthorization: Bearer %s\r\n"
               "Accept: text/event-stream\r\n\r\n" % self.client.token())
        s.sendall(req.encode())
        f = s.makefile("rb")
        status = f.readline()
        if b" 200 " not in status:
            raise OSError("status %r" % status)
        chunked = False
        while True:  # cabeçalhos
            line = f.readline()
            if not line or line in (b"\r\n", b"\n"):
                break
            if line.lower().startswith(b"transfer-encoding:") and b"chunked" in line.lower():
                chunked = True
        self.connected.emit(True)
        reader = _ChunkedLines(f) if chunked else _PlainLines(f)
        typ = None
        for line in reader:
            if self._stop:
                return
            if line.startswith("event: "):
                typ = line[7:]
            elif line.startswith("data: ") and typ:
                try:
                    data = json.loads(line[6:])
                except ValueError:
                    data = None
                self.event.emit(typ, data)
            elif line == "":
                typ = None


class _PlainLines:
    def __init__(self, f):
        self.f = f

    def __iter__(self):
        for raw in self.f:
            yield raw.decode("utf-8", "replace").rstrip("\r\n")


class _ChunkedLines:
    """Desfaz o "chunked transfer encoding" e devolve linhas."""

    def __init__(self, f):
        self.f = f

    def __iter__(self):
        buf = b""
        while True:
            size_line = self.f.readline()
            if not size_line:
                return
            try:
                size = int(size_line.strip().split(b";")[0], 16)
            except ValueError:
                return
            if size == 0:
                return
            data = self.f.read(size)
            self.f.readline()  # CRLF depois do pedaço
            buf += data
            while b"\n" in buf:
                line, buf = buf.split(b"\n", 1)
                yield line.decode("utf-8", "replace").rstrip("\r")
