"""Cores, fontes e estilo, claros e escuros, no espírito do macOS.

Todas as superfícies do Tossbox são pintadas por ele mesmo (fundo opaco),
para não depender de como o tema do sistema (ex.: Kvantum) desenha
áreas de rolagem e caixas.
"""

from PyQt5.QtGui import QColor, QFont, QFontDatabase, QPalette
from PyQt5.QtWidgets import QApplication

from .model import is_dark_color

ACCENT = "#2F7BF6"


class Palette:
    def __init__(self, dark):
        self.dark = dark
        if dark:
            self.window = QColor("#1E1E20")
            self.toolbar = QColor("#2A2A2D")
            self.card = QColor("#2C2C2F")
            self.card_hover = QColor("#353539")
            self.field = QColor("#1B1B1D")
            self.text = QColor("#F2F2F4")
            self.secondary = QColor("#A1A1A8")
            self.tertiary = QColor("#6E6E76")
            self.separator = QColor(255, 255, 255, 28)
            self.border = QColor(255, 255, 255, 34)
            self.ring = QColor(255, 255, 255, 22)
            self.shadow = QColor(0, 0, 0, 110)
            self.accent = QColor("#3D8BFF")
            self.danger = QColor("#FF6B5E")
            self.success = QColor("#3DD68C")
            self.track = QColor(255, 255, 255, 30)
        else:
            self.window = QColor("#F5F5F7")
            self.toolbar = QColor("#ECECEF")
            self.card = QColor("#FFFFFF")
            self.card_hover = QColor("#F2F4F8")
            self.field = QColor("#FFFFFF")
            self.text = QColor("#1D1D1F")
            self.secondary = QColor("#6E6E73")
            self.tertiary = QColor("#A1A1A6")
            self.separator = QColor(0, 0, 0, 22)
            self.border = QColor(0, 0, 0, 30)
            self.ring = QColor(0, 0, 0, 16)
            self.shadow = QColor(0, 0, 0, 38)
            self.accent = QColor(ACCENT)
            self.danger = QColor("#E0443A")
            self.success = QColor("#1E9E55")
            self.track = QColor(0, 0, 0, 22)

    def hex(self, c):
        return c.name(QColor.HexArgb) if c.alpha() < 255 else c.name()

    def rgba(self, c):
        return "rgba(%d,%d,%d,%.3f)" % (c.red(), c.green(), c.blue(), c.alphaF())


def system_is_dark(app=None):
    app = app or QApplication.instance()
    if app is None:
        return False
    c = app.palette().color(QPalette.Window)
    return is_dark_color(c.red(), c.green(), c.blue())


def resolve_dark(appearance, app=None):
    if appearance == "dark":
        return True
    if appearance == "light":
        return False
    return system_is_dark(app)


def pick_font_family():
    fams = set(QFontDatabase().families())
    for f in ("Inter", "Inter Variable", "Inter Display"):
        if f in fams:
            return f
    return QApplication.font().family()


def font(px, weight=QFont.Normal, family=None):
    f = QFont(family or _family[0])
    f.setPixelSize(int(px))
    f.setWeight(weight)
    f.setHintingPreference(QFont.PreferNoHinting)
    return f


_family = [None]


def init_fonts():
    _family[0] = pick_font_family()


def stylesheet(p):
    """Estilo dos campos padrão do Qt (linhas de texto, rolagem, menus)."""
    return """
    QLineEdit, QPlainTextEdit, QTextBrowser {{
        background: {field}; color: {text};
        border: 1px solid {border}; border-radius: 7px;
        padding: 5px 8px; selection-background-color: {accent}; selection-color: white;
    }}
    QLineEdit:focus, QPlainTextEdit:focus {{ border: 2px solid {accent_soft}; padding: 4px 7px; }}
    QLineEdit:disabled {{ color: {tertiary}; background: {disabled}; }}
    QScrollArea, QScrollArea > QWidget > QWidget {{ background: transparent; border: none; }}
    QScrollBar:vertical {{ background: transparent; width: 10px; margin: 2px; }}
    QScrollBar::handle:vertical {{ background: {handle}; border-radius: 3px; min-height: 30px; margin: 0 2px; }}
    QScrollBar::handle:vertical:hover {{ background: {handle_hover}; }}
    QScrollBar::add-line, QScrollBar::sub-line {{ height: 0; width: 0; }}
    QScrollBar::add-page, QScrollBar::sub-page {{ background: transparent; }}
    QToolTip {{ background: {card}; color: {text}; border: 1px solid {border}; padding: 4px 6px; border-radius: 6px; }}
    """.format(
        field=p.hex(p.field), text=p.hex(p.text), border=p.rgba(p.border), accent=p.hex(p.accent),
        accent_soft=p.rgba(QColor(p.accent.red(), p.accent.green(), p.accent.blue(), 170)),
        tertiary=p.hex(p.tertiary), disabled=p.rgba(p.track), card=p.hex(p.card),
        handle=p.rgba(QColor(128, 128, 128, 110)), handle_hover=p.rgba(QColor(128, 128, 128, 170)),
    )


_current = [Palette(False)]


def current():
    """Paleta em uso (os widgets leem daqui ao pintar)."""
    return _current[0]


def set_current(p):
    _current[0] = p
