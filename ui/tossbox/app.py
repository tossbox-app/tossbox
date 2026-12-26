"""Aplicativo Tossbox para Linux: bandeja, janela e diálogos sobre o tossboxd."""

import json
import os
import sys
import time

from PyQt5.QtCore import QCoreApplication, QEvent, QObject, Qt, QTimer
from PyQt5.QtNetwork import QLocalServer, QLocalSocket
from PyQt5.QtWidgets import QAction, QApplication, QFileDialog, QMenu, QMessageBox, QSystemTrayIcon

from . import VERSION, api, paths, theme
from .dialogs.about import AboutDialog
from .dialogs.history import HistoryDialog
from .dialogs.send import SendPicker
from .dialogs.settings import SettingsDialog
from .dialogs.simple import MessageDialog, PinDialog, RequestDialog, SendTextDialog, show_in_folder
from .i18n import set_language, tr
from .mainwindow import MainWindow
from .model import AppState, count_files, elide_middle, format_size, resolve_icon_theme


class Controller(QObject):
    def __init__(self, app, client, hidden=False):
        super().__init__()
        self.app = app
        self.client = client
        self.state = AppState()
        self.requests = {}       # id -> RequestDialog
        self.pin_asked = set()   # envios que pararam pedindo PIN e já perguntamos
        self.pickers = []        # janelas "Enviar para…" abertas
        self.about_dlg = None
        self.dismissed = set()
        self.notified = set()
        self.settings_dlg = None
        self.history_dlg = None
        self._dark = None
        self._icon_key = None

        self.apply_theme(force=True)
        self.window = MainWindow(self)
        self.tray = None
        if QSystemTrayIcon.isSystemTrayAvailable():
            self.tray = QSystemTrayIcon(self)
            self.tray.activated.connect(self._tray_activated)
            self.tray.messageClicked.connect(self.show_window)
            self.tray.setToolTip(tr("app.name"))
            self._build_tray_menu()
        self.apply_icons()
        if self.tray:
            self.tray.show()

        self.stream = api.EventStream(client, self)
        self.stream.event.connect(self.on_event)
        self.stream.connected.connect(self.on_connected)
        self.stream.start()

        self.tick = QTimer(self)
        self.tick.setInterval(1000)
        self.tick.timeout.connect(self.update_strip)
        self.tick.start()
        app.installEventFilter(self)
        if not hidden or not self.tray:
            self.show_window()

    # ---- aparência ----
    def eventFilter(self, obj, ev):
        if obj is self.app and ev.type() == QEvent.ApplicationPaletteChange:
            QTimer.singleShot(0, self.apply_theme)
        return False

    def apply_theme(self, force=False):
        appearance = ((self.state.config or {}).get("interface") or {}).get("appearance", "auto")
        dark = theme.resolve_dark(appearance, self.app)
        if dark == self._dark and not force:
            return
        self._dark = dark
        pal = theme.Palette(dark)
        theme.set_current(pal)
        self.app.setStyleSheet(theme.stylesheet(pal))
        for w in self.app.allWidgets():
            if hasattr(w, "restyle"):
                w.restyle()
            w.update()
        self.apply_icons()

    def icon_theme(self):
        return ((self.state.config or {}).get("interface") or {}).get("icon_theme", "auto")

    def apply_icons(self):
        t = self.icon_theme()
        win_theme = resolve_icon_theme(t, self._dark)
        if win_theme.startswith("mono"):
            win_theme = "grafite" if self._dark else "azul"
        icon = paths.app_icon(win_theme)
        self.app.setWindowIcon(icon)
        if hasattr(self, "window"):
            self.window.setWindowIcon(icon)
            self.window.radar.set_own(self.own_name(), paths.pixmap(win_theme, 128))
        if getattr(self, "tray", None):
            self.tray.setIcon(paths.app_icon(resolve_icon_theme(t, self._dark, for_tray=True)))

    # ---- janela e bandeja ----
    def has_tray(self):
        return self.tray is not None

    def show_window(self):
        self.window.show()
        self.window.raise_()
        self.window.activateWindow()

    def _tray_activated(self, reason):
        if reason in (QSystemTrayIcon.Trigger, QSystemTrayIcon.DoubleClick):
            if self.window.isVisible() and self.window.isActiveWindow():
                self.window.hide()
            else:
                self.show_window()

    def _build_tray_menu(self):
        m = QMenu()
        a = m.addAction(tr("tray.open"))
        a.triggered.connect(self.show_window)
        self.tray_send = m.addMenu(tr("tray.send"))
        self.tray_send.aboutToShow.connect(self._fill_tray_send)
        a = m.addAction(tr("main.history"))
        a.triggered.connect(self.open_history)
        a = m.addAction(tr("main.settings") + "…")
        a.triggered.connect(self.open_settings)
        m.addSeparator()
        self.tray_receiving = QAction(tr("tray.receiving"), m, checkable=True)
        self.tray_receiving.toggled.connect(self.set_receiving)
        m.addAction(self.tray_receiving)
        m.aboutToShow.connect(self._sync_tray)
        a = m.addAction(tr("tray.about"))
        a.triggered.connect(self.open_about)
        m.addSeparator()
        a = m.addAction(tr("tray.quit"))
        a.triggered.connect(self.quit)
        self.tray_menu = m
        self.tray.setContextMenu(m)

    def receiving(self):
        return ((self.state.config or {}).get("receive") or {}).get("who_can_send", "everyone") != "nobody"

    def _sync_tray(self):
        self.tray_receiving.blockSignals(True)
        self.tray_receiving.setChecked(self.receiving())
        self.tray_receiving.blockSignals(False)

    def set_receiving(self, on):
        try:
            self.client.set_receiving(on)
        except Exception:
            pass

    def open_about(self):
        if self.about_dlg is None:
            self.about_dlg = AboutDialog(resolve_icon_theme(self.icon_theme(), self._dark).replace("mono", "azul"),
                                         self.window if self.window.isVisible() else None)
        self.about_dlg.show()
        self.about_dlg.raise_()
        self.about_dlg.activateWindow()

    def _fill_tray_send(self):
        self.tray_send.clear()
        if not self.state.devices:
            a = self.tray_send.addAction(tr("main.no_devices"))
            a.setEnabled(False)
            return
        for d in self.state.devices:
            a = self.tray_send.addAction(d.get("alias") or "?")
            a.triggered.connect(lambda _=False, fp=d["fingerprint"]: self.send_files(fp))

    def notify(self, title, text, key=None):
        if not self.tray or (key and key in self.notified):
            return
        if key:
            self.notified.add(key)
        if self.window.isVisible() and self.window.isActiveWindow():
            return
        self.tray.showMessage(title, text, paths.app_icon("azul"), 6000)

    def quit(self):
        self.stream.stop()
        self.client.quit()
        if self.tray:
            self.tray.hide()
        self.app.quit()

    # ---- eventos do núcleo ----
    def on_connected(self, ok):
        self.state.connected = ok
        if not ok:
            self.window.radar.set_offline(tr("main.daemon_down"))
            # o núcleo caiu? tenta subir de novo
            QTimer.singleShot(1500, self._revive)
        else:
            self.update_header()

    def _revive(self):
        if not self.state.connected:
            api.start_daemon(self.client, timeout=4)

    def on_event(self, typ, data):
        if not self.state.apply(typ, data):
            if typ == "message":
                self.on_message(data)
            elif typ == "history" and self.history_dlg and self.history_dlg.isVisible():
                self.history_dlg.reload()
            elif typ == "history_cleared" and self.history_dlg:
                self.history_dlg.reload()
            elif typ == "paired":
                if self.settings_dlg is not None:
                    self.settings_dlg.paired(data)
                self.notify(tr("app.name"), tr("tray.paired", name=(data or {}).get("name") or "?"),
                            key="paired:" + str((data or {}).get("id")))
            return
        if typ == "devices":
            self.window.radar.set_devices(self.state.devices)
            for p in self.pickers:
                p.set_devices(self.state.devices)
        elif typ in ("status", "config", "scanning"):
            if typ == "config":
                self.apply_theme()
                self.apply_icons()
            self.update_header()
        elif typ == "transfer":
            self.on_transfer(data)
        elif typ == "request":
            self.on_request(data)
        elif typ == "request_closed":
            dlg = self.requests.pop(data.get("id"), None)
            if dlg:
                dlg.closed_elsewhere()
        elif typ == "favorites" and self.settings_dlg:
            self.settings_dlg.refresh_favorites()
        elif typ == "server" and self.settings_dlg:
            self.settings_dlg.refresh_server(self.state.server)

    def own_name(self):
        return ((self.state.config or {}).get("device") or {}).get("name") or ""

    def update_header(self):
        st, cfg = self.state.status, self.state.config
        name = self.own_name()
        self.window.toolbar.subtitle.setText(tr("main.visible_as", name=name) if name else "")
        self.window.radar.set_own(name, self.window.radar.own_pixmap)
        offline = ""
        if self.state.connected and st:
            if st.get("error"):
                offline = tr("main.port_error", error=st.get("error"))
            elif not st.get("localsend"):
                offline = tr("main.offline")
        elif not self.state.connected:
            offline = tr("main.daemon_down")
        self.window.radar.set_offline(offline)
        folder = ((cfg or {}).get("receive") or {}).get("folder") or ""
        self.window.footer.left.setText("%s  ·  %s" % (tr("main.receiving_from", who=self.state.who_label()),
                                                       tr("main.folder", path=elide_middle(folder, 48))))
        right = tr("main.scanning") if self.state.scanning else ""
        self.window.footer.right.setText(right)

    def update_strip(self):
        visible = [t for t in self.state.visible_transfers(time.time()) if t["id"] not in self.dismissed]
        self.window.strip.set_transfers(visible)

    def on_transfer(self, t):
        """Vale para qualquer transferência, também as começadas por outro
        programa pela API (menu "Compartilhar", linha de comando)."""
        self.update_strip()
        tid = t.get("id")
        state = t.get("state")
        out = t.get("direction") == "out"
        name = (t.get("peer") or {}).get("alias") or "?"
        if state == "pin_required" and out and tid not in self.pin_asked:
            self.pin_asked.add(tid)
            QTimer.singleShot(0, lambda: self.ask_pin(t))
        if state == "done" and not out:
            what = count_files(len(t.get("received") or [])) + " (%s)" % format_size(t.get("total"))
            self.notify(tr("app.name"), tr("tray.received", name=name, what=what), key="done:" + tid)
        elif out and state in ("done", "declined", "failed"):
            key = {"done": "tray.sent", "declined": "tray.declined", "failed": "tray.failed"}[state]
            self.notify(tr("app.name"), tr(key, name=name), key="out:" + tid)

    def on_request(self, req):
        rid = req.get("id")
        if rid in self.requests:
            return
        folder = ((self.state.config or {}).get("receive") or {}).get("folder") or ""
        dlg = RequestDialog(req, folder, self.window if self.window.isVisible() else None)
        dlg.decided.connect(self.decide)
        dlg.finished.connect(lambda _=0, rid=rid: self.requests.pop(rid, None))
        self.requests[rid] = dlg
        files = req.get("files") or []
        what = "%s (%s)" % (count_files(len(files)), format_size(req.get("total")))
        self.notify(tr("req.title"), tr("tray.request", name=(req.get("peer") or {}).get("alias") or "?", what=what),
                    key="req:" + rid)
        dlg.setWindowFlag(Qt.WindowStaysOnTopHint, True)
        dlg.show()
        dlg.raise_()
        dlg.activateWindow()

    def decide(self, rid, accept, always):
        try:
            self.client.decide(rid, accept, always)
        except Exception:
            pass

    def on_message(self, data):
        peer = data.get("peer") or {}
        dlg = MessageDialog(peer, data.get("text") or "", self.window if self.window.isVisible() else None)
        dlg.setAttribute(Qt.WA_DeleteOnClose, True)
        dlg.setWindowFlag(Qt.WindowStaysOnTopHint, True)
        self.notify(tr("app.name"), tr("tray.message", name=peer.get("alias") or "?"), key="msg:" + str(data.get("id")))
        dlg.show()
        dlg.raise_()

    # ---- ações ----
    def refresh(self):
        try:
            self.client.refresh()
        except Exception:
            pass

    def open_history(self):
        if self.history_dlg is None:
            self.history_dlg = HistoryDialog(self.client, self.window)
        else:
            self.history_dlg.reload()
        self.history_dlg.show()
        self.history_dlg.raise_()

    def open_settings(self):
        if self.settings_dlg is not None and self.settings_dlg.isVisible():
            self.settings_dlg.raise_()
            return
        self.settings_dlg = SettingsDialog(self.client, self.state, self.window)
        self.settings_dlg.show()

    def build_send_menu(self, fp):
        m = QMenu(self.window)
        for key, fn in (("main.send_files", self.send_files), ("main.send_folder", self.send_folder),
                        ("main.send_text", self.send_text)):
            a = m.addAction(tr(key))
            a.triggered.connect(lambda _=False, fn=fn: fn(fp))
        return m

    def device_menu(self, fp, pos):
        d = self.state.device(fp)
        if not d:
            return
        m = QMenu(self.window)
        title = m.addAction(d.get("alias") or "?")
        title.setEnabled(False)
        m.addSeparator()
        for key, fn in (("device.send_files", self.send_files), ("device.send_folder", self.send_folder),
                        ("device.send_text", self.send_text)):
            a = m.addAction(tr(key))
            a.triggered.connect(lambda _=False, fn=fn: fn(fp))
        m.addSeparator()
        fav = QAction(tr("device.favorite"), m, checkable=True)
        fav.setChecked(bool(d.get("favorite")))
        fav.toggled.connect(lambda on: self._set_fav(fp, on, bool(d.get("auto_accept")) and on))
        m.addAction(fav)
        auto = QAction(tr("device.always_accept"), m, checkable=True)
        auto.setChecked(bool(d.get("auto_accept")))
        auto.toggled.connect(lambda on: self._set_fav(fp, on or bool(d.get("favorite")), on))
        m.addAction(auto)
        m.exec_(pos)

    def _set_fav(self, fp, fav, auto):
        try:
            self.client.set_favorite(fp, fav, auto)
        except api.ApiError as e:
            QMessageBox.warning(self.window, tr("app.name"), e.message)
        except OSError as e:
            QMessageBox.warning(self.window, tr("app.name"), str(e))

    def _pick_device(self):
        devs = self.state.devices
        if len(devs) == 1:
            return devs[0]["fingerprint"]
        m = QMenu(self.window)
        if not devs:
            a = m.addAction(tr("main.no_devices"))
            a.setEnabled(False)
        else:
            t = m.addAction(tr("main.pick_device"))
            t.setEnabled(False)
            for d in devs:
                a = m.addAction(d.get("alias") or "?")
                a.setData(d["fingerprint"])
        b = self.window.toolbar.send
        chosen = m.exec_(b.mapToGlobal(b.rect().bottomLeft()))
        return chosen.data() if chosen and chosen.data() else None

    def send_files(self, fp=None):
        fp = fp or self._pick_device()
        if not fp:
            return
        files, _ = QFileDialog.getOpenFileNames(self.window if self.window.isVisible() else None, tr("main.send_files"),
                                                os.path.expanduser("~"))
        if files:
            self.send_paths(fp, files)

    def send_folder(self, fp=None):
        fp = fp or self._pick_device()
        if not fp:
            return
        d = QFileDialog.getExistingDirectory(self.window, tr("main.send_folder"), os.path.expanduser("~"))
        if d:
            self.send_paths(fp, [d])

    def send_text(self, fp=None):
        fp = fp or self._pick_device()
        if not fp:
            return
        dev = self.state.device(fp) or {"fingerprint": fp}
        dlg = SendTextDialog(dev, self.window)
        if dlg.exec_() and dlg.value().strip():
            self._send(fp, [], dlg.value())

    def send_paths(self, fp, files):
        self._send(fp, files, None)

    def drop_missed(self, files):
        if len(self.state.devices) == 1:
            self.send_paths(self.state.devices[0]["fingerprint"], files)

    def _send(self, fp, files, text, pin=""):
        try:
            self.client.send(fp, files, text, pin)
        except api.ApiError as e:
            QMessageBox.warning(self.window, tr("app.name"), e.message)
        except OSError as e:
            QMessageBox.warning(self.window, tr("app.name"), str(e))

    def ask_pin(self, t):
        peer = t.get("peer") or {}
        dev = self.state.device(peer.get("fingerprint")) or peer
        dlg = PinDialog(dev, t.get("error") == "pin_invalid", self.window if self.window.isVisible() else None)
        dlg.setWindowFlag(Qt.WindowStaysOnTopHint, True)
        if dlg.exec_() and dlg.value():
            try:
                self.client.retry_pin(t["id"], dlg.value())
            except api.ApiError as e:
                QMessageBox.warning(self.window if self.window.isVisible() else None, tr("app.name"), e.message)
            except OSError as e:
                QMessageBox.warning(None, tr("app.name"), str(e))

    def open_send_picker(self, paths_):
        """tossbox --send: escolher o aparelho para estes arquivos."""
        dlg = SendPicker(paths_, self.window if self.window.isVisible() else None)
        dlg.setAttribute(Qt.WA_DeleteOnClose, True)
        dlg.set_devices(self.state.devices)
        dlg.chosen.connect(self.send_paths)
        dlg.refresh.connect(self.refresh)
        dlg.finished.connect(lambda _=0, d=dlg: self.pickers.remove(d) if d in self.pickers else None)
        self.pickers.append(dlg)
        self.refresh()
        dlg.show()
        dlg.raise_()
        dlg.activateWindow()

    def cancel_transfer(self, tid):
        try:
            self.client.cancel(tid)
        except Exception:
            pass

    def dismiss_transfer(self, tid):
        self.dismissed.add(tid)
        self.update_strip()

    def show_transfer_folder(self, tid):
        t = self.state.transfers.get(tid) or {}
        rec = t.get("received") or []
        if rec:
            show_in_folder(rec[0].get("path"))


