# Tossbox no F-Droid · Tossbox on F-Droid

🇧🇷 Receita para incluir o app Android no [F-Droid](https://f-droid.org). O arquivo
[metadata/io.github.tossbox_app.tossbox.yml](metadata/io.github.tossbox_app.tossbox.yml) vai para o repositório
[fdroiddata](https://gitlab.com/fdroid/fdroiddata), no mesmo caminho (`metadata/`).

🇺🇸 Recipe to get the Android app into [F-Droid](https://f-droid.org). The metadata file goes to the
[fdroiddata](https://gitlab.com/fdroid/fdroiddata) repository, at the same path (`metadata/`).

## Como a receita funciona · How the recipe works

- O F-Droid baixa o Go oficial na versão de `android/versoes.env` (com o SHA-256 conferido), compila o núcleo
  (`scripts/android.sh core`: `gomobile` na versão de `android/golib/go.mod`, NDK fixado) e depois o APK com o
  Gradle, sem assinatura. · F-Droid fetches the pinned official Go, builds the core AAR from source, then the
  unsigned APK with Gradle.
- **Compilação reproduzível · Reproducible build.** `Binaries` aponta para o APK assinado das Releases e
  `AllowedAPKSigningKeys` traz o SHA-256 do certificado. Se o APK do F-Droid for idêntico ao nosso tirando a
  assinatura, o F-Droid publica **o nosso APK**, e quem instalou pelo GitHub pode atualizar pelo F-Droid (e
  vice-versa). · If F-Droid's build matches ours minus the signature, F-Droid ships our signed APK.
- Certificado · Certificate SHA-256:
  `404754de4a7a5cd7f31a313b32dac28d7945ac58d20f832b18e4ac6e0421a9fd`
- **Versões alpha · Alpha tags.** `UpdateCheckMode: Tags ^v[0-9.]+(-[a-z]+[0-9]*)?$` aceita `v0.4.0-alpha`; o
  `versionCode` é lido de `android/app/build.gradle.kts` e o nome da versão do arquivo `VERSION`
  (`UpdateCheckData`). · Accepts `-alpha` tags; reads versionCode and versionName from the repository files.

Testado · Tested (0.4.0-alpha): uma segunda compilação, em outra pasta e sem a chave, saiu idêntica ao APK
publicado tirando a assinatura (`apksigcopier compare`: ok). Ainda não testado no servidor de compilação do
F-Droid (JDK e sistema deles). · A second build in another folder, without the key, matched the published APK
minus the signature; not yet tested on F-Droid's build server.

Conferir em casa · Checking locally: sem a chave, `make android` gera
`dist/tossbox-<versão>-android-unsigned.apk`; compare com o APK publicado:

```sh
pip install apksigcopier
apksigcopier compare tossbox-0.4.0-alpha-android.apk --unsigned dist/tossbox-0.4.0-alpha-android-unsigned.apk && echo idênticos
```

## Enviar ao F-Droid · Submitting

🇧🇷 Precisa de uma conta no GitLab (gratuita). Passo a passo:

1. Crie a conta em <https://gitlab.com/users/sign_up> e entre.
2. Abra <https://gitlab.com/fdroid/fdroiddata> e clique em **Fork** (no seu usuário).
3. No computador (troque `SEU_USUARIO`):
   ```sh
   git clone https://gitlab.com/SEU_USUARIO/fdroiddata.git
   cd fdroiddata
   git checkout -b io.github.tossbox_app.tossbox
   cp ~/tossbox/fdroid/metadata/io.github.tossbox_app.tossbox.yml metadata/
   ```
4. No arquivo copiado, troque `commit: v0.4.0-alpha` pelo hash completo da tag
   (`git -C ~/tossbox rev-list -n1 v0.4.0-alpha`); o F-Droid prefere o hash.
5. Opcional (testa antes): `pip install fdroidserver` e, dentro de `fdroiddata`,
   `fdroid readmeta && fdroid rewritemeta io.github.tossbox_app.tossbox && fdroid lint io.github.tossbox_app.tossbox`.
6. Envie:
   ```sh
   git add metadata/io.github.tossbox_app.tossbox.yml
   git commit -m "New App: io.github.tossbox_app.tossbox"
   git push origin io.github.tossbox_app.tossbox
   ```
   O GitLab roda os testes do fdroiddata (inclusive a compilação) no seu fork.
7. Abra o *merge request* em <https://gitlab.com/fdroid/fdroiddata/-/merge_requests/new>, do seu ramo para o
   `master` do `fdroid/fdroiddata`, com o modelo **App inclusion**, e marque o que ele pede (licença,
   sem rastreadores, sem dependências proprietárias). Responda às perguntas dos revisores ali.

Alternativa sem compilar nada: abrir um pedido (*Request For Packaging*) em
<https://gitlab.com/fdroid/rfp/-/issues> com o link do repositório; demora mais.

Atenção: a política do F-Droid diz que o app deve ter **uns 6 meses de desenvolvimento público** (há exceções).
O Tossbox é novo; vale dizer no pedido que é software livre desde o início, sem rastreadores, e que o APK é
reproduzível.

🇺🇸 Needs a (free) GitLab account: fork `fdroid/fdroiddata`, create a branch named after the app ID, copy the
metadata file into `metadata/`, replace `commit:` with the full tag hash, optionally run `fdroid lint`, commit
"New App: io.github.tossbox_app.tossbox", push and open a merge request with the **App inclusion** template.
Alternatively, open a Request For Packaging at <https://gitlab.com/fdroid/rfp/-/issues>. Note F-Droid's
inclusion policy expects about 6 months of public development (exceptions exist).
