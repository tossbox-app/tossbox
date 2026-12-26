🇧🇷 Português · [🇺🇸 English](CHANGELOG.en.md)

# Mudanças

## Em desenvolvimento

Próximos passos: mais testes do servidor no uso real, o app Android no F-Droid (e, depois, na Google Play) e só
depois a 1.0 estável.

## 0.4.0-alpha — 26 de dezembro de 2026

Pré-lançamento. Primeira versão com o **app Android** (APK assinado nas Releases). O servidor auto-hospedado e o
app web continuam **experimentais**.

### App Android
- **App nativo para Android 8 ou mais novo**, em `android/`: o núcleo em Go do app para Linux compilado com
  `gomobile` (um protocolo só) e a interface em Kotlin com Jetpack Compose e Material 3, em português e
  inglês, clara e escura, com o ícone adaptativo da marca.
- Envia e recebe na rede local com o Tossbox e com os apps do LocalSend (multicast com `MulticastLock`),
  adiciona aparelhos por endereço e usa o servidor Tossbox para os aparelhos pareados (QR do app de computador
  ou código de 6 dígitos; a chave do QR é conferida).
- Menu **Compartilhar ▸ Tossbox** de qualquer app (arquivos, fotos, textos e links), escolha de arquivos e de
  fotos, envio de texto. Os arquivos escolhidos vão ao núcleo pelo descritor, sem cópia.
- Recebimento num serviço em primeiro plano com notificação fixa (e botão para parar), pedido de
  confirmação (na tela ou na notificação), PIN e favoritos como no computador, arquivos em
  **Download/Tossbox** e retomada de transferências interrompidas.
- Sem Google Play Services, sem rastreadores e só dependências livres; textos de loja em
  `fastlane/metadata/android`. `make android` e `make android-test`.
- Núcleo: as interfaces de rede são lidas de um jeito que funciona no Android 11+, e os arquivos a enviar podem
  vir de outra fonte além de um caminho (usado pelo app Android). Nada muda no app para Linux.
- Instalação: baixe `tossbox-0.4.0-alpha-android.apk` nas Releases do GitHub e permita instalar de fontes
  desconhecidas. `versionCode` 4000; as próximas versões se instalam por cima (mesma chave de assinatura).

### Correções (núcleo, valem para o computador e o Android)
- **Porta ocupada:** se a porta 53317 já está em uso (por exemplo, pelo app oficial do LocalSend aberto no
  mesmo aparelho), o Tossbox usa a primeira livre entre as 10 seguintes e anuncia essa porta, para os outros
  aparelhos o encontrarem. O status mostra a porta em uso (`port`) e a configurada (`preferred_port`); o app
  Android avisa sem bloquear e, só se nenhuma porta servir, mostra o erro com a dica de fechar o LocalSend. O
  multicast continua dividindo a porta com o LocalSend. Ao reiniciar a rede local, a porta antiga é fechada
  antes de abrir de novo.
- **"Sempre aceitar deste aparelho"** agora fica salvo também para aparelhos que só aparecem pelo servidor
  (antes o pedido era recusado com "aparelho desconhecido" sem aviso); no computador, um erro ao marcar
  aparece na tela.

### Projeto
- **Versão única** no arquivo `VERSION` para o app de computador, o servidor, o app web e o Android
  (`make check-version` confere as cópias no código e roda junto com `make test-go`).
- Novo esquema de `versionCode` do Android: `(MAIOR*10000 + MENOR*100 + CORREÇÃO) * 10 + N` (0.4.0-alpha = 4000).
- Compilação do Android preparada para o F-Droid: Go e NDK fixados (`android/versoes.env`), `gomobile`
  compilado do código na versão do `go.mod`, APK sem assinatura quando não há chave, sem `baseline.prof` e sem
  dados do Git dentro do APK (compilação reproduzível). Receita do F-Droid em [fdroid/](fdroid/README.md).

## 0.3.0-alpha — 26 de dezembro de 2026

Pré-lançamento. Inclui tudo da 0.2.0-alpha, que não teve pacote próprio. **O servidor auto-hospedado e o app
web são experimentais:** funcionam nos testes, mas ainda estão sendo validados no uso real.

### App web
- **App web instalável**, entregue pelo próprio `tossbox-server` no endereço dele (por exemplo
  `https://share.example.com`): funciona no navegador de celulares e computadores sem o Tossbox e pode ser
  instalado na tela inicial (PWA). JavaScript puro, sem framework e sem nada de fora; claro e escuro;
  português e inglês.
- **Pareamento** apontando a câmera para o QR que o Tossbox do computador mostra (o link já leva o código e a
  chave do aparelho, conferida no pareamento) ou digitando o código de 6 dígitos. O navegador também mostra
  código e QR para parear outro aparelho.
- **Envia e recebe** arquivos e textos com um Tossbox pareado ou com outro navegador, pelo servidor (WebRTC
  direto ou retransmitido pelo TURN), com o mesmo protocolo, as mesmas assinaturas e a mesma retomada do app.
  Pergunta antes de receber; os arquivos recebidos ficam com o botão **Salvar**.
- No celular, aparece no menu **Compartilhar** do sistema quando instalado (Web Share Target).
- A identidade do navegador é uma chave Ed25519 que não sai dele (WebCrypto, não exportável, no IndexedDB).
- Servidor: `GET /v1/qr` (QR em SVG), tipo certo para o manifest e `no-cache` para os arquivos do app.

## 0.2.0-alpha — 26 de dezembro de 2026 (sem pacote; publicada junto com a 0.3.0-alpha)

