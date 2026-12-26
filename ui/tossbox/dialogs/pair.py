"""Parear um aparelho pelo servidor: mostrar o código (e o QR) ou digitar o
código que o outro aparelho mostra."""

import time

from PyQt5.QtCore import QRectF, QSize, Qt, QTimer, pyqtSignal
from PyQt5.QtGui import QColor, QFont, QPainter
from PyQt5.QtWidgets import QLineEdit, QWidget

from .. import theme
from ..i18n import tr
from ..widgets.common import Button, Label, hbox
from .base import BaseDialog


def pair_error(e):
    """Texto do erro no idioma da interface quando o servidor mandou um código."""
    code = getattr(e, "code", "")
    if code in ("bad_code", "too_many", "not_member", "offline"):
        return tr("pair.err." + code)
    return getattr(e, "message", None) or str(e)


class QRView(QWidget):
    """Desenha o QR que o núcleo manda como linhas de '1' e '0'."""

    def __init__(self, rows=None, parent=None, size=200):
        super().__init__(parent)
        self.rows = rows or []
        self.setFixedSize(size, size)

    def set_rows(self, rows):
        self.rows = rows or []
        self.update()

    def sizeHint(self):
        return QSize(self.width(), self.height())

    def paintEvent(self, e):
        p = QPainter(self)
        pal = theme.current()
        p.fillRect(self.rect(), pal.window)
        n = len(self.rows)
        # fundo branco sempre (os leitores de QR esperam escuro sobre claro)
        p.setRenderHint(QPainter.Antialiasing)
        p.setPen(Qt.NoPen)
        p.setBrush(QColor("white"))
        p.drawRoundedRect(QRectF(self.rect()), 12, 12)
        if not n:
            return
        quiet = 3
        cell = (min(self.width(), self.height()) - 8) / (n + 2 * quiet)
        off = (self.width() - cell * n) / 2
        p.setRenderHint(QPainter.Antialiasing, False)
        p.setBrush(QColor("black"))
        for y, row in enumerate(self.rows):
            for x, ch in enumerate(row):
                if ch == "1":
                    p.drawRect(QRectF(off + x * cell, off + y * cell, cell + 0.5, cell + 0.5))


class ShowCodeDialog(BaseDialog):
    """Mostra um código de 6 dígitos e o QR; fecha sozinho ao parear."""

    def __init__(self, client, parent=None):
        super().__init__(tr("pair.title"), parent)
        self.client = client
        self.expires = 0
        self.lay.addWidget(Label(tr("pair.show_heading"), 17, QFont.Bold))
        self.lay.addWidget(Label(tr("pair.show_hint"), 12, role="secondary", wrap=True))
        self.qr = QRView()
        self.lay.addLayout(hbox(None, self.qr, None))
        self.code = Label("", 34, QFont.Bold)
        self.code.setAlignment(Qt.AlignCenter)
        self.code.setTextInteractionFlags(Qt.TextSelectableByMouse)
        self.lay.addWidget(self.code)
        self.info = Label("", 12, role="secondary", wrap=True)
        self.info.setAlignment(Qt.AlignCenter)
        self.lay.addWidget(self.info)
        self.again = Button(tr("pair.new_code"), "secondary")
        self.again.clicked.connect(self.load)
        self.again.hide()
        close = Button(tr("tr.close"), "primary")
        close.clicked.connect(self.accept)
        row = self.button_row(close)
        row.insertWidget(0, self.again)
        self.set_default(close)
        self.timer = QTimer(self)
        self.timer.setInterval(1000)
        self.timer.timeout.connect(self._tick)
        self.setMinimumWidth(400)
        QTimer.singleShot(0, self.load)

    def load(self):
        self.again.hide()
        self.info.set_role("secondary")
        self.info.setText(tr("pair.asking"))
        try:
            pc = self.client.pair_create()
        except Exception as e:  # noqa: BLE001
            self.code.setText("")
            self.qr.set_rows([])
            self.info.set_role("danger")
            self.info.setText(pair_error(e))
            self.again.show()
            return
        code = pc.get("code") or ""
        self.code.setText("%s %s" % (code[:3], code[3:]))
        self.qr.set_rows(pc.get("qr") or [])
        self.expires = pc.get("expires") or 0
        self.timer.start()
        self._tick()

    def _tick(self):
        left = int(self.expires - time.time())
        if left <= 0:
            self.timer.stop()
            self.code.setText("")
            self.qr.set_rows([])
            self.info.setText(tr("pair.expired"))
            self.again.show()
            return
        self.info.setText(tr("pair.expires_in", min=left // 60, sec="%02d" % (left % 60)))

    def paired(self, peer):
        """O núcleo avisou que um aparelho usou o código."""
        self.timer.stop()
        self.code.setText("✓")
        self.qr.set_rows([])
        self.qr.hide()
        self.info.set_role("text")
        self.info.setText(tr("pair.done", name=(peer or {}).get("name") or "?"))


class EnterCodeDialog(BaseDialog):
    """Digitar o código que o outro aparelho mostra."""

    done = pyqtSignal(dict)

    def __init__(self, client, parent=None):
        super().__init__(tr("pair.title"), parent)
        self.client = client
        self.lay.addWidget(Label(tr("pair.enter_heading"), 17, QFont.Bold))
        self.lay.addWidget(Label(tr("pair.enter_hint"), 12, role="secondary", wrap=True))
        self.edit = QLineEdit()
        self.edit.setFont(theme.font(26, QFont.Bold))
        self.edit.setAlignment(Qt.AlignCenter)
        self.edit.setMaxLength(7)
        self.edit.setPlaceholderText("000 000")
        self.edit.setInputMethodHints(Qt.ImhDigitsOnly)
        self.lay.addWidget(self.edit)
        self.info = Label("", 12, role="secondary", wrap=True)
        self.lay.addWidget(self.info)
        cancel = Button(tr("text.cancel"), "secondary")
        cancel.clicked.connect(self.reject)
        self.ok = Button(tr("pair.connect"), "primary")
        self.ok.clicked.connect(self.claim)
        self.edit.returnPressed.connect(self.claim)
        self.button_row(cancel, self.ok)
        self.set_default(self.ok)
        self.setMinimumWidth(380)
        self.edit.setFocus()

    def value(self):
        return "".join(ch for ch in self.edit.text() if ch.isdigit())

    def claim(self):
        code = self.value()
        if len(code) != 6:
            self.info.set_role("danger")
            self.info.setText(tr("pair.six_digits"))
            return
        self.ok.setEnabled(False)
        self.info.set_role("secondary")
        self.info.setText(tr("pair.asking"))
        try:
            peer = self.client.pair_claim(code)
        except Exception as e:  # noqa: BLE001
            self.ok.setEnabled(True)
            self.info.set_role("danger")
            self.info.setText(pair_error(e))
            return
        self.done.emit(peer or {})
        self.info.set_role("text")
        self.info.setText(tr("pair.done", name=(peer or {}).get("name") or "?"))
        QTimer.singleShot(1200, self.accept)
