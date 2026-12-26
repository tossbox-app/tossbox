"""Desenhos simples (tipo de aparelho, botões da barra), feitos com QPainter.

Desenhados aqui, e não tirados do tema de ícones do sistema, para ficarem
iguais em qualquer área de trabalho.
"""

import math

from PyQt5.QtCore import QPointF, QRectF, Qt
from PyQt5.QtGui import QPainterPath, QPen


def _pen(color, w):
    pen = QPen(color, w)
    pen.setCapStyle(Qt.RoundCap)
    pen.setJoinStyle(Qt.RoundJoin)
    return pen


def device(p, kind, rect, color):
    """Desenha o tipo de aparelho dentro de rect (traço na cor dada)."""
    p.save()
    s = min(rect.width(), rect.height())
    w = max(1.4, s * 0.075)
    p.setPen(_pen(color, w))
    p.setBrush(Qt.NoBrush)
    cx, cy = rect.center().x(), rect.center().y()
    if kind == "mobile":
        r = QRectF(cx - s * 0.20, cy - s * 0.34, s * 0.40, s * 0.68)
        p.drawRoundedRect(r, s * 0.07, s * 0.07)
        p.drawLine(QPointF(cx - s * 0.05, r.bottom() - s * 0.08), QPointF(cx + s * 0.05, r.bottom() - s * 0.08))
    elif kind == "web":
        r = s * 0.32
        p.drawEllipse(QPointF(cx, cy), r, r)
        p.drawEllipse(QPointF(cx, cy), r * 0.45, r)
        p.drawLine(QPointF(cx - r, cy), QPointF(cx + r, cy))
    elif kind == "server":
        for i in range(2):
            top = cy - s * 0.30 + i * s * 0.32
            box = QRectF(cx - s * 0.32, top, s * 0.64, s * 0.26)
            p.drawRoundedRect(box, s * 0.05, s * 0.05)
            p.drawPoint(QPointF(box.right() - s * 0.10, box.center().y()))
    elif kind == "headless":
        box = QRectF(cx - s * 0.34, cy - s * 0.26, s * 0.68, s * 0.52)
        p.drawRoundedRect(box, s * 0.06, s * 0.06)
        path = QPainterPath()
        path.moveTo(box.left() + s * 0.12, cy - s * 0.08)
        path.lineTo(box.left() + s * 0.22, cy + s * 0.01)
        path.lineTo(box.left() + s * 0.12, cy + s * 0.10)
        p.drawPath(path)
        p.drawLine(QPointF(cx, cy + s * 0.10), QPointF(cx + s * 0.16, cy + s * 0.10))
    else:  # desktop / notebook
        screen = QRectF(cx - s * 0.30, cy - s * 0.26, s * 0.60, s * 0.38)
        p.drawRoundedRect(screen, s * 0.04, s * 0.04)
        base = QPainterPath()
        base.moveTo(cx - s * 0.40, cy + s * 0.20)
        base.lineTo(cx + s * 0.40, cy + s * 0.20)
        p.drawPath(base)
    p.restore()


def tool(p, name, rect, color):
    """Glifos da barra de ferramentas."""
    p.save()
    s = min(rect.width(), rect.height())
    p.setPen(_pen(color, max(1.5, s * 0.085)))
    p.setBrush(Qt.NoBrush)
    cx, cy = rect.center().x(), rect.center().y()
    r = s * 0.32
    if name == "refresh":
        box = QRectF(cx - r, cy - r, 2 * r, 2 * r)
        p.drawArc(box, 60 * 16, 290 * 16)
        # ponta da seta no fim do arco
        a = math.radians(60)
        tip = QPointF(cx + r * math.cos(a), cy - r * math.sin(a))
        p.drawLine(tip, tip + QPointF(-s * 0.16, -s * 0.02))
        p.drawLine(tip, tip + QPointF(-s * 0.02, s * 0.15))
    elif name == "history":
        p.drawEllipse(QPointF(cx, cy), r, r)
        p.drawLine(QPointF(cx, cy), QPointF(cx, cy - r * 0.6))
        p.drawLine(QPointF(cx, cy), QPointF(cx + r * 0.45, cy + r * 0.25))
    elif name == "settings":
        # engrenagem: contorno com 8 dentes e furo no meio
        path = QPainterPath()
        teeth = 8
        ro, ri = r * 1.05, r * 0.78
        for i in range(teeth * 4):
            a = (i / (teeth * 4.0)) * 2 * math.pi
            rad = ro if (i % 4) in (1, 2) else ri
            pt = QPointF(cx + rad * math.cos(a), cy + rad * math.sin(a))
            if i == 0:
                path.moveTo(pt)
            else:
                path.lineTo(pt)
        path.closeSubpath()
        p.drawPath(path)
        p.drawEllipse(QPointF(cx, cy), r * 0.32, r * 0.32)
    elif name == "close":
        d = s * 0.18
        p.drawLine(QPointF(cx - d, cy - d), QPointF(cx + d, cy + d))
        p.drawLine(QPointF(cx + d, cy - d), QPointF(cx - d, cy + d))
    elif name == "folder":
        path = QPainterPath()
        path.moveTo(cx - r, cy + r * 0.7)
        path.lineTo(cx - r, cy - r * 0.7)
        path.lineTo(cx - r * 0.25, cy - r * 0.7)
        path.lineTo(cx, cy - r * 0.4)
        path.lineTo(cx + r, cy - r * 0.4)
        path.lineTo(cx + r, cy + r * 0.7)
        path.closeSubpath()
        p.drawPath(path)
    elif name == "send":
        path = QPainterPath()
        path.moveTo(cx, cy - r)
        path.lineTo(cx, cy + r)
        p.drawPath(path)
        p.drawLine(QPointF(cx, cy - r), QPointF(cx - r * 0.6, cy - r * 0.4))
        p.drawLine(QPointF(cx, cy - r), QPointF(cx + r * 0.6, cy - r * 0.4))
    elif name in ("arrow-up", "arrow-down"):
        sign = -1 if name == "arrow-up" else 1
        p.drawLine(QPointF(cx, cy - sign * r), QPointF(cx, cy + sign * r))
        p.drawLine(QPointF(cx, cy + sign * r), QPointF(cx - r * 0.55, cy + sign * r * 0.45))
        p.drawLine(QPointF(cx, cy + sign * r), QPointF(cx + r * 0.55, cy + sign * r * 0.45))
    elif name == "text":
        for i, frac in enumerate((1.0, 1.0, 0.6)):
            y = cy - r * 0.6 + i * r * 0.6
            p.drawLine(QPointF(cx - r, y), QPointF(cx - r + 2 * r * frac, y))
    elif name == "star":
        path = QPainterPath()
        for i in range(10):
            a = -math.pi / 2 + i * math.pi / 5
            rr = r if i % 2 == 0 else r * 0.45
            pt = QPointF(cx + rr * math.cos(a), cy + rr * math.sin(a))
            if i == 0:
                path.moveTo(pt)
            else:
                path.lineTo(pt)
        path.closeSubpath()
        p.setBrush(color)
        p.drawPath(path)
    elif name == "chevron-down":
        d = s * 0.14
        p.drawLine(QPointF(cx - d, cy - d * 0.5), QPointF(cx, cy + d * 0.5))
        p.drawLine(QPointF(cx, cy + d * 0.5), QPointF(cx + d, cy - d * 0.5))
    p.restore()
