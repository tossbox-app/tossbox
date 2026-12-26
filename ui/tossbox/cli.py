"""Linha de comando do Tossbox.

    tossbox                      abre a janela (ou traz a que já está aberta)
    tossbox --hidden             começa só na bandeja
    tossbox --send ARQUIVO...    escolhe para quem enviar arquivos ou pastas
    tossbox --receiving on|off   liga ou desliga o recebimento
    tossbox --receiving status   mostra se está recebendo
    tossbox --version

As opções de recebimento não abrem janela e não precisam do Qt: servem para
painéis do sistema (como a Central de Controle do Pomar OS).
"""

import argparse
import os
import sys

from . import VERSION


def parse(argv):
    p = argparse.ArgumentParser(prog="tossbox", description="Tossbox: envie arquivos para aparelhos por perto.")
    p.add_argument("--hidden", action="store_true", help="começa só na bandeja")
    p.add_argument("--send", nargs="+", metavar="ARQUIVO", help="abre a escolha de aparelho com estes arquivos ou pastas")
    p.add_argument("--receiving", choices=["on", "off", "status"], help="liga, desliga ou mostra o recebimento")
    p.add_argument("--json", action="store_true", help="com --receiving: responde em JSON")
    p.add_argument("--version", action="store_true", help="mostra a versão")
    return p.parse_known_args(argv)


def receiving(action, as_json=False):
    import json

    from . import api
    client = api.ControlClient()
    ok, _ = api.start_daemon(client)
    if not ok:
        print("tossbox: não foi possível iniciar o tossboxd", file=sys.stderr)
        return 1
    try:
        st = client.receiving() if action == "status" else client.set_receiving(action == "on")
    except (OSError, api.ApiError) as e:
        print("tossbox: %s" % (getattr(e, "message", None) or e), file=sys.stderr)
        return 1
    if as_json:
        print(json.dumps(st))
    else:
        print("on" if st.get("enabled") else "off")
    return 0


def main(argv=None):
    args, qt_args = parse(sys.argv[1:] if argv is None else argv)
    if args.version:
        print("tossbox", VERSION)
        return 0
    if args.receiving:
        return receiving(args.receiving, args.json)
    send = None
    if args.send:
        send = []
        for f in args.send:
            path = os.path.abspath(os.path.expanduser(f))
            if not os.path.exists(path):
                print("tossbox: %s: arquivo não encontrado" % f, file=sys.stderr)
                return 2
            send.append(path)
    from .app import run
    return run(hidden=args.hidden, send=send, qt_args=qt_args)
