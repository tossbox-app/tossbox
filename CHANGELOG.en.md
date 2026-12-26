[🇧🇷 Português](CHANGELOG.md) · 🇺🇸 English

# Changelog

## In development

- **Resume partial files** between two Tossbox devices: if the connection drops, sending continues where it
  stopped, in the same session or in a new send of the same file, with a SHA-256 check at the end. With
  LocalSend everything works as before (compatible extension, see
  [PROTOCOLO-LOCALSEND.md](docs/PROTOCOLO-LOCALSEND.md)).
- Receive events always arrive in order (before, "finished" could overtake the last file).
- `tossbox --send FILE...` (files and folders) opens a "Send to…" window with live devices; if Tossbox is
  already open, the window opens there. Meant for file managers' "Share" menus.
- The window asks for the PIN and shows notifications for transfers started by other programs through the
  API too (before, only for its own). New: `POST /v1/transfers/{id}/pin` retries a send stopped for a PIN.
- Turn receiving on and off without stopping the core: `tossbox --receiving on|off|status`, `GET`/`PUT
  /v1/receiving` and a "Receive files" tray item. Turning it on restores the previous choice.
- System-wide install: `sudo ./install.sh --prefix /opt/tossbox` (commands in `/usr/local/bin`).
- "About Tossbox" window (version, license, project page), in the tray menu and in Settings.
- The window class (WM_CLASS) and app id are now `tossbox` (it used to show `__main__.py`).
- ARM 64-bit package: `make package-arm64` (and `make release-assets` builds everything).

## 0.1.0-alpha — December 25, 2026

First version: a Linux app that sends and receives on the local network, compatible with LocalSend.

### Core (`tossboxd`, Go, static binary)
- LocalSend protocol v2: multicast discovery (`224.0.0.167:53317`), answers via `register` and multicast,
  HTTP sweep of the /24 when multicast finds nobody.
- HTTPS with its own self-signed certificate (RSA-2048), also used as the client certificate (mTLS); the
  announced SHA-256 fingerprint is checked on both ends.
- Send and receive files and folders, with progress, cancel from either side, optional PIN (with an attempt
  limit), SHA-256 check when provided and retry of a failed file.
- Text messages and links (shown as a message by LocalSend and Tossbox).
- Who can send: everyone, favorites only or nobody; auto-accept from favorites; "always accept from this
  device".
- History, settings in `~/.config/tossbox/tossbox.toml` and a local API for the interface (unix socket with
  a token, real-time events).
- Pluggable routes: the server route (alpha 0.2) plugs in without changing the interface.

### Interface (Python 3 + PyQt5)
- macOS-style window: clean toolbar, a "radar" view with devices around "This computer", drag and drop onto
  a device, progress cards.
- Incoming request with file list and sizes, messages, PIN, history with "Show in folder".
- Settings applied instantly: name, folder, who can send, favorites, PIN, light/dark theme, icon, language
  (Portuguese or English), open at login, LocalSend compatibility and the "Server" section (coming in 0.2).
- Tray icon that follows the light or dark theme.

### Quality
- Protocol tests, end-to-end tests with two instances, interop with the official LocalSend CLI, and
  headless interface tests.
- `.tar.gz` package with an installer for `~/.local` (no root) and a `.deb`.
