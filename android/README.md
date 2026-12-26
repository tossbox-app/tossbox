# App Android do Tossbox · Tossbox Android app

🇧🇷 **Em desenvolvimento (alpha).** App nativo para Android 8 ou mais novo. No iPhone e no iPad, use o app web
do seu servidor.
🇺🇸 **In development (alpha).** Native app for Android 8 or newer. On iPhone and iPad, use your server's web app.

## Como é feito · How it is built

- **Núcleo em Go, o mesmo do computador · Same Go core as the desktop.** `android/golib` é uma camada fina sobre
  `internal/core` (LocalSend v2, retomada `.tossbox-part`, rota pelo servidor com WebRTC/Pion, pareamento),
  compilada com `gomobile bind` num AAR. Um protocolo só, testado uma vez. · A thin layer over `internal/core`,
  compiled with `gomobile bind` into an AAR: one protocol implementation.
- **Interface em Kotlin + Jetpack Compose (Material 3)**, em `android/app`. Português e inglês (segue o
  sistema), claro e escuro. · Kotlin + Compose UI, Portuguese and English, light and dark.
- **Sem Google Play Services, sem rastreadores.** Só dependências livres (AndroidX, Compose, ZXing). · No Google
  Play Services, no trackers, FOSS dependencies only.

| Parte · Part | O que faz · What it does |
|---|---|
| `Core.kt` | núcleo Go no processo do app; eventos → estado da tela · Go core in the app process |
| `ReceiveService.kt` | serviço em primeiro plano com notificação fixa e `MulticastLock` · foreground service |
| `Saver.kt` | o que chega vai para `Download/Tossbox` (MediaStore); as partes para retomar ficam na pasta do app |
| `Sender.kt` | arquivos `content://` vão ao núcleo pelo descritor, sem cópia · sent from file descriptors |
| `Ui.kt` | telas: aparelhos, transferências, pedidos, ajustes (servidor, QR), histórico |

## Compilar · Build

```bash
make android        # núcleo (AAR) + APK → dist/tossbox-<versão>-android.apk
make android-test   # testes Go da camada Android + testes do app na JVM
```

Precisa · Needs: JDK 17+, Android SDK (plataforma 37.2, build-tools), NDK e `gomobile`
(`go install golang.org/x/mobile/cmd/gomobile@latest golang.org/x/mobile/cmd/gobind@latest`). O script
`scripts/android.sh` usa o que estiver em `.ferramentas/` (fora do Git) ou as variáveis `JAVA_HOME`,
`ANDROID_HOME`, `ANDROID_NDK_HOME`.

**Assinatura · Signing.** Com o arquivo `.ferramentas/keystore/keystore.properties` (ou o caminho em
`TOSSBOX_KEYSTORE_PROPERTIES`), o APK sai assinado com essa chave; sem ele, com a chave de depuração. Chaves e
senhas nunca vão para o repositório. · Signed with the key described there; otherwise with the debug key.

Versão do app · App version: `android/app/build.gradle.kts` (`tossboxVersion`, `tossboxVersionCode`).
Ícones · Icons: `android/tools/gerar-icones-android.py` (a partir de `brand/fonte/gerar-icones.py`).

## Lojas · Stores

Textos e imagens da loja em `fastlane/metadata/android` (pt-BR e en-US), no formato que o F-Droid lê.
Store texts in `fastlane/metadata/android`, the format F-Droid reads.
