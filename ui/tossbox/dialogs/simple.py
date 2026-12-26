"""Diálogos pequenos: pedido recebido, mensagem, enviar texto, PIN."""

import os
import re

from PyQt5.QtCore import QRectF, Qt, QTimer, QUrl, pyqtSignal
from PyQt5.QtGui import QDesktopServices, QFont, QPainter, QPen
from PyQt5.QtWidgets import QApplication, QHBoxLayout, QLineEdit, QPlainTextEdit, QVBoxLayout, QWidget

from .. import theme
from ..i18n import tr
from ..model import count_files, elide_middle, format_size
from ..widgets.common import Button, Label, OpaqueScroll, Switch, hbox
from .base import AvatarHeader, BaseDialog


class FileList(QWidget):
    """Lista de arquivos do pedido (nome e tamanho), num cartão."""

    def __init__(self, files, parent=None):
        super().__init__(parent)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        lay = QVBoxLayout(self)
        lay.setContentsMargins(14, 8, 14, 8)
        lay.setSpacing(0)
        for i, f in enumerate(files):
            row = QHBoxLayout()
            row.setContentsMargins(0, 6, 0, 6)
            name = Label(elide_middle(f.get("name") or "", 52), 13)
            name.setToolTip(f.get("name") or "")
            size = Label(format_size(f.get("size")), 12, role="secondary")
            row.addWidget(name, 1)
            row.addWidget(size)
            lay.addLayout(row)
        lay.addStretch(1)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), pal.window)
        r = QRectF(self.rect()).adjusted(0.5, 0.5, -0.5, -0.5)
        p.setPen(QPen(pal.border, 1))
        p.setBrush(pal.card)
        p.drawRoundedRect(r, 10, 10)


class RequestDialog(BaseDialog):
    """Alguém quer enviar arquivos: aceitar ou recusar."""

    decided = pyqtSignal(str, bool, bool)  # id, aceitar, sempre

    def __init__(self, req, folder, parent=None):
        super().__init__(tr("req.title"), parent)
        self.req = req
        self._done = False
        files = req.get("files") or []
        what = "%s (%s)" % (count_files(len(files)), format_size(req.get("total")))
        self.lay.addWidget(AvatarHeader(req.get("peer"), tr("req.wants", what=what)))
        fl = FileList(files)
        if len(files) > 6:
            scroll = OpaqueScroll(fl)
            scroll.setFixedHeight(230)
            self.lay.addWidget(scroll)
        else:
            self.lay.addWidget(fl)
        if not (req.get("peer") or {}).get("verified"):
            self.lay.addWidget(Label(tr("req.unverified"), 12, role="danger", wrap=True))
        self.lay.addWidget(Label(tr("req.saved_to", path=elide_middle(folder, 60)), 12, role="secondary", wrap=True))
        self.always = Switch(behind="window")
        self.lay.addLayout(hbox(self.always, Label(tr("req.always"), 13), None, spacing=10))
        decline = Button(tr("req.decline"), "secondary")
        accept = Button(tr("req.accept"), "primary")
        decline.clicked.connect(lambda: self._answer(False))
        accept.clicked.connect(lambda: self._answer(True))
        self.button_row(decline, accept)
        self.set_default(accept)
        self.setMinimumWidth(460)

    def _answer(self, ok):
        if not self._done:
            self._done = True
            self.decided.emit(self.req["id"], ok, self.always.isChecked())
        self.accept()

    def closed_elsewhere(self):
        """O pedido acabou sem resposta daqui (desistência ou tempo)."""
        self._done = True
        self.reject()

    def reject(self):
        if not self._done:
            self._done = True
            self.decided.emit(self.req["id"], False, False)
        super().reject()


URL_RE = re.compile(r"(https?://[^\s<>\"']+[^\s<>\"'.,;:!?)\]])", re.I)


