"""Base dos diálogos: fundo pintado, margens generosas, botões à direita."""

from PyQt5.QtCore import QRectF, Qt
from PyQt5.QtGui import QFont, QPainter
from PyQt5.QtWidgets import QAbstractButton, QDialog, QHBoxLayout, QVBoxLayout, QWidget

from .. import theme
from ..widgets.common import Label, paint_avatar


class BaseDialog(QDialog):
    def __init__(self, title, parent=None):
        super().__init__(parent)
        self.setWindowTitle(title)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.lay = QVBoxLayout(self)
        self.lay.setContentsMargins(22, 20, 22, 18)
        self.lay.setSpacing(12)
        self.setStyleSheet(theme.stylesheet(theme.current()))
        self.default_button = None

    def set_default(self, button):
        """Botão principal: recebe o foco ao abrir e responde ao Enter."""
        self.default_button = button

    def showEvent(self, e):
        super().showEvent(e)
        fw = self.focusWidget()
        if self.default_button is not None and (fw is None or isinstance(fw, QAbstractButton)):
            self.default_button.setFocus(Qt.OtherFocusReason)

    def keyPressEvent(self, e):
        if e.key() in (Qt.Key_Return, Qt.Key_Enter) and self.default_button is not None \
                and self.default_button.isEnabled() and self.focusWidget().__class__.__name__ != "QPlainTextEdit":
            self.default_button.click()
            return
        super().keyPressEvent(e)

    def paintEvent(self, e):
        p = QPainter(self)
        p.fillRect(self.rect(), theme.current().window)

    def button_row(self, *buttons):
        row = QHBoxLayout()
        row.setSpacing(10)
        row.addStretch(1)
        for b in buttons:
            row.addWidget(b)
        self.lay.addSpacing(4)
        self.lay.addLayout(row)
        return row


class AvatarHeader(QWidget):
    """Avatar grande do aparelho, nome e uma frase."""

    def __init__(self, peer, line, parent=None, size=56):
        super().__init__(parent)
        self.peer = peer or {}
        self.size = size
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        lay = QHBoxLayout(self)
        lay.setContentsMargins(size + 16, 0, 0, 0)
        col = QVBoxLayout()
        col.setSpacing(2)
        col.addStretch(1)
        self.name = Label(self.peer.get("alias") or "?", 16, QFont.DemiBold)
        self.line = Label(line, 13, role="secondary", wrap=True)
        col.addWidget(self.name)
        col.addWidget(self.line)
        col.addStretch(1)
        lay.addLayout(col, 1)
        self.setMinimumHeight(size + 4)

    def paintEvent(self, e):
        p = QPainter(self)
        p.fillRect(self.rect(), theme.current().window)
        y = (self.height() - self.size) / 2
        paint_avatar(p, QRectF(2, y, self.size, self.size), self.peer.get("fingerprint") or "",
                     self.peer.get("device_type") or "desktop")
