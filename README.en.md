<p align="center">
  <img src="brand/icons/azul/tossbox-azul-256.png" width="128" alt="Tossbox icon">
</p>

<h1 align="center">Tossbox</h1>

<p align="center">
  <b>Send files to any device. Nearby or anywhere.</b><br>
  Open source, lightweight, cross-platform and LocalSend compatible.
</p>

<p align="center">
  <a href="README.md">🇧🇷 Português</a> · 🇺🇸 English
</p>

<p align="center">
  <img alt="Status: alpha 0.1" src="https://img.shields.io/badge/status-alpha%200.1-orange">
  <img alt="Next: alpha 0.2" src="https://img.shields.io/badge/next-alpha%200.2-blue">
  <img alt="License Apache 2.0" src="https://img.shields.io/badge/license-Apache%202.0-green">
</p>

---

> **🎉 Alpha 0.1 is out!** A Linux app that sends and receives on the local network, LocalSend compatible.
> Download it from [Releases](https://github.com/tossbox-app/tossbox/releases) and see how to
> [install](#installing) it. It's a test release: the server (0.2) and the web app (0.3) are already in the code and ship in the next release.

<p align="center">
  <img src="docs/imagens/mac-principal-claro.png" width="49%" alt="Tossbox main window, light theme">
  <img src="docs/imagens/mac-recebido-escuro.png" width="49%" alt="Tossbox main window, dark theme, after receiving files">
</p>

<sub>The interface defaults to Brazilian Portuguese; English can be picked in Settings.</sub>

## What it is

Tossbox is an app to **send files, photos, text and links between your devices**: computers, phones and
tablets, on any system. Pick the device, drop the file, done.

It brings together the best of two worlds:

- **On the same network (Wi-Fi or cable):** it sends directly, device to device, with no internet and no
  server. It speaks the open [LocalSend](https://github.com/localsend/localsend) protocol, so it also works
  with the LocalSend apps you already have on your phone or computer.
- **Away from home:** if the device isn't on the same network and you have set up **your own server**
  (self-hosted), Tossbox switches to it on its own. The file still travels directly between the devices,
  encrypted; the server only introduces them.

No account, no third-party cloud, no ads and no tracking.

## How it works

```mermaid
flowchart TB
    A["📤 Your device"] -->|"1. looks on the local network"| B{"Found?"}
    B -->|yes| C["📥 Direct transfer<br/>(LocalSend protocol)"]
    B -->|no| D{"Server<br/>configured?"}
    D -->|no| E["Says the device<br/>isn't nearby"]
    D -->|yes| F["🛰️ Your Tossbox server<br/>introduces the devices"]
    F --> G["📥 Direct transfer over the internet<br/>(WebRTC, encrypted)"]
    G -.->|"if networks block it"| H["🔁 Relay through the server<br/>(still encrypted)"]
```

1. **Local network first.** Tossbox announces itself and looks for devices on the network. Found: direct transfer.
2. **Then your server.** If the paired device isn't nearby, the app asks the server to introduce both and
   opens a direct connection between them over the internet.
3. **Relay as a last resort.** If both networks block a direct connection, the server relays the data
   without being able to read it.

Details in [How it works](docs/HOW-IT-WORKS.en.md).

## The parts of the project

| Part | What it does |
|---|---|
| **Tossbox app** (client) | Sends and receives. Linux first; then Windows and macOS. |
| **Tossbox server** | Optional and self-hosted: introduces devices outside the local network, provides the fallback relay and serves the web app. One binary with systemd plus coturn; fits a 256 MB RAM, 1 vCPU VM ([deploy/](deploy/README.en.md)). |
| **Web app** | Served by your server: works in any phone or computer browser and can be installed to the home screen, no app store needed. |

## Highlights

- **LocalSend compatible** on the local network
- **Automatic route switching:** local network → your server → relay
- **Pair once**, with a code or QR; afterwards devices recognize each other at home or away
- **End-to-end encryption** and verified device identities
- **Fully configurable:** device name, download folder, who can send to you, auto-accept from your own
  devices, server on or off
- **Lightweight:** runs in the background using almost nothing
- **Icons for every theme:** blue, orange, green, purple, pink, graphite, light and monochrome
  (see [brand/](brand/README.md))

## Roadmap

| Version | Contents |
|---|---|
| alpha 0.1 | Linux app: send and receive on the local network, LocalSend compatible, tray and settings |
| alpha 0.2 | Self-hosted server, pairing and automatic switching outside the local network |
| **alpha 0.3** | Installable web app (phones and computers without the app) |
| beta | Windows and macOS, packages (.deb, Flatpak, AppImage) and a Docker image for the server |
| 1.0 | Stable, with a security audit of the protocol |

## Alpha 0.3 (in development)

- **Web app** at your server's address (like `https://share.example.com`): open it on your phone, point the
  camera at the QR code under **Settings → Tossbox server → Show code** on the computer, and you're done
- Sends and receives files and text with your devices and other paired browsers, from any network
- Installable on the home screen; on Android, it shows up in the **Share** menu

<p align="center">
  <img src="docs/imagens/web-principal-claro.png" width="40%" alt="Tossbox web app on a phone, light theme">
  <img src="docs/imagens/web-principal-escuro.png" width="40%" alt="Tossbox web app on a phone, dark theme">
</p>

## Alpha 0.2 (in development)

- **Your own server** ([deploy/](deploy/README.en.md)): `tossbox-server` with systemd and coturn, behind a
  reverse proxy (such as Nginx Proxy Manager) or with an automatic certificate
- **Pairing** with a 6-digit code or QR, in **Settings → Tossbox server**; the first device joins with an
  invite (`sudo tossbox-server invite`)
- **Automatic switching:** a paired device goes over the local network when it is nearby and through the
  server when it is not, direct (WebRTC) or relayed by TURN, always encrypted; each transfer shows its path
- Half-sent files resume where they stopped, on both routes
- For Pomar OS and other systems: `tossbox --send`, `tossbox --receiving on|off` and an `/opt/tossbox` install

## Alpha 0.1

What already works (Linux):

- Finding devices on the local network (multicast and, if needed, a network sweep) and showing them on a
  "radar" around **This computer**
- Sending files, folders, text and links: by dragging onto a device, with the **Send…** button or from the tray
  icon
- Receiving with a confirmation request (file list and sizes, **Always accept from this device**), optional
  PIN, progress, cancel and a history with **Show in folder**
- Talking to the official LocalSend apps in both directions (tested with LocalSend 1.19)
- Settings applied instantly: name, folder, who can send (everyone, favorites only, nobody), auto-accept from
  favorites, PIN, light/dark theme, icon, language (Portuguese or English), open at login

<details>
<summary>More screenshots</summary>

| Light | Dark |
|---|---|
| ![Incoming request](docs/imagens/pedido-claro.png) | ![Incoming request](docs/imagens/mac-pedido-escuro.png) |
| ![Message received](docs/imagens/mensagem-claro.png) | ![Message received](docs/imagens/mensagem-escuro.png) |
| ![Settings](docs/imagens/ajustes-claro.png) | ![Settings](docs/imagens/ajustes-escuro.png) |
| ![History](docs/imagens/historico-claro.png) | ![History](docs/imagens/historico-escuro.png) |

</details>

## Building

You need **Go 1.27 or newer** (standard library only; the core is a static binary, no cgo) and, for the
interface, **Python 3** with **PyQt5** (on Ubuntu/Debian: `sudo apt install python3-pyqt5`).

```sh
git clone https://github.com/tossbox-app/tossbox.git
cd tossbox
make build        # builds dist/tossboxd
make test         # core, end-to-end and interface tests
make run          # runs Tossbox straight from the source tree
make package      # builds dist/tossbox-0.1.0-alpha-linux-amd64.tar.gz
make deb          # optional: builds a .deb (needs dpkg-deb)
```

Other targets: `make test-race` (race detector, needs gcc), `make build-arm64` and `make interop` (downloads
the official LocalSend CLI, checks its SHA-256 and tests the two talking to each other).

## Installing

For your user only, no root (into `~/.local`):

```sh
tar -xzf tossbox-0.1.0-alpha-linux-amd64.tar.gz
cd tossbox-0.1.0-alpha-linux-amd64
./install.sh
```

Then open **Tossbox** from the application menu or with `~/.local/bin/tossbox`. To remove it:
`./install.sh --uninstall` (your settings in `~/.config/tossbox` are kept).

For every user on the computer (as root), in a system folder, with the commands in `/usr/local/bin`:

```sh
sudo ./install.sh --prefix /opt/tossbox
# optional: --bindir /usr/local/bin --sharedir /usr/local/share (the defaults)
sudo ./install.sh --uninstall --prefix /opt/tossbox
```

This gives `/opt/tossbox/{bin,ui,icons}`, the `tossbox` and `tossboxd` commands in `/usr/local/bin`, the menu
entry in `/usr/local/share/applications` and icons in `/usr/local/share/icons`. Each user keeps their own
settings.

### Command line

```sh
tossbox                       # opens the window (or raises the open one)
tossbox --hidden              # starts in the tray only
tossbox --send photo.jpg Dir  # pick who to send to (for "Share" menus)
tossbox --receiving off       # turns receiving off (on / status); --json for scripts
```

`--receiving` opens no window: it is meant for system panels. Receiving off declines every request (the same
as "Who can send: Nobody"), but the core keeps running and this computer can still send; turning it back on
restores the previous choice. Local API: `GET`/`PUT /v1/receiving` with `{"enabled": false}`.

If the computer has a firewall, allow port **53317** (TCP and UDP) on the local network; otherwise other
devices cannot find this one. On Ubuntu with ufw: `sudo ufw allow 53317`.

## Quick answers

**Do I need a server?** No. At home or at the office, on the same network, it works with nothing else. The
server is only for sending when devices are on different networks.

**Do my files go through the server?** Usually not: it only introduces the devices. When networks prevent a
direct connection, data goes through it **encrypted**, and it can't read it.

**Why not just LocalSend?** LocalSend is great and Tossbox speaks the same protocol. Tossbox adds a route
through your own server for when devices aren't on the same network.

## Get involved

Ideas, questions and bug reports are welcome in [Issues](https://github.com/tossbox-app/tossbox/issues).
To contribute code, see [CONTRIBUTING.en.md](CONTRIBUTING.en.md). Security issues: [SECURITY.md](SECURITY.md).

## License

[Apache 2.0](LICENSE). LocalSend is an independent project; Tossbox is not affiliated with its authors and
only implements the open protocol they published.
