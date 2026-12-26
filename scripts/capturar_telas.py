#!/usr/bin/env python3
"""Tira capturas da interface com aparelhos fictícios (sem dados pessoais).

Use pelo scripts/capturar-telas.sh, que sobe os aparelhos de demonstração.
Takes UI screenshots with fictional devices (run via capturar-telas.sh).
"""

import os
import sys
import tempfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "ui"))

from PyQt5.QtCore import QTimer  # noqa: E402
from PyQt5.QtWidgets import QApplication  # noqa: E402

from tossbox import api, app as tapp, theme  # noqa: E402
from tossbox.i18n import set_language  # noqa: E402

OUT = sys.argv[1]
MODE = sys.argv[2]  # light | dark
BASE = os.environ["TOSSBOX_DEMO_DIR"]
LANG = os.environ.get("TOSSBOX_SHOT_LANG", "pt-BR")


def demo_client(port):
    return api.ControlClient(os.path.join(BASE, str(port), "run"))


def main():
    os.makedirs(OUT, exist_ok=True)
    qapp = QApplication(sys.argv[:1])
    qapp.setQuitOnLastWindowClosed(False)
    theme.init_fonts()
    qapp.setFont(theme.font(13))
    client = api.ControlClient()
    ok, _ = api.start_daemon(client)
    assert ok, "tossboxd não subiu"
    client.update_config({"interface": {"appearance": MODE, "language": LANG}})
    set_language(LANG)
    ctl = tapp.Controller(qapp, client)
    ctl.state.config = client.config()
    ctl.apply_theme(force=True)
    ctl.window.resize(780, 600)
    me = client.status()["fingerprint"]
    tmp = tempfile.mkdtemp(prefix="tossbox-shot-")
    files = []
    for name, size in (("Relatório anual.pdf", 2_400_000), ("Foto da praia.jpg", 3_100_000), ("Planilha de gastos.ods", 48_000)):
        p = os.path.join(tmp, name)
        with open(p, "wb") as f:
            f.write(os.urandom(size))
        files.append(p)

    def grab(widget, name):
        QApplication.processEvents()
        pm = widget.grab()
        path = os.path.join(OUT, "%s-%s.png" % (name, MODE))
        pm.save(path)
        print("salvo", path)

    steps = []

    def step(delay):
        def deco(fn):
            steps.append((delay, fn))
            return fn
        return deco

    @step(5000)
    def s_main():
        grab(ctl.window, "principal")

    def send_from(port, **kw):
        # espera o aparelho de demonstração enxergar este
        import time
        c = demo_client(port)
        for _ in range(40):
            try:
                return c.send(me, **kw)
            except api.ApiError:
                c.refresh()
                time.sleep(0.25)
        raise SystemExit("aparelho de demonstração não achou o principal")

    @step(400)
    def s_request():
        send_from(53401, files=files)

    @step(1500)
    def s_request_grab():
        dlgs = list(ctl.requests.values())
        if dlgs:
            grab(dlgs[0], "pedido")
            dlgs[0]._answer(True)

    @step(1500)
    def s_after():
        grab(ctl.window, "transferencia")

    @step(300)
    def s_message():
        send_from(53403, text="Oi Maria! O link do álbum: https://example.com/album")

    @step(1200)
    def s_message_grab():
        from tossbox.dialogs.simple import MessageDialog
        for w in qapp.topLevelWidgets():
            if isinstance(w, MessageDialog) and w.isVisible():
                grab(w, "mensagem")
                w.close()

    @step(300)
    def s_settings():
        ctl.open_settings()

    @step(800)
    def s_settings_grab():
        grab(ctl.settings_dlg, "ajustes")
        ctl.settings_dlg.close()
        ctl.open_history()

    @step(800)
    def s_history():
        try:
            if ctl.history_dlg is None:
                print("histórico ainda não aberto; abrindo agora", flush=True)
                ctl.open_history()
                qapp.processEvents()
            grab(ctl.history_dlg, "historico")
        finally:
            finish()

    def finish():
        ctl.stream.stop()
        client.quit()
        qapp.quit()

    def guarded(fn):
        def run():
            try:
                fn()
            except BaseException as e:  # noqa: BLE001
                import traceback; traceback.print_exc()
                finish()
        return run

    total = 0
    for delay, fn in steps:
        total += delay
        QTimer.singleShot(total, guarded(fn))
    QTimer.singleShot(total + 20000, finish)  # trava de segurança
    qapp.exec_()


if __name__ == "__main__":
    main()
