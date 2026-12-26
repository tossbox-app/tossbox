[🇧🇷 Português](COMO-FUNCIONA.md) · 🇺🇸 English

# How Tossbox works

> Design document. It describes how Tossbox **will** work; details may change before 1.0.

## Overview

```mermaid
flowchart TB
    subgraph Home["Same network"]
        A["Tossbox app<br/>(Linux)"] <-->|"LocalSend v2<br/>HTTPS + multicast"| B["LocalSend or Tossbox app<br/>(phone, Windows, Mac)"]
    end
    subgraph Internet
        S["Tossbox server<br/>(self-hosted)"]
        T["TURN relay<br/>(same server)"]
    end
    A <-->|"signaling<br/>WebSocket/HTTPS"| S
    C["Web app or Tossbox<br/>on another network"] <-->|"signaling"| S
    A <-.->|"direct WebRTC<br/>(encrypted)"| C
    A <-.->|"if blocked"| T <-.-> C
```

Three pieces:

1. **Tossbox app** (client): runs in the background, announces the device, sends and receives. It has a tray
   icon, a send window and settings. **Linux** first; Windows and macOS later.
2. **Tossbox server** (optional): a small program you install on your own server. It introduces devices,
   serves the web app and includes a relay (TURN) for when a direct connection is impossible.
3. **Web app**: served by the server, runs in the browser and can be installed to the home screen (PWA).

## Route 1: the local network (LocalSend compatible)

Tossbox implements the open, documented **LocalSend v2 protocol**:

- **Discovery:** each device announces its name, type and certificate fingerprint over UDP multicast
  (`224.0.0.167`, port `53317`) and answers whoever looks for it. If multicast is blocked, an HTTP sweep of
  the subnet is the fallback.
- **Transfer:** an HTTPS API on port `53317`. The sender asks to send (a file list), the receiver accepts or
  declines, then the files follow. Between two Tossbox devices, a file that stopped halfway continues where it
  stopped (a compatible extension; with LocalSend it is sent again from the start).
- **Security:** each device has its own certificate; the announced fingerprint is checked on connection.

A summary of the protocol, pinned to the spec version we follow and with notes on what Tossbox does at each
point, is in [PROTOCOLO-LOCALSEND.md](PROTOCOLO-LOCALSEND.md).

Because it speaks the same protocol, Tossbox **sends to and receives from the official LocalSend apps**
(Android, iOS, Windows, macOS and Linux) with no setup.

## Route 2: through your server

When the target is a **paired device** that isn't on the local network, Tossbox uses the configured server:

```mermaid
sequenceDiagram
    participant A as Device A
    participant S as Tossbox server
    participant B as Device B
    A->>S: connects (WebSocket over HTTPS), identifies with its key
    B->>S: connects, identifies with its key
    A->>S: "I want to send to B" + signed WebRTC offer
    S->>B: forwards the offer
    B->>S: signed WebRTC answer
    S->>A: forwards the answer
    A-->>B: direct WebRTC data channel (DTLS)
    Note over A,B: with no direct path, the channel goes through the server's TURN, still encrypted
    A->>B: files
```

- **Signaling:** the server only exchanges what devices need to find each other (offers, answers and network
  candidates).
- **Direct connection:** WebRTC, with NAT traversal through STUN. This is the path on most networks.
- **Relay (TURN):** when both networks block a direct connection (some mobile and corporate networks), traffic
  goes through the server. Relay credentials are short-lived and only devices registered on the server get
  them, so nobody else can use your bandwidth.

## Pairing and identity

- Each device creates an **Ed25519 key pair** on first run: that is its identity.
- **Pairing** exchanges these keys once, with a **6-digit code** or a **QR code**, through the server. The QR
  also carries the server address, to set up a phone in one go. The key is kept on the device
  (`~/.config/tossbox/paired.json`): if the server later shows a different key, the connection is refused.
- To join the server, the first device uses an **invite** (`sudo tossbox-server invite`); others join by
  pairing with a device that already joined.
- On server routes, each side **signs** its WebRTC connection fingerprint with its key. The other side checks
  the signature against the paired key. Neither the server nor anyone in the middle can impersonate a device
  or read the data.

