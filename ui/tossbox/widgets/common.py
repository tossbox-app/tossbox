"""Widgets básicos pintados pelo próprio Tossbox (fundo sempre opaco)."""

from PyQt5.QtCore import (QEasingCurve, QPointF, QPropertyAnimation, QRectF, QSize, Qt,
                          pyqtProperty, pyqtSignal)
from PyQt5.QtGui import QColor, QFont, QFontMetrics, QLinearGradient, QPainter, QPainterPath, QPen
from PyQt5.QtWidgets import (QAbstractButton, QFrame, QHBoxLayout, QLabel, QScrollArea, QSizePolicy,
                             QVBoxLayout, QWidget)

from .. import theme
from ..model import avatar_colors
from . import glyphs


class Surface(QWidget):
    """Área com fundo opaco de uma cor da paleta (window, toolbar, card)."""

    def __init__(self, role="window", parent=None, separator_bottom=False, separator_top=False):
        super().__init__(parent)
        self.role = role
        self.separator_bottom = separator_bottom
        self.separator_top = separator_top
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.setAutoFillBackground(False)

    def paintEvent(self, e):
        p = QPainter(self)
        pal = theme.current()
        p.fillRect(self.rect(), getattr(pal, self.role))
        if self.separator_bottom:
            p.fillRect(0, self.height() - 1, self.width(), 1, pal.separator)
        if self.separator_top:
            p.fillRect(0, 0, self.width(), 1, pal.separator)


class Card(QWidget):
    """Cartão arredondado. O fundo de trás é pintado também (opaco)."""

    def __init__(self, parent=None, radius=12, behind="window", padding=(16, 14, 16, 14)):
        super().__init__(parent)
        self.radius = radius
        self.behind = behind
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.lay = QVBoxLayout(self)
        self.lay.setContentsMargins(*padding)
        self.lay.setSpacing(10)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), getattr(pal, self.behind))
        r = QRectF(self.rect()).adjusted(0.5, 0.5, -0.5, -0.5)
        p.setPen(QPen(pal.border, 1))
        p.setBrush(pal.card)
        p.drawRoundedRect(r, self.radius, self.radius)


class Separator(QWidget):
    def __init__(self, parent=None, role="card"):
        super().__init__(parent)
        self.role = role
        self.setFixedHeight(1)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)

    def paintEvent(self, e):
        p = QPainter(self)
        pal = theme.current()
        p.fillRect(self.rect(), getattr(pal, self.role))
        p.fillRect(self.rect(), pal.separator)


class Label(QLabel):
    """Rótulo com cor da paleta (text, secondary, tertiary, accent, danger)."""

    def __init__(self, text="", px=13, weight=QFont.Normal, role="text", parent=None, wrap=False, selectable=False):
        super().__init__(text, parent)
        self.role = role
        self.setFont(theme.font(px, weight))
        self.setWordWrap(wrap)
        if selectable:
            self.setTextInteractionFlags(Qt.TextSelectableByMouse)
        self.restyle()

    def set_role(self, role):
        self.role = role
        self.restyle()

    def restyle(self):
        pal = theme.current()
        self.setStyleSheet("color: %s; background: transparent;" % pal.hex(getattr(pal, self.role)))


class ElidedLabel(Label):
    """Rótulo de uma linha que corta com "…" em vez de alargar a janela."""

    def __init__(self, text="", *args, **kw):
        super().__init__(text, *args, **kw)
        self.full = text
        self.setSizePolicy(QSizePolicy.Ignored, QSizePolicy.Preferred)
        self.setMinimumWidth(40)
        self.setToolTip(text)

    def setText(self, text):
        self.full = text
        self._fit()

    def resizeEvent(self, e):
        super().resizeEvent(e)
        self._fit()

    def _fit(self):
        shown = QFontMetrics(self.font()).elidedText(getattr(self, "full", ""), Qt.ElideRight, max(self.width(), 40))
        QLabel.setText(self, shown)


