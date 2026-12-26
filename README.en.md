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
  <img alt="Status: in development" src="https://img.shields.io/badge/status-in%20development-orange">
  <img alt="Next: alpha 0.1" src="https://img.shields.io/badge/next-alpha%200.1-blue">
  <img alt="License Apache 2.0" src="https://img.shields.io/badge/license-Apache%202.0-green">
</p>

---

> **A new project, under construction.** There is nothing to download yet. **Alpha 0.1** is coming soon:
> follow [Releases](https://github.com/tossbox-app/tossbox/releases) or ⭐ / *Watch* the repository.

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
| **Tossbox server** | Optional and self-hosted: introduces devices outside the local network, provides the fallback relay and serves the web app. Runs on a small server (512 MB RAM and 1 vCPU are enough) as a single container. |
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
| **alpha 0.1** | Linux app: send and receive on the local network, LocalSend compatible, tray and settings |
| alpha 0.2 | Self-hosted server, pairing and automatic switching outside the local network |
| alpha 0.3 | Installable web app (phones and computers without the app) |
| beta | Windows and macOS, packages (.deb, Flatpak, AppImage) and a Docker image for the server |
| 1.0 | Stable, with a security audit of the protocol |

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
