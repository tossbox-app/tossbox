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

`prepare-download` / `download` para navegadores. **Não implementado na alpha 0.1** (`download: false`).

## 6. `GET /api/localsend/v2/info`

Só para depuração: mesmos campos da resposta do `register`.

## 7. Tipos de aparelho · Device types

`mobile`, `desktop`, `web`, `headless`, `server`. Valores desconhecidos viram `desktop`. O Tossbox se anuncia
como `deviceType: "desktop"`, `deviceModel: "Linux"`, `version: "2.2"`, `alias` = nome do aparelho.

## O que o Tossbox ainda não faz · Not yet in Tossbox

- Download API (seção 5) e IPv6 multicast (`ff12::167`, extensão do app oficial).
- Retomar um arquivo pela metade: a v2 não tem envio por faixas de bytes. O Tossbox aceita reenviar um arquivo
  que falhou na mesma sessão (mesmo token) e o remetente tenta de novo uma vez.
