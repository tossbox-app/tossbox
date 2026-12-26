"""Onde ficam os ícones da marca (na pasta do projeto ou instalados)."""

import os

from PyQt5.QtGui import QIcon, QPixmap

_HERE = os.path.dirname(os.path.abspath(__file__))
SIZES = (16, 24, 32, 48, 64, 128, 256, 512)


def icons_dir():
    env = os.environ.get("TOSSBOX_ICONS")
    candidates = [env] if env else []
    candidates += [
        os.path.join(_HERE, "..", "..", "brand", "icons"),      # pasta do projeto
        os.path.join(_HERE, "..", "..", "icons"),               # ~/.local/lib/tossbox/icons
        os.path.expanduser("~/.local/share/tossbox/icons"),
    ]
    for c in candidates:
        if c and os.path.isdir(os.path.join(c, "azul")):
            return os.path.normpath(c)
    return None


def icon_file(theme, size):
    d = icons_dir()
    if not d:
        return None
    p = os.path.join(d, theme, "tossbox-%s-%d.png" % (theme, size))
    return p if os.path.exists(p) else None


def app_icon(theme="azul"):
    icon = QIcon()
    for s in SIZES:
        p = icon_file(theme, s)
        if p:
            icon.addFile(p)
    if icon.isNull():
        icon = QIcon.fromTheme("tossbox")
    return icon


def pixmap(theme, size):
    """Pixmap nítido do ícone no tamanho pedido (escolhe o PNG maior mais próximo)."""
    for s in SIZES:
        if s >= size:
            p = icon_file(theme, s)
            if p:
                return QPixmap(p)
    p = icon_file(theme, 512)
    return QPixmap(p) if p else QPixmap()
