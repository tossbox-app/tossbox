"""Vista "radar": este computador embaixo e os aparelhos por perto em arcos."""

import time

from PyQt5.QtCore import QPointF, QRectF, Qt, QTimer, pyqtSignal
from PyQt5.QtGui import QColor, QFont, QFontMetrics, QPainter, QPen
from PyQt5.QtWidgets import QWidget

from .. import theme
from ..i18n import tr
from ..model import RING0, RING_STEP, device_subtitle, radar_positions
from . import glyphs
from .common import paint_avatar

AVATAR = 64


class RadarView(QWidget):
    deviceClicked = pyqtSignal(str, object)  # impressão digital, posição global
    filesDropped = pyqtSignal(str, list)  # impressão digital, caminhos
    dropMissed = pyqtSignal(list)

    def __init__(self, parent=None):
        super().__init__(parent)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.setAcceptDrops(True)
        self.setMouseTracking(True)
        self.setMinimumSize(420, 300)
        self.devices = []
        self.own_name = ""
        self.own_pixmap = None
        self.scanning = False
        self.offline_text = ""
        self._hit = {}
        self._hover = None
        self._drop_target = None
        self._dragging = False
        self._t0 = time.monotonic()
        self._timer = QTimer(self)
        self._timer.setInterval(40)
        self._timer.timeout.connect(self.update)

    # dados
    def set_devices(self, devices):
        self.devices = list(devices)
        self._sync_timer()
        self.update()

    def set_own(self, name, pixmap):
        self.own_name = name
        self.own_pixmap = pixmap
        self.update()

    def set_offline(self, text):
        self.offline_text = text or ""
        self._sync_timer()
        self.update()

    def _sync_timer(self):
        searching = not self.devices and not self.offline_text
        if searching and self.isVisible():
            if not self._timer.isActive():
                self._timer.start()
        else:
            self._timer.stop()

    def showEvent(self, e):
        self._sync_timer()

    def hideEvent(self, e):
        self._timer.stop()

    # geometria
    def _center(self):
        return QPointF(self.width() / 2.0, self.height() - 78)

    def _layout(self):
        c = self._center()
        return radar_positions(len(self.devices), self.width(), self.height(), center_y=c.y(), avatar=AVATAR)

    def device_at(self, pos):
        for fp, r in self._hit.items():
            if r.contains(QPointF(pos)):
                return fp
        return None

    # pintura
    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), pal.window)
        c = self._center()

        # anéis do radar
        step = RING_STEP
        maxr = max(self.width(), self.height()) * 1.1
        r = RING0
        while r < maxr:
            pen = QPen(pal.ring, 1)
            p.setPen(pen)
            p.setBrush(Qt.NoBrush)
            p.drawEllipse(c, r, r)
            r += step
        if self._timer.isActive():
            # onda que se expande enquanto procura
            t = (time.monotonic() - self._t0) % 2.6 / 2.6
            rr = 40 + t * (maxr * 0.55)
            col = QColor(pal.accent)
            col.setAlpha(int(90 * (1 - t)))
            p.setPen(QPen(col, 2))
            p.drawEllipse(c, rr, rr)

        # este computador
        own = QRectF(c.x() - AVATAR / 2, c.y() - AVATAR / 2, AVATAR, AVATAR)
        paint_avatar(p, own, "", "desktop", own_pixmap=self.own_pixmap)
        p.setPen(pal.text)
        p.setFont(theme.font(13, QFont.DemiBold))
        p.drawText(QRectF(c.x() - 150, own.bottom() + 6, 300, 18), Qt.AlignHCenter | Qt.AlignTop, tr("main.this_computer"))
        p.setPen(pal.secondary)
        p.setFont(theme.font(11))
        fm = QFontMetrics(p.font())
        p.drawText(QRectF(c.x() - 150, own.bottom() + 24, 300, 16), Qt.AlignHCenter | Qt.AlignTop,
                   fm.elidedText(self.own_name, Qt.ElideRight, 280))

        # aparelhos
        self._hit = {}
        positions = self._layout()
        for d, (x, y) in zip(self.devices, positions):
            fp = d.get("fingerprint")
            rect = QRectF(x - AVATAR / 2, y - AVATAR / 2, AVATAR, AVATAR)
            highlight = fp == self._drop_target
            paint_avatar(p, rect, fp, d.get("device_type") or "desktop", hover=(fp == self._hover), highlight=highlight)
            if d.get("favorite"):
                star = QRectF(rect.right() - 20, rect.top() - 2, 22, 22)
                p.setPen(Qt.NoPen)
                p.setBrush(pal.window)
                p.drawEllipse(star)
                glyphs.tool(p, "star", star.adjusted(2, 2, -2, -2), QColor("#F5B300"))
            p.setFont(theme.font(12, QFont.DemiBold))
            fm = QFontMetrics(p.font())
            name = fm.elidedText(d.get("alias") or "?", Qt.ElideRight, 150)
            p.setPen(pal.text)
            label = QRectF(x - 80, rect.bottom() + 7, 160, 17)
            p.drawText(label, Qt.AlignHCenter | Qt.AlignTop, name)
            p.setFont(theme.font(11))
            fm2 = QFontMetrics(p.font())
            p.setPen(pal.secondary)
            sub = fm2.elidedText(device_subtitle(d), Qt.ElideRight, 150)
            p.drawText(QRectF(x - 80, rect.bottom() + 24, 160, 15), Qt.AlignHCenter | Qt.AlignTop, sub)
            self._hit[fp] = QRectF(x - 70, rect.top() - 6, 140, AVATAR + 50)

        # textos de estado
        if not self.devices:
            title = self.offline_text or tr("main.searching")
            p.setPen(pal.text)
            p.setFont(theme.font(17, QFont.DemiBold))
            top = max(24.0, c.y() - 250)
            p.drawText(QRectF(20, top, self.width() - 40, 26), Qt.AlignHCenter, title)
            if not self.offline_text:
                p.setPen(pal.secondary)
                p.setFont(theme.font(13))
                p.drawText(QRectF(self.width() / 2 - 210, top + 32, 420, 60), Qt.AlignHCenter | Qt.TextWordWrap,
                           tr("main.searching_hint"))
        elif self._dragging and not self._drop_target:
            p.setPen(pal.secondary)
            p.setFont(theme.font(13))
            p.drawText(QRectF(0, 14, self.width(), 20), Qt.AlignHCenter, tr("main.drop_hint"))

    # mouse
    def mouseMoveEvent(self, e):
        fp = self.device_at(e.pos())
        if fp != self._hover:
            self._hover = fp
            self.setCursor(Qt.PointingHandCursor if fp else Qt.ArrowCursor)
            self.update()

    def leaveEvent(self, e):
        if self._hover:
            self._hover = None
            self.update()

    def mouseReleaseEvent(self, e):
        if e.button() not in (Qt.LeftButton, Qt.RightButton):
            return
        fp = self.device_at(e.pos())
        if fp:
            self.deviceClicked.emit(fp, e.globalPos())

    # arrastar e soltar
    @staticmethod
    def _paths(mime):
        return [u.toLocalFile() for u in mime.urls() if u.isLocalFile() and u.toLocalFile()]

    def dragEnterEvent(self, e):
        if e.mimeData().hasUrls() and self._paths(e.mimeData()):
            self._dragging = True
            e.acceptProposedAction()
            self.update()

    def dragMoveEvent(self, e):
        fp = self.device_at(e.pos())
        if fp != self._drop_target:
            self._drop_target = fp
            self.update()
        e.acceptProposedAction()

    def dragLeaveEvent(self, e):
        self._dragging = False
        self._drop_target = None
        self.update()

    def dropEvent(self, e):
        paths = self._paths(e.mimeData())
        fp = self.device_at(e.pos())
        self._dragging = False
        self._drop_target = None
        self.update()
        if not paths:
            return
        e.acceptProposedAction()
        if fp:
            self.filesDropped.emit(fp, paths)
        else:
            self.dropMissed.emit(paths)
