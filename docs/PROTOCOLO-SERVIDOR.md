# Protocolo pelo servidor Tossbox · Tossbox server protocol

Versão 1 (desde a alpha 0.2). Como dois aparelhos pareados se acham pelo `tossbox-server` e transferem por um canal
de dados WebRTC. O código está em `internal/signal` (mensagens e assinaturas), `internal/server` (servidor),
`internal/remote` (cliente) e `internal/rtc` (canal de dados).

Version 1 (since alpha 0.2). How two paired devices find each other through `tossbox-server` and transfer over a
WebRTC data channel. Code: `internal/signal` (messages and signatures), `internal/server` (server),
`internal/remote` (client) and `internal/rtc` (data channel).

## 1. Identidade · Identity

- Cada aparelho tem uma chave **Ed25519** (`~/.config/tossbox/identity/ed25519.pem`).
  Each device has an **Ed25519** key.
- Na rede, a chave pública vai em base64url sem `=`. O **id** do aparelho é o hex dos primeiros 16 bytes do
  SHA-256 da chave pública. · On the wire the public key is unpadded base64url. The device **id** is the hex of
  the first 16 bytes of SHA-256(public key).
- `lan_fp` é a impressão digital LocalSend do aparelho (SHA-256 do certificado), para o app saber que é o
  mesmo aparelho nas duas rotas. · `lan_fp` is the device's LocalSend fingerprint, so the app knows it is the
  same device on both routes.

## 2. Sinalização · Signaling

WebSocket em `wss://SERVIDOR/v1/ws`. Cada mensagem é um objeto JSON com `type`; pedidos podem levar `ref`, que
volta na resposta (ou num `error`). · WebSocket at `wss://SERVER/v1/ws`. Each message is a JSON object with a
`type`; requests may carry `ref`, echoed in the reply (or in an `error`).

### 2.1 Entrada · Hello

```
S → A  {"type":"challenge","nonce":"…"}
A → S  {"type":"hello","pub":"…","sig":"…","name":"Notebook","kind":"desktop","lan_fp":"…","invite":"ABCD-EFGH"}
S → A  {"type":"welcome","id":"…","member":true,"public_url":"https://share.example.com","peers":[PeerInfo…]}
```

- `sig` = Ed25519 sobre `"tossbox-hello-v1\n" + nonce`. · `sig` = Ed25519 over `"tossbox-hello-v1\n" + nonce`.
- `member`: o aparelho entrou no servidor (convite, `open_registration`, ou pareou com um membro). Quem não é
  membro só pode parear. · The device joined (invite, `open_registration`, or paired with a member).
  Non-members can only pair.
- `PeerInfo` = `{"id","pub","name","kind","lan_fp","online"}`, só dos aparelhos pareados. · Paired devices only.
- Uma conexão nova do mesmo aparelho substitui a antiga. Ping a cada 25 s (`ping`/`pong` ou ping do
  WebSocket). · A newer connection replaces the old one. Ping every 25 s.

### 2.2 Mensagens · Messages

| Tipo · Type | Direção | Campos · Fields |
| --- | --- | --- |
| `presence` | S → A | `peer`, `online` (um pareado entrou ou saiu · a paired device came or went) |
| `turn_request` → `turn` | A ⇄ S | `turn: {urls, username, credential, ttl}` (só membros · members only) |
| `pair_create` → `pair_code` | A ⇄ S | `code` (6 dígitos), `expires` (unix) — só membros, vale 10 min |
| `pair_claim` → `paired` | B ⇄ S | `code` → `peer` (A); A recebe `paired` com `peer` = B |
| `unpair` | A → S | `id`; o outro recebe `unpaired` |
| `rename` | A → S | `name` |
| `signal` | A → S → B | `to` / `from`, `data` (ver 3); só entre pareados · paired devices only |
| `error` | S → A | `error` (código), `message` |

Códigos de erro · Error codes: `not_member`, `bad_code`, `too_many` (8 códigos errados por IP em 10 min ·
8 wrong codes per IP in 10 min), `not_paired`, `offline`, `bad_hello`, `bad_message`, `unavailable`.

**TURN:** credenciais da TURN REST API: `username = "<expira-unix>:<id>"`,
`credential = base64(HMAC-SHA1(segredo, username))`, o mesmo esquema de `use-auth-secret` do coturn. ·
TURN REST API credentials, the same scheme as coturn's `use-auth-secret`.

