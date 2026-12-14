<p align="center">
  <img src="assets/zylpher-mascot.png" alt="Mascote Zylpher" width="280">
</p>

# Zylpher

Motor local em Go para controlar sessoes e mensagens por uma API HTTP, pensado
para integracao com agentes de IA. A API usa a biblioteca padrao do Go e as
credenciais WhatsApp ficam em um SQLite local.

O Zylpher gerencia várias sessões, envia e recebe texto e mídia e entrega
eventos por webhooks assinados. O WhatsApp é acessado por um cliente
independente baseado no `whatsmeow`.

## Requisitos

Para instalar a partir dos binários, baixe um pacote da
[release v1.2.9](https://github.com/victor1mor/Zylpher/releases/tag/v1.2.9)
para o seu sistema e arquitetura. Os pacotes incluem `zylpher`,
`zylpher-probe` e `zylpher-webhook-receiver`.

Para compilar o motor e o receptor, instale Go 1.27.4 ou uma versão mais
recente seguindo as [instruções oficiais de instalação do Go](https://go.dev/doc/install).
O [go.mod](go.mod) indica a toolchain Go 1.27.4 e declara Go 1.26.0
como versão mínima do módulo.

## Instalar como serviço no Debian 13

Em um Debian 13 com `systemd`, use uma conta com `sudo`.

### Baixar e conferir os binários

Em uma pasta de trabalho, instale os utilitários e baixe o pacote `amd64`
ou `arm64` correspondente ao Debian. O comando só extrai o arquivo depois
de conferir o SHA-256.

```bash
sudo apt update
sudo apt install ca-certificates curl openssl

arquitetura=$(dpkg --print-architecture)
case "$arquitetura" in
  amd64|arm64) ;;
  *) printf 'Arquitetura sem pacote: %s\n' "$arquitetura" >&2; exit 1 ;;
esac

versao=v1.2.9
pacote="zylpher-$versao-linux-$arquitetura.tar.gz"
release="https://github.com/victor1mor/Zylpher/releases/download/$versao"
curl -fLO "$release/$pacote" &&
  curl -fLO "$release/SHA256SUMS" &&
  awk -v pacote="$pacote" '$2 == pacote' SHA256SUMS | sha256sum --check - &&
  tar -xzf "$pacote" &&
  cd "${pacote%.tar.gz}"
```

### Compilar no Debian 13

Para instalar a partir do código-fonte, clone a tag e compile na raiz do
repositório. Depois, siga o mesmo procedimento de configuração do serviço.

```bash
sudo apt update
sudo apt install ca-certificates curl git openssl
git clone --branch v1.2.9 --depth 1 https://github.com/victor1mor/Zylpher.git
cd Zylpher
go build -mod=readonly -o zylpher ./cmd/zylpher
go build -mod=readonly -o zylpher-probe ./cmd/zylpher-probe
```

### Configurar e iniciar o serviço

Execute os comandos a partir da pasta extraída ou do clone após a compilação.

Crie o usuário do serviço, instale os binários e gere a chave da API. O bloco
preserva o arquivo de ambiente se ele já existir. Para configurar webhooks,
edite `/etc/zylpher/zylpher.env` como administrador.

```bash
if ! id -u zylpher >/dev/null 2>&1; then
  sudo useradd --system --user-group --home-dir /var/lib/zylpher \
    --shell /usr/sbin/nologin zylpher
fi
sudo install -d -o zylpher -g zylpher -m 0700 /var/lib/zylpher
sudo install -d -o root -g zylpher -m 0750 /etc/zylpher
sudo install -o root -g root -m 0755 zylpher zylpher-probe /usr/local/bin/
if ! sudo test -e /etc/zylpher/zylpher.env; then
  chave="$(openssl rand -hex 32)" &&
    { sed '/^ZYLPHER_API_KEY=/d' deploy/zylpher.env.example
      printf 'ZYLPHER_API_KEY=%s\n' "$chave"
    } | sudo install -o root -g zylpher -m 0640 /dev/stdin /etc/zylpher/zylpher.env
  unset chave
fi
sudo install -o root -g root -m 0644 deploy/zylpher.service /etc/systemd/system/zylpher.service
```

Valide e inicie o serviço. Carregue a mesma chave no terminal para testar a
API e parear a sessão.

```bash
sudo systemd-analyze verify /etc/systemd/system/zylpher.service
sudo systemctl daemon-reload
sudo systemctl enable --now zylpher
export ZYLPHER_API_KEY="$(sudo sed -n 's/^ZYLPHER_API_KEY=//p' /etc/zylpher/zylpher.env)"
curl -fsS --retry 30 --retry-delay 1 --retry-connrefused \
  -H "Authorization: Bearer $ZYLPHER_API_KEY" http://127.0.0.1:7360/health
```

Se o serviço falhar ao iniciar, consulte `sudo systemctl status --no-pager zylpher`
e `sudo journalctl -u zylpher -n 50 --no-pager`.

### Parear uma sessão pela API

No mesmo terminal, crie a sessão `default` uma vez, inicie-a e abra o QR no
terminal local.

```bash
base=http://127.0.0.1:7360
auth="Authorization: Bearer $ZYLPHER_API_KEY"

curl -fsS -H "$auth" -H 'Content-Type: application/json' \
  -d '{"name":"default"}' "$base/sessions"
curl -fsS -H "$auth" -X POST "$base/sessions/default/start"
zylpher-probe -qr-url "$base/sessions/default/qr"
```

No WhatsApp, abra **Dispositivos conectados → Conectar dispositivo** e
escaneie o QR. Se ele ainda estiver indisponível ou tiver expirado, confira
o estado da sessão. Em `STARTING`, repita o comando do QR. Em `STOPPED` ou
`FAILED`, solicite `start` de novo. Depois do pareamento, a consulta abaixo
deve retornar `WORKING`.

```bash
curl -fsS -H "$auth" "$base/sessions/default"
```

Para confirmar que as credenciais foram salvas, deixe a sessão ativa,
reinicie o serviço e consulte o estado novamente. Espere `WORKING` sem
escanear outro QR.

```bash
sudo systemctl restart zylpher
curl -fsS --retry 30 --retry-delay 1 --retry-connrefused \
  -H "$auth" "$base/sessions/default"
```

`sudo systemctl stop zylpher` envia `SIGINT` para encerrar o processo de forma
graciosa. Para parar uma sessão pela API, use
`POST /sessions/default/stop`, que mantém o pareamento. O endpoint de
logout foi adicionado após a v1.2.9. Para desvincular o aparelho no
WhatsApp, use a mesma chave da API.

```bash
curl -fsS -H "$auth" -X POST "$base/sessions/default/logout"
```

O logout retorna a sessão em `STOPPED` e o próximo `start` exige um novo
pareamento. No cliente Go, use `LogoutSession`. Uma nova
chamada de logout em uma sessão já desvinculada retorna `STOPPED`. Se o
WhatsApp não concluir o logout, a API retorna `502 logout_failed` e a
operação pode ser repetida. O QR permite vincular a conta e deve ser
exibido apenas localmente.

## Executar no Windows

### Baixar e conferir os binários no Windows

Abra o PowerShell em uma pasta de trabalho. Baixe o ZIP da arquitetura do
Windows e confira o SHA-256 antes de extrair.

```powershell
$arquitetura = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture) {
    'X64'   { 'amd64' }
    'Arm64' { 'arm64' }
    default { throw 'Esta arquitetura do Windows não tem pacote na release.' }
}

$versao = 'v1.2.9'
$pasta = "zylpher-$versao-windows-$arquitetura"
$pacote = "$pasta.zip"
$release = "https://github.com/victor1mor/Zylpher/releases/download/$versao"
Invoke-WebRequest -UseBasicParsing -Uri "$release/$pacote" -OutFile $pacote -ErrorAction Stop
Invoke-WebRequest -UseBasicParsing -Uri "$release/SHA256SUMS" -OutFile SHA256SUMS -ErrorAction Stop

$linhas = @(Get-Content -LiteralPath SHA256SUMS | Where-Object { $_.EndsWith("  $pacote") })
if ($linhas.Count -ne 1) { throw 'O SHA256SUMS não contém uma entrada única para o pacote.' }
$esperado = ($linhas[0] -split '\s+', 2)[0]
if ((Get-FileHash -LiteralPath $pacote -Algorithm SHA256).Hash -ne $esperado) {
    throw 'A verificação SHA-256 do pacote falhou.'
}

Expand-Archive -LiteralPath $pacote -DestinationPath . -ErrorAction Stop
Set-Location -LiteralPath $pasta -ErrorAction Stop
```

### Iniciar o Zylpher no Windows

Na pasta dos executáveis, gere a chave de API e inicie o servidor em uma
janela separada. Use o mesmo PowerShell para as chamadas à API.

```powershell
$bytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
$env:ZYLPHER_API_KEY = [BitConverter]::ToString($bytes).Replace('-', '').ToLowerInvariant()

Start-Process -FilePath .\zylpher.exe -WorkingDirectory (Get-Location).Path
```

Quando o servidor iniciar, crie e inicie a sessão no PowerShell. O mesmo
procedimento de leitura do QR pelo WhatsApp se aplica.

```powershell
$base = 'http://127.0.0.1:7360'
$headers = @{ Authorization = "Bearer $env:ZYLPHER_API_KEY" }
Invoke-RestMethod -Headers $headers -Uri "$base/health"
Invoke-RestMethod -Method Post -Headers $headers -ContentType 'application/json' -Body '{"name":"default"}' -Uri "$base/sessions"
Invoke-RestMethod -Method Post -Headers $headers -Uri "$base/sessions/default/start"
.\zylpher-probe.exe -qr-url "$base/sessions/default/qr"
```

### Compilar no Windows

Para instalar a partir do código-fonte, clone a tag e compile os dois
executáveis na raiz do repositório. Em seguida, siga as instruções em
[Iniciar o Zylpher no Windows](#iniciar-o-zylpher-no-windows).

```powershell
git clone --branch v1.2.9 --depth 1 https://github.com/victor1mor/Zylpher.git
Set-Location -LiteralPath Zylpher
go build -mod=readonly -o zylpher.exe ./cmd/zylpher
go build -mod=readonly -o zylpher-probe.exe ./cmd/zylpher-probe
```

## Variaveis de ambiente

| Variavel | Padrao | Uso |
| --- | --- | --- |
| `ZYLPHER_ADDR` | `127.0.0.1:7360` | Endereco do servidor HTTP. |
| `ZYLPHER_API_KEY` | obrigatoria | Chave enviada como `Authorization: Bearer`. |
| `ZYLPHER_DATA_DIR` | `data` | Pasta dos dados de sessão, mídia e fila de webhooks. |
| `ZYLPHER_LOG_LEVEL` | `info` | `debug`, `info`, `warn` ou `error`. |
| `ZYLPHER_WEBHOOK_URL` | vazio | URL opcional para os webhooks. |
| `ZYLPHER_WEBHOOK_SECRET` | condicional | Obrigatoria quando o webhook estiver ativo. |
| `ZYLPHER_HISTORY_ENABLED` | `false` | Use `true` para gravar novos textos recebidos pelo adaptador WhatsApp no SQLite da sessão. |
| `ZYLPHER_HISTORY_SYNC_ENABLED` | `false` | Use `true` com o histórico ativado para importar textos recebidos nos lotes iniciais do WhatsApp. |
| `ZYLPHER_HISTORY_TTL` | `0` | Prazo para os textos recebidos com o histórico ativado, como `720h`. `0` desliga a limpeza. Prazo mínimo de `1h`. |
| `ZYLPHER_MEDIA_MAX_BYTES` | `16777216` | Maior anexo aceito, nos dois sentidos (1 a 104857600). |
| `ZYLPHER_MEDIA_TTL` | `24h` | Idade a partir da qual a limpeza remove anexos recebidos (minimo `1m`). |

Os endereços padrão usam o bloco `7360–7369` do Zylpher. Em instalações
existentes, confira o endereço dos clientes da API, o valor de
`ZYLPHER_ADDR` e a URL do receptor em `ZYLPHER_WEBHOOK_URL`.

## API

O contrato [OpenAPI 3.1](openapi.json) descreve as rotas HTTP, os corpos e
códigos de resposta e os eventos enviados ao receptor de webhooks. Importe
o arquivo na ferramenta de sua preferência e use o endereço da sua instância.

| Metodo | Rota | Descricao |
| --- | --- | --- |
| `GET` | `/health` | Verifica se o servidor esta ativo. |
| `GET` | `/metrics` | Expoe as metricas da fila de webhooks no formato Prometheus. |
| `GET` | `/sessions` | Lista as sessoes. |
| `GET` | `/sessions/{name}` | Consulta uma sessao e atualiza seu estado real. |
| `GET` | `/sessions/{name}/qr` | Retorna o QR textual atual durante o pareamento. |
| `POST` | `/sessions` | Cria uma sessao. |
| `POST` | `/sessions/{name}/start` | Inicia uma sessao. |
| `POST` | `/sessions/{name}/stop` | Para uma sessao. |
| `POST` | `/sessions/{name}/logout` | Desvincula o aparelho, para a sessão e exige novo pareamento no próximo início. |
| `DELETE` | `/sessions/{name}` | Exclui uma sessão em `STOPPED` e seus dados locais. |
| `GET` | `/sessions/{name}/contacts` | Lista os contatos conhecidos pelo dispositivo vinculado à sessão. |
| `POST` | `/sessions/{name}/numbers/check` | Consulta se um número internacional está cadastrado no WhatsApp. |
| `GET` | `/sessions/{name}/chats` | Lista as conversas observadas pela sessão. |
| `GET` | `/sessions/{name}/chats/{jid}/messages` | Consulta os textos recebidos de uma conversa, com paginação por cursor. |
| `GET` | `/sessions/{name}/groups` | Lista os grupos de que a sessão participa, só com JID e nome. |
| `POST` | `/sessions/{name}/groups` | Cria um grupo com um participante inicial. |
| `GET` | `/sessions/{name}/groups/{jid}` | Consulta detalhes de um grupo de que a sessão participa. |
| `GET` | `/sessions/{name}/groups/{jid}/participants` | Lista os JIDs e os indicadores de administrador dos participantes. |
| `GET` | `/sessions/{name}/groups/{jid}/invite` | Consulta o link atual de convite do grupo. |
| `POST` | `/sessions/{name}/groups/{jid}/invite/revoke` | Revoga o convite atual e devolve um link novo. |
| `POST` | `/sessions/{name}/groups/{jid}/participants` | Adiciona um participante pelo JID individual. |
| `PATCH` | `/sessions/{name}/groups/{jid}/participants/{participant}` | Altera o papel de administrador de um participante. |
| `DELETE` | `/sessions/{name}/groups/{jid}/participants/{participant}` | Remove um participante pelo JID individual. |
| `POST` | `/sessions/{name}/messages/text` | Envia texto pela sessao `WORKING`. |
| `POST` | `/sessions/{name}/messages/template` | Envia `hello_world` pela sessão Cloud de teste. |
| `POST` | `/sessions/{name}/messages/edit` | Edita texto enviado pela sessão `WORKING` no privado ou em grupo. |
| `POST` | `/sessions/{name}/messages/revoke` | Apaga para todos uma mensagem própria no privado ou em grupo pela sessão `WORKING`. |
| `POST` | `/sessions/{name}/messages/reaction` | Reage a uma mensagem recebida no privado ou em grupo pela sessão `WORKING`. |
| `POST` | `/sessions/{name}/messages/location` | Envia um ponto fixo no mapa. |
| `POST` | `/sessions/{name}/messages/contact` | Envia um vCard com `name` e `phone`, ou vários vCards com `contacts`. Cada telefone inclui o DDI. |
| `POST` | `/sessions/{name}/messages/poll` | Cria uma enquete de texto. |
| `POST` | `/sessions/{name}/messages/poll/vote` | Registra, substitui ou retira o voto da sessão. |
| `POST` | `/sessions/{name}/messages/read` | Envia recibo de leitura de uma mensagem individual pela sessão `WORKING`. |
| `POST` | `/sessions/{name}/presence` | Atualiza o indicador de digitação de uma conversa individual pela sessão `WORKING`. |
| `POST` | `/sessions/{name}/chats/archive` | Arquiva ou desarquiva uma conversa individual pela sessão `WORKING`. |
| `POST` | `/sessions/{name}/messages/media` | Envia foto, audio (inclusive mensagem de voz), video ou documento. |
| `GET` | `/sessions/{name}/media/{id}` | Baixa um anexo recebido. |
| `DELETE` | `/sessions/{name}/media/{id}` | Apaga um anexo recebido depois de buscado. |

Para excluir uma sessão, use `DELETE /sessions/{name}` com a chave Bearer ou
`DeleteSession` no cliente Go. A operação exige `STOPPED`, desvincula o
aparelho se necessário e remove o cadastro, o SQLite da sessão, os anexos
locais e os webhooks ainda na fila, mesmo com a entrega desativada. O
sucesso retorna `204`. A API retorna `409` se houver uma operação em
andamento ou se outra sessão tiver um nome que difira só por maiúsculas
e minúsculas. Cópias de eventos já entregues pertencem ao receptor.

`GET /sessions/{name}/contacts` requer uma sessão `WORKING`. A rota lê o
cache local do dispositivo vinculado e retorna JIDs individuais em ordem
de JID, com `name` quando disponível ou `[]` se o cache estiver vazio.
A cobertura depende da sincronização com o WhatsApp. Uma mesma pessoa
pode aparecer com um JID `@s.whatsapp.net` e outro `@lid`. No cliente
Go, use `ListContacts`.

`POST /sessions/{name}/numbers/check` requer uma sessão `WORKING`.
Envie um único número no campo JSON `phone`, com DDI e de 8 a 15 dígitos,
com ou sem o prefixo `+`. A API devolve `{"registered":true}` ou
`{"registered":false}` quando o WhatsApp informa a situação do número.
Formato inválido retorna `400`, sessão parada retorna `409` e uma
consulta remota malsucedida ou inconclusiva retorna `502`. No cliente Go,
use `CheckNumber`.

`GET /sessions/{name}/chats` requer uma sessão `WORKING`. Retorna `jid`
e `last_message_at` de conversas individuais e grupos com atividade
observada a partir da ativação do recurso. A lista começa vazia, ordena
da atividade mais recente à mais antiga e usa o JID para desempatar.
O SQLite guarda apenas esses metadados por dispositivo vinculado,
inclusive com webhooks desativados. Reiniciar preserva a lista.
Desvincular ou excluir a sessão remove o catálogo. No cliente Go, use
`ListChats`.

Com `ZYLPHER_HISTORY_ENABLED=true`, novas mensagens de texto recebidas em
conversas individuais e grupos são gravadas no SQLite da sessão, inclusive
com webhooks desativados. Cada registro guarda o ID da mensagem, o JID da
conversa, o remetente, o horário da mensagem e o texto. A gravação deduplica
repetições e fica desligada por padrão. Desligar a opção interrompe a gravação.
Com a retenção desligada, os registros existentes persistem até desvincular
ou excluir a sessão.
[Validação do histórico](docs/cobertura.md#gravação-opcional-de-textos-recebidos).

`GET /sessions/{name}/chats/{jid}/messages` requer Bearer, uma sessão
`WORKING` e `ZYLPHER_HISTORY_ENABLED=true`. Use o JID individual ou de grupo
retornado por `GET /sessions/{name}/chats`. A resposta `200` tem até 50 itens
com `id`, `from`, `timestamp` (UTC) e `text`, dos mais recentes aos mais
antigos. Uma conversa sem textos retorna `{"items":[]}`. Quando houver
outra página, envie `next_cursor` como `?cursor=...` na mesma sessão e
conversa. Mensagens mais novas que a posição do cursor aparecem ao consultar
novamente a primeira página. O Zylpher responde com `Cache-Control: no-store`.

JID ou cursor inválido retorna `400`. Sessão inexistente retorna `404`.
Sessão fora de `WORKING` ou histórico desativado retorna `409` com
`session_not_working` ou `history_disabled`. No cliente Go, use
`ListTextHistory`.
[Validação da consulta paginada](docs/cobertura.md#consulta-paginada-de-textos-recebidos).

Para filtrar pelo horário da mensagem, passe `from` (início inclusivo)
ou `to` (fim exclusivo) na mesma rota. Os dois são opcionais. Use RFC 3339
com fuso explícito e até três dígitos fracionários, por exemplo
`?from=2026-12-09T00:00:00-03:00&to=2026-12-10T00:00:00-03:00`.
Limite vazio ou inválido, repetição do mesmo parâmetro ou `from >= to`
retorna `400 invalid_input`.

Nas páginas seguintes, repita o período junto de `cursor`. Horários em
fusos diferentes que representam os mesmos instantes são aceitos. Mudar
ou omitir um limite usado na página anterior retorna `400`. Os cursores
emitidos antes do filtro continuam válidos em consultas sem período.
[Validação do filtro por período](docs/cobertura.md#filtro-por-período-no-histórico).

Com `ZYLPHER_HISTORY_ENABLED=true` e um prazo em `ZYLPHER_HISTORY_TTL`,
o Zylpher remove do SQLite apenas textos com horário anterior a
`agora - TTL`. Textos exatamente no limite são mantidos. A limpeza roda
ao abrir o banco e a cada hora nos bancos que o Zylpher já abriu. Para
uma sessão cujo banco esteja fechado, a limpeza espera a próxima abertura.
Se uma limpeza falhar, o Zylpher registra um aviso e tenta novamente na
rodada seguinte.
[Validação da retenção do histórico](docs/cobertura.md#retenção-configurável-do-histórico).

Com `ZYLPHER_HISTORY_ENABLED=true` e `ZYLPHER_HISTORY_SYNC_ENABLED=true`,
o adaptador importa para o SQLite os textos recebidos em conversas
individuais e grupos dos lotes `INITIAL_BOOTSTRAP` e `RECENT` que o WhatsApp
entregar. O alcance depende desses lotes. Os registros são consultados pelo
JID na rota de histórico e respeitam a deduplicação e o prazo de retenção
da sessão. A importação grava só no histórico e ocorre sem emitir webhooks
de mensagem recebida.
[Validação da sincronização inicial](docs/cobertura.md#sincronização-inicial-de-textos-recebidos).

`POST /sessions/{name}/chats/archive` requer uma sessão `WORKING`.
Envie o JID individual em `chat` e o booleano obrigatório `archived`
com `true` para arquivar ou `false` para desarquivar. O estado é atualizado
no WhatsApp. Arquivar também desafixa a conversa. A rota retorna `204`
sem corpo, `400` para entrada inválida, `409` para sessão parada e
`502` para falha na atualização. No cliente Go, use `SetChatArchived`.

`POST /sessions/{name}/messages/read` requer uma sessão `WORKING`.
Para uma mensagem recebida **em conversa individual**, envie o `payload.id`
do evento `message.received` em `id` e o `payload.from` em `chat`, usando
a sessão do próprio evento. O HTTP `204` indica o envio pelo motor. A
exibição ao remetente segue as configurações de privacidade do WhatsApp.
Entrada inválida retorna `400`, sessão parada retorna `409` e falha no
envio do recibo retorna `502`. No cliente Go, use `MarkRead`.

`POST /sessions/{name}/messages/edit` requer uma sessão `WORKING`.
Use o `id` devolvido no envio do texto pela própria sessão, o JID da
conversa individual ou do grupo em `chat` e o novo conteúdo em `text`. Faça
a edição dentro da janela de 15 minutos documentada pelo WhatsApp. A
rota retorna `204` quando o motor envia a edição, `400` para entrada
inválida e `409` para sessão parada. No cliente Go, use `EditText`.

`POST /sessions/{name}/messages/revoke` envia o pedido **Apagar para todos**
de uma mensagem própria no privado ou em grupo. Use a sessão `WORKING`
que enviou a mensagem, o `id` original e o JID da conversa em `chat`.
A rota retorna `204` quando o motor envia a revogação,
`400` para entrada inválida e `409` para sessão parada. O efeito
segue as regras do WhatsApp. No cliente Go, use `RevokeMessage`.

`POST /sessions/{name}/messages/reaction` requer uma sessão `WORKING`.
Use a sessão do evento `message.received`, `payload.id` em `id` e um emoji
em `emoji`, como `👍`. No privado, envie `payload.from` em `chat`. Em grupo,
envie `payload.group_jid` em `chat` e `payload.from` em `sender` para
identificar quem escreveu a mensagem original. Para trocar a reação da
sessão, envie outro emoji para a mesma mensagem. Para remover a reação,
envie `"emoji": ""`. O campo `emoji` é obrigatório e `null` retorna `400`.
A rota retorna `204` sem corpo quando o WhatsApp aceita o envio, `400`
para entrada inválida e `409` para sessão parada. No cliente Go, use
`SendReaction`.

Os formatos abaixo aceitam o mesmo `to` do envio de texto, incluindo grupos
de que a sessão participa. O HTTP `200` traz o ID e o horário do envio.

| Formato | Campos JSON além de `to` | Cliente Go |
| --- | --- | --- |
| Localização fixa | `latitude` e `longitude` obrigatórias. `name` e `address` opcionais. | `SendLocation` |
| Cartão de contato | `name` e `phone` em formato internacional | `SendContact` |
| Enquete | `question`, `options` com 2 a 12 textos distintos e `max_selections` opcional, com padrão 1 | `SendPoll` |
| Voto | `poll_id`, `creator` com o JID recebido em `payload.from` e `options` com os rótulos exatos. Omita `creator` para uma enquete da própria conta e use `[]` para retirar o voto. | `SendPollVote` |

Uma enquete recebida pelo dispositivo fornece a chave que permite votar. Se a
chave estiver ausente no dispositivo, o voto retorna `404`. Para contar os
votos recebidos pela integração, correlacione `poll_vote.poll_id` com o ID da
enquete e compare `option_hashes` com o SHA-256 hexadecimal de cada rótulo em
UTF-8. Use a seleção mais recente por remetente, conforme
`poll_vote.timestamp_ms`. Uma seleção vazia retira o voto anterior.

`POST /sessions/{name}/presence` requer uma sessão `WORKING`. Envie
o JID individual em `chat` e use `state: "composing"` para exibir
“digitando…” ou `state: "paused"` para limpar o indicador. Cada chamada
envia um estado e retorna `204` sem corpo. Entrada inválida retorna
`400`, sessão parada retorna `409` e falha no envio retorna `502`.
No cliente Go, use `SendChatPresence`.

Com uma sessão em `WORKING`, envie um texto para um número autorizado.
Use o número com DDI e DDD, com ou sem o prefixo `+`. Para responder a um
contato individual, use o `payload.from` do evento `message.received`
diretamente em `to`, na sessão indicada pelo evento. Os JIDs de contato
`@s.whatsapp.net` e `@lid` são aceitos. Se o JID inclui um identificador
de dispositivo, o envio usa o JID do contato.

```bash
curl -fsS http://127.0.0.1:7360/sessions/default/messages/text \
  -H "Authorization: Bearer $ZYLPHER_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"to":"NUMERO_AUTORIZADO","text":"Teste do Zylpher"}'
```

Para enviar a um grupo, a conta da sessão precisa participar dele. Liste os
grupos e use o `jid` terminado em `@g.us` em `to`, no texto ou na mídia. A
lista traz apenas o JID e o nome de cada grupo, sem participantes.

```bash
curl -fsS http://127.0.0.1:7360/sessions/default/groups \
  -H "Authorization: Bearer $ZYLPHER_API_KEY"

curl -fsS http://127.0.0.1:7360/sessions/default/messages/text \
  -H "Authorization: Bearer $ZYLPHER_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"to":"JID_DO_GRUPO@g.us","text":"Teste do Zylpher"}'
```

Se o grupo não existe ou a conta não participa dele, o envio responde `404`
com o código `group_not_found`.

`GET /sessions/{name}/groups/{jid}` requer uma sessão `WORKING`. Use o JID
`@g.us` da listagem ou o `payload.group_jid` de um webhook da mesma sessão.
A resposta traz `jid`, `name` e `only_admins_can_send`. A `description`
aparece quando o grupo tem descrição. O `participant_count` aparece quando
o WhatsApp informa o total. Sessão inexistente retorna `404 not_found`.
Grupo inexistente ou sem participação da sessão retorna `404 group_not_found`.
No cliente Go, use `GetGroup`. [Provas do item 4](docs/cobertura.md#provas-do-item-4-grupos).

`GET /sessions/{name}/groups/{jid}/participants` usa a mesma sessão `WORKING`
e o mesmo JID de grupo `@g.us`. A resposta `200` contém uma lista em que cada
entrada traz `jid`, `is_admin` e `is_super_admin`. As duas flags são booleanas
e aparecem mesmo quando valem `false`. O JID individual é o informado pelo
WhatsApp. No cliente Go, use `ListGroupParticipants`.

`PATCH /sessions/{name}/groups/{jid}/participants/{participant}` requer uma
sessão `WORKING` e o JID individual retornado pela listagem. Envie
`{"is_admin":true}` para promover ou `{"is_admin":false}` para rebaixar a
membro. A resposta `204` confirma a alteração. O WhatsApp aplica as
permissões do grupo. A recusa por permissão retorna `403 group_admin_forbidden`.
Se a chamada retornar `502 remote_failure`, confira a listagem antes de
repetir. No cliente Go, use `SetGroupAdmin`.
[Prova de promoção e rebaixamento com duas contas](docs/benchmarks/2026-12-08-group-admin-wsl2.json).

Para adicionar um participante, use `POST /sessions/{name}/groups/{jid}/participants`
com `{"jid":"12345@lid"}` ou um JID individual `@s.whatsapp.net`. A resposta
`200` traz `{"status":"added"}` quando o WhatsApp confirma a inclusão, ou
`{"status":"invite_required"}` quando a entrada depende de convite.
Nesse caso, o participante ainda está fora do grupo e a API deixa o convite
para um fluxo separado.

Para remover um participante, use
`DELETE /sessions/{name}/groups/{jid}/participants/{participant}` com o JID
individual da listagem. A resposta `204` confirma a remoção. As duas rotas
exigem uma sessão `WORKING` e aceitam um único JID por chamada. Em caso de
`502 remote_failure`, confira a listagem antes de repetir. No cliente Go,
use `AddGroupParticipant` e `RemoveGroupParticipant`.
[Prova de remoção e adição com duas contas](docs/benchmarks/2026-12-08-group-membership-wsl2.json).

`GET /sessions/{name}/groups/{jid}/invite` requer uma sessão `WORKING`.
A resposta `200` traz o campo `link` e o cabeçalho `Cache-Control: no-store`.
O WhatsApp define a permissão de consulta. Uma recusa por permissão retorna
`403 group_invite_forbidden`. A consulta mantém o convite atual. No cliente
Go, use `GetGroupInviteLink`.
[Prova de duas consultas do convite](docs/benchmarks/2026-12-08-group-invite-wsl2.json).

`POST /sessions/{name}/groups/{jid}/invite/revoke` invalida o convite atual
e retorna `200` com o novo `link` e `Cache-Control: no-store`. A sessão
precisa estar `WORKING` e ter permissão para revogar o convite no WhatsApp.
Em caso de `502 remote_failure`, consulte o link atual antes de repetir.
No cliente Go, use `RevokeGroupInviteLink`.
[Prova da revogação do convite](docs/benchmarks/2026-12-08-group-invite-revoke-wsl2.json).

`POST /sessions/{name}/groups` requer uma sessão `WORKING`. Envie `name`
com até 25 caracteres e `participant` com o JID individual do participante
inicial (`@s.whatsapp.net` ou `@lid`). A conta da sessão entra como criadora.
HTTP `201` retorna `jid` e `name` do grupo criado. O campo
`participant_added` indica se o participante entrou quando a resposta do
WhatsApp informa esse resultado. Se a criação ficar sem confirmação,
confira a listagem antes de repetir a chamada. No cliente Go, use `CreateGroup`.

Todas as rotas, inclusive `/health`, exigem o header Bearer. Bodies JSON tem
limite de 64 KiB e nomes de sessao aceitam ate 64 caracteres alfanumericos,
`_` ou `-`.

### Sessão de teste da WhatsApp Business Cloud API

No **API Setup** do app Meta, escolha o número remetente de teste e
cadastre o destinatário. Configure na instância `ZYLPHER_CLOUD_SESSION`
com um nome livre, como `cloud-teste`, `ZYLPHER_CLOUD_GRAPH_VERSION`
com a versão `vN.0` indicada pelo painel, `ZYLPHER_CLOUD_PHONE_NUMBER_ID`
com o ID do remetente e `ZYLPHER_CLOUD_ACCESS_TOKEN` com o token da Meta.
Defina o token no ambiente do serviço. A configuração habilita o canal
de teste para esse nome, que fica reservado na API de sessões.

Use a chave Bearer do Zylpher para chamar a rota. Informe o número
do destinatário com DDI em `to`.

```bash
curl -fsS http://127.0.0.1:7360/sessions/cloud-teste/messages/template \
  -H "Authorization: Bearer $ZYLPHER_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"to":"NUMERO_DE_TESTE_COM_DDI"}'
```

A rota envia somente `hello_world` em `en_US`. HTTP `200` retorna o
`id` no formato `wamid.…` e `status: "accepted"` quando a Meta aceita
o envio. Confira a entrega no WhatsApp do destinatário. No cliente Go,
use `SendHelloWorld`. A instância habilita o canal Cloud por configuração,
enquanto `/sessions` gerencia as sessões vinculadas por QR.

### Cliente Go gerado

O pacote [`github.com/victor1mor/Zylpher/client`](client) oferece as 26
operações HTTP do `openapi.json` e usa apenas a biblioteca padrão.

```go
c, err := client.New("http://127.0.0.1:7360", os.Getenv("ZYLPHER_API_KEY"), nil)
if err != nil {
    return err
}
health, err := c.GetHealth(context.Background())
if err != nil {
    return err
}
fmt.Println(health.Status)
```

`SendMedia` recebe um `io.Reader` e o Content-Type do arquivo. Leia e feche
o `response.Body` retornado por `DownloadMedia`. Use o header
`X-Zylpher-SHA256` para verificar os bytes. As respostas de erro HTTP são
`*client.APIError`, com status, código e mensagem quando enviados pela API.

Após editar `openapi.json`, rode `go generate ./client` e `go test ./...`.
Os testes verificam se o cliente gerado corresponde ao contrato e executam as
operações contra o roteador do Zylpher por HTTP, com um motor WhatsApp de teste.

#### Instalar o cliente Go

O caminho de importação do cliente é `github.com/victor1mor/Zylpher/client`.
Para testar o código de um clone local, execute no módulo consumidor e
ajuste `../Zylpher` para o caminho do clone.

```bash
go mod edit -replace=github.com/victor1mor/Zylpher=../Zylpher
go mod tidy
```

Para instalar a v1.2.9 pública, remova a diretiva local `replace` caso
tenha configurado uma e execute o comando abaixo.

```bash
go get github.com/victor1mor/Zylpher/client@v1.2.9
```

#### Prova contra o serviço no Debian 13

Use uma instalação de teste com diretório de dados separado e sem sessões.
Exporte `ZYLPHER_SERVICE_TEST_URL` com o endereço HTTP da instância.
Exporte também `ZYLPHER_API_KEY` e `ZYLPHER_DATA_DIR` com os valores do
serviço. Rode o teste com um usuário que possa gravar no diretório de dados.

```bash
go test -count=1 -v ./internal/api -run '^TestGeneratedClientAgainstService$/^requests$'
```

A prova cria a sessão `sdk-proof` em `STOPPED`, testa as respostas de erro
de pareamento e envio e grava um anexo sintético para baixar, conferir e
excluir. Reinicie a unidade de teste com systemd. Quando a API voltar a
responder, confira a sessão persistida e a exclusão do anexo.

```bash
go test -count=1 -v ./internal/api -run '^TestGeneratedClientAgainstService$/^after_restart$'
```

## Midia

Desde a `v1.1.0`, o Zylpher recebe e envia foto, audio, video e documento.

**Receber.** Com `ZYLPHER_WEBHOOK_URL` configurada, quando chega um anexo o Zylpher baixa e guarda em
`<ZYLPHER_DATA_DIR>/media/<sessao>/` (pasta `0700`, arquivos `0600`) e manda o
webhook `message.received` com `text` igual a legenda e o campo `media`:

```json
{
  "id": "3EB0...",
  "kind": "audio",
  "mime_type": "audio/ogg; codecs=opus",
  "size": 18234,
  "sha256": "9f2c...",
  "voice": true
}
```

`kind` identifica `image`, `audio`, `video`, `document` ou `sticker`.
O campo `media.animated` identifica uma figurinha animada e `media.gif`
identifica um MP4 reproduzido como GIF. O consumidor
busca os bytes com `GET /sessions/{name}/media/{id}`, confere o
`X-Zylpher-SHA256` e apaga com `DELETE`. Anexos que ainda estiverem no disco
depois de `ZYLPHER_MEDIA_TTL` sao removidos na proxima limpeza, feita ao iniciar
e a cada hora. O `GET` preserva o arquivo. Se o anexo nao puder ser guardado, o
evento segue sem `media` e com `media_error`: `too_large`, `download_failed` ou
`no_store`. Ha no maximo dois recebimentos simultaneos no processo. Se ambos
estiverem ocupados, o evento segue com `download_failed`.

Com o webhook desativado, o Zylpher deixa de baixar novos anexos. O envio de
midia pela API continua disponivel.

**Enviar.** O corpo e o arquivo cru; o resto vai na URL. O parâmetro `to`
aceita os mesmos destinos do envio de texto. Codifique o valor para uso na
query string ao montar a URL a partir do webhook.

No exemplo, defina `DESTINO` com o número autorizado, incluindo o DDI e
usando apenas dígitos.

```bash
curl -X POST "http://localhost:7360/sessions/default/messages/media?to=$DESTINO&kind=audio&voice=true" \
  -H "Authorization: Bearer $ZYLPHER_API_KEY" \
  -H "Content-Type: audio/ogg; codecs=opus" \
  --data-binary @resposta.ogg
```

| `kind` | `Content-Type` aceito | Parametros opcionais |
| --- | --- | --- |
| `image` | `image/jpeg`, `image/png`, `image/webp` | `caption` |
| `audio` | `audio/ogg`, `audio/mpeg`, `audio/mp4`, `audio/aac`, `audio/amr` | `voice=true` (so `audio/ogg`, Opus) |
| `video` | `video/mp4`, `video/3gpp` | `caption`. Para MP4 curto, `gif=true` envia um GIF nativo. Para vídeo circular, use MP4 quadrado com `video_note=true` e `duration_seconds` de 1 a 60. |
| `document` | qualquer | `file_name`, `caption` |
| `sticker` | `image/webp` de 512 × 512 e até 100 KiB se estático, ou 500 KiB se animado. Também aceita `image/png` e `image/jpeg` para conversão estática. | Detecção automática. |
| `sticker_pack` | `application/zip` | `pack_name` obrigatório e `caption` opcional para a descrição. |

Acima de `ZYLPHER_MEDIA_MAX_BYTES` a resposta é `413`. A legenda de imagem,
vídeo comum, GIF ou documento tem até 1024 caracteres. Vídeo circular usa
apenas o MP4 e a sua duração real.

Para converter PNG ou JPEG, o processo precisa encontrar `ffmpeg` com
`libwebp` no PATH. A imagem pode ter até 4096 pixels por lado. A conversão
preserva a proporção e usa margens transparentes. Se o encoder estiver
indisponível, a API responde `503 sticker_encoder_unavailable`.

O ZIP de um pacote leva `tray.png` (252 × 252, até 50 KiB) e de 3 a 30
figurinhas WebP de 512 × 512 na raiz. Use nomes como `azul.webp` e
`circulo-verde.webp`. Aplicam-se os mesmos limites de tamanho de cada
figurinha e o limite geral do upload.

## Webhooks

Quando `ZYLPHER_WEBHOOK_URL` estiver configurada, o Zylpher envia `POST` com
`Content-Type: application/json`. O envelope usa timestamp Unix em
milissegundos:

```json
{
  "id": "message-1",
  "event": "message.received",
  "session": "default",
  "timestamp": 1783728000000,
  "payload": {}
}
```

Eventos atuais:

| Evento | Payload |
| --- | --- |
| `message.sent` | Resultado do envio: ID, sessao, destino, status e timestamp. |
| `message.received` | ID, sessão, remetente, destinatário, texto, timestamp e `group_jid` quando recebido em grupo. Inclui `location`, `contacts`, `poll`, `poll_vote` ou `reaction` conforme a mensagem. Figurinhas WebP aparecem em `media` com `kind=sticker`. Pacotes de figurinhas trazem nome e itens em `sticker_pack`. Vídeos circulares trazem `video_note.duration_seconds`. Na visualização única, `view_once: true` acompanha apenas metadados, sem download ou armazenamento do anexo. |
| `session.status` | Sessao completa depois de cada mudanca de estado persistida. |

O campo `text` é vazio em localização, contato, enquete, voto e reação. O histórico
SQLite continua a gravar textos recebidos. Use o webhook para consumir os
campos estruturados.

Nas reações recebidas, `payload.reaction.message_id` aponta para a mensagem
original. O `id` do evento identifica a reação recebida e `payload.from`
identifica quem reagiu. Em grupos, `payload.group_jid` identifica a conversa.
`payload.reaction.emoji` contém o emoji atual na adição ou troca e uma
string vazia na remoção.

`POST /sessions/{name}/messages/text` aceita `context` opcional. O webhook
`message.received` expõe esses metadados de texto em `payload.context`.

| Campo de `context` | Uso |
| --- | --- |
| `reply_to` | Use `id` e `text` da mensagem original na mesma conversa. Em grupos, inclua `sender` com o JID individual do autor. |
| `forward` | Envie em `text` o conteúdo a encaminhar. `count` é a contagem anterior e começa em zero. O evento recebido traz a contagem do novo encaminhamento. |
| `link` | Informe `url` HTTP(S) e pelo menos `title` ou `description`. Inclua a mesma URL no texto, separada por espaços. A prévia usa os dados fornecidos pelo cliente. |
| `mentions` | Informe os JIDs individuais a mencionar em um grupo. No texto, use `@` seguido da parte antes de `@` em cada JID. |
| `mention_all` | Use `true` e inclua `@all` no texto de uma mensagem de grupo. O WhatsApp aplica as regras vigentes de menção coletiva. |

Para responder no mesmo grupo, use `payload.group_jid` em `to` na sessão
do evento. Em conversa individual, use `payload.from`.
O JSON do evento entra em `<ZYLPHER_DATA_DIR>/webhooks.db` antes da primeira
tentativa. Um processo entrega um evento por vez, com timeout de cinco
segundos por tentativa. Um `2xx` confirma a entrega e remove o evento da
fila. Falhas mantêm o evento no SQLite, com uma espera que começa em um
segundo e dobra até o máximo de cinco minutos. O processo recupera os
eventos pendentes e seus prazos após reiniciar.

Use a URL final do receptor. Respostas `3xx` entram em retentativa.
Pendências só são enviadas para a mesma URL configurada quando o evento
entrou na fila. Se o webhook for desativado, elas permanecem no banco e
retomam quando o mesmo endereço voltar a ser configurado.

A entrega é **ao menos uma vez** após a gravação no SQLite. Uma queda do
processo depois do `2xx` e antes da remoção da fila pode repetir o evento.
O consumidor pode deduplicar pelo SHA-256 dos bytes originais do JSON,
preservados em cada retentativa. Isso também vale para `session.status`,
cujo campo `id` é o nome da sessão e se repete a cada mudança.

As falhas são registradas sem o payload. Se a gravação da fila falhar
depois que o WhatsApp aceitou um envio, o endpoint retorna o resultado do
envio e a falha de gravação aparece no log.

### Métricas da fila

Consulte `GET /metrics` com a mesma chave da API.

```bash
curl -fsS http://127.0.0.1:7360/metrics \
  -H "Authorization: Bearer $ZYLPHER_API_KEY"
```

| Métrica | O que mede |
| --- | --- |
| `zylpher_webhook_pending` | Eventos ainda no SQLite para a URL atual, inclusive durante uma tentativa de entrega. |
| `zylpher_webhook_delivery_failures_total` | Tentativas com erro de transporte, timeout ou resposta fora de `2xx`. |
| `zylpher_webhook_retries_total` | Novas tentativas iniciadas após uma falha registrada na fila. |
| `zylpher_webhook_oldest_pending_age_seconds` | Segundos desde que o evento pendente mais antigo entrou na fila. Vale zero com a fila vazia. |

Pendências e idade são lidas do SQLite e recuperadas após reiniciar. Para
eventos gravados antes desta atualização, a idade usa o timestamp do evento
quando disponível. Os contadores de falhas e retentativas começam em zero
a cada início do processo. Com o webhook desativado, as quatro métricas
retornam zero.

Cada corpo é assinado com HMAC-SHA256 usando `ZYLPHER_WEBHOOK_SECRET`. O header
`X-Zylpher-Signature` tem o formato `sha256=<hex>` e deve ser comparado em
tempo constante contra o HMAC calculado sobre os bytes exatos recebidos.

### Receptor local em systemd

`cmd/zylpher-webhook-receiver` escuta em `127.0.0.1:7361`. Ele verifica a
assinatura e grava o JSON original em SQLite antes de confirmar a entrega.
O SHA-256 do corpo evita duplicatas em retentativas. Cada corpo pode ter até
1 MiB, e o banco retém os eventos até que o operador faça a limpeza.

Use o `zylpher-webhook-receiver` do pacote para Linux. Em um clone do
código-fonte, compile com o comando abaixo.

```bash
go build -mod=readonly -o zylpher-webhook-receiver ./cmd/zylpher-webhook-receiver
```

Instale o binário em `/usr/local/bin` e a unidade
`deploy/zylpher-webhook-receiver.service` em `/etc/systemd/system`. Em
`/etc/zylpher/webhook-receiver.env`, defina `ZYLPHER_WEBHOOK_SECRET` com o
mesmo valor usado pelo Zylpher e restrinja o arquivo a `root` com modo `0600`.

Ative a unidade com `systemctl daemon-reload` e
`systemctl enable --now zylpher-webhook-receiver.service`. A rota `/ready`
retorna HTTP 204, e o banco fica em
`/var/lib/zylpher-webhook-receiver/events.db`. Configure
`ZYLPHER_WEBHOOK_URL=http://127.0.0.1:7361/webhook` no Zylpher e reinicie
`zylpher.service`.

## Seguranca

A API usa chave Bearer e escuta apenas no loopback por padrao. Nao coloque TLS
dentro do Zylpher: para acesso remoto, mantenha o processo no loopback e use um
proxy reverso com TLS, autenticacao e rate limit. Enquanto a API permanecer
local, um rate limiter no processo apenas adicionaria estado sem reduzir o
risco real.

No Debian, o diretorio de dados e restringido a `0700` e os bancos SQLite a
`0600`. No Windows, `os.Chmod` nao substitui ACLs NTFS; mantenha os dados em um
perfil privado e configure ACLs se outros usuarios tiverem acesso ao host.

### Backup e restauracao

Os bancos SQLite dão acesso às contas pareadas. Instale o GnuPG com
`sudo apt install gnupg` no Debian. Gere o backup criptografado em um
terminal e guarde a senha separadamente.
O serviço é reiniciado ao sair do bloco.

```bash
(
  set -e -o pipefail
  umask 077
  export GPG_TTY="$(tty)"
  sudo systemctl stop zylpher
  trap 'sudo systemctl start zylpher' EXIT
  sudo tar -C /var/lib -czf - zylpher |
    gpg --symmetric --cipher-algo AES256 --output "zylpher-$(date +%Y%m%dT%H%M%S).tgz.gpg"
)
```

Para restaurar, descriptografe e extraia o backup em um diretório temporário
privado. Confirme que a descriptografia e a extração terminaram com sucesso.
Pare o serviço, preserve uma cópia dos dados atuais e restaure o diretório em
`/var/lib/zylpher`. Ajuste o proprietário para `zylpher:zylpher` e as
permissões do diretório para `0700` antes de iniciar o serviço.

## Limites conhecidos

- O cliente WhatsApp nao e oficial; mudancas do protocolo podem interromper o
  funcionamento ou causar restricoes na conta.
- Texto e mídia (foto, áudio, vídeo, documento) desde a `v1.1.0`.
  Chamadas e Status seguem no roadmap.
- Cria grupos com um participante inicial e envia texto e mídia a grupos
  de que a conta participa. A administração de participantes e convites
  está prevista no roadmap.
- Os anexos ficam em claro no disco até a exclusão pela API ou pela limpeza
  periódica. Proteja a pasta de dados como as credenciais.
- Uma indisponibilidade prolongada do receptor pode aumentar a fila de
  webhooks. O banco guarda conteúdo de mensagens em disco, sob as mesmas
  permissões dos dados da sessão. Anexos referenciados por eventos atrasados
  podem expirar conforme o TTL de mídia.
- Credenciais SQLite equivalem ao acesso da conta e nao devem entrar em Git,
  logs ou backups sem criptografia.

## Estado das entregas

| Entrega | Situação |
| --- | --- |
| Texto, mídia e origem no webhook de grupos | Publicados na `main`. `message.received` inclui `group_jid` para texto e mídia de grupo. [Commit do webhook](https://github.com/victor1mor/Zylpher/commit/d53b4338d84bbb6aa4e231a389fc1ea41a8ac376) |
| Criação de grupos | Publicada na `main`. A prova retornou HTTP 201 e confirmou dois participantes pela API. A exibição no segundo aparelho aguarda confirmação. [Commit da criação](https://github.com/victor1mor/Zylpher/commit/e506263853d5a3b8325fbc2954c08a651b38ca7c) |
| Detalhes de um grupo | Validados com duas contas no grupo de teste. |
| WhatsApp Business Cloud API | Template de teste disponível com configuração opcional. A Meta aceitou `hello_world` na última prova registrada. A confirmação da entrega está pendente. |

## Desempenho

O [benchmark de desempenho](docs/desempenho.md) acompanha Zylpher, WAHA
(GOWS) e Evolution API (Baileys). Cada rodada registra as versões, o
ambiente, a operação e os tempos p50, p95 e p99.

A [matriz de cobertura](docs/cobertura.md) relaciona as operações já
construídas, suas provas e a meta de paridade funcional na edição
auto-hospedada do Zylpher sob Apache-2.0.

Na listagem autenticada de sessões vazias, com os três serviços no mesmo
Ubuntu/WSL 2, o p95 mediano foi de **0,677 ms no Zylpher**, **4,502 ms
no WAHA GOWS** e **9,317 ms na Evolution API Baileys**. Nesse cenário,
o p95 do Zylpher foi **85,0% menor que o do WAHA** e **92,7% menor que
o da Evolution API**, em 2.700 requisições por motor.
[Dados das três execuções](docs/benchmarks/2026-12-07-sessions-wsl2.json)

Com uma sessão pareada em cada motor, o p95 mediano da listagem foi de
**0,641 ms no Zylpher**, **5,006 ms no WAHA GOWS** e **12,279 ms na
Evolution API Baileys**, também com 2.700 requisições por motor.
[Dados com sessão pareada](docs/benchmarks/2026-12-07-sessions-paired-wsl2.json)

Na consulta do estado de uma sessão ativa pelo nome, o p95 mediano foi de
**0,634 ms no Zylpher**, **5,192 ms no WAHA GOWS** e **6,797 ms na
Evolution API Baileys**, em 2.700 requisições por motor.
[Dados da consulta de estado](docs/benchmarks/2026-12-07-session-status-wsl2.json)

Os três motores também geraram um QR válido e excluíram a sessão
descartável. As sessões pareadas continuaram ativas.
[Prova do ciclo até o QR](docs/benchmarks/2026-12-07-session-qr-wsl2.json)

Na listagem do mesmo grupo real, o p95 foi de **28,010 ms no WAHA GOWS**,
**107,396 ms no Zylpher** e **603,485 ms na Evolution API Baileys**,
com 30 requisições por motor.
[Dados da listagem de grupos](docs/benchmarks/2026-12-07-groups-wsl2.json)

Na consulta individual do mesmo grupo, o p95 foi de **6,217 ms no WAHA
GOWS**, **167,007 ms no Zylpher local** e **550,774 ms na Evolution API
Baileys**, com 30 requisições por motor.
[Dados da consulta individual](docs/benchmarks/2026-12-07-group-detail-wsl2.json)

Na prova de criação de grupos, as três APIs retornaram HTTP 201. A
segunda conta viu os três grupos em uma sessão independente, e cada
grupo tinha as mesmas duas contas de teste.
[Prova de criação de grupos](docs/benchmarks/2026-12-08-group-create-wsl2.json)

Na consulta do próprio número da conta de teste, o p95 foi de **12,719 ms
na Evolution API**, **94,443 ms no Zylpher** e **99,414 ms no WAHA GOWS**.
[Dados da consulta de cadastro](docs/benchmarks/2026-12-07-number-check-wsl2.json)

Na leitura dos mesmos 409 identificadores de contato, o p95 foi de
**4,400 ms no Zylpher**, **20,777 ms no WAHA GOWS** e **27,691 ms na
Evolution API**. Para três conversas em comum, os valores foram
**1,218 ms**, **20,644 ms** e **15,346 ms**, respectivamente. A Evolution
API usou uma base descartável com a carga preparada em memória.
[Dados de contatos e conversas](docs/benchmarks/2026-12-08-contacts-chats-wsl2.json)

No teste de envio de texto, as três APIs aceitaram uma mensagem cada, e as
três apareceram no histórico do mesmo grupo e no celular de teste.
[Prova de envio de texto](docs/desempenho.md#prova-de-envio-de-texto-ao-grupo)

No teste de mídia, os três motores enviaram a mesma imagem sintética,
e as três cópias abriram no celular.
[Prova de envio de imagem](docs/desempenho.md#prova-de-envio-de-imagem-ao-grupo)

Os três motores também enviaram o mesmo documento de 7.040 bytes. A
segunda conta baixou os três arquivos com bytes e SHA-256 idênticos.
[Prova de envio de documento](docs/benchmarks/2026-12-08-group-document-wsl2.json)

Na série de 12 envios desse documento por motor, a mediana da API foi de
424,44 ms no Zylpher, 386,28 ms no WAHA e 580,00 ms na Evolution API.
[Latência até observar o documento e percentis](docs/desempenho.md#série-de-latência-para-o-mesmo-documento)

O teste de concorrência acelerou o texto no privado, mas aumentou o
tempo do documento no grupo. O Zylpher manteve a ordem de envio anterior.
[Comparação de texto e documento em paralelo](docs/desempenho.md#texto-no-privado-durante-upload-para-o-grupo)

A prova de SQLite reduziu o tempo de gravação da conversa com WAL, mas
o p95 do documento piorou. O journal padrão segue no produto.
[Resultados da prova de SQLite](docs/desempenho.md#sqlite-e-latência-do-envio-de-documento)

No rastreamento do documento, a resposta da API até o início do download
teve mediana de 100,91 ms. A transferência HTTPS levou 3,93 ms em conexão
aquecida. A maior espera na recepção apareceu antes do download, com
quatro transações SQLite observadas nessa etapa.
[Tempos do documento até o webhook](docs/desempenho.md#rastreamento-do-documento-até-o-webhook)

Com WAL no SQLite do Zylpher que recebe o documento, a mediana entre
a resposta da API e o webhook caiu de 88,85 ms para 51,15 e 45,96 ms.
O p95 de ponta a ponta variou entre as duas séries, com texto privado
como controle.
[Comparação do journal no receptor](docs/desempenho.md#wal-no-zylpher-que-recebe-o-documento)

Em 12 rodadas alternadas no mesmo receptor, o WAL reduziu o p95 até o
webhook do documento de 625,45 para 554,31 ms e o do texto de 285,25
para 257,41 ms.
[Confirmação em rodadas alternadas](docs/desempenho.md#confirmação-do-p95-com-delete-e-wal-alternados)

O lote de fechamento comparou texto, imagem, vídeo, nota de voz e áudio
com um receptor comum. Entre os três motores, o Zylpher teve o menor p95
até o webhook em texto, vídeo e nota de voz. O WAHA teve o menor p95 em
imagem. O áudio comum teve comparação entre Zylpher e Evolution API.
[Números do lote de fechamento](docs/desempenho.md#lote-de-fechamento-do-comparativo-de-envios)

Na conversa individual, as três edições e as três revogações foram
confirmadas no celular de teste.
[Prova de edição e revogação](docs/benchmarks/2026-12-07-direct-messages-wsl2.json)

O recibo de leitura do Zylpher apareceu no celular. A prova também
registrou as respostas de presença e arquivamento.
[Prova do estado da conversa](docs/desempenho.md#estado-da-conversa-individual)

O receptor do Zylpher validou eventos assinados de sessão, envio e
recebimento. A imagem de teste enviada ao grupo pela segunda conta
foi baixada com SHA-256 íntegro e removida do armazenamento local.
[Prova de webhooks e anexos](docs/benchmarks/2026-12-07-webhook-zylpher-wsl2.json)

No envio com webhook, o p95 até a observação do registro foi de **514 ms
no Zylpher**, **512 ms na Evolution API** e **256 ms no WAHA GOWS**.
Foram 12 amostras por motor, com configurações de recepção diferentes.
O WAHA usou a segunda conta de teste. Os três motores entregaram o evento
após a falha controlada.
[Latência e recuperação dos webhooks](docs/desempenho.md#latência-e-recuperação-dos-webhooks)

## Validar

```bash
go test ./...
go build ./cmd/...
```

Para repetir a prova real de foto e mensagem de voz nos dois sentidos, siga
o [roteiro com uma conta dedicada](docs/prova-midia.md).

## Publicar uma versão

Em um checkout limpo do `main`, rode o comando na raiz do clone e troque
`vX.Y.Z` pela nova versão estável. No Windows, use o Git Bash. O Git
usa a identidade configurada no clone para o commit e a tag.

```bash
bash .github/scripts/release-readme.sh vX.Y.Z --tag
```

O comando atualiza os links e os comandos de instalação do README,
cria o commit e sobe `main` e a tag juntos. O workflow **Release**
confere a versão no README da tag. Depois do CI em Debian, Windows e macOS,
publica os pacotes para Linux, Windows e macOS (`amd64` e `arm64`),
o `SHA256SUMS` e o código-fonte correspondente com as dependências.
Após a publicação, o workflow baixa os anexos, confere o SHA-256 e roda
os três executáveis em Linux, Windows e macOS, nas arquiteturas amd64 e arm64.
No Windows amd64, a prova inclui 60 partidas limpas, cinco conflitos de porta
e cinco recuperações. Em caso de falha, os logs de partida ficam no artefato
`windows-amd64-startup-logs-*` da execução.

Para validar o processo antes de criar uma tag, execute **Release**
manualmente no Actions. A prova gera os mesmos pacotes com o nome
`v0.0.0` e disponibiliza o conjunto como artefato `release-assets`.
Preencha `published_version` com uma tag já publicada para incluir a
prova dos binários baixados nessa execução manual.

## Licenca

O codigo do Zylpher usa [Apache-2.0](LICENSE). Dependencias mantem suas
licencas proprias, inclusive o `whatsmeow` sob MPL-2.0.
