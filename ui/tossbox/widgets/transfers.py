"""Faixa de transferências em andamento na janela principal."""

from PyQt5.QtCore import QRectF, Qt, pyqtSignal
from PyQt5.QtGui import QFont, QPainter, QPen
from PyQt5.QtWidgets import QHBoxLayout, QVBoxLayout, QWidget

from .. import theme
from ..i18n import tr
from ..model import transfer_detail, transfer_fraction, transfer_title
from .common import Button, IconButton, Label, ProgressBar, Surface, paint_avatar


class _Avatar(QWidget):
    def __init__(self, parent=None):
        super().__init__(parent)
        self.setFixedSize(34, 34)
        self.fp = ""
        self.kind = "desktop"

    def paintEvent(self, e):
        p = QPainter(self)
        p.fillRect(self.rect(), theme.current().card)
        paint_avatar(p, QRectF(1, 1, 32, 32), self.fp, self.kind)


class TransferRow(QWidget):
    cancelRequested = pyqtSignal(str)
    showFolder = pyqtSignal(str)
    dismissed = pyqtSignal(str)

    def __init__(self, parent=None):
        super().__init__(parent)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.tid = None
        self.data = {}
        lay = QHBoxLayout(self)
        lay.setContentsMargins(12, 9, 10, 9)
        lay.setSpacing(10)
        self.avatar = _Avatar(self)
        lay.addWidget(self.avatar)
        mid = QVBoxLayout()
        mid.setSpacing(3)
        self.title = Label("", 13, QFont.DemiBold)
        self.detail = Label("", 11, role="secondary")
        self.bar = ProgressBar(self)
        mid.addWidget(self.title)
        mid.addWidget(self.bar)
        mid.addWidget(self.detail)
        lay.addLayout(mid, 1)
        self.folder_btn = Button(tr("tr.show_in_folder"), "plain")
        self.folder_btn.clicked.connect(lambda: self.showFolder.emit(self.tid))
        lay.addWidget(self.folder_btn)
        self.cancel_btn = IconButton("close", tr("tr.cancel"), behind="card", size=26)
        self.cancel_btn.clicked.connect(self._close)
        lay.addWidget(self.cancel_btn)

    def _close(self):
        from ..model import is_final
        if is_final(self.data):
            self.dismissed.emit(self.tid)
        else:
            self.cancelRequested.emit(self.tid)

    def set_transfer(self, t):
        from ..model import is_final
        self.tid = t.get("id")
        self.data = t
        peer = t.get("peer") or {}
        self.avatar.fp = peer.get("fingerprint") or ""
        self.avatar.kind = peer.get("device_type") or "desktop"
        self.avatar.update()
        self.title.setText(transfer_title(t))
        detail = transfer_detail(t)
        self.detail.setText(detail)
        self.detail.setVisible(bool(detail))
        pal = theme.current()
        state = t.get("state")
        color = None
        if state == "done":
            color = pal.success
        elif state in ("failed", "declined", "busy", "pin_required"):
            color = pal.danger
        elif state == "canceled":
            color = pal.tertiary
        self.bar.set_value(transfer_fraction(t) if state != "waiting" else 0.0, color)
        self.bar.setVisible(state not in ("waiting",) or True)
        can_show = state == "done" and t.get("direction") == "in" and t.get("received")
        self.folder_btn.setVisible(bool(can_show))
        self.cancel_btn.setToolTip(tr("tr.close") if is_final(t) else tr("tr.cancel"))

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), pal.window)
        r = QRectF(self.rect()).adjusted(0.5, 0.5, -0.5, -0.5)
        p.setPen(QPen(pal.border, 1))
        p.setBrush(pal.card)
        p.drawRoundedRect(r, 12, 12)


class TransferStrip(Surface):
    """Lista curta (até 4) de cartões de transferência."""

    cancelRequested = pyqtSignal(str)
    showFolder = pyqtSignal(str)
    dismissed = pyqtSignal(str)

    def __init__(self, parent=None):
        super().__init__("window", parent)
        self.lay = QVBoxLayout(self)
        self.lay.setContentsMargins(18, 0, 18, 10)
        self.lay.setSpacing(8)
        self.rows = []

    def set_transfers(self, transfers):
        while len(self.rows) < len(transfers):
            row = TransferRow(self)
            row.cancelRequested.connect(self.cancelRequested)
            row.showFolder.connect(self.showFolder)
            row.dismissed.connect(self.dismissed)
            self.lay.addWidget(row)
            self.rows.append(row)
        for i, row in enumerate(self.rows):
            if i < len(transfers):
                row.set_transfer(transfers[i])
                row.show()
            else:
                row.hide()
        self.setVisible(bool(transfers))
