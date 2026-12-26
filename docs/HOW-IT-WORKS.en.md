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
  declines, then the files follow, with resume if the connection drops.
- **Security:** each device has its own certificate; the announced fingerprint is checked on connection.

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
- **Pairing** exchanges these keys once, with a **6-digit code** or a **QR code**, on the local network or
  through the server. The QR also carries the server address, to set up a phone in one go.
- On server routes, each side **signs** its WebRTC connection fingerprint with its key. The other side checks
  the signature against the paired key. Neither the server nor anyone in the middle can impersonate a device
  or read the data.

## What the server stores

- The **public keys** of registered devices and who is paired with whom.
- **No files and no content.** Data only passes through it when relayed, end-to-end encrypted.
- Minimal operational logs, without file names.

## App settings

| Setting | Options |
|---|---|
| Device name | what others see |
| Download folder | where files arrive |
| Who can send to me | everyone on the network · paired devices only · nobody |
| Auto-accept | from my paired devices · never |
| Server | address (e.g. `https://share.example.com`), on or off |
| LocalSend compatibility | on (default) or off |
| Icon theme | blue, orange, green, purple, pink, graphite, light, monochrome or automatic |

Example configuration file (`~/.config/tossbox/tossbox.toml`):

```toml
[device]
name = "Maria's laptop"

[receive]
folder = "~/Downloads/Tossbox"
who_can_send = "paired"   # "everyone" | "paired" | "nobody"
auto_accept = true

[server]
enabled = true
address = "https://share.example.com"
```

## The server

- **Requirements:** Linux with Docker, **512 MB RAM, 1 vCPU and a few GB of disk**; a public IPv4; a host name
  with HTTPS (the certificate is obtained automatically via Let's Encrypt).
- **Ports:** `443/tcp` (site, web app and signaling), `3478/udp+tcp` (STUN/TURN) and a UDP range for the relay
  (e.g. `49160-49200`).
- **Bandwidth is what matters most**, and only when the relay is used; memory and CPU are barely touched.
- One command to start it (preview, subject to change):

```bash
docker run -d --name tossbox-server --restart unless-stopped \
  -p 443:443 -p 3478:3478 -p 3478:3478/udp -p 49160-49200:49160-49200/udp \
  -v tossbox-data:/data -e TOSSBOX_DOMAIN=share.example.com \
  ghcr.io/tossbox-app/tossbox-server
```

## Technical choices (initial)

- **Core in Go:** one small, dependency-free binary for Linux, Windows and macOS; WebRTC with
  [Pion](https://github.com/pion/webrtc). The same code powers the app and the server.
- **Native UI per system**, starting with Qt on Linux, talking to the core.
- **Web app** without a heavy framework, using the browser's own WebRTC.
