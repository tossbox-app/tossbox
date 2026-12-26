"""Ajustes: aplicados na hora, como nas Preferências do macOS."""

import os

from PyQt5.QtCore import QRectF, QSize, Qt, QTimer, pyqtSignal
from PyQt5.QtGui import QColor, QFont, QIntValidator, QPainter, QPen
from PyQt5.QtWidgets import QFileDialog, QHBoxLayout, QLineEdit, QVBoxLayout, QWidget

from .. import autostart, paths, theme
from ..i18n import tr
from ..model import elide_middle, resolve_icon_theme, short_fingerprint
from ..widgets.common import Button, Card, Label, OpaqueScroll, Segmented, Separator, Switch
from .base import BaseDialog

ICON_THEMES = ["auto", "azul", "laranja", "verde", "roxo", "rosa", "grafite", "claro", "mono"]


class IconPicker(QWidget):
    changed = pyqtSignal(str)

    def __init__(self, parent=None):
        super().__init__(parent)
        self.value = "auto"
        self.setFixedHeight(40)
        self.setMinimumWidth(len(ICON_THEMES) * 38)
        self.setCursor(Qt.PointingHandCursor)
        self.setMouseTracking(True)

    def sizeHint(self):
        return QSize(len(ICON_THEMES) * 38, 40)

    def _rect(self, i):
        return QRectF(4 + i * 38, 4, 32, 32)

    def set_value(self, v):
        self.value = v
        self.update()

    def mouseMoveEvent(self, e):
        for i, t in enumerate(ICON_THEMES):
            if self._rect(i).contains(e.pos()):
                self.setToolTip(tr("icon." + t))
                return

    def mousePressEvent(self, e):
        for i, t in enumerate(ICON_THEMES):
            if self._rect(i).contains(e.pos()) and t != self.value:
                self.value = t
                self.update()
                self.changed.emit(t)

    def paintEvent(self, e):
        p = QPainter(self)
        p.setRenderHint(QPainter.Antialiasing)
        p.setRenderHint(QPainter.SmoothPixmapTransform)
        pal = theme.current()
        p.fillRect(self.rect(), pal.card)
        for i, t in enumerate(ICON_THEMES):
            r = self._rect(i)
            folder = resolve_icon_theme(t, pal.dark)
            pm = paths.pixmap(folder, 64)
            if t == "mono":
                p.setPen(Qt.NoPen)
                p.setBrush(QColor("#2C2C2F") if pal.dark else QColor("#E4E4E8"))
                p.drawRoundedRect(r, 8, 8)
            if not pm.isNull():
                p.drawPixmap(r.toRect(), pm)
            if t == "auto":
                p.setPen(Qt.NoPen)
                p.setBrush(pal.accent)
                badge = QRectF(r.right() - 12, r.bottom() - 12, 14, 14)
                p.drawEllipse(badge)
                p.setPen(QColor("white"))
                p.setFont(theme.font(9, QFont.Bold))
                p.drawText(badge, Qt.AlignCenter, "A")
            if t == self.value:
                p.setPen(QPen(pal.accent, 2))
                p.setBrush(Qt.NoBrush)
                p.drawRoundedRect(r.adjusted(-3, -3, 3, 3), 10, 10)


class Row(QWidget):
    """Linha de ajuste: rótulo (e dica) à esquerda, controle à direita."""

    def __init__(self, label, control=None, hint=None, parent=None):
        super().__init__(parent)
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        lay = QHBoxLayout(self)
        lay.setContentsMargins(0, 4, 0, 4)
        lay.setSpacing(14)
        col = QVBoxLayout()
        col.setSpacing(2)
        self.label = Label(label, 13)
        col.addWidget(self.label)
        self.hint = None
        if hint:
            self.hint = Label(hint, 11, role="secondary", wrap=True)
            col.addWidget(self.hint)
        lay.addLayout(col, 1)
        if control is not None:
            lay.addWidget(control, 0, Qt.AlignRight | Qt.AlignVCenter)

    def paintEvent(self, e):
        QPainter(self).fillRect(self.rect(), theme.current().card)


def section(title):
    lbl = Label(title, 12, QFont.DemiBold, role="secondary")
    lbl.setContentsMargins(6, 10, 0, 0)
    return lbl