### Rota pelo servidor
- **`tossbox-server`**, servidor opcional e auto-hospedado: binário Go estático com systemd (sem Docker),
  sinalização por WebSocket, aparelhos identificados por chave Ed25519, convites
  (`sudo tossbox-server invite`), pareamento por código de 6 dígitos ou QR e credenciais TURN de curta duração
  para o coturn. Modos atrás de proxy reverso (confia em `X-Forwarded-For` só dos proxies configurados) e com
  certificado automático do Let's Encrypt. Instalação e os dois modos em [deploy/](deploy/README.md).
- **Rota "servidor" no app:** WebRTC (Pion) com a impressão DTLS de cada lado assinada pela chave do aparelho
  e conferida com a chave guardada no pareamento. Rede local primeiro; um aparelho pareado fora da rede (ou que
  não responde nela) vai pelo servidor, direto ou retransmitido. Envios interrompidos continuam de onde
  pararam. Protocolo em [PROTOCOLO-SERVIDOR.md](docs/PROTOCOLO-SERVIDOR.md).
- **Interface:** seção **Servidor Tossbox** nos Ajustes (endereço, convite, situação, aparelhos pareados),
  janelas para mostrar o código com QR e para digitar o código, e o caminho de cada transferência (rede local,
  servidor direto, servidor retransmitido).
- API local: `/v1/server`, `/v1/server/join`, `/v1/pair/create`, `/v1/pair/claim`, `DELETE /v1/paired/{id}`.

### Outras mudanças
- **Retomar arquivos pela metade** entre dois Tossbox: se a conexão cai, o envio continua de onde parou, na
  mesma sessão ou num novo envio do mesmo arquivo, com conferência do SHA-256 no fim. Com o LocalSend tudo
  segue como antes (extensão compatível, veja [PROTOCOLO-LOCALSEND.md](docs/PROTOCOLO-LOCALSEND.md)).
- Os eventos de recebimento chegam sempre na ordem (antes, "concluído" podia passar na frente do último
  arquivo).
- `tossbox --send ARQUIVO...` (arquivos e pastas) abre a janela "Enviar para…" com os aparelhos ao vivo; se o
  Tossbox já está aberto, a janela abre nele. Feito para menus "Compartilhar" do gerenciador de arquivos.
- A janela pergunta o PIN e mostra avisos também para envios começados por outro programa pela API (antes,
  só para os que ela mesma começou). Novo: `POST /v1/transfers/{id}/pin` repete um envio que parou pedindo PIN.
- Ligar e desligar o recebimento sem parar o núcleo: `tossbox --receiving on|off|status`, `GET`/`PUT
  /v1/receiving` e o item "Receber arquivos" no menu da bandeja. Ao ligar, volta a escolha anterior.
- Instalação para todos os usuários: `sudo ./install.sh --prefix /opt/tossbox` (comandos em `/usr/local/bin`).
- Janela "Sobre o Tossbox" (versão, licença, página do projeto), no menu da bandeja e nos Ajustes.
- A classe da janela (WM_CLASS) e o app id agora são `tossbox` (antes aparecia `__main__.py`).
- Pacote para ARM 64 bits: `make package-arm64` (e `make release-assets` monta tudo).

## 0.1.0-alpha — 25 de dezembro de 2026

Primeira versão: app para Linux que envia e recebe na rede local, compatível com o LocalSend.

### Núcleo (`tossboxd`, Go, binário estático)
- Protocolo LocalSend v2: descoberta por multicast (`224.0.0.167:53317`), resposta por `register` e por
  multicast, varredura HTTP do /24 quando o multicast não acha ninguém.
- HTTPS com certificado autoassinado próprio (RSA-2048) usado também como certificado de cliente (mTLS); a
  impressão digital SHA-256 anunciada é conferida nas duas pontas.
- Envio e recebimento de arquivos e pastas, com progresso, cancelamento pelos dois lados, PIN opcional (com
  limite de tentativas), checagem de SHA-256 quando informado e reenvio de um arquivo que falhou.
- Mensagens de texto e links (aparecem como mensagem no LocalSend e no Tossbox).
- Quem pode enviar: todos na rede, só favoritos ou ninguém; aceitar sozinho dos favoritos; "sempre aceitar
  deste aparelho".
- Histórico, ajustes em `~/.config/tossbox/tossbox.toml` e API local para a interface (soquete unix com
  token, eventos em tempo real).
- Rotas plugáveis: a rota pelo servidor (alpha 0.2) entra sem mudar a interface.

### Interface (Python 3 + PyQt5)
- Janela no estilo do macOS: barra limpa, vista "radar" com os aparelhos em volta de "Este computador",
  arrastar e soltar sobre um aparelho, cartões de progresso.
- Pedido de envio com lista de arquivos e tamanhos, mensagens, PIN, histórico com "Mostrar na pasta".
- Ajustes aplicados na hora: nome, pasta, quem pode enviar, favoritos, PIN, tema claro/escuro, ícone,
  idioma (português ou inglês), abrir ao entrar na sessão, compatibilidade com o LocalSend e a seção
  "Servidor" (em breve, 0.2).
- Ícone na bandeja que acompanha o tema claro ou escuro.

### Qualidade
- Testes do protocolo, ponta a ponta com duas instâncias, interoperabilidade com o LocalSend CLI oficial e
  testes da interface sem tela.
- Pacote `.tar.gz` com instalador para `~/.local` (sem root) e `.deb`.
