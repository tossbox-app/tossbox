"""Sobre o Tossbox: versão, licença, endereço do projeto e créditos."""

from PyQt5.QtCore import Qt, QUrl
from PyQt5.QtGui import QDesktopServices, QFont
from PyQt5.QtWidgets import QLabel

from .. import VERSION, paths
from ..i18n import tr
from ..widgets.common import Button, Label
from .base import BaseDialog

PROJECT_URL = "https://github.com/tossbox-app/tossbox"
LICENSE_URL = PROJECT_URL + "/blob/main/LICENSE"


class AboutDialog(BaseDialog):
    def __init__(self, icon_theme="azul", parent=None):
        super().__init__(tr("about.title"), parent)
        self.lay.setSpacing(6)
        icon = QLabel()
        icon.setPixmap(paths.pixmap(icon_theme, 96).scaled(96, 96, Qt.KeepAspectRatio, Qt.SmoothTransformation))
        icon.setAlignment(Qt.AlignCenter)
        icon.setAttribute(Qt.WA_TranslucentBackground, True)
        self.lay.addWidget(icon)
        for w in (Label(tr("app.name"), 20, QFont.Bold), Label(tr("about.version", version=VERSION), 12, role="secondary"),
                  Label(tr("app.tagline"), 13)):
            w.setAlignment(Qt.AlignCenter)
            self.lay.addWidget(w)
        self.lay.addSpacing(8)
        credits = Label(tr("about.credits"), 11, role="secondary", wrap=True)
        credits.setAlignment(Qt.AlignCenter)
        self.lay.addWidget(credits)
        lic = Label(tr("about.license"), 11, role="tertiary", wrap=True)
        lic.setAlignment(Qt.AlignCenter)
        self.lay.addWidget(lic)
        site = Button(tr("about.site"), "secondary")
        site.clicked.connect(lambda: QDesktopServices.openUrl(QUrl(PROJECT_URL)))
        license_b = Button(tr("about.license_button"), "secondary")
        license_b.clicked.connect(lambda: QDesktopServices.openUrl(QUrl(LICENSE_URL)))
        close = Button(tr("tr.close"), "primary")
        close.clicked.connect(self.accept)
        self.button_row(site, license_b, close)
        self.set_default(close)
        self.setMinimumWidth(420)