class Button(QAbstractButton):
    """Botão arredondado: primary (cor de destaque), secondary, plain, danger."""

    def __init__(self, text="", kind="secondary", parent=None, glyph=None, menu_arrow=False):
        super().__init__(parent)
        self.setText(text)
        self.kind = kind
        self.glyph = glyph
        self.menu_arrow = menu_arrow
        self.setCursor(Qt.PointingHandCursor)
        self.setFont(theme.font(13, QFont.Medium))
        self.setFocusPolicy(Qt.StrongFocus)
        self._hover = False
        self.setSizePolicy(QSizePolicy.Fixed, QSizePolicy.Fixed)

    def sizeHint(self):
        fm = QFontMetrics(self.font())
        w = fm.horizontalAdvance(self.text()) + 28
        if self.glyph:
            w += 20
        if self.menu_arrow:
            w += 14
        return QSize(max(w, 72 if self.text() else 30), 30)

    def enterEvent(self, e):
        self._hover = True
        self.update()

    def leaveEvent(self, e):
        self._hover = False
        self.update()

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        r = QRectF(self.rect()).adjusted(0.5, 0.5, -0.5, -0.5)
        enabled = self.isEnabled()
        if self.kind == "primary":
            bg = QColor(pal.accent)
            if self.isDown():
                bg = bg.darker(115)
            elif self._hover:
                bg = bg.lighter(108)
            fg = QColor("white")
            border = Qt.NoPen
        elif self.kind == "danger":
            bg = QColor(pal.danger)
            if self._hover:
                bg = bg.lighter(108)
            fg = QColor("white")
            border = Qt.NoPen
        elif self.kind == "plain":
            bg = QColor(0, 0, 0, 0)
            if self._hover or self.isDown():
                bg = QColor(pal.track)
            fg = QColor(pal.accent)
            border = Qt.NoPen
        else:
            bg = QColor(pal.card if not pal.dark else QColor("#3A3A3E"))
            if self.isDown():
                bg = bg.darker(108)
            elif self._hover:
                bg = QColor(pal.card_hover) if not pal.dark else QColor("#46464B")
            fg = QColor(pal.text)
            border = QPen(pal.border, 1)
        if not enabled:
            fg.setAlpha(110)
            bg.setAlpha(int(bg.alpha() * 0.5))
        p.setPen(border)
        p.setBrush(bg)
        p.drawRoundedRect(r, 7, 7)
        if self.hasFocus() and self.kind != "plain":
            p.setPen(QPen(QColor(pal.accent.red(), pal.accent.green(), pal.accent.blue(), 200), 2))
            p.setBrush(Qt.NoBrush)
            p.drawRoundedRect(r.adjusted(1, 1, -1, -1), 6, 6)
        x = r.left() + 14
        if self.glyph:
            glyphs.tool(p, self.glyph, QRectF(x - 2, r.center().y() - 9, 18, 18), fg)
            x += 20
        p.setPen(fg)
        p.setFont(self.font())
        text_rect = QRectF(x, r.top(), r.right() - x - (24 if self.menu_arrow else 14), r.height())
        align = Qt.AlignVCenter | (Qt.AlignLeft if (self.glyph or self.menu_arrow) else Qt.AlignHCenter)
        if not self.glyph and not self.menu_arrow:
            text_rect = r
        p.drawText(text_rect, align, self.text())
        if self.menu_arrow:
            glyphs.tool(p, "chevron-down", QRectF(r.right() - 22, r.center().y() - 8, 16, 16), fg)


class IconButton(QAbstractButton):
    """Botão só com desenho, redondo no hover (barra de ferramentas)."""

    def __init__(self, glyph, tooltip="", parent=None, size=32, behind="toolbar"):
        super().__init__(parent)
        self.glyph = glyph
        self.behind = behind
        self.setToolTip(tooltip)
        self.setAccessibleName(tooltip)
        self.setFixedSize(size, size)
        self.setCursor(Qt.PointingHandCursor)
        self._hover = False

    def enterEvent(self, e):
        self._hover = True
        self.update()

    def leaveEvent(self, e):
        self._hover = False
        self.update()

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), getattr(pal, self.behind))
        if self._hover or self.isDown():
            p.setPen(Qt.NoPen)
            p.setBrush(pal.track)
            p.drawRoundedRect(QRectF(self.rect()).adjusted(1, 1, -1, -1), 8, 8)
        color = QColor(pal.secondary if not self._hover else pal.text)
        if not self.isEnabled():
            color.setAlpha(90)
        s = self.width() * 0.62
        glyphs.tool(p, self.glyph, QRectF((self.width() - s) / 2, (self.height() - s) / 2, s, s), color)