## What the server stores

- The **public keys** of registered devices and who is paired with whom.
- **No files and no content.** Data only passes through it when relayed, end-to-end encrypted.
- Minimal operational logs, without file names.

## App settings

Everything that changes behaviour lives in Settings (applied instantly):

| Setting | Options |
|---|---|
| Device name | what others see |
| Receive folder | where files arrive (default `~/Downloads/Tossbox`) |
| Who can send to me | everyone on the network · favorite devices only · nobody |
| Auto-accept | from favorite devices · from a device marked "always accept" · never |
| PIN | ask senders for a PIN (optional) |
| LocalSend compatibility | on (default) or off; port (default `53317`) |
| Appearance | automatic (follows the system), light or dark |
| Icon theme | blue, orange, green, purple, pink, graphite, light, monochrome or automatic |
| Language | Portuguese (default) or English |
| Open at login | off by default |
| Server | address (e.g. `https://share.example.com`), on or off, invite and paired devices (**Tossbox server** section) |

**Favorites** are the devices you mark in the main window (click a device → **Favorite**) plus the devices
paired through the server, which count as favorites. To count as a favorite, a device must prove its
identity (certificate checked on connection).

Example configuration file (`~/.config/tossbox/tossbox.toml`, written by the app):

```toml
[device]
name = "Notebook da Maria"
type = "desktop"          # "desktop" | "mobile" | "server" | "headless" | "web"
model = "Linux"

[receive]
folder = "~/Downloads/Tossbox"
who_can_send = "paired"   # "everyone" | "paired" (favorites) | "nobody"
auto_accept = true        # auto-accept from favorites
pin = ""                  # empty = no PIN

[network]
localsend = true
port = 53317

[interface]
appearance = "auto"       # "auto" | "light" | "dark"
icon_theme = "auto"
language = "pt-BR"        # "pt-BR" | "en"
autostart = false

[server]                  # optional
enabled = false
address = "https://share.example.com"
```

## How the app is built

- **`tossboxd`**, the Go core (static binary), does discovery, sending and receiving, and keeps the history
  and favorite and paired devices. Each way of sending is a "route": the local network (LocalSend) and the
  server (WebRTC with [Pion](https://github.com/pion/webrtc)). A paired device on the local network goes over
  the local network; if it is not there, or does not answer there, it goes through the server.
- The **interface** (Python 3 + PyQt5) talks to the core through a local API on a unix socket
  (`$XDG_RUNTIME_DIR/tossbox/control.sock`), protected by a random token, and receives events in real time.
  Each transfer shows how it went: local network, server direct or server relayed.
- If the interface closes, the core keeps running until you choose **Quit** in the tray.
- The server protocol (signaling and data channel) is in [PROTOCOLO-SERVIDOR.md](PROTOCOLO-SERVIDOR.md).

## The server

- **`tossbox-server`**: a static Go binary with **systemd** (no Docker), plus Ubuntu's **coturn** for the
  relay. It fits a **256 MB RAM, 1 vCPU** VM: idle, the server uses about 7 MB and coturn about 17 MB; during a
  50 MB relay they stayed at 9 MB and 18 MB.
- **Two ways to publish it:** behind a **reverse proxy** that already has HTTPS (Nginx Proxy Manager, Caddy,
  Nginx, with WebSocket enabled) or with an **automatic certificate** from Let's Encrypt on the server itself.
- **Ports:** `443/tcp` (through the proxy or direct), `3478/udp+tcp` (STUN/TURN, not through the proxy) and a
  UDP range for the relay (e.g. `49160-49200`).
- **Bandwidth is what matters most**, and only when the relay is used.
- Installation, both modes and optional Docker: [deploy/README.md](../deploy/README.md).

## Technical choices (initial)

- **Core in Go:** one small, dependency-free binary for Linux, Windows and macOS; WebRTC with
  [Pion](https://github.com/pion/webrtc). The same code powers the app and the server.
- **Native UI per system**, starting with Qt on Linux, talking to the core.
- **Web app** without a heavy framework, using the browser's own WebRTC.
