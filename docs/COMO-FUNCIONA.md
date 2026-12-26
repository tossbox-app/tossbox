🇧🇷 Português · [🇺🇸 English](HOW-IT-WORKS.en.md)

# Como o Tossbox funciona

> Documento de projeto. Descreve como o Tossbox **vai** funcionar; detalhes podem mudar até a versão 1.0.

## Visão geral

```mermaid
flowchart TB
    subgraph Casa["Mesma rede"]
        A["App Tossbox<br/>(Linux)"] <-->|"LocalSend v2<br/>HTTPS + multicast"| B["App LocalSend ou Tossbox<br/>(celular, Windows, Mac)"]
    end
    subgraph Internet
        S["Servidor Tossbox<br/>(auto-hospedado)"]
        T["Repasse TURN<br/>(no mesmo servidor)"]
    end
    A <-->|"sinalização<br/>WebSocket/HTTPS"| S
    C["App web ou Tossbox<br/>em outra rede"] <-->|"sinalização"| S
    A <-.->|"WebRTC direto<br/>(criptografado)"| C
    A <-.->|"se bloqueado"| T <-.-> C
```

São três peças:

1. **App Tossbox** (cliente): fica em segundo plano, anuncia o aparelho, recebe e envia. Tem bandeja, janela de
   envio e ajustes. Começa pelo **Linux**; Windows e macOS vêm depois.
2. **Servidor Tossbox** (opcional): um programa pequeno que você instala no seu servidor. Ele apresenta os
   aparelhos, entrega o app web e tem um repasse (TURN) para quando a ligação direta é impossível.
3. **App web**: entregue pelo servidor, funciona no navegador e pode ser instalado na tela inicial (PWA).

## Caminho 1: a rede local (compatível com o LocalSend)

O Tossbox implementa o **protocolo LocalSend v2**, aberto e documentado:

- **Descoberta:** cada aparelho anuncia o seu nome, tipo e a impressão digital do seu certificado por
  multicast UDP (`224.0.0.167`, porta `53317`), e responde a quem o procura. Se o multicast estiver bloqueado,
  há uma varredura HTTP da sub-rede como reserva.
- **Envio:** uma API HTTPS na porta `53317`. O remetente pede para enviar (lista de arquivos), o destinatário
  aceita ou recusa, e os arquivos seguem em seguida. Entre dois Tossbox, um arquivo que parou no meio continua
  de onde parou (extensão compatível; com o LocalSend, ele é reenviado do começo).
- **Segurança:** cada aparelho tem um certificado próprio; a impressão digital anunciada é conferida na conexão.

O resumo do protocolo, fixado na versão da especificação que seguimos e com as notas do que o Tossbox faz em
cada ponto, está em [PROTOCOLO-LOCALSEND.md](PROTOCOLO-LOCALSEND.md).

Por falar o mesmo protocolo, o Tossbox **envia e recebe dos apps oficiais do LocalSend** (Android, iOS,
Windows, macOS e Linux) sem nenhuma configuração.

## Caminho 2: pelo seu servidor

Quando o aparelho de destino é um **aparelho pareado** e não está na rede local, o Tossbox usa o servidor
configurado:

```mermaid
sequenceDiagram
    participant A as Aparelho A
    participant S as Servidor Tossbox
    participant B as Aparelho B
    A->>S: conecta (WebSocket sobre HTTPS) e se identifica pela chave
    B->>S: conecta e se identifica pela chave
    A->>S: "quero enviar para B" + oferta WebRTC assinada
    S->>B: repassa a oferta
    B->>S: resposta WebRTC assinada
    S->>A: repassa a resposta
    A-->>B: canal de dados WebRTC direto (DTLS)
    Note over A,B: se não houver caminho direto, o canal passa pelo TURN do servidor, ainda criptografado
    A->>B: arquivos
```

- **Sinalização:** o servidor só troca as mensagens que os aparelhos precisam para se encontrar (ofertas,
  respostas e candidatos de rede).
- **Ligação direta:** WebRTC, com travessia de NAT por STUN. É o caminho na maioria das redes.
- **Repasse (TURN):** quando as duas redes bloqueiam a ligação direta (algumas redes de celular e de
  empresa), o tráfego passa pelo servidor. As credenciais do repasse são temporárias e só os aparelhos
  registrados no servidor as recebem, para que ninguém use a sua banda.

## Pareamento e identidade

- Cada aparelho cria um **par de chaves Ed25519** na primeira execução: é a identidade dele.
- **Parear** é trocar essas chaves uma única vez, por **código de 6 dígitos** ou **QR**, pelo servidor. O QR
  também leva o endereço do servidor, para configurar o celular de uma vez. A chave fica guardada no aparelho
  (`~/.config/tossbox/paired.json`): se o servidor mostrar outra chave depois, a ligação é recusada.
- Para entrar no servidor, o primeiro aparelho usa um **convite** (`sudo tossbox-server invite`); os outros
  entram ao parear com um aparelho que já entrou.
- Nas ligações pelo servidor, cada lado **assina** a impressão digital da sua conexão WebRTC com a sua chave.
  O outro lado confere a assinatura com a chave pareada. Assim, nem o servidor nem alguém no meio do
  caminho consegue se passar por um dos aparelhos ou ler os dados.