class Switch(QAbstractButton):
    """Interruptor no estilo do macOS."""

    def __init__(self, parent=None, behind="card"):
        super().__init__(parent)
        self.setCheckable(True)
        self.behind = behind
        self.setFixedSize(40, 24)
        self.setCursor(Qt.PointingHandCursor)
        self._pos = 0.0
        self._anim = QPropertyAnimation(self, b"knob", self)
        self._anim.setDuration(140)
        self._anim.setEasingCurve(QEasingCurve.OutCubic)
        self.toggled.connect(self._animate)

    def _animate(self, on):
        self._anim.stop()
        self._anim.setStartValue(self._pos)
        self._anim.setEndValue(1.0 if on else 0.0)
        self._anim.start()

    def setChecked(self, on):
        super().setChecked(on)
        self._anim.stop()
        self._pos = 1.0 if on else 0.0
        self.update()

    def get_knob(self):
        return self._pos

    def set_knob(self, v):
        self._pos = v
        self.update()

    knob = pyqtProperty(float, get_knob, set_knob)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), getattr(pal, self.behind))
        r = QRectF(self.rect()).adjusted(1, 2, -1, -2)
        off = QColor(pal.track) if not pal.dark else QColor(255, 255, 255, 45)
        on = QColor(pal.accent)
        t = self._pos
        bg = QColor(int(off.red() + (on.red() - off.red()) * t), int(off.green() + (on.green() - off.green()) * t),
                    int(off.blue() + (on.blue() - off.blue()) * t), int(off.alpha() + (on.alpha() - off.alpha()) * t))
        if not self.isEnabled():
            bg.setAlpha(int(bg.alpha() * 0.45))
        p.setPen(Qt.NoPen)
        p.setBrush(bg)
        p.drawRoundedRect(r, r.height() / 2, r.height() / 2)
        d = r.height() - 4
        x = r.left() + 2 + (r.width() - d - 4) * t
        p.setBrush(QColor(0, 0, 0, 40))
        p.drawEllipse(QRectF(x, r.top() + 2.6, d, d))
        knob = QColor("white") if self.isEnabled() else QColor(235, 235, 235)
        p.setBrush(knob)
        p.drawEllipse(QRectF(x, r.top() + 2, d, d))


class Segmented(QWidget):
    """Controle segmentado (uma escolha entre poucas opções)."""

    changed = pyqtSignal(str)

    def __init__(self, options, parent=None, behind="card"):
        super().__init__(parent)
        self.options = list(options)  # [(valor, rótulo)]
        self.value = self.options[0][0] if self.options else None
        self.behind = behind
        self.setFont(theme.font(12, QFont.Medium))
        self.setFixedHeight(28)
        self.setCursor(Qt.PointingHandCursor)
        fm = QFontMetrics(self.font())
        self._w = max(fm.horizontalAdvance(lbl) for _, lbl in self.options) + 26
        self.setMinimumWidth(self._w * len(self.options) + 4)
        self.setSizePolicy(QSizePolicy.Fixed, QSizePolicy.Fixed)

    def sizeHint(self):
        return QSize(self._w * len(self.options) + 4, 28)

    def set_value(self, v):
        if v != self.value:
            self.value = v
            self.update()

    def mousePressEvent(self, e):
        if not self.isEnabled():
            return
        w = (self.width() - 4) / max(1, len(self.options))
        i = int((e.pos().x() - 2) // w)
        if 0 <= i < len(self.options):
            v = self.options[i][0]
            if v != self.value:
                self.value = v
                self.update()
                self.changed.emit(v)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), getattr(pal, self.behind))
        r = QRectF(self.rect()).adjusted(0.5, 0.5, -0.5, -0.5)
        p.setPen(Qt.NoPen)
        p.setBrush(pal.track)
        p.drawRoundedRect(r, 8, 8)
        n = max(1, len(self.options))
        w = (r.width() - 4) / n
        p.setFont(self.font())
        for i, (v, lbl) in enumerate(self.options):
            seg = QRectF(r.left() + 2 + i * w, r.top() + 2, w, r.height() - 4)
            if v == self.value:
                p.setPen(QPen(pal.border, 0.8))
                p.setBrush(pal.card if not pal.dark else QColor("#5A5A60"))
                p.drawRoundedRect(seg, 6, 6)
            elif i > 0 and self.options[i - 1][0] != self.value:
                p.setPen(QPen(pal.separator, 1))
                p.drawLine(QPointF(seg.left(), seg.top() + 6), QPointF(seg.left(), seg.bottom() - 6))
            c = QColor(pal.text)
            if not self.isEnabled():
                c.setAlpha(100)
            p.setPen(c)
            p.drawText(seg, Qt.AlignCenter, lbl)


