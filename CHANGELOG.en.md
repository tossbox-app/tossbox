[🇧🇷 Português](CHANGELOG.md) · 🇺🇸 English

# Changelog

## In development

Next steps: more real-world testing of the server, the Android app on F-Droid (and later on Google Play) and
only then 1.0 stable.

## 0.4.0-alpha — December 26, 2026

Pre-release. First version with the **Android app** (signed APK in Releases). The self-hosted server and the web
app are still **experimental**.

### Android app
- **Native app for Android 8 or newer**, in `android/`: the Linux app's Go core compiled with `gomobile` (one
  protocol implementation) and a Kotlin interface with Jetpack Compose and Material 3, in Portuguese and
  English, light and dark, with the brand's adaptive icon.
- Sends and receives on the local network with Tossbox and the LocalSend apps (multicast with a
  `MulticastLock`), adds devices by address, and uses the Tossbox server for paired devices (the desktop app's
  QR code or a 6-digit code; the key in the QR is checked).
- **Share ▸ Tossbox** from any app (files, photos, texts and links), file and photo pickers, sending text.
  Picked files reach the core as file descriptors, without a copy.
- Receiving in a foreground service with a persistent notification (and a button to stop), confirmation
  prompt (on screen or in the notification), PIN and favourites as on the desktop, files saved to
  **Download/Tossbox**, and resume of interrupted transfers.
- No Google Play Services, no trackers and only free dependencies; store texts in
  `fastlane/metadata/android`. `make android` and `make android-test`.
- Core: network interfaces are read in a way that works on Android 11+, and files to send can come from a
  source other than a path (used by the Android app). Nothing changes in the Linux app.
- Installing: download `tossbox-0.4.0-alpha-android.apk` from the GitHub Releases and allow installing from
  unknown sources. `versionCode` 4000; later versions install over it (same signing key).

### Fixes (core, for both the desktop and Android)
- **Port in use:** if port 53317 is taken (for example by the official LocalSend app open on the same
  device), Tossbox uses the first free one of the next 10 and announces it, so other devices find it. The
  status shows the port in use (`port`) and the configured one (`preferred_port`); the Android app shows a
  non-blocking note and, only if no port works, the error with a hint to close LocalSend. Multicast still
  shares its port with LocalSend. Restarting the local network closes the old port before opening it again.
- **"Always accept from this device"** is now saved for devices seen only through the server too (it used to
  fail with "unknown device" silently); on the desktop an error while setting it is shown.

### Project
- **Single version** in the `VERSION` file for the desktop app, the server, the web app and Android
  (`make check-version` checks the copies in the code and runs with `make test-go`).
- New Android `versionCode` scheme: `(MAJOR*10000 + MINOR*100 + PATCH) * 10 + N` (0.4.0-alpha = 4000).
- Android build ready for F-Droid: pinned Go and NDK (`android/versoes.env`), `gomobile` built from source at
  the `go.mod` version, unsigned APK when there is no key, no `baseline.prof` and no Git data inside the APK
  (reproducible build). F-Droid recipe in [fdroid/](fdroid/README.md).

## 0.3.0-alpha — December 26, 2026

Pre-release. It includes everything from 0.2.0-alpha, which had no package of its own. **The self-hosted
server and the web app are experimental:** they work in tests but are still being validated in real-world use.

### Web app
- **Installable web app**, served by `tossbox-server` itself at its address (for example
  `https://share.example.com`): it works in the browser on phones and computers without Tossbox and can be
  installed on the home screen (PWA). Plain JavaScript, no framework and nothing external; light and dark;
  Portuguese and English.
- **Pairing** by pointing the camera at the QR code shown by Tossbox on the computer (the link carries the code
  and the device key, checked when pairing) or by typing the 6-digit code. The browser can also show a code
  and QR to pair another device.
- **Sends and receives** files and text with a paired Tossbox or another browser through the server (WebRTC,
  direct or relayed through TURN), with the same protocol, signatures and resume as the app. It asks before
  receiving; received files get a **Save** button.
- On phones, it shows up in the system **Share** menu once installed (Web Share Target).
- The browser identity is an Ed25519 key that never leaves it (WebCrypto, non-extractable, in IndexedDB).
- Server: `GET /v1/qr` (SVG QR code), the right type for the manifest and `no-cache` for the app files.

## 0.2.0-alpha — December 26, 2026 (no package; released together with 0.3.0-alpha)

### Server route
- **`tossbox-server`**, an optional self-hosted server: a static Go binary with systemd (no Docker), WebSocket
  signaling, devices identified by Ed25519 keys, invites (`sudo tossbox-server invite`), pairing with a 6-digit
  code or QR, and short-lived TURN credentials for coturn. Modes behind a reverse proxy (trusts
  `X-Forwarded-For` only from the configured proxies) and with an automatic Let's Encrypt certificate.
  Installation and both modes in [deploy/](deploy/README.en.md).
- **"Server" route in the app:** WebRTC (Pion) with each side's DTLS fingerprint signed by the device key and
  checked against the key stored at pairing. Local network first; a paired device that is not on the network
  (or does not answer there) goes through the server, direct or relayed. Interrupted sends resume where they
  stopped. Protocol in [PROTOCOLO-SERVIDOR.md](docs/PROTOCOLO-SERVIDOR.md).
- **Interface:** a **Tossbox server** section in Settings (address, invite, status, paired devices), windows to
  show the code with a QR and to enter a code, and each transfer's path (local network, server direct, server
  relayed).
- Local API: `/v1/server`, `/v1/server/join`, `/v1/pair/create`, `/v1/pair/claim`, `DELETE /v1/paired/{id}`.

### Other changes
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
