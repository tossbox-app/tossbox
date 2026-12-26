"""Testes da interface sem tela (QT_QPA_PLATFORM=offscreen)."""

import os
import tempfile
import unittest

os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")

from PyQt5.QtCore import QMimeData, QPoint, QPointF, Qt, QUrl  # noqa: E402
from PyQt5.QtGui import QDropEvent  # noqa: E402
from PyQt5.QtWidgets import QApplication  # noqa: E402

from tossbox import autostart, i18n, theme  # noqa: E402
from tossbox.model import AppState  # noqa: E402

app = QApplication.instance() or QApplication([])
theme.init_fonts()


class FakeClient:
    def __init__(self):
        self.calls = []
        self.cfg = {
            "device": {"name": "Notebook da Maria", "type": "desktop", "model": "Linux"},
            "receive": {"folder": "~/Downloads/Tossbox", "who_can_send": "everyone", "auto_accept": False, "pin": ""},
            "network": {"localsend": True, "port": 53317, "multicast_port": 53317, "multicast_group": "224.0.0.167", "https": True},
            "server": {"enabled": False, "address": ""},
            "interface": {"icon_theme": "auto", "autostart": False, "language": "pt-BR", "appearance": "auto"},
        }

    def config(self):
        return self.cfg

    def update_config(self, partial):
        self.calls.append(("config", partial))
        for k, v in partial.items():
            self.cfg[k].update(v)
        return self.cfg

    def set_favorite(self, fp, fav, auto):
        self.calls.append(("fav", fp, fav, auto))

    def history(self):
        return [{"id": "1", "time": "2026-12-25T10:00:00-03:00", "direction": "in", "peer": {"alias": "Ana", "fingerprint": "F"},
                 "files": [{"name": "foto.jpg", "path": "/nao/existe/foto.jpg", "size": 10}], "state": "done"}]

    def clear_history(self):
        self.calls.append(("clear",))

    def server_join(self, address, invite=""):
        self.calls.append(("join", address, invite))
        self.cfg["server"] = {"enabled": True, "address": address}
        return {}

    def pair_create(self):
        import time
        return {"code": "123456", "expires": time.time() + 600, "link": "https://share.example.com/#pair=123456",
                "qr": ["1" * 21] + ["1" + "0" * 19 + "1"] * 19 + ["1" * 21]}

    def pair_claim(self, code):
        from tossbox.api import ApiError
        if code != "654321":
            raise ApiError(409, "código desconhecido ou vencido", "bad_code")
        return {"id": "ab", "name": "Celular do João"}

    def unpair(self, pid):
        self.calls.append(("unpair", pid))


DEVICES = [
    {"fingerprint": "A" * 64, "alias": "Celular do João", "device_type": "mobile", "device_model": "Android", "favorite": True},
    {"fingerprint": "B" * 64, "alias": "Computador do escritório", "device_type": "desktop", "device_model": "Windows"},
    {"fingerprint": "C" * 64, "alias": "Servidor de casa", "device_type": "server", "device_model": "Linux"},
]


class ThemedTest(unittest.TestCase):
    def for_each_theme(self, fn):
        for dark in (False, True):
            theme.set_current(theme.Palette(dark))
            fn(dark)
        theme.set_current(theme.Palette(False))


