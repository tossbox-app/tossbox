"""Entrada de início automático (~/.config/autostart/tossbox.desktop)."""

import os
import shutil
import sys

ENTRY = """[Desktop Entry]
Type=Application
Name=Tossbox
Comment=Envie arquivos para aparelhos por perto
Comment[en]=Send files to nearby devices
Exec={exec} --hidden
Icon=tossbox
Terminal=false
Categories=Network;FileTransfer;
X-GNOME-Autostart-enabled=true
"""


def path():
    x = os.environ.get("XDG_CONFIG_HOME")
    base = x if x and os.path.isabs(x) else os.path.expanduser("~/.config")
    return os.path.join(base, "autostart", "tossbox.desktop")


def launcher():
    """Comando que abre o Tossbox (o instalado, se houver)."""
    exe = shutil.which("tossbox")
    if exe:
        return exe
    return "%s -m tossbox" % sys.executable


def is_enabled():
    return os.path.exists(path())


def set_enabled(on):
    p = path()
    if on:
        os.makedirs(os.path.dirname(p), exist_ok=True)
        with open(p, "w") as f:
            f.write(ENTRY.format(exec=launcher()))
    elif os.path.exists(p):
        os.remove(p)
