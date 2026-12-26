"""Escolher para quem enviar: usado por "tossbox --send ARQUIVO..." (menus
"Compartilhar" do gerenciador de arquivos)."""

import os

from PyQt5.QtCore import QRectF, QSize, Qt, pyqtSignal
from PyQt5.QtGui import QFont, QPainter, QPen
from PyQt5.QtWidgets import QAbstractButton, QVBoxLayout, QWidget

from .. import theme
from ..i18n import tr
from ..model import elide_middle
from ..widgets.common import Button, Label, OpaqueScroll, paint_avatar
from .base import BaseDialog


def describe_items(paths):
    """"relatório.pdf", "relatório.pdf e mais 2", "Fotos (pasta)"."""
    if not paths:
        return ""
    first = os.path.basename(paths[0].rstrip(os.sep)) or paths[0]
    if os.path.isdir(paths[0]):
        first = tr("pick.folder", name=first)
    first = elide_middle(first, 40)
    if len(paths) == 1:
        return first
    return tr("pick.and_more", first=first, n=len(paths) - 1)


def device_hint(d):
    if d.get("route") == "server" or (d.get("remote") and not d.get("ip")):
        return tr("route.via_server")
    return d.get("device_model") or d.get("ip") or ""


class DeviceRow(QAbstractButton):
    """Um aparelho: avatar, nome e por onde vai. Clique para enviar."""

    def __init__(self, device, parent=None):
        super().__init__(parent)
        self.device = device
        self.setCursor(Qt.PointingHandCursor)
        self.setAttribute(Qt.WA_Hover, True)
        self.setFocusPolicy(Qt.StrongFocus)
        self.setAccessibleName(device.get("alias") or "?")
        self.setFixedHeight(58)

    def sizeHint(self):
        return QSize(360, 58)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), pal.card)
        r = QRectF(self.rect()).adjusted(1, 1, -1, -1)
        if self.underMouse() or self.hasFocus():
            p.setPen(QPen(pal.accent, 1.5) if self.hasFocus() else Qt.NoPen)
            p.setBrush(pal.card_hover)
            p.drawRoundedRect(r, 10, 10)
        paint_avatar(p, QRectF(10, 9, 40, 40), self.device.get("fingerprint") or "", self.device.get("device_type") or "desktop")
        p.setPen(pal.text)
        p.setFont(theme.font(14, QFont.DemiBold))
        p.drawText(QRectF(62, 8, self.width() - 72, 22), Qt.AlignLeft | Qt.AlignVCenter,
                   elide_middle(self.device.get("alias") or "?", 40))
        p.setPen(pal.secondary)
        p.setFont(theme.font(11))
        p.drawText(QRectF(62, 30, self.width() - 72, 18), Qt.AlignLeft | Qt.AlignVCenter, device_hint(self.device))


class DeviceList(QWidget):
    def __init__(self, parent=None):
        super().__init__(parent)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.lay = QVBoxLayout(self)
        self.lay.setContentsMargins(6, 6, 6, 6)
        self.lay.setSpacing(2)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), pal.window)
        p.setPen(QPen(pal.border, 1))
        p.setBrush(pal.card)
        p.drawRoundedRect(QRectF(self.rect()).adjusted(0.5, 0.5, -0.5, -0.5), 12, 12)


class SendPicker(BaseDialog):
    """Lista ao vivo dos aparelhos; ao escolher um, envia e fecha."""

    chosen = pyqtSignal(str, list)  # impressão digital, caminhos
    refresh = pyqtSignal()

    def __init__(self, paths, parent=None):
        super().__init__(tr("pick.title"), parent)
        self.paths = list(paths)
        self.lay.addWidget(Label(tr("pick.heading"), 17, QFont.Bold))
        n = len(self.paths)
        what = describe_items(self.paths)
        sub = Label(what if n == 1 else "%s · %s" % (what, tr("count.items", n=n)), 12, role="secondary", wrap=True)
        sub.setToolTip("\n".join(self.paths[:20]))
        self.lay.addWidget(sub)
        self.list = DeviceList()
        self.scroll = OpaqueScroll(self.list)
        self.scroll.setMinimumHeight(220)
        self.lay.addWidget(self.scroll, 1)
        self.empty = Label(tr("main.searching"), 13, role="secondary", wrap=True)
        self.empty_hint = Label(tr("main.searching_hint"), 11, role="tertiary", wrap=True)
        again = Button(tr("main.refresh"), "secondary")
        again.clicked.connect(self.refresh.emit)
        cancel = Button(tr("text.cancel"), "secondary")
        cancel.clicked.connect(self.reject)
        row = self.button_row(again, cancel)
        row.insertWidget(0, again)  # "procurar de novo" à esquerda
        row.insertStretch(1, 1)
        self.setMinimumWidth(440)
        self.resize(460, 420)
        self.set_devices([])

    def set_devices(self, devices):
        lay = self.list.lay
        while lay.count():
            it = lay.takeAt(0)
            w = it.widget()
            if w is not None and w not in (self.empty, self.empty_hint):
                w.deleteLater()
            elif w is not None:
                w.setParent(None)
        if not devices:
            lay.addWidget(self.empty)
            lay.addWidget(self.empty_hint)
            self.empty.setContentsMargins(10, 10, 10, 0)
            self.empty_hint.setContentsMargins(10, 0, 10, 10)
        for d in sorted(devices, key=lambda d: (not d.get("favorite"), (d.get("alias") or "").lower())):
            row = DeviceRow(d)
            row.clicked.connect(lambda _=False, fp=d["fingerprint"]: self._choose(fp))
            lay.addWidget(row)
        lay.addStretch(1)

    def _choose(self, fp):
        self.chosen.emit(fp, self.paths)
        self.accept()