class TestRadar(ThemedTest):
    def test_paint_and_hit(self):
        from tossbox.widgets.radar import RadarView

        def run(dark):
            r = RadarView()
            r.resize(760, 480)
            r.set_own("Notebook da Maria", None)
            r.set_devices(DEVICES)
            img = r.grab().toImage()
            self.assertFalse(img.isNull())
            bg = img.pixelColor(5, 5)
            self.assertEqual(bg.name(), theme.current().window.name(), "fundo não opaco/pintado")
            # cada aparelho pode ser clicado no centro do avatar
            hits = []
            r.deviceClicked.connect(lambda fp, pos: hits.append(fp))
            for fp, rect in r._hit.items():
                self.assertEqual(r.device_at(rect.center().toPoint()), fp)
            self.assertEqual(len(r._hit), 3)
        self.for_each_theme(run)

    def test_empty_and_offline(self):
        from tossbox.widgets.radar import RadarView
        r = RadarView()
        r.resize(600, 400)
        r.set_devices([])
        r.grab()
        r.set_offline("Rede local desligada")
        self.assertFalse(r._timer.isActive())
        r.grab()

    def test_drop_on_device(self):
        from tossbox.widgets.radar import RadarView
        r = RadarView()
        r.resize(760, 480)
        r.set_devices(DEVICES)
        r.grab()
        got = []
        r.filesDropped.connect(lambda fp, paths: got.append((fp, paths)))
        fp, rect = next(iter(r._hit.items()))
        mime = QMimeData()
        mime.setUrls([QUrl.fromLocalFile("/tmp/arquivo.txt")])
        ev = QDropEvent(QPointF(rect.center()), Qt.CopyAction, mime, Qt.LeftButton, Qt.NoModifier)
        r.dropEvent(ev)
        self.assertEqual(got, [(fp, ["/tmp/arquivo.txt"])])


class TestCommon(ThemedTest):
    def test_widgets_paint(self):
        from tossbox.widgets.common import Button, Card, IconButton, Label, ProgressBar, Segmented, Switch

        def run(dark):
            for w in (Button("Aceitar", "primary"), Button("Recusar"), Button("x", "plain"), IconButton("settings"),
                      IconButton("refresh"), Switch(), Segmented([("a", "Um"), ("b", "Dois")]), ProgressBar(), Card(),
                      Label("texto")):
                from PyQt5.QtCore import QSize
                w.resize(w.sizeHint().expandedTo(w.minimumSize()).expandedTo(QSize(60, 24)))
                self.assertFalse(w.grab().isNull())
        self.for_each_theme(run)

    def test_segmented_click(self):
        from PyQt5.QtTest import QTest
        from tossbox.widgets.common import Segmented
        s = Segmented([("everyone", "Todos"), ("paired", "Favoritos"), ("nobody", "Ninguém")])
        s.resize(s.sizeHint())
        got = []
        s.changed.connect(got.append)
        QTest.mouseClick(s, Qt.LeftButton, pos=QPoint(s.width() - 10, 10))
        self.assertEqual(got, ["nobody"])

    def test_switch(self):
        from tossbox.widgets.common import Switch
        s = Switch()
        s.setChecked(True)
        self.assertEqual(s.knob, 1.0)
        s.click()
        self.assertFalse(s.isChecked())


