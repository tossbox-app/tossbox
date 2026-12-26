# Protocolo LocalSend v2: resumo fixado · LocalSend protocol v2: pinned summary

🇧🇷 Resumo do que o Tossbox implementa da especificação oficial, para conferência sem depender da internet.
O texto completo e normativo está em <https://github.com/localsend/protocol> (README.md, versão "v2.2"),
lido no commit `62bd3406ec80d62f2ed46269cdc06c4dcc391083` (2026-08-07). Notas marcadas com **[impl]** vêm do
código do app oficial (LocalSend 1.19.x), não da especificação, e foram necessárias para conversar com ele.

🇺🇸 Summary of what Tossbox implements from the official specification, for offline reference. The full,
normative text is at the link above (pinned commit). Notes marked **[impl]** come from the official app's code
(LocalSend 1.19.x), not the spec, and were needed to interoperate with it.

## 1. Padrões · Defaults

| | |
|---|---|
| Multicast (UDP) | grupo `224.0.0.167`, porta `53317` |
| HTTP(S) (TCP) | porta `53317` |

## 2. Impressão digital · Fingerprint

- HTTPS: SHA-256 do certificado (DER). **[impl]** em hexadecimal maiúsculo; comparar sem diferenciar
  maiúsculas.
- HTTP: texto aleatório.
- **[impl]** O mesmo certificado autoassinado (RSA-2048) serve de certificado do servidor **e de cliente**
  (mTLS). O servidor oficial exige o certificado do cliente e confere que o `fingerprint` declarado em
  `register` e `prepare-upload` é o do certificado; se não for, ignora o `register` e responde 403 ao
  `prepare-upload`. O cliente oficial confere o certificado do servidor contra a impressão digital anunciada.

## 3. Descoberta · Discovery

### 3.1 Multicast

Anúncio (ao abrir o app; o oficial repete após 100 ms, 500 ms e 2 s):

```json
{"alias":"Nice Orange","version":"2.0","deviceModel":"Samsung","deviceType":"mobile",
 "fingerprint":"…","port":53317,"protocol":"https","download":false,"announce":true}
```

Quem recebe `announce: true` responde com `POST /api/localsend/v2/register` para o IP de origem (mesmo corpo,
sem `announce`); se falhar, responde por multicast com `announce: false`. **[impl]** Apps antigos usam o nome
`announcement` (protocolo v1) para o mesmo campo; o Tossbox envia e aceita os dois.

### 3.2 HTTP (modo legado)

Quando o multicast não acha ninguém: `POST /api/localsend/v2/register` para todos os endereços locais (o
Tossbox varre o /24 de cada rede privada). Resposta: `alias`, `version`, `deviceModel`, `deviceType`,
`fingerprint`, `download`.

## 4. Envio · Upload API

### 4.1 `POST /api/localsend/v2/prepare-upload[?pin=123456]`

Corpo: `{"info": {…dados do aparelho…}, "files": {"<id>": {"id","fileName","size","fileType","sha256"?,
"preview"?, "metadata"?: {"modified"?, "accessed"?}}}}`.
Resposta: `{"sessionId": "…", "files": {"<id>": "<token>"}}` só com os arquivos aceitos.

| Código | Significado |
|---|---|
| 204 | Concluído, nada a transferir |
| 400 | Corpo inválido |
| 401 | PIN necessário / PIN errado |
| 403 | Recusado |
| 409 | Ocupado com outra sessão |
| 429 | Tentativas demais |
| 500 | Erro desconhecido |

- **[impl]** Mensagem de texto = um único arquivo `text/plain` com o texto em `preview` (até 16 KiB). O
  receptor mostra o texto e responde 204. Texto maior vai como arquivo `.txt`.
- **[impl]** `fileName` pode conter pastas (`pasta/sub/arquivo`) quando uma pasta é enviada.
- **[impl]** PIN: três tentativas erradas por IP levam a 429.

### 4.2 `POST /api/localsend/v2/upload?sessionId=…&fileId=…&token=…`

Corpo: bytes do arquivo. Pode ser chamado em paralelo. Se `sha256` foi informado, o receptor confere e
responde 422 se não bater. Erros: 400 parâmetros, 403 token ou IP inválidos, 409 outra sessão, 422 checksum,
500 erro.

### 4.3 `POST /api/localsend/v2/cancel?sessionId=…`

Quem envia cancela a sessão. **[impl]** O receptor oficial também chama o `cancel` de quem envia (com o
`sessionId` que ele mesmo emitiu) quando o usuário cancela o recebimento.

## 5. Download API (envio reverso)

`prepare-download` / `download` para navegadores. **Não implementado** (o app web do servidor cobre os navegadores) (`download: false`).

## 6. `GET /api/localsend/v2/info`

Só para depuração: mesmos campos da resposta do `register`.

## 7. Tipos de aparelho · Device types

`mobile`, `desktop`, `web`, `headless`, `server`. Valores desconhecidos viram `desktop`. O Tossbox se anuncia
como `deviceType: "desktop"`, `deviceModel: "Linux"`, `version: "2.2"`, `alias` = nome do aparelho.

## 8. Extensão Tossbox: retomar arquivos · Tossbox extension: resume

A v2 não tem envio por faixas de bytes. Entre **dois Tossbox** (e só entre eles), um arquivo que parou no meio
continua de onde parou. Com apps do LocalSend nada muda.
*v2 has no byte ranges. Between two Tossbox devices only, a file that stopped halfway continues where it
stopped; with LocalSend apps nothing changes.*

1. **Capacidade · Capability.** O `info`/`register`/multicast/`prepare-upload` leva um campo extra, ignorado
   pelos apps do LocalSend: `"tossbox": {"version": "0.2", "features": ["resume"]}`.
2. **Parte guardada · Kept part.** O receptor grava em `.<nome>.<chave>.tossbox-part` e, ao lado,
   `….tossbox-part.json` com o remetente, nome, tamanho, data, o `offset` recebido e o SHA-256 desses bytes
   (`prefixSha256`). A chave vem do remetente e do arquivo, então uma sessão nova acha a parte antiga. Partes
   abandonadas somem depois de 7 dias. Com remetentes LocalSend a parte é apagada quando falha, como antes.
3. **Pergunta · Query.** Antes de cada envio de arquivo o remetente chama
   `POST /api/localsend/v2/tossbox/resume?sessionId=…&fileId=…&token=…` →
   `{"offset": 2097152, "sha256": "<hash dos primeiros offset bytes>"}` (`offset: 0` quando não há parte).
4. **Resto · Remainder.** Se os seus primeiros `offset` bytes têm o mesmo hash, envia só o resto:
   `POST …/upload?sessionId=…&fileId=…&token=…&offset=2097152`. Senão, envia do zero.
   O receptor responde `416` se a parte não confere (o remetente recomeça do zero).
5. **Conferência final · Final check.** Entre Tossbox o upload vai em *chunked* com o trailer HTTP
   `X-Tossbox-Sha256` (hash do arquivo inteiro). O receptor confere antes de guardar; se não bater, apaga a
   parte e responde `422`.
6. **Novas tentativas · Retries.** Com um Tossbox, o remetente tenta até 6 vezes por arquivo, com pausas de
   0,5 s a 4 s; com LocalSend, uma nova tentativa imediata do começo. Se o remetente volta enquanto o
   receptor ainda acha que a conexão antiga está viva, a antiga é encerrada guardando o que chegou.

## O que o Tossbox ainda não faz · Not yet in Tossbox

- Download API (seção 5) e IPv6 multicast (`ff12::167`, extensão do app oficial).
