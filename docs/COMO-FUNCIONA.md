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
  aceita ou recusa, e os arquivos seguem em seguida, com retomada em caso de queda.
- **Segurança:** cada aparelho tem um certificado próprio; a impressão digital anunciada é conferida na conexão.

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
- **Parear** é trocar essas chaves uma única vez, por **código de 6 dígitos** ou **QR**, na rede local ou pelo
  servidor. O QR também leva o endereço do servidor, para configurar o celular de uma vez.
- Nas ligações pelo servidor, cada lado **assina** a impressão digital da sua conexão WebRTC com a sua chave.
  O outro lado confere a assinatura com a chave pareada. Assim, nem o servidor nem alguém no meio do
  caminho consegue se passar por um dos aparelhos ou ler os dados.

## O que o servidor guarda

- As **chaves públicas** dos aparelhos registrados e quem está pareado com quem.
- **Nenhum arquivo e nenhum conteúdo.** Os dados só passam por ele no repasse, criptografados de ponta a ponta.
- Registros mínimos de funcionamento, sem nomes de arquivos.

## Ajustes do app

Tudo o que muda o comportamento fica nos ajustes:

| Ajuste | Opções |
|---|---|
| Nome do aparelho | o que aparece para os outros |
| Pasta de recebimento | onde os arquivos chegam |
| Quem pode enviar para mim | todos na rede · só aparelhos pareados · ninguém |
| Aceitar automaticamente | dos meus aparelhos pareados · nunca |
| Servidor | endereço (ex.: `https://share.exemplo.com`), ligado ou desligado |
| Compatibilidade LocalSend | ligada (padrão) ou desligada |
| Tema do ícone | azul, laranja, verde, roxo, rosa, grafite, claro, monocromático ou automático |

Exemplo do arquivo de configuração (`~/.config/tossbox/tossbox.toml`):

```toml
[device]
name = "Notebook da Maria"

[receive]
folder = "~/Downloads/Tossbox"
who_can_send = "paired"   # "everyone" | "paired" | "nobody"
auto_accept = true

[server]
enabled = true
address = "https://share.exemplo.com"
```

## O servidor

- **Requisitos:** Linux com Docker, **512 MB de RAM, 1 vCPU e alguns GB de disco**; IPv4 público; um nome com
  HTTPS (o certificado é obtido sozinho, via Let's Encrypt).
- **Portas:** `443/tcp` (site, app web e sinalização), `3478/udp+tcp` (STUN/TURN) e uma faixa UDP para o
  repasse (ex.: `49160-49200`).
- **O que mais pesa é a banda**, e só quando o repasse é usado; memória e processador quase não são usados.
- Um comando para subir (prévia, sujeita a mudança):

```bash
docker run -d --name tossbox-server --restart unless-stopped \
  -p 443:443 -p 3478:3478 -p 3478:3478/udp -p 49160-49200:49160-49200/udp \
  -v tossbox-data:/data -e TOSSBOX_DOMAIN=share.exemplo.com \
  ghcr.io/tossbox-app/tossbox-server
```

## Escolhas técnicas (iniciais)

- **Núcleo em Go:** um binário pequeno, sem dependências, para Linux, Windows e macOS; WebRTC com
  [Pion](https://github.com/pion/webrtc). O mesmo código serve ao app e ao servidor.
- **Interface nativa por sistema**, começando por Qt no Linux, conversando com o núcleo.
- **App web** sem framework pesado, com WebRTC do próprio navegador.
