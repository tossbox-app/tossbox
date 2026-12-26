<p align="center">
  <img src="brand/icons/azul/tossbox-azul-256.png" width="128" alt="Ícone do Tossbox">
</p>

<h1 align="center">Tossbox</h1>

<p align="center">
  <b>Envie arquivos para qualquer aparelho. Perto ou longe.</b><br>
  Aberto, leve, multiplataforma e compatível com o LocalSend.
</p>

<p align="center">
  🇧🇷 Português · <a href="README.en.md">🇺🇸 English</a>
</p>

<p align="center">
  <img alt="Estado: alpha 0.4" src="https://img.shields.io/badge/estado-alpha%200.4-orange">
  <img alt="Licença Apache 2.0" src="https://img.shields.io/badge/licen%C3%A7a-Apache%202.0-green">
</p>

---

> **🧪 Alpha 0.4 disponível!** App para Linux, **app para Android**, servidor próprio opcional e app web
> para celulares.
> Baixe em [Releases](https://github.com/tossbox-app/tossbox/releases) e veja como [instalar](#instalar)
> o app e [o servidor](#instalar-o-servidor). É uma versão de testes (pré-lançamento): **a parte do servidor
> ainda está sendo validada no uso real** e pode mudar.

<p align="center">
  <img src="docs/imagens/mac-principal-claro.png" width="49%" alt="Janela principal do Tossbox, tema claro">
  <img src="docs/imagens/mac-recebido-escuro.png" width="49%" alt="Janela principal do Tossbox, tema escuro, depois de receber arquivos">
</p>

## O que é

O Tossbox é um aplicativo para **enviar arquivos, fotos, textos e links entre os seus aparelhos**: computador,
celular e tablet, de qualquer sistema. Você escolhe o aparelho, solta o arquivo e pronto.

Ele junta o melhor de dois mundos:

- **Na mesma rede (Wi-Fi ou cabo):** envia direto, de aparelho para aparelho, sem internet e sem servidor.
  Usa o protocolo aberto do [LocalSend](https://github.com/localsend/localsend), então conversa também com
  os apps do LocalSend que você já tem no celular ou no computador.
- **Longe de casa:** se o aparelho não estiver na mesma rede e você tiver configurado um **servidor próprio**
  (auto-hospedado), o Tossbox segue por ele sozinho, sem você precisar escolher nada. O arquivo continua
  indo direto entre os aparelhos e criptografado; o servidor só os apresenta.

Sem conta, sem nuvem de terceiros, sem anúncios e sem rastreamento.

## Como funciona

```mermaid
flowchart TB
    A["📤 Seu aparelho"] -->|"1. procura na rede local"| B{"Achou?"}
    B -->|sim| C["📥 Envio direto<br/>(protocolo LocalSend)"]
    B -->|não| D{"Servidor<br/>configurado?"}
    D -->|não| E["Avisa que o aparelho<br/>não está por perto"]
    D -->|sim| F["🛰️ Seu servidor Tossbox<br/>apresenta os aparelhos"]
    F --> G["📥 Envio direto pela internet<br/>(WebRTC, criptografado)"]
    G -.->|"se as redes bloquearem"| H["🔁 Repasse pelo servidor<br/>(ainda criptografado)"]
```

1. **Primeiro, a rede local.** O Tossbox anuncia e procura aparelhos na rede. Achou, envia direto.
2. **Depois, o seu servidor.** Se o aparelho pareado não estiver por perto, o app pede ao servidor para
   apresentar os dois e abre uma ligação direta entre eles pela internet.
3. **Por último, o repasse.** Se as redes dos dois lados bloquearem a ligação direta, o próprio servidor
   repassa os dados, sem conseguir lê-los.

Os detalhes estão em [Como funciona](docs/COMO-FUNCIONA.md).

## As partes do projeto

| Parte | O que faz |
|---|---|
| **App Tossbox** (cliente) | Envia e recebe. Linux primeiro; depois Windows e macOS. |
| **Servidor Tossbox** | Opcional e auto-hospedado: apresenta os aparelhos fora da rede local, faz o repasse de reserva e entrega o app web. Um binário com systemd mais o coturn; cabe numa VM de 256 MB de RAM e 1 vCPU ([deploy/](deploy/README.md)). |
| **App web** | Servido pelo seu servidor: funciona no navegador de qualquer celular ou computador e pode ser instalado na tela inicial, sem loja de apps. |

## Destaques

- **Compatível com o LocalSend** na rede local
- **Troca automática de caminho:** rede local → servidor próprio → repasse
- **Pareamento uma vez só**, por código ou QR; depois os aparelhos se reconhecem em casa ou fora
- **Criptografia de ponta a ponta** e verificação da identidade de cada aparelho
- **Tudo configurável:** nome do aparelho, pasta de recebimento, quem pode enviar para você, aceitar
  automaticamente dos seus aparelhos, servidor ligado ou desligado
- **Leve:** roda em segundo plano gastando quase nada
- **Ícones para cada tema:** azul, laranja, verde, roxo, rosa, grafite, claro e monocromático
  (veja [brand/](brand/README.md))

## O que vem na alpha 0.4

- **App para Android (novo, alpha):** envia e recebe com o Tossbox e com os apps do LocalSend no mesmo Wi-Fi e
  com os aparelhos pareados pelo seu servidor, aparece no menu **Compartilhar** e retoma transferências. Veja
  [Android](#android) abaixo

- **Envio na rede local compatível com o LocalSend:** acha os aparelhos sozinho (multicast e, se precisar,
  varredura da rede), envia arquivos, pastas, textos e links e conversa com os apps oficiais do LocalSend nos
  dois sentidos
- **Retomada de transferências interrompidas** entre dois Tossbox: se a conexão cai, o envio continua de onde
  parou, com conferência do SHA-256 no fim
- **Servidor próprio opcional** ([deploy/](deploy/README.md)): pareamento por código de 6 dígitos ou QR;
  depois, um aparelho pareado vai pela rede local quando está por perto e pelo servidor quando não está, por
  WebRTC direto ou, se as redes bloquearem, retransmitido pelo TURN (coturn), sempre cifrado de ponta a ponta;
  cada transferência mostra o caminho
- **App web instalável (PWA)** no endereço do seu servidor (como `https://share.example.com`): funciona no
  navegador de qualquer celular ou computador, sem loja de apps; abra no celular, aponte a câmera para o QR em
  **Ajustes → Servidor Tossbox → Mostrar código** no computador e pronto. Instalável na tela inicial; no
  Android, aparece no menu **Compartilhar**
- **App para Linux** (amd64 e arm64): janela "radar" com os aparelhos em volta de **Este computador**,
  arrastar e soltar, pedido de confirmação com lista de arquivos, PIN opcional, histórico com **Mostrar na
  pasta**, ícone na bandeja, tema claro/escuro, português e inglês, e comandos para painéis do sistema
  (`tossbox --send`, `tossbox --receiving on|off`)

<p align="center">
  <img src="docs/imagens/web-principal-claro.png" width="40%" alt="App web do Tossbox no celular, tema claro">
  <img src="docs/imagens/web-principal-escuro.png" width="40%" alt="App web do Tossbox no celular, tema escuro">
</p>

## Situação

O envio pela rede local (compatível com o LocalSend) e o app para Linux são a parte mais testada. O
**servidor próprio** (pareamento, WebRTC, TURN) e o **app web** são novos: funcionam nos nossos testes, mas
ainda estão sendo validados no uso real, em redes diferentes. Relatos em
[Issues](https://github.com/tossbox-app/tossbox/issues) ajudam muito.

## Planos

1. **Mais testes do servidor no uso real:** redes móveis, NAT de operadora, retransmissão pelo TURN,
   aparelhos diferentes
2. **App Android nas lojas:** primeiro o F-Droid (em breve), depois a Google Play; por enquanto, o APK está
   nas Releases (veja abaixo)
3. **1.0 estável**, só depois dos dois passos acima

### Android

**App para Android 8 ou mais novo (alpha).** Baixe o arquivo `tossbox-0.4.0-alpha-android.apk` em
[Releases](https://github.com/tossbox-app/tossbox/releases), abra no celular e permita instalar de fontes
desconhecidas quando o Android pedir. As próximas versões se instalam por cima. **No F-Droid: em breve.** Na
Google Play: mais adiante.

O app usa o mesmo núcleo em Go do app para Linux (compilado com `gomobile`) e uma interface própria em Kotlin com
Material 3: envia e recebe com o Tossbox e com os apps do LocalSend no mesmo Wi-Fi e com os aparelhos pareados
pelo seu servidor, aparece no menu **Compartilhar**, pergunta antes de receber, guarda em **Download/Tossbox** e
retoma transferências interrompidas. Sem Google Play Services e sem rastreadores. O código está em
[android/](android/README.md).

Para conferir o APK (`apksigner verify --print-certs`), o SHA-256 do certificado de assinatura é
`404754de4a7a5cd7f31a313b32dac28d7945ac58d20f832b18e4ac6e0421a9fd`.

**iPhone e iPad:** use o **app web** do seu servidor, que é a forma recomendada: abra no Safari, toque em
Compartilhar ▸ Adicionar à Tela de Início, e ele funciona como um app. Não haverá app na App Store. Como opção
avançada, no futuro, poderemos oferecer um IPA sem assinatura para quem instala por conta própria com o
SideStore ou o AltStore (com conta Apple gratuita, o app precisa ser renovado a cada 7 dias).

Depois: Windows e macOS, mais pacotes (.deb, Flatpak, AppImage), imagem Docker do servidor e auditoria de
segurança do protocolo.

O histórico de cada versão está no [CHANGELOG](CHANGELOG.md).

<details>
<summary>Mais imagens</summary>

| Claro | Escuro |
|---|---|
| ![Pedido de envio](docs/imagens/pedido-claro.png) | ![Pedido de envio](docs/imagens/mac-pedido-escuro.png) |
| ![Mensagem recebida](docs/imagens/mensagem-claro.png) | ![Mensagem recebida](docs/imagens/mensagem-escuro.png) |
| ![Ajustes](docs/imagens/ajustes-claro.png) | ![Ajustes](docs/imagens/ajustes-escuro.png) |
| ![Histórico](docs/imagens/historico-claro.png) | ![Histórico](docs/imagens/historico-escuro.png) |

</details>

## Compilar

Precisa de **Go 1.27 ou mais novo** (só a biblioteca padrão; o núcleo sai como binário estático, sem cgo) e,
para a interface, **Python 3** com **PyQt5** (no Ubuntu/Debian: `sudo apt install python3-pyqt5`).

```sh
git clone https://github.com/tossbox-app/tossbox.git
cd tossbox
make build        # gera dist/tossboxd
make test         # testes do núcleo, ponta a ponta e da interface
make run          # abre o Tossbox direto do código
make package      # gera dist/tossbox-0.4.0-alpha-linux-amd64.tar.gz
make deb          # opcional: gera um .deb (precisa de dpkg-deb)
```

Outros alvos: `make test-race` (detector de corridas, precisa de gcc), `make build-arm64` e `make interop`
(baixa o LocalSend CLI oficial, confere o SHA-256 e testa a conversa entre os dois).

App Android (alpha): `make android` gera `dist/tossbox-0.4.0-alpha-android.apk` e `make android-test` roda os
testes dele. Precisa de JDK, Android SDK, NDK e `gomobile`; veja [android/README.md](android/README.md).

## Instalar

Só para o seu usuário, sem root (em `~/.local`):

```sh
tar -xzf tossbox-0.4.0-alpha-linux-amd64.tar.gz
cd tossbox-0.4.0-alpha-linux-amd64
./install.sh
```

Depois abra o **Tossbox** pelo menu de aplicativos ou com `~/.local/bin/tossbox`. Para remover:
`./install.sh --remover` (seus ajustes em `~/.config/tossbox` ficam).

Para todos os usuários do computador (como root), numa pasta do sistema, com os atalhos em `/usr/local/bin`:

```sh
sudo ./install.sh --prefix /opt/tossbox
# opcional: --bindir /usr/local/bin --sharedir /usr/local/share (são os padrões)
sudo ./install.sh --remover --prefix /opt/tossbox
```

Ficam `/opt/tossbox/{bin,ui,icons}`, os comandos `tossbox` e `tossboxd` em `/usr/local/bin`, o atalho em
`/usr/local/share/applications` e os ícones em `/usr/local/share/icons`. Cada usuário tem os próprios ajustes.

Em Raspberry Pi e outros ARM 64 bits, use o pacote `linux-arm64`.

### Linha de comando

```sh
tossbox                       # abre a janela (ou traz a que já está aberta)
tossbox --hidden              # começa só na bandeja
tossbox --send foto.jpg Pasta # escolhe para quem enviar (para menus "Compartilhar")
tossbox --receiving off       # desliga o recebimento (on liga; status mostra); --json para scripts
```

`--receiving` não abre janela: serve para painéis do sistema. Desligar o recebimento recusa todo pedido (é o
"Quem pode enviar: Ninguém"), mas o núcleo continua rodando e este computador continua enviando; ao ligar de
novo, volta a escolha anterior. Pela API local: `GET`/`PUT /v1/receiving` com `{"enabled": false}`.

Se o computador tiver firewall, libere a porta **53317** (TCP e UDP) para a rede local; sem isso os outros
aparelhos não acham este. No Ubuntu com ufw: `sudo ufw allow 53317`.

## Instalar o servidor

O servidor é opcional e, nesta alpha, **experimental**: só serve para enviar quando os aparelhos estão em redes
diferentes e para entregar o app web. Em resumo, num Linux com systemd (cabe numa VM de 256 MB de RAM):

```sh
tar -xzf tossbox-server-0.4.0-alpha-linux-amd64.tar.gz
cd tossbox-server-0.4.0-alpha-linux-amd64
sudo apt install coturn
sudo ./install.sh --public-url https://share.example.com ...   # veja as opções em deploy/
sudo tossbox-server invite                                      # convite para o primeiro aparelho
```

O passo a passo, as portas e os dois modos (atrás de um proxy reverso ou com certificado automático do Let's
Encrypt) estão em [deploy/README.md](deploy/README.md).

## Perguntas rápidas

**Preciso de servidor?** Não. Em casa ou no escritório, na mesma rede, funciona sem nada. O servidor é só para
enviar quando os aparelhos estão em redes diferentes.

**Meus arquivos passam pelo servidor?** Na maioria das vezes, não: ele só apresenta os aparelhos. Quando as
redes impedem a ligação direta, os dados passam por ele **criptografados**, sem que ele consiga lê-los.

**Por que não usar só o LocalSend?** O LocalSend é ótimo e o Tossbox fala o mesmo protocolo. O Tossbox
acrescenta o caminho por um servidor seu, para quando os aparelhos não estão na mesma rede.

## Participe

Ideias, dúvidas e relatos de problemas são bem-vindos em [Issues](https://github.com/tossbox-app/tossbox/issues).
Para contribuir com código, veja [CONTRIBUTING.md](CONTRIBUTING.md). Problemas de segurança: [SECURITY.md](SECURITY.md).

## Licença

[Apache 2.0](LICENSE). LocalSend é um projeto independente; o Tossbox não tem ligação com os seus autores e
apenas implementa o protocolo aberto que eles publicaram.