class TestDialogs(ThemedTest):
    def test_request_dialog(self):
        from tossbox.dialogs.simple import RequestDialog
        req = {"id": "r1", "peer": {"alias": "Celular do João", "fingerprint": "A", "device_type": "mobile", "verified": True},
               "files": [{"id": "1", "name": "foto.jpg", "size": 1000}, {"id": "2", "name": "nota.txt", "size": 10}],
               "total": 1010}
        d = RequestDialog(req, "~/Downloads/Tossbox")
        got = []
        d.decided.connect(lambda rid, ok, always: got.append((rid, ok, always)))
        d.always.setChecked(True)
        d._answer(True)
        self.assertEqual(got, [("r1", True, True)])
        # fechar a janela depois de responder não manda outra resposta
        d.reject()
        self.assertEqual(len(got), 1)
        d2 = RequestDialog(req, "~")
        d2.decided.connect(lambda rid, ok, always: got.append((rid, ok, always)))
        d2.reject()  # fechar sem responder = recusar
        self.assertEqual(got[-1], ("r1", False, False))
        # ao abrir, o foco fica em Aceitar e Enter aceita (nunca recusar sem querer)
        from PyQt5.QtTest import QTest
        d4 = RequestDialog(req, "~")
        d4.decided.connect(lambda rid, ok, always: got.append((rid, ok, always)))
        d4.show()
        app.processEvents()
        self.assertIs(d4.focusWidget(), d4.default_button)
        QTest.keyClick(d4, Qt.Key_Return)
        self.assertEqual(got[-1], ("r1", True, False))
        del got[-1]
        d4.close()
        d3 = RequestDialog(req, "~")
        d3.decided.connect(lambda rid, ok, always: got.append((rid, ok, always)))
        d3.closed_elsewhere()
        self.assertEqual(len(got), 2)

    def test_message_and_text_dialogs(self):
        from tossbox.dialogs.simple import MessageDialog, PinDialog, SendTextDialog
        m = MessageDialog({"alias": "Ana"}, "Fotos: https://example.com/album.")
        m.grab()
        from tossbox.dialogs.simple import URL_RE
        self.assertEqual(URL_RE.search(m.text).group(1), "https://example.com/album")
        self.assertIsNone(URL_RE.search("sem link aqui"))
        t = SendTextDialog({"alias": "Ana", "fingerprint": "A"})
        self.assertFalse(t.send.isEnabled() and not t.value().strip())
        t.edit.setPlainText("olá")
        self.assertTrue(t.send.isEnabled())
        self.assertEqual(t.value(), "olá")
        p = PinDialog({"alias": "Ana"}, wrong=True)
        p.edit.setText(" 1234 ")
        self.assertEqual(p.value(), "1234")

    def test_settings_dialog_saves(self):
        from tossbox.dialogs.settings import SettingsDialog
        client = FakeClient()
        state = AppState()
        state.config = client.cfg
        state.status = {"fingerprint": "ABCDEF0123456789"}
        state.favorites = {"F" * 64: {"alias": "Celular do João", "favorite": True, "auto_accept": True}}

        def run(dark):
            client.calls.clear()
            d = SettingsDialog(client, state)
            d.grab()
            d.who.changed.emit("paired")
            self.assertIn(("config", {"receive": {"who_can_send": "paired"}}), client.calls)
            self.assertTrue(d.who_row.hint.isVisibleTo(d))
            d.name.setText("Mesa da Maria")
            d._save_name()
            self.assertIn(("config", {"device": {"name": "Mesa da Maria"}}), client.calls)
            d.auto.click()
            self.assertIn(("config", {"receive": {"auto_accept": True}}), client.calls)
            d._remove_fav("F" * 64)
            self.assertIn(("fav", "F" * 64, False, False), client.calls)
            client.cfg["device"]["name"] = "Notebook da Maria"
            client.cfg["receive"]["auto_accept"] = False
        self.for_each_theme(run)

    def test_history_dialog(self):
        from tossbox.dialogs.history import HistoryDialog
        d = HistoryDialog(FakeClient())
        d.grab()


class TestTransfers(ThemedTest):
    def test_strip(self):
        from tossbox.widgets.transfers import TransferStrip
        s = TransferStrip()
        s.set_transfers([{"id": "1", "direction": "in", "state": "done", "peer": {"alias": "Ana"}, "total": 10,
                          "bytes": 10, "files": 1, "files_done": 1, "received": [{"path": "/tmp/x"}]},
                         {"id": "2", "direction": "out", "state": "running", "peer": {"alias": "João"}, "total": 10, "bytes": 3}])
        s.resize(700, 200)
        s.grab()
        self.assertTrue(s.rows[0].folder_btn.isVisibleTo(s.rows[0]))
        self.assertFalse(s.rows[1].folder_btn.isVisibleTo(s.rows[1]))
        s.set_transfers([])
        self.assertFalse(s.isVisibleTo(None) and s.rows[0].isVisible())


