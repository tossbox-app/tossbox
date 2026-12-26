#!/usr/bin/env bash
# Instala o tossbox-server com systemd (sem Docker). Rode como root, na pasta do pacote.
# Installs tossbox-server with systemd (no Docker). Run as root, from the package folder.
#
#   sudo ./install.sh --public-url https://share.example.com [opções]
#
#   --public-url URL        endereço que os aparelhos usam (obrigatório na 1ª vez)
#   --mode proxy|autocert   proxy (padrão): atrás de um proxy reverso com HTTPS
#                           autocert: o servidor pega o certificado sozinho (80 e 443)
#   --listen ENDEREÇO       onde escutar no modo proxy (padrão 127.0.0.1:8080)
#   --trusted-proxy IP      endereço do proxy reverso (pode repetir)
#   --email EMAIL           contato no Let's Encrypt (modo autocert)
#   --coturn IP_PUBLICO[/IP_INTERNO]
#                           escreve /etc/turnserver.conf com o mesmo segredo e liga o coturn
#                           (instale antes: apt install coturn)
#   --remover               para e remove o serviço (mantém /etc/tossbox e /var/lib/tossbox)
#
# A configuração existente (/etc/tossbox/server.toml) nunca é sobrescrita.
set -euo pipefail
AQUI="$(cd "$(dirname "$0")" && pwd)"
[ "$(id -u)" = 0 ] || { echo "rode como root (sudo $0 ...)" >&2; exit 1; }

URL="" MODE="proxy" LISTEN="127.0.0.1:8080" PROXIES=() EMAIL="" COTURN="" REMOVER=0
while [ $# -gt 0 ]; do
    case "$1" in
        --public-url) URL="${2:?}"; shift ;;
        --mode) MODE="${2:?}"; shift ;;
        --listen) LISTEN="${2:?}"; shift ;;
        --trusted-proxy) PROXIES+=("${2:?}"); shift ;;
        --email) EMAIL="${2:?}"; shift ;;
        --coturn) COTURN="${2:?}"; shift ;;
        --remover|--uninstall) REMOVER=1 ;;
        -h|--help) sed -n '2,20p' "$0"; exit 0 ;;
        *) echo "opção desconhecida: $1" >&2; exit 2 ;;
    esac
    shift
done

if [ "$REMOVER" = 1 ]; then
    systemctl disable --now tossbox-server 2>/dev/null || true
    rm -f /etc/systemd/system/tossbox-server.service /usr/local/bin/tossbox-server
    systemctl daemon-reload
    echo "tossbox-server removido (ficam /etc/tossbox e /var/lib/tossbox)."
    exit 0
fi

BIN="$AQUI/tossbox-server"
[ -x "$BIN" ] || BIN="$AQUI/../dist/tossbox-server"
[ -x "$BIN" ] || { echo "tossbox-server não encontrado (rode make build-server)" >&2; exit 1; }

getent group tossbox >/dev/null || groupadd --system tossbox
getent passwd tossbox >/dev/null || useradd --system --gid tossbox --home-dir /var/lib/tossbox --no-create-home \
    --shell /usr/sbin/nologin --comment "Tossbox server" tossbox
install -d -m 750 -o tossbox -g tossbox /var/lib/tossbox
install -d -m 750 -o root -g tossbox /etc/tossbox
install -m 755 "$BIN" /usr/local/bin/tossbox-server.novo
mv -f /usr/local/bin/tossbox-server.novo /usr/local/bin/tossbox-server

CONF=/etc/tossbox/server.toml
SEGREDO=""
if [ ! -f "$CONF" ]; then
    [ -n "$URL" ] || { echo "informe --public-url https://seu.dominio na primeira instalação" >&2; exit 2; }
    URL="${URL%/}"
    HOST="${URL#*://}"; HOST="${HOST%%/*}"; HOST="${HOST%%:*}"
    SEGREDO="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
    if [ ${#PROXIES[@]} -eq 0 ]; then PROXIES=("127.0.0.1"); fi
    LISTA=""
    for p in "${PROXIES[@]}"; do LISTA="$LISTA${LISTA:+, }\"$p\""; done
    sed -e "s|^mode = .*|mode = \"$MODE\"|" \
        -e "s|^listen = .*|listen = \"$LISTEN\"|" \
        -e "s|^public_url = .*|public_url = \"$URL\"|" \
        -e "s|^trusted_proxies = .*|trusted_proxies = [$LISTA]|" \
        -e "s|^domain = .*|domain = \"$HOST\"|" \
        -e "s|^email = .*|email = \"$EMAIL\"|" \
        -e "s|^secret = .*|secret = \"$SEGREDO\"|" \
        -e "s|share\.example\.com|$HOST|g" \
        "$AQUI/server.toml.example" > "$CONF.novo"
    chown root:tossbox "$CONF.novo"; chmod 640 "$CONF.novo"; mv "$CONF.novo" "$CONF"
    echo "Configuração criada em $CONF."
else
    echo "Mantida a configuração existente em $CONF."
    SEGREDO="$(sed -n 's/^secret *= *"\(.*\)"/\1/p' "$CONF" | head -1)"
    HOST="$(sed -n 's|^public_url *= *"https\?://\([^/:"]*\).*|\1|p' "$CONF" | head -1)"
fi

if [ -n "$COTURN" ]; then
    command -v turnserver >/dev/null || { echo "coturn não instalado: apt install coturn" >&2; exit 1; }
    [ -n "$SEGREDO" ] || { echo "sem [turn] secret em $CONF" >&2; exit 1; }
    PUB="${COTURN%%/*}"
    INTERNO=""; [ "$COTURN" = "$PUB" ] || INTERNO="${COTURN#*/}"
    [ ! -f /etc/turnserver.conf ] || cp -a /etc/turnserver.conf "/etc/turnserver.conf.antes-tossbox.$(date +%Y%m%d%H%M%S)"
    sed -e "s|^external-ip=.*|external-ip=$COTURN|" \
        -e "s|^realm=.*|realm=$HOST|" \
        -e "s|^static-auth-secret=.*|static-auth-secret=$SEGREDO|" \
        "$AQUI/turnserver.conf.example" > /etc/turnserver.conf.novo
    if [ -n "$INTERNO" ]; then
        sed -i "s|^allowed-peer-ip=.*|allowed-peer-ip=$INTERNO|" /etc/turnserver.conf.novo
    else
        sed -i "s|^allowed-peer-ip=.*|allowed-peer-ip=$PUB|" /etc/turnserver.conf.novo
    fi
    chown root:turnserver /etc/turnserver.conf.novo 2>/dev/null || true
    chmod 640 /etc/turnserver.conf.novo
    mv /etc/turnserver.conf.novo /etc/turnserver.conf
    [ ! -f /etc/default/coturn ] || sed -i 's/^#\?TURNSERVER_ENABLED=.*/TURNSERVER_ENABLED=1/' /etc/default/coturn
    systemctl enable coturn >/dev/null 2>&1 || true
    systemctl restart coturn
    echo "coturn configurado (/etc/turnserver.conf) e reiniciado."
fi

install -m 644 "$AQUI/tossbox-server.service" /etc/systemd/system/tossbox-server.service
systemctl daemon-reload
/usr/local/bin/tossbox-server check -config "$CONF"
systemctl enable tossbox-server >/dev/null 2>&1
systemctl restart tossbox-server
sleep 1
systemctl --no-pager --lines=0 status tossbox-server | head -3
echo
echo "Pronto. Convite para o primeiro aparelho: sudo tossbox-server invite"
