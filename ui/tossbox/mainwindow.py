"""Janela principal: barra no topo, radar de aparelhos e transferências."""

from PyQt5.QtCore import QRectF, QSize, Qt
from PyQt5.QtGui import QFont, QPainter
from PyQt5.QtWidgets import QHBoxLayout, QVBoxLayout, QWidget

from . import theme
from .i18n import tr
from .widgets.common import Button, IconButton, Label, Surface
from .widgets.radar import RadarView
from .widgets.transfers import TransferStrip


class Toolbar(Surface):
    def __init__(self, parent=None):
        super().__init__("toolbar", parent, separator_bottom=True)
        self.setFixedHeight(58)
        lay = QHBoxLayout(self)
        lay.setContentsMargins(18, 8, 12, 8)
        lay.setSpacing(6)
        col = QVBoxLayout()
        col.setSpacing(0)
        self.title = Label(tr("app.name"), 15, QFont.Bold)
        self.subtitle = Label("", 11, role="secondary")
        col.addStretch(1)
        col.addWidget(self.title)
        col.addWidget(self.subtitle)
        col.addStretch(1)
        lay.addLayout(col)
        lay.addStretch(1)
        self.send = Button(tr("main.send"), "primary", menu_arrow=True)
        lay.addWidget(self.send)
        lay.addSpacing(8)
        self.refresh = IconButton("refresh", tr("main.refresh"))
        self.history = IconButton("history", tr("main.history"))
        self.settings = IconButton("settings", tr("main.settings"))
        for b in (self.refresh, self.history, self.settings):
            lay.addWidget(b)


class Footer(Surface):
    def __init__(self, parent=None):
        super().__init__("window", parent)
        lay = QHBoxLayout(self)
        lay.setContentsMargins(20, 2, 20, 10)
        self.left = Label("", 11, role="secondary")
        self.right = Label("", 11, role="secondary")
        lay.addWidget(self.left, 1)
        lay.addWidget(self.right)


class MainWindow(QWidget):
    def __init__(self, controller):
        super().__init__()
        self.c = controller
        self.setWindowTitle(tr("app.name"))
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.setMinimumSize(560, 470)
        self.resize(760, 580)
        lay = QVBoxLayout(self)
        lay.setContentsMargins(0, 0, 0, 0)
        lay.setSpacing(0)
        self.toolbar = Toolbar(self)
        lay.addWidget(self.toolbar)
        self.radar = RadarView(self)
        lay.addWidget(self.radar, 1)
        self.strip = TransferStrip(self)
        self.strip.hide()
        lay.addWidget(self.strip)
        self.footer = Footer(self)
        lay.addWidget(self.footer)

        tb = self.toolbar
        tb.send.clicked.connect(self._send_menu)
        tb.refresh.clicked.connect(controller.refresh)
        tb.history.clicked.connect(controller.open_history)
        tb.settings.clicked.connect(controller.open_settings)
        self.radar.deviceClicked.connect(controller.device_menu)
        self.radar.filesDropped.connect(controller.send_paths)
        self.radar.dropMissed.connect(controller.drop_missed)
        self.strip.cancelRequested.connect(controller.cancel_transfer)
        self.strip.showFolder.connect(controller.show_transfer_folder)
        self.strip.dismissed.connect(controller.dismiss_transfer)

    def sizeHint(self):
        return QSize(760, 580)

    def _send_menu(self):
        menu = self.c.build_send_menu(None)
        b = self.toolbar.send
        menu.exec_(b.mapToGlobal(b.rect().bottomLeft()))

    def paintEvent(self, e):
        QPainter(self).fillRect(self.rect(), theme.current().window)

    def closeEvent(self, e):
        if self.c.has_tray():
            e.ignore()
            self.hide()
        else:
            e.accept()
            self.c.quit()