class MessageDialog(BaseDialog):
    def __init__(self, peer, text, parent=None):
        super().__init__(tr("msg.title"), parent)
        name = (peer or {}).get("alias") or "?"
        self.lay.addWidget(AvatarHeader(peer, tr("msg.sent")))
        box = QPlainTextEdit()
        box.setPlainText(text)
        box.setReadOnly(True)
        box.setFont(theme.font(14))
        box.setMinimumHeight(110)
        self.lay.addWidget(box)
        self.text = text
        copy = Button(tr("msg.copy"), "secondary")
        copy.clicked.connect(lambda: self._copy(copy))
        close = Button(tr("tr.close"), "primary")
        close.clicked.connect(self.accept)
        buttons = [copy]
        m = URL_RE.search(text)
        if m:
            link = Button(tr("msg.open_link"), "secondary")
            link.clicked.connect(lambda: QDesktopServices.openUrl(QUrl(m.group(1))))
            buttons.append(link)
        buttons.append(close)
        self.button_row(*buttons)
        self.set_default(close)
        self.setMinimumWidth(440)

    def _copy(self, btn):
        QApplication.clipboard().setText(self.text)
        btn.setText(tr("msg.copied"))
        QTimer.singleShot(1500, lambda: btn.setText(tr("msg.copy")))


class SendTextDialog(BaseDialog):
    def __init__(self, device, parent=None):
        super().__init__(tr("text.title"), parent)
        self.lay.addWidget(AvatarHeader(device, tr("text.to", name=device.get("alias") or "?"), size=44))
        self.edit = QPlainTextEdit()
        self.edit.setPlaceholderText(tr("text.placeholder"))
        self.edit.setFont(theme.font(14))
        self.edit.setMinimumHeight(120)
        clip = QApplication.clipboard().text()
        if clip and URL_RE.fullmatch(clip.strip()):
            self.edit.setPlainText(clip.strip())
            self.edit.selectAll()
        self.lay.addWidget(self.edit)
        cancel = Button(tr("text.cancel"), "secondary")
        cancel.clicked.connect(self.reject)
        self.send = Button(tr("text.send"), "primary")
        self.send.clicked.connect(self.accept)
        self.button_row(cancel, self.send)
        self.edit.textChanged.connect(lambda: self.send.setEnabled(bool(self.edit.toPlainText().strip())))
        self.send.setEnabled(bool(self.edit.toPlainText().strip()))
        self.setMinimumWidth(440)
        self.edit.setFocus()

    def value(self):
        return self.edit.toPlainText()


class PinDialog(BaseDialog):
    def __init__(self, device, wrong=False, parent=None):
        super().__init__(tr("pin.title"), parent)
        name = (device or {}).get("alias") or "?"
        self.lay.addWidget(AvatarHeader(device, tr("pin.ask", name=name), size=44))
        if wrong:
            self.lay.addWidget(Label(tr("pin.wrong"), 12, role="danger"))
        self.edit = QLineEdit()
        self.edit.setFont(theme.font(15))
        self.edit.setAlignment(Qt.AlignCenter)
        self.edit.setMaxLength(32)
        self.lay.addWidget(self.edit)
        cancel = Button(tr("text.cancel"), "secondary")
        cancel.clicked.connect(self.reject)
        ok = Button(tr("pin.send"), "primary")
        ok.clicked.connect(self.accept)
        self.edit.returnPressed.connect(self.accept)
        self.button_row(cancel, ok)
        self.set_default(ok)
        self.setMinimumWidth(380)
        self.edit.setFocus()

    def value(self):
        return self.edit.text().strip()


def show_in_folder(path):
    """Abre o gerenciador de arquivos com o arquivo selecionado (ou a pasta)."""
    try:
        from PyQt5.QtDBus import QDBus, QDBusConnection, QDBusMessage
        msg = QDBusMessage.createMethodCall("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1",
                                            "org.freedesktop.FileManager1", "ShowItems")
        msg.setArguments([[QUrl.fromLocalFile(path).toString()], ""])
        reply = QDBusConnection.sessionBus().call(msg, QDBus.Block, 3000)
        if reply.type() != QDBusMessage.ErrorMessage:
            return
    except Exception:
        pass
    QDesktopServices.openUrl(QUrl.fromLocalFile(os.path.dirname(path) if os.path.isfile(path) else path))