class SettingsContent(QWidget):
    def __init__(self, dlg):
        super().__init__()
        self.setAttribute(Qt.WA_OpaquePaintEvent, True)
        self.lay = QVBoxLayout(self)
        self.lay.setContentsMargins(0, 0, 8, 0)
        self.lay.setSpacing(6)

    def paintEvent(self, e):
        QPainter(self).fillRect(self.rect(), theme.current().window)


class SettingsDialog(BaseDialog):
    def __init__(self, client, state, parent=None):
        super().__init__(tr("set.title"), parent)
        self.client = client
        self.state = state
        self._loading = True
        cfg = state.config or client.config()
        self.cfg = cfg
        head = QHBoxLayout()
        head.addWidget(Label(tr("set.title"), 20, QFont.Bold))
        head.addStretch(1)
        self.feedback = Label("", 12, role="secondary")
        head.addWidget(self.feedback)
        self.lay.addLayout(head)

        content = SettingsContent(self)
        c = content.lay

        # Este aparelho
        c.addWidget(section(tr("set.device")))
        card = Card()
        self.name = QLineEdit(cfg["device"]["name"])
        self.name.setMaxLength(64)
        self.name.setFont(theme.font(13))
        self.name.setMinimumWidth(230)
        self.name.editingFinished.connect(self._save_name)
        card.lay.addWidget(Row(tr("set.name"), self.name, tr("set.name_hint")))
        fp = (state.status or {}).get("fingerprint") or ""
        card.lay.addWidget(Label(tr("set.fingerprint", fp=short_fingerprint(fp)), 11, role="tertiary", selectable=True))
        c.addWidget(card)

        # Recebimento
        c.addWidget(section(tr("set.receive")))
        card = Card()
        folder_box = QWidget()
        fl = QHBoxLayout(folder_box)
        fl.setContentsMargins(0, 0, 0, 0)
        fl.setSpacing(8)
        self.folder = Label(elide_middle(cfg["receive"]["folder"], 34), 12, role="secondary")
        self.folder.setToolTip(cfg["receive"]["folder"])
        self.folder.setMaximumWidth(240)
        choose = Button(tr("set.choose"), "secondary")
        choose.clicked.connect(self._choose_folder)
        fl.addWidget(self.folder)
        fl.addWidget(choose)
        card.lay.addWidget(Row(tr("set.folder"), folder_box))
        card.lay.addWidget(Separator())
        self.who = Segmented([("everyone", tr("set.who.everyone")), ("paired", tr("set.who.paired")),
                              ("nobody", tr("set.who.nobody"))])
        self.who.set_value(cfg["receive"]["who_can_send"])
        self.who.changed.connect(self._save_who)
        self.who_row = Row(tr("set.who"), self.who, tr("set.who_hint.paired"))
        self.who_row.hint.setVisible(self.who.value == "paired")
        card.lay.addWidget(self.who_row)
        card.lay.addWidget(Separator())
        self.auto = Switch()
        self.auto.setChecked(cfg["receive"]["auto_accept"])
        self.auto.toggled.connect(lambda v: self._save({"receive": {"auto_accept": v}}))
        card.lay.addWidget(Row(tr("set.auto_accept"), self.auto))
        card.lay.addWidget(Separator())
        pin_box = QWidget()
        pl = QHBoxLayout(pin_box)
        pl.setContentsMargins(0, 0, 0, 0)
        pl.setSpacing(10)
        self.pin = QLineEdit(cfg["receive"].get("pin") or "")
        self.pin.setPlaceholderText(tr("set.pin_placeholder"))
        self.pin.setMaxLength(32)
        self.pin.setFont(theme.font(13))
        self.pin.setFixedWidth(110)
        self.pin.editingFinished.connect(self._save_pin)
        self.pin_on = Switch()
        self.pin_on.setChecked(bool(cfg["receive"].get("pin")))
        self.pin.setEnabled(self.pin_on.isChecked())
        self.pin_on.toggled.connect(self._pin_toggled)
        pl.addWidget(self.pin)
        pl.addWidget(self.pin_on)
        card.lay.addWidget(Row(tr("set.pin"), pin_box))
        c.addWidget(card)

        # Favoritos
        c.addWidget(section(tr("set.favorites")))
        self.fav_card = Card()
        c.addWidget(self.fav_card)
        self._fill_favorites()

        # Aparência
        c.addWidget(section(tr("set.appearance")))
        card = Card()
        self.appearance = Segmented([("auto", tr("set.theme.auto")), ("light", tr("set.theme.light")),
                                     ("dark", tr("set.theme.dark"))])
        self.appearance.set_value(cfg["interface"]["appearance"])
        self.appearance.changed.connect(lambda v: self._save({"interface": {"appearance": v}}))
        card.lay.addWidget(Row(tr("set.theme"), self.appearance))
        card.lay.addWidget(Separator())
        self.icons = IconPicker()
        self.icons.set_value(cfg["interface"]["icon_theme"])
        self.icons.changed.connect(lambda v: self._save({"interface": {"icon_theme": v}}))
        card.lay.addWidget(Row(tr("set.icon"), self.icons))
        card.lay.addWidget(Separator())
        self.language = Segmented([("pt-BR", "Português"), ("en", "English")])
        self.language.set_value(cfg["interface"]["language"])
        self.language.changed.connect(lambda v: self._save({"interface": {"language": v}}))
        card.lay.addWidget(Row(tr("set.language"), self.language, tr("set.language_hint")))
        c.addWidget(card)

        # Geral e rede
        c.addWidget(section(tr("set.general")))
        card = Card()
        self.autostart = Switch()
        self.autostart.setChecked(cfg["interface"]["autostart"])
        self.autostart.toggled.connect(self._save_autostart)
        card.lay.addWidget(Row(tr("set.autostart"), self.autostart))
        card.lay.addWidget(Separator())
        self.localsend = Switch()
        self.localsend.setChecked(cfg["network"]["localsend"])
        self.localsend.toggled.connect(lambda v: self._save({"network": {"localsend": v}}))
        card.lay.addWidget(Row(tr("set.localsend"), self.localsend, tr("set.localsend_hint")))
        card.lay.addWidget(Separator())
        self.port = QLineEdit(str(cfg["network"]["port"]))
        self.port.setValidator(QIntValidator(1024, 65535))
        self.port.setFixedWidth(90)
        self.port.setFont(theme.font(13))
        self.port.setAlignment(Qt.AlignRight)
        self.port.editingFinished.connect(self._save_port)
        card.lay.addWidget(Row(tr("set.port"), self.port))
        c.addWidget(card)

        # Servidor Tossbox (aparelhos em redes diferentes)
        c.addWidget(section(tr("set.server")))
        card = Card()
        self.srv_on = Switch()
        self.srv_on.setChecked(bool(cfg["server"]["enabled"]))
        self.srv_on.toggled.connect(self._server_toggled)
        card.lay.addWidget(Row(tr("set.server_on"), self.srv_on, tr("set.server_hint")))
        card.lay.addWidget(Separator())
        self.srv_addr = QLineEdit(cfg["server"]["address"])
        self.srv_addr.setPlaceholderText("https://share.example.com")
        self.srv_addr.setMinimumWidth(230)
        self.srv_addr.setFont(theme.font(13))
        self.srv_addr.editingFinished.connect(self._save_server_address)
        card.lay.addWidget(Row(tr("set.server_address"), self.srv_addr))
        card.lay.addWidget(Separator())
        self.srv_state = Label("", 12, role="secondary", wrap=True)
        card.lay.addWidget(Row(tr("srv.state"), self.srv_state))
        # convite: só enquanto este aparelho não é membro
        self.invite_box = QWidget()
        il = QHBoxLayout(self.invite_box)
        il.setContentsMargins(0, 0, 0, 0)
        il.setSpacing(8)
        self.invite = QLineEdit()
        self.invite.setPlaceholderText("ABCD-EFGH")
        self.invite.setFixedWidth(130)
        self.invite.setFont(theme.font(13))
        join = Button(tr("srv.join"), "secondary")
        join.clicked.connect(self._join)
        self.invite.returnPressed.connect(self._join)
        il.addWidget(self.invite)
        il.addWidget(join)
        self.invite_row = Row(tr("srv.invite"), self.invite_box, tr("srv.invite_hint"))
        card.lay.addWidget(self.invite_row)
        card.lay.addWidget(Separator())
        pair_box = QWidget()
        pl2 = QHBoxLayout(pair_box)
        pl2.setContentsMargins(0, 0, 0, 0)
        pl2.setSpacing(8)
        self.show_code = Button(tr("srv.show_code"), "secondary")
        self.show_code.clicked.connect(self._show_code)
        self.enter_code = Button(tr("srv.enter_code"), "secondary")
        self.enter_code.clicked.connect(self._enter_code)
        pl2.addWidget(self.show_code)
        pl2.addWidget(self.enter_code)
        card.lay.addWidget(Row(tr("srv.pair"), pair_box, tr("srv.pair_hint")))
        c.addWidget(card)
        c.addWidget(section(tr("srv.paired")))
        self.paired_card = Card()
        c.addWidget(self.paired_card)
        self.code_dlg = None
        self.server = {}
        self.refresh_server(state.server or {})
        c.addStretch(1)

        self.scroll = OpaqueScroll(content)
        self.lay.addWidget(self.scroll, 1)
        about = Button(tr("tray.about"), "plain")
        about.clicked.connect(self._about)
        close = Button(tr("tr.close"), "primary")
        close.clicked.connect(self.accept)
        row = self.button_row(close)
        row.insertWidget(0, about)
        self.resize(600, 680)
        self._loading = False

    # servidor
    def refresh_server(self, st=None):
        if st is not None:
            self.server = st or {}
        st = self.server
        enabled = bool(self.cfg["server"]["enabled"])
        state = st.get("state") or "off"
        connected = enabled and state == "connected"
        member = bool(st.get("member"))
        if not enabled:
            text = tr("srv.off")
        elif state == "connected":
            text = tr("srv.connected_member") if member else tr("srv.connected_guest")
        elif state == "connecting":
            text = tr("srv.connecting")
        else:
            text = tr("srv.disconnected")
        err = st.get("error") or ""
        if err and not (connected and member):
            text += " · " + err
        self.srv_state.setText(text)
        self.invite_row.setVisible(enabled and not member)
        self.show_code.setEnabled(connected and member)
        self.enter_code.setEnabled(connected)
        self._fill_paired(st.get("paired") or [])

    def _fill_paired(self, peers):
        lay = self.paired_card.lay
        while lay.count():
            it = lay.takeAt(0)
            if it.widget():
                it.widget().deleteLater()
        if not peers:
            lay.addWidget(Label(tr("srv.paired_empty"), 12, role="secondary", wrap=True))
            return
        for i, p in enumerate(peers):
            if i:
                lay.addWidget(Separator())
            remove = Button(tr("set.remove"), "plain")
            remove.clicked.connect(lambda _=False, pid=p.get("id"): self._unpair(pid))
            hint = tr("srv.online") if p.get("online") else tr("srv.offline")
            lay.addWidget(Row(p.get("name") or "?", remove, hint))

    def _unpair(self, pid):
        try:
            self.client.unpair(pid)
        except Exception as e:  # noqa: BLE001
            self._flash(tr("set.error", error=getattr(e, "message", None) or e), error=True)

    def _server_toggled(self, on):
        addr = self.srv_addr.text().strip()
        if on and not addr:
            self.srv_addr.setFocus()
            self._flash(tr("srv.need_address"), error=True)
            self.srv_on.blockSignals(True)
            self.srv_on.setChecked(False)
            self.srv_on.blockSignals(False)
            return
        self._save({"server": {"enabled": on, "address": addr}})
        self.refresh_server()

    def _save_server_address(self):
        addr = self.srv_addr.text().strip()
        if addr != self.cfg["server"]["address"]:
            if not self._save({"server": {"address": addr}}):
                self.srv_addr.setText(self.cfg["server"]["address"])
            self.refresh_server()

    def _join(self):
        addr = self.srv_addr.text().strip()
        if not addr:
            self._flash(tr("srv.need_address"), error=True)
            return
        try:
            self.client.server_join(addr, self.invite.text().strip())
            self.cfg = self.client.config()
            self.state.config = self.cfg
            self.srv_on.blockSignals(True)
            self.srv_on.setChecked(True)
            self.srv_on.blockSignals(False)
            self.invite.clear()
            self._flash(tr("srv.joining"))
        except Exception as e:  # noqa: BLE001
            self._flash(tr("set.error", error=getattr(e, "message", None) or e), error=True)

    def _show_code(self):
        from .pair import ShowCodeDialog
        self.code_dlg = ShowCodeDialog(self.client, self)
        self.code_dlg.finished.connect(lambda _=0: setattr(self, "code_dlg", None))
        self.code_dlg.show()

    def _enter_code(self):
        from .pair import EnterCodeDialog
        EnterCodeDialog(self.client, self).exec_()

    def paired(self, peer):
        if self.code_dlg is not None:
            self.code_dlg.paired(peer)

    def _about(self):
        from .about import AboutDialog
        theme_name = resolve_icon_theme(self.cfg["interface"]["icon_theme"], theme.current().dark).replace("mono", "azul")
        AboutDialog(theme_name, self).exec_()

    # favoritos
    def _fill_favorites(self):
        lay = self.fav_card.lay
        while lay.count():
            it = lay.takeAt(0)
            if it.widget():
                it.widget().deleteLater()
        favs = self.state.favorites or {}
        if not favs:
            lay.addWidget(Label(tr("set.favorites_empty"), 12, role="secondary", wrap=True))
            return
        first = True
        for fp, p in sorted(favs.items(), key=lambda kv: (kv[1].get("alias") or "").lower()):
            if not first:
                lay.addWidget(Separator())
            first = False
            remove = Button(tr("set.remove"), "plain")
            remove.clicked.connect(lambda _=False, fp=fp: self._remove_fav(fp))
            hint = short_fingerprint(fp)
            if p.get("auto_accept"):
                hint += " · " + tr("set.auto")
            lay.addWidget(Row(p.get("alias") or "?", remove, hint))

    def _remove_fav(self, fp):
        try:
            self.client.set_favorite(fp, False, False)
            self.state.favorites.pop(fp, None)
        except Exception as e:  # noqa: BLE001
            self._flash(tr("set.error", error=e), error=True)
        self._fill_favorites()

    def refresh_favorites(self):
        self._fill_favorites()

    # salvar
    def _flash(self, text, error=False):
        self.feedback.set_role("danger" if error else "secondary")
        self.feedback.setText(text)
        QTimer.singleShot(2500, lambda: self.feedback.setText(""))

    def _save(self, partial):
        if self._loading:
            return False
        try:
            self.cfg = self.client.update_config(partial)
            self.state.config = self.cfg
            self._flash(tr("set.saved"))
            return True
        except Exception as e:  # noqa: BLE001
            msg = getattr(e, "message", None) or str(e)
            self._flash(tr("set.error", error=msg), error=True)
            return False

    def _save_name(self):
        name = self.name.text().strip()
        if name and name != self.cfg["device"]["name"]:
            if not self._save({"device": {"name": name}}):
                self.name.setText(self.cfg["device"]["name"])

    def _save_who(self, v):
        self.who_row.hint.setVisible(v == "paired")
        self._save({"receive": {"who_can_send": v}})

    def _choose_folder(self):
        start = os.path.expanduser(self.cfg["receive"]["folder"])
        if not os.path.isdir(start):
            start = os.path.expanduser("~")
        d = QFileDialog.getExistingDirectory(self, tr("set.folder"), start)
        if d:
            home = os.path.expanduser("~")
            shown = "~" + d[len(home):] if d == home or d.startswith(home + os.sep) else d
            if self._save({"receive": {"folder": shown}}):
                self.folder.setText(elide_middle(shown, 34))
                self.folder.setToolTip(shown)

    def _pin_toggled(self, on):
        self.pin.setEnabled(on)
        if on:
            self.pin.setFocus()
            if self.pin.text().strip():
                self._save({"receive": {"pin": self.pin.text().strip()}})
        else:
            self._save({"receive": {"pin": ""}})

    def _save_pin(self):
        if self.pin_on.isChecked():
            self._save({"receive": {"pin": self.pin.text().strip()}})

    def _save_port(self):
        try:
            port = int(self.port.text())
        except ValueError:
            return
        if port != self.cfg["network"]["port"]:
            if not self._save({"network": {"port": port, "multicast_port": port}}):
                self.port.setText(str(self.cfg["network"]["port"]))

    def _save_autostart(self, on):
        try:
            autostart.set_enabled(on)
        except OSError as e:
            self._flash(tr("set.error", error=e), error=True)
            return
        self._save({"interface": {"autostart": on}})
