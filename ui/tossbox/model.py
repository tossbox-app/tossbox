"""Lógica da interface sem widgets (testável sem tela)."""

import datetime
import hashlib
import math
import os

from .i18n import tr, language


def format_size(n):
    """Tamanho legível: 12,4 MB em português, 12.4 MB em inglês."""
    n = float(n or 0)
    units = ["B", "KB", "MB", "GB", "TB"]
    i = 0
    while n >= 1000 and i < len(units) - 1:
        n /= 1000.0
        i += 1
    if i == 0:
        s = "%d" % n
    elif n >= 100:
        s = "%d" % round(n)
    else:
        s = ("%.1f" % n).rstrip("0").rstrip(".")
    if language() != "en":
        s = s.replace(".", ",")
    return "%s %s" % (s, units[i])


def count_files(n):
    return tr("count.file") if n == 1 else tr("count.files", n=n)


def files_summary(files):
    """"3 arquivos (12,4 MB)" ou "foto.jpg (1,2 MB)"."""
    files = files or []
    total = sum(int(f.get("size") or 0) for f in files)
    if len(files) == 1:
        name = os.path.basename(files[0].get("name") or "")
        return "%s (%s)" % (name, format_size(total))
    return "%s (%s)" % (count_files(len(files)), format_size(total))


def elide_middle(text, limit=40):
    if len(text) <= limit:
        return text
    keep = (limit - 1) // 2
    return text[:keep] + "…" + text[-(limit - 1 - keep):]


def short_fingerprint(fp):
    fp = (fp or "").upper()
    return " ".join(fp[i:i + 4] for i in range(0, min(len(fp), 16), 4))


# Cores dos avatares: pares (claro, escuro) de um degradê.
AVATAR_COLORS = [
    ("#5AB0FF", "#1F6FEB"),  # azul
    ("#FFB259", "#F0780A"),  # laranja
    ("#5BD68A", "#1E9E55"),  # verde
    ("#B58CFF", "#7A4DE0"),  # roxo
    ("#FF8AB3", "#E0457E"),  # rosa
    ("#5ED6D0", "#18A39C"),  # turquesa
    ("#FF7A6B", "#D9402E"),  # coral
    ("#9AA8BC", "#5D6B80"),  # grafite
]


def avatar_colors(fingerprint):
    h = hashlib.sha256((fingerprint or "?").encode()).digest()
    return AVATAR_COLORS[h[0] % len(AVATAR_COLORS)]


def device_subtitle(device):
    model = (device.get("device_model") or "").strip()
    kind = tr("device.type." + (device.get("device_type") or "desktop"))
    if device.get("route") == "server":
        return "%s · %s" % (kind, tr("route.via_server"))
    if model and model.lower() not in kind.lower():
        return "%s · %s" % (kind, model)
    return kind


def route_label(path):
    """Por onde a transferência vai: rede local, servidor direto ou retransmitido."""
    return {"lan": tr("route.lan"), "direct": tr("route.direct"), "relay": tr("route.relay")}.get(path or "", "")


RING0 = 96
RING_STEP = 118