def single_instance(name, message=b"show\n"):
    """Se já houver um Tossbox aberto, entrega a mensagem a ele e retorna None."""
    sock = QLocalSocket()
    sock.connectToServer(name)
    if sock.waitForConnected(300):
        sock.write(message)
        sock.waitForBytesWritten(1000)
        sock.disconnectFromServer()
        return None
    QLocalServer.removeServer(name)
    server = QLocalServer()
    server.listen(name)
    return server


def handle_message(ctl, line):
    """Mensagens de outra chamada de "tossbox": "show" ou "send <json>"."""
    line = line.strip()
    if line.startswith("send "):
        try:
            paths_ = [p for p in json.loads(line[5:]) if isinstance(p, str)]
        except ValueError:
            return
        if paths_:
            ctl.open_send_picker(paths_)
    elif line:
        ctl.show_window()


def run(hidden=False, send=None, qt_args=()):
    QCoreApplication.setAttribute(Qt.AA_EnableHighDpiScaling, True)
    QCoreApplication.setAttribute(Qt.AA_UseHighDpiPixmaps, True)
    # argv[0] e applicationName "tossbox": a classe da janela (WM_CLASS) e o
    # app id do Wayland ficam "tossbox", não "__main__.py".
    app = QApplication(["tossbox"] + list(qt_args))
    app.setApplicationName("tossbox")
    app.setApplicationDisplayName("Tossbox")
    app.setDesktopFileName("tossbox")
    app.setQuitOnLastWindowClosed(False)
    theme.init_fonts()
    app.setFont(theme.font(13))

    message = b"show\n" if not send else ("send " + json.dumps(send) + "\n").encode()
    # TOSSBOX_INSTANCE separa uma segunda cópia (testes) da janela do usuário.
    server = single_instance("tossbox-ui-%d%s" % (os.getuid(), os.environ.get("TOSSBOX_INSTANCE", "")), message)
    if server is None:
        return 0

    client = api.ControlClient()
    ok, _ = api.start_daemon(client)
    if not ok:
        set_language("pt-BR")
        QMessageBox.critical(None, "Tossbox", tr("error.daemon"))
        return 1
    try:
        cfg = client.config()
    except Exception:
        cfg = {}
    set_language(((cfg or {}).get("interface") or {}).get("language", "pt-BR"))
    ctl = Controller(app, client, hidden=hidden or bool(send))
    ctl.state.config = cfg or {}
    ctl.apply_theme(force=True)
    if send:
        QTimer.singleShot(0, lambda: ctl.open_send_picker(send))

    def on_new_connection():
        c = server.nextPendingConnection()
        if not c:
            return
        buf = bytearray()

        def read():
            buf.extend(bytes(c.readAll()))
            while b"\n" in buf:
                i = buf.index(b"\n")
                line = bytes(buf[:i]).decode("utf-8", "replace")
                del buf[:i + 1]
                handle_message(ctl, line)
        c.readyRead.connect(read)
        c.disconnected.connect(c.deleteLater)
    server.newConnection.connect(on_new_connection)
    return app.exec_()


def main(argv=None):
    from .cli import main as cli_main
    return cli_main(argv)


if __name__ == "__main__":
    sys.exit(main())
