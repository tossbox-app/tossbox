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
  <img alt="Status: alpha 0.4" src="https://img.shields.io/badge/status-alpha%200.4-orange">
  <img alt="License Apache 2.0" src="https://img.shields.io/badge/license-Apache%202.0-green">
</p>

---

> **🧪 Alpha 0.4 is out!** A Linux app, an **Android app**, an optional self-hosted server and a web app for
> phones.
> Download it from [Releases](https://github.com/tossbox-app/tossbox/releases) and see how to
> [install](#installing) the app and [the server](#installing-the-server). It's a test release (pre-release):
> **the server part is still being validated in real-world use** and may change.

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

## What's in alpha 0.4

- **Android app (new, alpha):** sends to and receives from Tossbox and the LocalSend apps on the same Wi-Fi
  and devices paired through your server, shows up in the **Share** menu and resumes transfers. See
  [Android](#android) below

- **LocalSend-compatible local sending:** finds devices on its own (multicast and, if needed, a network
  sweep), sends files, folders, text and links, and talks to the official LocalSend apps in both directions
- **Resume of interrupted transfers** between two Tossbox devices: if the connection drops, the transfer picks
  up where it stopped, with a SHA-256 check at the end
- **Optional self-hosted server** ([deploy/](deploy/README.en.md)): pairing with a 6-digit code or QR; then a
  paired device goes over the local network when it is nearby and through the server when it is not, by direct
  WebRTC or, if the networks block it, relayed by TURN (coturn), always end-to-end encrypted; each transfer
  shows its path
- **Installable web app (PWA)** at your server's address (like `https://share.example.com`): works in the
  browser of any phone or computer, no app store needed; open it on your phone, point the camera at the QR code
  under **Settings → Tossbox server → Show code** on the computer, and you're done. Installable on the home
  screen; on Android, it shows up in the **Share** menu
- **Linux desktop app** (amd64 and arm64): "radar" window with devices around **This computer**, drag and
  drop, confirmation request with the file list, optional PIN, history with **Show in folder**, tray icon,
  light/dark theme, Portuguese and English, and commands for system panels (`tossbox --send`,
  `tossbox --receiving on|off`)

<p align="center">
  <img src="docs/imagens/web-principal-claro.png" width="40%" alt="Tossbox web app on a phone, light theme">
  <img src="docs/imagens/web-principal-escuro.png" width="40%" alt="Tossbox web app on a phone, dark theme">
</p>

## Status

Local sending (LocalSend compatible) and the Linux app are the most tested parts. The **self-hosted server**
(pairing, WebRTC, TURN) and the **web app** are new: they work in our tests but are still being validated in
real-world use, across different networks. Reports in [Issues](https://github.com/tossbox-app/tossbox/issues)
help a lot.

## Roadmap

1. **More real-world testing of the server:** mobile networks, carrier-grade NAT, TURN relaying, different
   devices
2. **Android app in the stores:** F-Droid first (coming soon), then Google Play; for now, the APK is in
   Releases (see below)
3. **1.0 stable**, only after the two steps above

### Android

**App for Android 8 or newer (alpha).** Download `tossbox-0.4.0-alpha-android.apk` from
[Releases](https://github.com/tossbox-app/tossbox/releases), open it on the phone and allow installing from
unknown sources when Android asks. Later versions install over it. **On F-Droid: coming soon.** On Google Play:
later.

The app uses the same Go core as the Linux app (compiled with `gomobile`) and its own Kotlin interface with
Material 3: it sends to and receives from Tossbox and the LocalSend apps on the same Wi-Fi, and from devices
paired through your server, shows up in the **Share** menu, asks before receiving, saves to
**Download/Tossbox** and resumes interrupted transfers. No Google Play Services and no trackers. The code lives
in [android/](android/README.md).

To check the APK (`apksigner verify --print-certs`), the signing certificate's SHA-256 is
`404754de4a7a5cd7f31a313b32dac28d7945ac58d20f832b18e4ac6e0421a9fd`.

**iPhone and iPad:** use your server's **web app**, the recommended way: open it in Safari, tap Share ▸ Add
to Home Screen, and it works like an app. There will be no App Store app. As an advanced option, later on, we
may offer an unsigned IPA for people who sideload it themselves with SideStore or AltStore (with a free Apple
account, the app has to be refreshed every 7 days).

Later: Windows and macOS, more packages (.deb, Flatpak, AppImage), a Docker image for the server and a
security audit of the protocol.

Each release's history is in the [CHANGELOG](CHANGELOG.en.md).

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
make package      # builds dist/tossbox-0.4.0-alpha-linux-amd64.tar.gz
make deb          # optional: builds a .deb (needs dpkg-deb)
```

Other targets: `make test-race` (race detector, needs gcc), `make build-arm64` and `make interop` (downloads
the official LocalSend CLI, checks its SHA-256 and tests the two talking to each other).

Android app (alpha): `make android` builds `dist/tossbox-0.4.0-alpha-android.apk` and `make android-test` runs
its tests. It needs a JDK, the Android SDK, the NDK and `gomobile`; see [android/README.md](android/README.md).

## Installing

For your user only, no root (into `~/.local`):

```sh
tar -xzf tossbox-0.4.0-alpha-linux-amd64.tar.gz
cd tossbox-0.4.0-alpha-linux-amd64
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

On a Raspberry Pi and other 64-bit ARM machines, use the `linux-arm64` package.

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

## Installing the server

The server is optional and, in this alpha, **experimental**: it is only needed to send when devices are on
different networks and to serve the web app. In short, on a Linux machine with systemd (a 256 MB RAM VM is enough):

```sh
tar -xzf tossbox-server-0.4.0-alpha-linux-amd64.tar.gz
cd tossbox-server-0.4.0-alpha-linux-amd64
sudo apt install coturn
sudo ./install.sh --public-url https://share.example.com ...   # see the options in deploy/
sudo tossbox-server invite                                      # invite for the first device
```

The step-by-step guide, the ports and both modes (behind a reverse proxy or with an automatic Let's Encrypt
certificate) are in [deploy/README.en.md](deploy/README.en.md).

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