**Link de pareamento · Pairing link:** `https://SERVIDOR/#pair=CÓDIGO&k=CHAVE&f=LAN_FP` (no QR). O fragmento
não vai para o servidor. · The fragment never reaches the server.

## 3. WebRTC

`data` de um `signal` é · `data` of a `signal` is:

```json
{"kind":"offer","session":"…","sdp":"…","sig":"…"}
{"kind":"answer","session":"…","sdp":"…","sig":"…"}
{"kind":"bye","session":"…","reason":"…"}
```

- SDP completo, sem trickle (os candidatos vão dentro). · Full SDP, no trickle (candidates inside).
- `sig` = Ed25519 sobre · over
  `"tossbox-webrtc-v1\n" + kind + "\n" + session + "\n" + from_id + "\n" + to_id + "\n" + dtls_fp`, com
  `dtls_fp` = `"sha-256 AB:CD:…"` da linha `a=fingerprint` do SDP.
- Quem recebe confere com a chave **guardada no pareamento** (não com a que o servidor mostra) e recusa SDP
  com mais de uma impressão diferente. Como o DTLS confere a impressão, um servidor desonesto não consegue
  ficar no meio. · The receiver checks against the key **stored at pairing** and rejects SDPs with more than
  one distinct fingerprint. Since DTLS checks the fingerprint, a dishonest server cannot sit in the middle.
- Um canal de dados `tossbox`, confiável e ordenado. · One reliable, ordered data channel named `tossbox`.

## 4. Canal de dados · Data channel

Mensagens de texto são JSON com `t`; mensagens binárias são pedaços (64 KiB) do arquivo anunciado por último.
· Text messages are JSON with `t`; binary messages are 64 KiB chunks of the last announced file.

```
S → R  offer   {session, alias, files: [FileDTO]}      FileDTO como no LocalSend · as in LocalSend
R → S  accept  {ids: [...]}  |  decline {code}  |  delivered   (mensagem de texto mostrada · text shown)
para cada arquivo aceito · for each accepted file:
S → R  ask     {id}                                     quanto já existe? · how much is there already?
R → S  have    {id, offset, sha256}                     sha256 do pedaço que já existe · of what exists
S → R  file    {id, offset}  + pedaços binários · binary chunks
S → R  end     {id, sha256}                             SHA-256 do arquivo inteiro · of the whole file
R → S  ok      {id}  |  fail {id, error}
S → R  done
qualquer lado · either side:  cancel {reason}
```

- Uma mensagem de texto vai como no LocalSend: um arquivo `text/plain` com `preview`. · A text message goes as
  in LocalSend: one `text/plain` file with `preview`.
- **Retomar · Resume:** se a ligação cai, o remetente abre outra (mesma `session`) e pergunta `ask` de novo; o
  destinatário responde com o que já tem (arquivo `.tossbox-part`, como na rota local) e o envio continua do
  `offset` se o `sha256` do começo bater. Uma sessão já aceita não pergunta de novo ao usuário. · If the link
  drops, the sender opens another (same `session`) and asks again; the receiver answers with what it has and
  sending continues from `offset` if the prefix `sha256` matches. An accepted session is not asked again.
- Controle de fluxo: o remetente para acima de 4 MB no buffer e volta abaixo de 1 MB. · Flow control: the
  sender pauses above 4 MB buffered and resumes below 1 MB.

## 5. App web · Web app

O app web (`internal/server/web/`, JavaScript puro) segue este mesmo protocolo, com `kind: "web"`. · The web
app follows this same protocol, with `kind: "web"`.

- Chave Ed25519 criada pelo WebCrypto, não exportável, guardada no IndexedDB da origem do servidor. · Ed25519
  key made by WebCrypto, non-extractable, kept in the server origin's IndexedDB.
- O link do QR `https://share.example.com/#pair=CÓDIGO&k=CHAVE` abre o app, que faz `pair_claim` e desfaz o
  pareamento se a chave do aparelho recebido não for `k`. O fragmento (`#…`) não vai ao servidor. · The QR
  link opens the app, which runs `pair_claim` and undoes the pairing if the returned device key is not `k`.
  The fragment never reaches the server.
- `GET /v1/qr?text=…` desenha um QR em SVG (até 512 caracteres). · draws an SVG QR code (up to 512 chars).
- O navegador guarda arquivos parciais na memória da página: a retomada vale enquanto a página fica aberta. ·
  The browser keeps partial files in page memory: resume works while the page stays open.