class TestPomarIntegration(ThemedTest):
    """tossbox --send, Sobre, PIN de envios começados fora da janela."""

    def test_send_picker(self):
        from tossbox.dialogs.send import SendPicker, describe_items
        d = tempfile.mkdtemp()
        f = os.path.join(d, "relatório.pdf")
        open(f, "w").close()
        self.assertEqual(describe_items([f]), "relatório.pdf")
        self.assertEqual(describe_items([f, d, d]), "relatório.pdf e mais 2")
        self.assertIn("(pasta)", describe_items([d]))

        def check(dark):
            dlg = SendPicker([f, d])
            got = []
            dlg.chosen.connect(lambda fp, paths: got.append((fp, paths)))
            dlg.set_devices([])
            self.assertTrue(dlg.empty.isVisibleTo(dlg) or dlg.empty.parent() is not None)
            dlg.set_devices(DEVICES + [{"fingerprint": "SRV:ab", "alias": "Celular longe", "route": "server", "remote": True}])
            dlg.show()
            app.processEvents()
            dlg.grab()
            from tossbox.dialogs.send import DeviceRow
            rows = dlg.findChildren(DeviceRow)
            self.assertEqual(len(rows), 4)
            self.assertEqual(rows[0].device["alias"], "Celular do João")  # favorito primeiro
            far = [r for r in rows if r.device["fingerprint"] == "SRV:ab"][0]
            from tossbox.dialogs.send import device_hint
            self.assertEqual(device_hint(far.device), "pelo servidor")
            far.click()
            self.assertEqual(got, [("SRV:ab", [f, d])])
            self.assertFalse(dlg.isVisible())
        self.for_each_theme(check)

    def test_about(self):
        from tossbox import VERSION
        from tossbox.dialogs.about import AboutDialog
        from tossbox.widgets.common import Label

        def check(dark):
            dlg = AboutDialog()
            dlg.show()
            app.processEvents()
            dlg.grab()
            texts = " ".join(lb.text() for lb in dlg.findChildren(Label))
            self.assertIn(VERSION, texts)
            self.assertIn("Apache", texts)
            dlg.close()
        self.for_each_theme(check)

    def test_cli_parse(self):
        from tossbox import cli
        a, rest = cli.parse(["--send", "a.txt", "b"])
        self.assertEqual(a.send, ["a.txt", "b"])
        a, rest = cli.parse(["--receiving", "off"])
        self.assertEqual(a.receiving, "off")
        a, rest = cli.parse(["--hidden", "-platform", "offscreen"])
        self.assertTrue(a.hidden)
        self.assertEqual(rest, ["-platform", "offscreen"])
        self.assertEqual(cli.main(["--send", "/nao/existe/arquivo"]), 2)

    def test_pin_for_transfer_started_elsewhere(self):
        """Um envio começado por outro programa pede PIN: a janela pergunta e repete pela API."""
        from unittest import mock

        from tossbox import app as appmod

        class Client:
            def __init__(self):
                self.calls = []

            def retry_pin(self, tid, pin):
                self.calls.append((tid, pin))
                return "novo"

        class FakePin:
            def __init__(self, dev, wrong, parent):
                FakePin.args = (dev, wrong)

            def setWindowFlag(self, *a):
                pass

            def exec_(self):
                return True

            def value(self):
                return "4321"

        ctl = mock.Mock()
        ctl.client = Client()
        ctl.state = AppState()
        ctl.pin_asked = set()
        ctl.window.isVisible.return_value = False
        t = {"id": "t1", "direction": "out", "state": "pin_required", "error": "pin_invalid",
             "peer": {"fingerprint": "B" * 64, "alias": "Aparelho B"}}
        with mock.patch.object(appmod, "PinDialog", FakePin), mock.patch.object(appmod.QTimer, "singleShot",
                                                                               lambda ms, fn: fn()):
            ctl.ask_pin = lambda t: appmod.Controller.ask_pin(ctl, t)
            appmod.Controller.on_transfer(ctl, t)
            appmod.Controller.on_transfer(ctl, t)  # o mesmo evento de novo: não pergunta duas vezes
        self.assertEqual(ctl.client.calls, [("t1", "4321")])
        self.assertEqual(FakePin.args[1], True)

    def test_handle_message(self):
        from tossbox.app import handle_message
        calls = []

        class Ctl:
            def open_send_picker(self, p):
                calls.append(("send", p))

            def show_window(self):
                calls.append(("show",))
        handle_message(Ctl(), 'send ["/a", "/b c"]')
        handle_message(Ctl(), "show")
        handle_message(Ctl(), "send {quebrado")
        self.assertEqual(calls, [("send", ["/a", "/b c"]), ("show",)])