def radar_positions(n, width, height, center_y=None, avatar=64, min_gap=150, nice_gap=200):
    """Posições (x, y) dos centros dos avatares sobre os anéis do radar.

    "Este computador" fica embaixo, no centro; os aparelhos se espalham nos
    anéis acima dele (raios RING0 + k * RING_STEP), sem se sobrepor: no
    mínimo min_gap pixels entre vizinhos, idealmente nice_gap.
    """
    if n <= 0:
        return []
    cx = width / 2.0
    cy = center_y if center_y is not None else height - 78
    top_limit = 40 + avatar / 2.0
    rings = []
    r = RING0 + RING_STEP
    while r <= cy - top_limit or not rings:
        rings.append(r)
        r += RING_STEP
        if len(rings) >= 6:
            break

    def max_half(radius):
        half_w = cx - 80  # deixa espaço para o nome
        h = math.radians(60)
        if radius > half_w > 0:
            h = min(h, math.asin(half_w / radius))
        return max(0.15, h)

    caps = [int(2 * max_half(rr) * rr // min_gap) + 1 for rr in rings]
    counts = []
    remaining = n
    for cap in caps:
        k = min(cap, remaining)
        counts.append(k)
        remaining -= k
    if remaining > 0:  # janela pequena: aperta no último anel
        counts[-1] += remaining
    positions = []
    for rr, k in zip(rings, counts):
        if k <= 0:
            continue
        if k == 1:
            angles = [0.0]
        else:
            span = min(2 * max_half(rr), (k - 1) * nice_gap / rr)
            angles = [-span / 2 + span * i / (k - 1) for i in range(k)]
        for a in angles:
            positions.append((cx + rr * math.sin(a), cy - rr * math.cos(a)))
    return positions


def resolve_icon_theme(theme, dark, for_tray=False):
    """Pasta de ícones em brand/icons para um tema escolhido."""
    if theme in (None, "", "auto"):
        if for_tray:
            return "mono-claro" if dark else "mono-escuro"
        return "azul"
    if theme == "mono":
        return "mono-claro" if dark else "mono-escuro"
    return theme


def is_dark_color(r, g, b):
    return (0.299 * r + 0.587 * g + 0.114 * b) < 128


def transfer_title(t):
    """Frase principal de uma transferência."""
    name = (t.get("peer") or {}).get("alias") or "?"
    state = t.get("state")
    out = t.get("direction") == "out"
    err = t.get("error") or ""
    if state == "waiting":
        return tr("tr.waiting", name=name)
    if state == "asking":
        return tr("tr.asking", name=name)
    if state == "running":
        return tr("tr.sending_to" if out else "tr.receiving_from", name=name)
    if state == "done":
        if out and t.get("text"):
            return tr("tr.text_done", name=name)
        return tr("tr.done_out" if out else "tr.done_in", name=name)
    if state == "declined":
        return tr("tr.declined", name=name) if out else tr("tr.declined_in", name=name)
    if state == "busy":
        return tr("tr.busy", name=name)
    if state == "pin_required":
        return tr("tr.pin_invalid") if err == "pin_invalid" else tr("tr.pin", name=name)
    if state == "canceled":
        if err == "canceled_by_receiver":
            return tr("tr.canceled_by_receiver", name=name)
        if err == "canceled_by_sender":
            return tr("tr.canceled_by_sender", name=name)
        return tr("tr.canceled")
    if state == "failed":
        if err == "too_many_attempts":
            return tr("tr.too_many")
        return tr("tr.failed", error=friendly_error(err))
    return name


def friendly_error(err):
    e = (err or "").lower()
    if "connection refused" in e or "no route" in e or "i/o timeout" in e or "deadline" in e:
        return "aparelho inacessível" if language() != "en" else "device unreachable"
    if "fingerprint" in e:
        return "identidade do aparelho mudou" if language() != "en" else "device identity changed"
    if "no space" in e:
        return "disco cheio" if language() != "en" else "disk full"
    return err[:80]


def transfer_detail(t):
    """Linha secundária: "12,4 MB de 40 MB · foto.jpg · pelo servidor (direto)"."""
    route = route_label(t.get("path")) if t.get("path") != "lan" else ""
    s = ""
    if t.get("state") in ("running",) and t.get("total"):
        s = tr("tr.progress", done=format_size(t.get("bytes")), total=format_size(t.get("total")))
        cur = os.path.basename(t.get("current") or "")
        if cur:
            s = "%s · %s" % (s, elide_middle(cur, 30))
    elif t.get("state") == "done" and t.get("total"):
        s = "%s · %s" % (count_files(t.get("files_done") or t.get("files") or 0), format_size(t.get("total")))
    if route:
        return "%s · %s" % (s, route) if s else route
    return s


def transfer_fraction(t):
    total = t.get("total") or 0
    if not total:
        return 1.0 if t.get("state") == "done" else 0.0
    return max(0.0, min(1.0, float(t.get("bytes") or 0) / total))


FINAL_STATES = ("done", "failed", "canceled", "declined", "pin_required", "busy")


def is_final(t):
    return t.get("state") in FINAL_STATES


def history_when(iso, now=None):
    try:
        ts = datetime.datetime.fromisoformat(iso.replace("Z", "+00:00"))
    except (ValueError, AttributeError):
        return ""
    ts = ts.astimezone()
    now = now or datetime.datetime.now().astimezone()
    hhmm = ts.strftime("%H:%M")
    if ts.date() == now.date():
        return tr("hist.today", time=hhmm)
    if (now.date() - ts.date()).days == 1:
        return tr("hist.yesterday", time=hhmm)
    if language() == "en":
        return ts.strftime("%b %d, %H:%M")
    return ts.strftime("%d/%m/%Y, %H:%M")


def history_title(h):
    name = (h.get("peer") or {}).get("alias") or "?"
    inbound = h.get("direction") == "in"
    if h.get("text") and not h.get("files"):
        return tr("hist.message_from" if inbound else "hist.message_to", name=name)
    return tr("hist.received" if inbound else "hist.sent", name=name)


def history_files_line(h):
    files = h.get("files") or []
    if not files:
        text = (h.get("text") or "").replace("\n", " ")
        return elide_middle(text, 60)
    first = os.path.basename(files[0].get("name") or files[0].get("path") or "")
    if len(files) == 1:
        return first
    return tr("hist.and_more", first=first, n=len(files) - 1)


class AppState:
    """Estado vindo do núcleo pelos eventos; a interface lê daqui."""

    def __init__(self):
        self.status = {}
        self.config = {}
        self.devices = []
        self.favorites = {}
        self.transfers = {}
        self.requests = {}
        self.scanning = False
        self.connected = False
        self.server = {}

    def apply(self, typ, data):
        """Aplica um evento. Retorna True se algo mudou."""
        if typ == "status":
            self.status = data or {}
        elif typ == "config":
            self.config = data or {}
        elif typ == "devices":
            self.devices = data or []
        elif typ == "favorites":
            self.favorites = data or {}
        elif typ == "transfer":
            if data and data.get("id"):
                self.transfers[data["id"]] = data
        elif typ == "request":
            if data and data.get("id"):
                self.requests[data["id"]] = data
        elif typ == "request_closed":
            if data:
                self.requests.pop(data.get("id"), None)
        elif typ == "scanning":
            self.scanning = bool(data)
        elif typ == "server":
            self.server = data or {}
        else:
            return False
        return True

    def device(self, fp):
        for d in self.devices:
            if d.get("fingerprint") == fp:
                return d
        return None

    def visible_transfers(self, now_ts, keep_seconds=8):
        """Transferências para a faixa de progresso: ativas e as recém-terminadas."""
        out = []
        for t in self.transfers.values():
            if t.get("state") == "asking":
                continue
            if is_final(t):
                upd = parse_ts(t.get("updated"))
                if upd is None or now_ts - upd > keep_seconds:
                    continue
            out.append(t)
        out.sort(key=lambda t: t.get("started") or "", reverse=True)
        return out[:4]

    def who_label(self):
        who = ((self.config.get("receive") or {}).get("who_can_send")) or "everyone"
        return tr("set.who." + who)


def parse_ts(iso):
    try:
        return datetime.datetime.fromisoformat((iso or "").replace("Z", "+00:00")).timestamp()
    except ValueError:
        return None