class ProgressBar(QWidget):
    def __init__(self, parent=None, behind="card"):
        super().__init__(parent)
        self.value = 0.0
        self.behind = behind
        self.color = None
        self.setFixedHeight(6)

    def set_value(self, v, color=None):
        self.value = max(0.0, min(1.0, v))
        self.color = color
        self.update()

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        pal = theme.current()
        p.fillRect(self.rect(), getattr(pal, self.behind))
        r = QRectF(self.rect()).adjusted(0, 1, 0, -1)
        p.setPen(Qt.NoPen)
        p.setBrush(pal.track)
        p.drawRoundedRect(r, r.height() / 2, r.height() / 2)
        if self.value > 0:
            fr = QRectF(r.left(), r.top(), max(r.height(), r.width() * self.value), r.height())
            p.setBrush(self.color or pal.accent)
            p.drawRoundedRect(fr, r.height() / 2, r.height() / 2)


def paint_avatar(p, rect, fingerprint, kind, hover=False, highlight=False, own_pixmap=None):
    """Avatar redondo com degradê e o desenho do tipo de aparelho."""
    pal = theme.current()
    p.save()
    p.setRenderHint(QPainter.Antialiasing)
    if highlight:
        p.setPen(Qt.NoPen)
        ring = QColor(pal.accent)
        ring.setAlpha(70)
        p.setBrush(ring)
        p.drawEllipse(rect.adjusted(-7, -7, 7, 7))
    # sombra suave
    p.setPen(Qt.NoPen)
    p.setBrush(pal.shadow)
    p.drawEllipse(rect.adjusted(1, 3, -1, 3))
    if own_pixmap is not None and not own_pixmap.isNull():
        path = QPainterPath()
        path.addEllipse(rect)
        p.setBrush(QColor("#FFFFFF") if not pal.dark else QColor("#3A3A3E"))
        p.drawEllipse(rect)
        inner = rect.adjusted(rect.width() * 0.12, rect.height() * 0.12, -rect.width() * 0.12, -rect.height() * 0.12)
        p.drawPixmap(inner.toRect(), own_pixmap)
    else:
        top, bottom = avatar_colors(fingerprint)
        g = QLinearGradient(rect.topLeft(), rect.bottomLeft())
        g.setColorAt(0, QColor(top))
        g.setColorAt(1, QColor(bottom))
        p.setBrush(g)
        p.drawEllipse(rect)
        glyphs.device(p, kind, rect.adjusted(rect.width() * 0.18, rect.height() * 0.18,
                                             -rect.width() * 0.18, -rect.height() * 0.18), QColor("white"))
    if hover and not highlight:
        p.setBrush(QColor(255, 255, 255, 40))
        p.drawEllipse(rect)
    p.restore()


class OpaqueScroll(QScrollArea):
    """Área de rolagem cujo conteúdo pinta o próprio fundo.

    No Plasma com Kvantum, áreas de rolagem transparentes deixam restos de
    pintura antiga; aqui o viewport e o conteúdo são sempre opacos.
    """

    def __init__(self, content, role="window", parent=None):
        super().__init__(parent)
        self.setWidgetResizable(True)
        self.setFrameShape(QFrame.NoFrame)
        self.setHorizontalScrollBarPolicy(Qt.ScrollBarAlwaysOff)
        self.role = role
        self.viewport().setAutoFillBackground(True)
        self.setWidget(content)
        self.restyle()

    def restyle(self):
        pal = theme.current()
        vp = self.viewport()
        palette = vp.palette()
        palette.setColor(vp.backgroundRole(), getattr(pal, self.role))
        vp.setPalette(palette)


def hbox(*widgets, spacing=8, margins=(0, 0, 0, 0)):
    lay = QHBoxLayout()
    lay.setSpacing(spacing)
    lay.setContentsMargins(*margins)
    for w in widgets:
        if w is None:
            lay.addStretch(1)
        elif isinstance(w, int):
            lay.addSpacing(w)
        else:
            lay.addWidget(w)
    return lay
