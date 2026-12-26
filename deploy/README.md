🇧🇷 Português · [🇺🇸 English](README.en.md)

# Servidor Tossbox

O servidor é **opcional**. Sem ele, o Tossbox funciona na rede local como sempre. Com ele, dois aparelhos
**pareados** se acham em qualquer rede (casa e 4G, por exemplo): o servidor só apresenta um ao outro; os
arquivos vão direto entre os dois por WebRTC, cifrados. Quando a rede não deixa a ligação direta, eles passam
pelo **coturn** (retransmissão TURN), ainda cifrados de ponta a ponta: o servidor não consegue ler os arquivos.

- `tossbox-server`: binário Go estático (~9 MB), sinalização por WebSocket, contas por chave Ed25519,
  convites, pareamento por código de 6 dígitos ou QR, credenciais TURN de curta duração.
- `coturn`: o do Ubuntu (`apt install coturn`), com a configuração mínima de `turnserver.conf.example`.
- Pouca memória: o servidor usa perto de 10 MB parado; serve uma VM de 256 MB com 1 vCPU.

O caminho principal é **systemd, sem Docker**.

## Portas

| Porta | Para quê | Quem precisa alcançar |
| --- | --- | --- |
| 443/tcp (HTTPS) | página, API e WebSocket | os aparelhos (pelo proxy, ou direto no modo autocert) |
| 80/tcp | modo proxy: só o proxy reverso; modo autocert: Let's Encrypt | proxy / internet |
| 3478/udp e 3478/tcp | STUN e TURN (coturn) | internet, **sem passar pelo proxy** |
| 49160–49200/udp | retransmissão do coturn | internet |

Atrás de NAT, encaminhe no roteador 3478 (udp+tcp) e 49160–49200/udp direto para o servidor.

## Instalar

```sh
tar -xzf tossbox-server-0.4.0-alpha-linux-amd64.tar.gz
cd tossbox-server-0.4.0-alpha-linux-amd64
sudo apt install coturn
```

### Modo 1: atrás de um proxy reverso (Nginx Proxy Manager, Caddy, Nginx)

O proxy cuida do HTTPS e do certificado; o `tossbox-server` fala HTTP simples na rede interna.

```sh
sudo ./install.sh --public-url https://share.example.com \
     --listen 192.0.2.10:80 --trusted-proxy 192.0.2.2 \
     --coturn 203.0.113.10/192.0.2.10
```

- `--listen`: o IP interno do servidor e a porta para onde o proxy encaminha.
- `--trusted-proxy`: o IP do proxy. Só dele o servidor aceita `X-Forwarded-For` (o IP verdadeiro de quem
  conecta, usado no limite de tentativas de pareamento). Pode repetir; aceita faixas (`192.0.2.0/24`).
- `--coturn IP_PÚBLICO/IP_INTERNO`: escreve `/etc/turnserver.conf` com o mesmo segredo e liga o coturn.

No proxy, crie o host `share.example.com` apontando para `http://192.0.2.10:80`, com certificado Let's Encrypt e
**WebSocket ligado** (no Nginx Proxy Manager: "Websockets Support"). Em Nginx puro:

```nginx
location / {
    proxy_pass http://192.0.2.10:80;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_read_timeout 120s;
}
```

Firewall do servidor (ufw), por exemplo: a porta 80 só para a rede do proxy; 3478 e a faixa do relay abertas.

```sh
sudo ufw allow from 192.0.2.0/24 to any port 80 proto tcp
sudo ufw allow 3478
sudo ufw allow 49160:49200/udp
```

### Modo 2: certificado automático (sem proxy)

O próprio servidor pega o certificado no Let's Encrypt. Precisa das portas 80 e 443 abertas para a internet e
do DNS apontando para ele.

```sh
sudo ./install.sh --mode autocert --public-url https://share.example.com --email voce@example.com \
     --coturn 203.0.113.10
sudo ufw allow 80/tcp; sudo ufw allow 443/tcp; sudo ufw allow 3478; sudo ufw allow 49160:49200/udp
```

Para testar sem gastar o limite do Let's Encrypt, ponha `staging = true` em `[autocert]` antes.

## Primeiro aparelho

Por padrão só entra quem tem convite. No servidor:

```sh
sudo tossbox-server invite          # um código como ABCD-EFGH, vale 24 h, para um aparelho só
```

No Tossbox do computador: **Ajustes → Servidor Tossbox**, endereço `https://share.example.com`, convite e
**Entrar**. Os outros aparelhos não precisam de convite: em **Parear aparelho**, um mostra o código (ou o QR)
e o outro digita.

## App web

O servidor também entrega o app web no próprio endereço (`https://share.example.com`). Para um celular sem o
Tossbox: no computador, **Ajustes → Servidor Tossbox → Mostrar código** e aponte a câmera do celular para o
QR; o navegador abre o app já pareando. No Chrome e no Edge, **Instalar app** põe o Tossbox na tela inicial.
O app precisa de HTTPS (os dois modos acima já dão).

## Conferir

```sh
systemctl status tossbox-server coturn
curl -s https://share.example.com/healthz          # ok
curl -s https://share.example.com/v1/info          # versão e se o TURN está configurado
sudo tossbox-server check                          # valida /etc/tossbox/server.toml
journalctl -u tossbox-server -f
```

Se `/healthz` responde mas os aparelhos ficam em "Conectando…", o WebSocket não está passando pelo proxy:
confira o suporte a WebSocket e o `proxy_read_timeout` (o servidor manda um ping a cada 25 s).

## Arquivos

| Caminho | O quê |
| --- | --- |
| `/usr/local/bin/tossbox-server` | o servidor |
| `/etc/tossbox/server.toml` | configuração (modelo em `server.toml.example`) |
| `/var/lib/tossbox/state.json` | aparelhos e pareamentos |
| `/var/lib/tossbox/invites/` | convites ainda não usados |
| `/etc/turnserver.conf` | coturn (o anterior fica como `.antes-tossbox.*`) |
| `/etc/systemd/system/tossbox-server.service` | unidade systemd (usuário `tossbox`, sem root) |

Atualizar: rode o `install.sh` do pacote novo (a configuração fica). Remover: `sudo ./install.sh --remover`.

## Docker (opcional)

Não é o caminho principal, mas o binário é estático e roda numa imagem vazia:

```dockerfile
FROM scratch
COPY tossbox-server /tossbox-server
ENTRYPOINT ["/tossbox-server", "-config", "/etc/tossbox/server.toml"]
```

Monte `/etc/tossbox` e `/var/lib/tossbox` como volumes. O coturn fica melhor fora do contêiner (ou com
`network_mode: host`), por causa da faixa de portas UDP.

## Segurança

- O servidor só repassa a "apresentação" (ofertas WebRTC) entre aparelhos pareados. Cada aparelho assina a
  impressão DTLS da sua ponta com a própria chave Ed25519, e o outro confere com a chave guardada no
  pareamento: nem o servidor consegue se meter no meio.
- As credenciais TURN valem 1 h e são geradas com o segredo compartilhado com o coturn.
- O coturn não alcança a rede interna (`denied-peer-ip`), sem console (`no-cli`) e com cotas.