## O que o servidor guarda

- As **chaves públicas** dos aparelhos registrados e quem está pareado com quem.
- **Nenhum arquivo e nenhum conteúdo.** Os dados só passam por ele no repasse, criptografados de ponta a ponta.
- Registros mínimos de funcionamento, sem nomes de arquivos.

## Ajustes do app

Tudo o que muda o comportamento fica nos ajustes (janela **Ajustes**, aplicados na hora):

| Ajuste | Opções |
|---|---|
| Nome do aparelho | o que aparece para os outros |
| Pasta de recebimento | onde os arquivos chegam (padrão `~/Downloads/Tossbox`) |
| Quem pode enviar para mim | todos na rede · só aparelhos favoritos · ninguém |
| Aceitar sozinho | dos aparelhos favoritos · de um aparelho marcado com "sempre aceitar" · nunca |
| PIN | pedir um PIN a quem envia (opcional) |
| Compatibilidade LocalSend | ligada (padrão) ou desligada; porta (padrão `53317`) |
| Aparência | automática (segue o sistema), clara ou escura |
| Tema do ícone | azul, laranja, verde, roxo, rosa, grafite, claro, monocromático ou automático |
| Idioma | português (padrão) ou inglês |
| Abrir ao entrar na sessão | desligado por padrão |
| Servidor | endereço (ex.: `https://share.exemplo.com`), ligado ou desligado (**em breve, alpha 0.2**) |

Na alpha 0.1, **favoritos** são os aparelhos que você marca na janela principal (clique no aparelho →
**Favorito**). Quando o pareamento chegar (alpha 0.2), os aparelhos pareados passam a contar como favoritos.
Para valer como favorito, o aparelho precisa provar a sua identidade (certificado conferido na conexão).

Exemplo do arquivo de configuração (`~/.config/tossbox/tossbox.toml`, escrito pelo app):

```toml
[device]
name = "Notebook da Maria"
type = "desktop"          # "desktop" | "mobile" | "server" | "headless" | "web"
model = "Linux"

[receive]
folder = "~/Downloads/Tossbox"
who_can_send = "paired"   # "everyone" | "paired" (favoritos) | "nobody"
auto_accept = true        # aceitar sozinho dos favoritos
pin = ""                  # vazio = sem PIN

[network]
localsend = true
port = 53317

[interface]
appearance = "auto"       # "auto" | "light" | "dark"
icon_theme = "auto"
language = "pt-BR"        # "pt-BR" | "en"
autostart = false

[server]                  # alpha 0.2
enabled = false
address = "https://share.exemplo.com"
```

## Como o app é montado (alpha 0.2)

- **`tossboxd`**, o núcleo em Go (binário estático), faz a descoberta, os envios e os recebimentos, guarda o
  histórico e os aparelhos favoritos e pareados. Cada caminho de envio é uma "rota": a rede local (LocalSend)
  e o servidor (WebRTC com [Pion](https://github.com/pion/webrtc)). Um aparelho pareado que está na rede local
  vai pela rede local; se não estiver, ou se não responder lá, vai pelo servidor.
- A **interface** (Python 3 + PyQt5) conversa com o núcleo por uma API local num soquete unix
  (`$XDG_RUNTIME_DIR/tossbox/control.sock`), protegida por um token aleatório, e recebe os eventos em tempo
  real. Cada transferência mostra por onde foi: rede local, servidor direto ou servidor retransmitido.
- Se a interface fechar, o núcleo segue no ar até você escolher **Sair** na bandeja.
- O protocolo pelo servidor (sinalização e canal de dados) está em
  [PROTOCOLO-SERVIDOR.md](PROTOCOLO-SERVIDOR.md).

## O servidor

- **`tossbox-server`**: binário Go estático, com **systemd** (sem Docker), mais o **coturn** do Ubuntu para o
  repasse. Cabe numa VM de **256 MB de RAM e 1 vCPU**: parado, o servidor usa perto de 7 MB e o coturn perto
  de 17 MB; num repasse de 50 MB ficaram em 9 MB e 18 MB.
- **Dois jeitos de publicar:** atrás de um **proxy reverso** que já tem HTTPS (Nginx Proxy Manager, Caddy,
  Nginx, com WebSocket ligado) ou com **certificado automático** do Let's Encrypt no próprio servidor.
- **Portas:** `443/tcp` (pelo proxy ou direto), `3478/udp+tcp` (STUN/TURN, sem passar pelo proxy) e uma faixa
  UDP para o repasse (ex.: `49160-49200`).
- **O que mais pesa é a banda**, e só quando o repasse é usado.
- Instalação, os dois modos e o Docker opcional: [deploy/README.md](../deploy/README.md).

## Escolhas técnicas (iniciais)

- **Núcleo em Go:** um binário pequeno, sem dependências, para Linux, Windows e macOS; WebRTC com
  [Pion](https://github.com/pion/webrtc). O mesmo código serve ao app e ao servidor.
- **Interface nativa por sistema**, começando por Qt no Linux, conversando com o núcleo.
- **App web** sem framework pesado, com WebRTC do próprio navegador.