class TestServerUI(ThemedTest):
    """Seção Servidor dos Ajustes, pareamento e rótulos de rota (alpha 0.2)."""

    def test_route_labels(self):
        from tossbox.model import device_subtitle, transfer_detail
        self.assertIn("pelo servidor", device_subtitle({"device_type": "mobile", "route": "server"}))
        t = {"state": "running", "total": 1000, "bytes": 500, "path": "relay"}
        self.assertIn("retransmitido", transfer_detail(t))
        t["path"] = "lan"
        self.assertNotIn("rede local", transfer_detail(t))
        self.assertIn("direto", transfer_detail({"state": "done", "total": 10, "files": 1, "path": "direct"}))

    def test_settings_server_section(self):
        from tossbox.dialogs.settings import SettingsDialog
        client = FakeClient()
        state = AppState()
        state.config = client.cfg
        state.status = {"fingerprint": "F" * 64}

        def check(dark):
            dlg = SettingsDialog(client, state)
            dlg.show()
            app.processEvents()
            self.assertFalse(dlg.invite_row.isVisible())
            dlg.srv_on.setChecked(True)  # sem endereço: não liga
            self.assertFalse(dlg.srv_on.isChecked())
            dlg.srv_addr.setText("https://share.example.com")
            dlg.invite.setText("ABCD-EFGH")
            dlg._join()
            self.assertIn(("join", "https://share.example.com", "ABCD-EFGH"), client.calls)
            dlg.refresh_server({"state": "connected", "member": False})
            self.assertTrue(dlg.invite_row.isVisible())
            self.assertFalse(dlg.show_code.isEnabled())
            self.assertTrue(dlg.enter_code.isEnabled())
            dlg.refresh_server({"state": "connected", "member": True,
                                "paired": [{"id": "ab", "name": "Celular do João", "online": True}]})
            self.assertFalse(dlg.invite_row.isVisible())
            self.assertTrue(dlg.show_code.isEnabled())
            dlg.grab()
            dlg._unpair("ab")
            self.assertIn(("unpair", "ab"), client.calls)
            dlg.close()
            client.cfg["server"] = {"enabled": False, "address": ""}
        self.for_each_theme(check)

    def test_pair_dialogs(self):
        from tossbox.dialogs.pair import EnterCodeDialog, ShowCodeDialog
        client = FakeClient()

        def check(dark):
            dlg = ShowCodeDialog(client)
            dlg.load()
            self.assertEqual(dlg.code.text(), "123 456")
            self.assertEqual(len(dlg.qr.rows), 21)
            self.assertIn("Vale por mais", dlg.info.text())
            dlg.show()
            app.processEvents()
            dlg.grab()
            dlg.paired({"name": "Celular do João"})
            self.assertIn("Celular do João", dlg.info.text())
            dlg.close()

            e = EnterCodeDialog(client)
            got = []
            e.done.connect(got.append)
            e.edit.setText("12")
            e.claim()
            self.assertIn("6 números", e.info.text())
            e.edit.setText("111 111")
            e.claim()
            self.assertEqual(e.info.text(), "Código errado ou vencido.")
            e.edit.setText("654 321")
            e.claim()
            self.assertEqual(got[0]["name"], "Celular do João")
            e.grab()
            e.close()
        self.for_each_theme(check)


class TestAutostart(unittest.TestCase):
    def test_toggle(self):
        with tempfile.TemporaryDirectory() as d:
            old = os.environ.get("XDG_CONFIG_HOME")
            os.environ["XDG_CONFIG_HOME"] = d
            try:
                autostart.set_enabled(True)
                self.assertTrue(autostart.is_enabled())
                with open(autostart.path()) as f:
                    text = f.read()
                self.assertIn("--hidden", text)
                self.assertIn("Name=Tossbox", text)
                autostart.set_enabled(False)
                self.assertFalse(autostart.is_enabled())
            finally:
                if old is None:
                    os.environ.pop("XDG_CONFIG_HOME")
                else:
                    os.environ["XDG_CONFIG_HOME"] = old


if __name__ == "__main__":
    i18n.set_language("pt-BR")
    unittest.main()
