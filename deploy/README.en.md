[🇧🇷 Português](README.md) · 🇺🇸 English

# Tossbox server

The server is **optional**. Without it, Tossbox works on the local network as always. With it, two **paired**
devices find each other on any network (home and 4G, for example): the server only introduces them; files go
straight between the two over WebRTC, encrypted. When the network blocks a direct connection, they go through
**coturn** (TURN relay), still end-to-end encrypted: the server cannot read the files.

- `tossbox-server`: static Go binary (~9 MB), WebSocket signaling, Ed25519-key accounts, invites, pairing with
  a 6-digit code or QR, short-lived TURN credentials.
- `coturn`: Ubuntu's (`apt install coturn`), with the minimal configuration in `turnserver.conf.example`.
- Small footprint: the server uses about 10 MB idle; a 256 MB VM with 1 vCPU is enough.

The main path is **systemd, no Docker**.

## Ports

| Port | What for | Who must reach it |
| --- | --- | --- |
| 443/tcp (HTTPS) | page, API and WebSocket | devices (through the proxy, or directly in autocert mode) |
| 80/tcp | proxy mode: only the reverse proxy; autocert mode: Let's Encrypt | proxy / internet |
| 3478/udp and 3478/tcp | STUN and TURN (coturn) | internet, **not through the proxy** |
| 49160–49200/udp | coturn relay | internet |

Behind NAT, forward 3478 (udp+tcp) and 49160–49200/udp on the router straight to the server.

## Install

```sh
tar -xzf tossbox-server-0.2.0-alpha-linux-amd64.tar.gz
cd tossbox-server-0.2.0-alpha-linux-amd64
sudo apt install coturn
```

### Mode 1: behind a reverse proxy (Nginx Proxy Manager, Caddy, Nginx)

The proxy handles HTTPS and the certificate; `tossbox-server` speaks plain HTTP on the internal network.

```sh
sudo ./install.sh --public-url https://share.example.com \
     --listen 192.0.2.10:80 --trusted-proxy 192.0.2.2 \
     --coturn 203.0.113.10/192.0.2.10
```

- `--listen`: the server's internal IP and the port the proxy forwards to.
- `--trusted-proxy`: the proxy's IP. Only from it does the server accept `X-Forwarded-For` (the real client IP,
  used for the pairing attempt limit). Repeatable; ranges work (`192.0.2.0/24`).
- `--coturn PUBLIC_IP/INTERNAL_IP`: writes `/etc/turnserver.conf` with the same secret and starts coturn.

On the proxy, create the host `share.example.com` pointing to `http://192.0.2.10:80`, with a Let's Encrypt
certificate and **WebSocket enabled** (in Nginx Proxy Manager: "Websockets Support"). In plain Nginx:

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

Server firewall (ufw), for example: port 80 only for the proxy's network; 3478 and the relay range open.

```sh
sudo ufw allow from 192.0.2.0/24 to any port 80 proto tcp
sudo ufw allow 3478
sudo ufw allow 49160:49200/udp
```

### Mode 2: automatic certificate (no proxy)

The server gets its own certificate from Let's Encrypt. Ports 80 and 443 must be open to the internet and DNS
must point to it.

```sh
sudo ./install.sh --mode autocert --public-url https://share.example.com --email you@example.com \
     --coturn 203.0.113.10
sudo ufw allow 80/tcp; sudo ufw allow 443/tcp; sudo ufw allow 3478; sudo ufw allow 49160:49200/udp
```

To test without using up Let's Encrypt's rate limit, set `staging = true` in `[autocert]` first.

## First device

By default only devices with an invite can join. On the server:

```sh
sudo tossbox-server invite          # a code like ABCD-EFGH, valid 24 h, for one device
```

In Tossbox on the computer: **Settings → Tossbox server**, address `https://share.example.com`, the invite,
then **Join**. Other devices need no invite: in **Pair a device**, one shows the code (or QR) and the other
enters it.

## Web app

The server also serves the web app at its own address (`https://share.example.com`). For a phone without
Tossbox: on the computer, **Settings → Tossbox server → Show code**, and point the phone camera at the QR
code; the browser opens the app and pairs right away. In Chrome and Edge, **Install app** puts Tossbox on the
home screen. The app needs HTTPS (both modes above provide it).

## Check

```sh
systemctl status tossbox-server coturn
curl -s https://share.example.com/healthz          # ok
curl -s https://share.example.com/v1/info          # version and whether TURN is configured
sudo tossbox-server check                          # validates /etc/tossbox/server.toml
journalctl -u tossbox-server -f
```

If `/healthz` answers but devices stay on "Connecting…", WebSocket is not getting through the proxy: check
WebSocket support and `proxy_read_timeout` (the server pings every 25 s).

## Files

| Path | What |
| --- | --- |
| `/usr/local/bin/tossbox-server` | the server |
| `/etc/tossbox/server.toml` | configuration (template in `server.toml.example`) |
| `/var/lib/tossbox/state.json` | devices and pairings |
| `/var/lib/tossbox/invites/` | unused invites |
| `/etc/turnserver.conf` | coturn (the previous one is kept as `.antes-tossbox.*`) |
| `/etc/systemd/system/tossbox-server.service` | systemd unit (user `tossbox`, not root) |

Update: run `install.sh` from the new package (configuration is kept). Remove: `sudo ./install.sh --uninstall`.

## Docker (optional)

Not the main path, but the binary is static and runs on an empty image:

```dockerfile
FROM scratch
COPY tossbox-server /tossbox-server
ENTRYPOINT ["/tossbox-server", "-config", "/etc/tossbox/server.toml"]
```

Mount `/etc/tossbox` and `/var/lib/tossbox` as volumes. coturn is better outside the container (or with
`network_mode: host`), because of the UDP port range.

## Security

- The server only forwards the "introduction" (WebRTC offers) between paired devices. Each device signs its
  DTLS fingerprint with its own Ed25519 key, and the other checks it against the key stored at pairing: not
  even the server can get in the middle.
- TURN credentials last 1 h and are made with the secret shared with coturn.
- coturn cannot reach the internal network (`denied-peer-ip`), has no console (`no-cli`) and has quotas.
