"""Histórico do que foi enviado e recebido."""

import os

from PyQt5.QtCore import QRectF, Qt
from PyQt5.QtGui import QFont, QPainter
from PyQt5.QtWidgets import QApplication, QHBoxLayout, QMessageBox, QVBoxLayout, QWidget

from .. import theme
from ..i18n import tr
from ..model import format_size, history_files_line, history_title, history_when
from ..widgets.common import Button, Card, ElidedLabel, Label, OpaqueScroll, paint_avatar
from .base import BaseDialog
from .simple import show_in_folder


class HistoryRow(QWidget):
    def __init__(self, h, parent=None):
        super().__init__(parent)
        self.h = h
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        lay = QHBoxLayout(self)
        lay.setContentsMargins(58, 10, 12, 10)
        lay.setSpacing(10)
        col = QVBoxLayout()
        col.setSpacing(2)
        title = history_title(h)
        state = h.get("state")
        if state in ("canceled", "failed"):
            title += " · " + tr("hist." + state)
        col.addWidget(ElidedLabel(title, 13, QFont.DemiBold))
        line = history_files_line(h)
        files = h.get("files") or []
        size = sum(int(f.get("size") or 0) for f in files)
        sub = history_when(h.get("time") or "")
        if size:
            sub += " · " + format_size(size)
        col.addWidget(ElidedLabel(line, 12, role="text"))
        col.addWidget(Label(sub, 11, role="secondary"))
        lay.addLayout(col, 1)
        paths = [f.get("path") for f in files if f.get("path") and os.path.exists(f.get("path"))]
        if h.get("direction") == "in" and paths:
            b = Button(tr("tr.show_in_folder"), "plain")
            b.clicked.connect(lambda: show_in_folder(paths[0]))
            lay.addWidget(b)
        elif h.get("text") and not files:
            b = Button(tr("msg.copy"), "plain")
            b.clicked.connect(lambda: QApplication.clipboard().setText(h.get("text") or ""))
            lay.addWidget(b)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), pal.card)
        peer = self.h.get("peer") or {}
        paint_avatar(p, QRectF(14, (self.height() - 34) / 2, 34, 34), peer.get("fingerprint") or "",
                     peer.get("device_type") or "desktop")
        p.fillRect(QRectF(58, self.height() - 1, self.width() - 58, 1), pal.separator)


class HistoryList(QWidget):
    def __init__(self, entries, parent=None):
        super().__init__(parent)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.lay = QVBoxLayout(self)
        self.lay.setContentsMargins(0, 0, 0, 0)
        self.lay.setSpacing(0)
        self.set_entries(entries)

    def set_entries(self, entries):
        while self.lay.count():
            it = self.lay.takeAt(0)
            if it.widget():
                it.widget().deleteLater()
        if not entries:
            empty = Label(tr("hist.empty"), 13, role="secondary")
            empty.setAlignment(Qt.AlignCenter)
            empty.setMinimumHeight(120)
            self.lay.addWidget(empty)
        for h in entries[:200]:
            self.lay.addWidget(HistoryRow(h))
        self.lay.addStretch(1)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), pal.card)


class HistoryDialog(BaseDialog):
    def __init__(self, client, parent=None):
        super().__init__(tr("hist.title"), parent)
        self.client = client
        self.lay.addWidget(Label(tr("hist.title"), 20, QFont.Bold))
        self.list = HistoryList(self._load())
        # a borda arredondada fica num cartão por fora da rolagem, para nunca ser
        # coberta pelo conteúdo
        self.card = Card(padding=(1, 8, 1, 8))
        self.scroll = OpaqueScroll(self.list, role="card")
        self.card.lay.addWidget(self.scroll)
        self.lay.addWidget(self.card, 1)
        clear = Button(tr("hist.clear"), "secondary")
        clear.clicked.connect(self._clear)
        close = Button(tr("tr.close"), "primary")
        close.clicked.connect(self.accept)
        self.button_row(clear, close)
        self.resize(560, 560)

    def _load(self):
        try:
            return self.client.history()
        except Exception:
            return []

    def reload(self):
        self.list.set_entries(self._load())

    def _clear(self):
        box = QMessageBox(QMessageBox.Question, tr("hist.clear"), tr("hist.clear_confirm"),
                          QMessageBox.Yes | QMessageBox.No, self)
        if box.exec_() == QMessageBox.Yes:
            try:
                self.client.clear_history()
            except Exception:
                pass
            self.reload()
