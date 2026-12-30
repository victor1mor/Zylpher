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

## Novidades da v1.5.0

A API tem 106 operações em 91 caminhos. As [seis novas operações](docs/cobertura.md#as-seis-operações-da-v150) cobrem consulta de bloqueio, renovação do QR de contato, privacidade, perfis comerciais e consulta de um link comercial sem envio.

O [painel Aurea](docs/painel.md) ganhou filtros, navegação por teclado e avisos na aba quando a permissão de notificação é negada. O download do histórico confere o vínculo antes e depois da consulta. Favoritos, listas, alertas e mensagens fixadas são locais. A consulta de canais reconhece cinco tipos de mídia e a de comunidade indica se a conta tem administração confirmada.

O [relatório da versão](docs/provas/validacao-local.md) separa as provas locais do que ainda exige aparelhos e contas externas. Inclui a recuperação do Chatwoot, transcrição local opcional, entregas durante o encerramento e testes de RabbitMQ e Kafka. Veja o [histórico de alterações](CHANGELOG.md) e o [roadmap](ROADMAP.md#plano-de-evolução-após-a-v129).

Antes de atualizar, pare o serviço e preserve uma cópia consistente dos bancos e anexos. Use uma instância por diretório de dados. Atualize o motor, o receptor e o cliente Go juntos. Consulte os [cuidados de migração](docs/entrega-local.md#antes-de-ativar) antes de habilitar o histórico ampliado ou trocar o armazenamento.

| Recurso | Guia |
| --- | --- |
| Sessões, QR, fila, mensagens e anexos | [Painel](docs/painel.md) |
| Conta vinculada e conversas | [Contatos e privacidade](docs/contatos-privacidade.md), [conversas e chamadas](docs/conversas.md), [histórico](docs/historico.md) |
| Grupos e contas comerciais | [Grupos](docs/grupos.md), [canais e comunidades](docs/canais-comunidades.md), [rótulos](docs/rotulos.md) |
| WhatsApp Business Cloud | [Configuração e eventos da Meta](docs/cloud-entrada.md), [contrato do callback](docs/cloud-webhook.openapi.json) |
| Atendimento e transcrição | [Chatwoot, Typebot, Dify e OpenAI](docs/integracoes.md) |
| Entregas e armazenamento | [Destinos de eventos](docs/destinos.md), [S3 e MinIO](docs/armazenamento.md) |

## Requisitos

Para instalar a partir dos binários, baixe um pacote da
[release v1.5.0](https://github.com/victor1mor/Zylpher/releases/tag/v1.5.0)
para o seu sistema e arquitetura. Os pacotes incluem `zylpher`,
`zylpher-probe` e `zylpher-webhook-receiver`.

Para compilar o motor e o receptor, instale Go 1.27.4 ou uma versão mais
recente seguindo as [instruções oficiais de instalação do Go](https://go.dev/doc/install).
O [go.mod](go.mod) indica a toolchain Go 1.27.4 e declara Go 1.26.0
como versão mínima do módulo.

## Painel local de sessões

O [painel](panel/) usa a Aurea UDS e permite gerenciar sessões, ler o QR, consultar as [filas](#métricas-da-fila), abrir conversas e enviar texto ou mídia.

A pasta `panel/` acompanha o [código-fonte da versão](panel/). Os pacotes de executáveis trazem os três programas Go. Para abrir o painel, use o código-fonte da mesma versão, Node.js 24 atualizado e a API em execução no mesmo computador. Na raiz do projeto, rode

```sh
cd panel
npm ci
npm test
npm start
```

Acesse `http://127.0.0.1:7362/`. Use `zylpher` como usuário e a chave da
API como senha. O navegador pode manter a autenticação enquanto estiver
aberto. Use uma janela privada em um computador compartilhado.
O painel consulta a API em `127.0.0.1:7360` por padrão. Para outra porta,
defina `ZYLPHER_ADDR` como `127.0.0.1:PORTA` no processo do painel.

O painel é executado a partir do código local. Os comandos afetam a sessão
indicada na linha e usam a mesma chave da API.

- **Iniciar** tenta conectar uma sessão parada ou com falha.
- **Ver QR** fica disponível enquanto a sessão está iniciando. O painel
  consulta o código ao abrir a tela ou ao selecionar **Atualizar QR**.
  Leia o código com o WhatsApp no celular. Não compartilhe a tela.
- **Parar** interrompe uma sessão conectada ou em início de conexão.
  O aparelho continua vinculado. Para retomar, use **Iniciar**.
- **Atualizar** consulta as sessões e a fila. Se aparecer um aviso de
  conflito ou falha, confira o estado atual antes de repetir o comando.

Atualizar a página não repete o último comando. O painel aceita comandos
somente da própria origem e pede ao navegador que não armazene as páginas.
O painel permite criar, consultar, desvincular e excluir sessões. Ao enviar
texto ou mídia, o motor compara a versão exibida com a sessão atual. Se
o vínculo mudar, reabra a conversa antes de enviar. Veja o [guia de uso](docs/painel.md).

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

versao=v1.5.0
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
git clone --branch v1.5.0 --depth 1 https://github.com/victor1mor/Zylpher.git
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

Se o aparelho foi desvinculado no celular, a sessão fica em `FAILED` e um
`start` sozinho falha. Peça `logout` antes do `start` para parear de novo.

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

$versao = 'v1.5.0'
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
git clone --branch v1.5.0 --depth 1 https://github.com/victor1mor/Zylpher.git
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
| `ZYLPHER_LOG_LEVEL` | `info` | `debug`, `info`, `warn` ou `error`. Respostas `500` saem como `ERROR` e os outros `5xx` como `WARN`, com o número mascarado. |
| `ZYLPHER_WEBHOOK_URL` | vazio | URL opcional para os webhooks. |
| `ZYLPHER_WEBHOOK_SECRET` | condicional | Obrigatoria quando o webhook estiver ativo. |
| `ZYLPHER_HISTORY_ENABLED` | `false` | Use `true` para gravar textos recebidos e manter a apuração das enquetes observadas no SQLite da sessão. |
| `ZYLPHER_HISTORY_SYNC_ENABLED` | `false` | Use `true` com o histórico ativado para importar textos recebidos nos lotes iniciais do WhatsApp. |
| `ZYLPHER_HISTORY_TTL` | `0` | Prazo de retenção de textos e enquetes, como `720h`. `0` desliga a limpeza. Prazo mínimo de `1h`. |
| `ZYLPHER_MEDIA_MAX_BYTES` | `16777216` | Limite local por anexo recebido ou enviado e por soma dos arquivos de um álbum enviado. Aceita de 1 a 104857600 bytes. |
| `ZYLPHER_MEDIA_TTL` | `24h` | Idade a partir da qual a limpeza remove anexos recebidos (minimo `1m`). |

Os endereços padrão usam as portas de `7360` a `7369` do Zylpher. Em instalações
existentes, confira o endereço dos clientes da API, o valor de
`ZYLPHER_ADDR` e a URL do receptor em `ZYLPHER_WEBHOOK_URL`.

## API

O contrato [OpenAPI 3.1](openapi.json) descreve as 106 operações da API
autenticada e os eventos de webhook. A [cobertura](docs/cobertura.md)
lista as seis operações da v1.5.0 e as 53 que chegaram na v1.4.0.
A tabela abaixo indica a versão de estreia das 47 rotas anteriores.

- `v1.2.9`: a rota existe desde a `v1.2.9` ou antes.
- `v1.3.0`: a rota entrou na `v1.3.0`. Na `v1.2.9`, chamá-la retorna `404`
  ou `405`.

Use o contrato da versão instalada na sua instância.

Todas as rotas da API, inclusive `/health`, exigem `Authorization: Bearer`.
O callback opcional `/cloud/webhook` usa a autenticação da Meta e tem
[contrato separado](docs/cloud-webhook.openapi.json).
Os corpos JSON têm limite de 64 KiB. Os nomes de sessão aceitam até
64 caracteres alfanuméricos, `_` ou `-`.

| Metodo | Rota | Descricao | Versão |
| --- | --- | --- | --- |
| `GET` | `/health` | Verifica se o servidor esta ativo. | `v1.2.9` |
| `GET` | `/metrics` | Expoe as metricas da fila de webhooks no formato Prometheus. | `v1.2.9` |
| `GET` | `/sessions` | Lista as sessoes. | `v1.2.9` |
| `GET` | `/sessions/{name}` | Consulta uma sessao e atualiza seu estado real. | `v1.2.9` |
| `GET` | `/sessions/{name}/qr` | Retorna o QR textual atual durante o pareamento. | `v1.2.9` |
| `POST` | `/sessions` | Cria uma sessao. | `v1.2.9` |
| `POST` | `/sessions/{name}/start` | Inicia uma sessao. | `v1.2.9` |
| `POST` | `/sessions/{name}/stop` | Para uma sessao. | `v1.2.9` |
| `POST` | `/sessions/{name}/logout` | Desvincula o aparelho, para a sessão e exige novo pareamento no próximo início. | `v1.3.0` |
| `DELETE` | `/sessions/{name}` | Exclui uma sessão em `STOPPED` e seus dados locais. | `v1.3.0` |
| `GET` | `/sessions/{name}/contacts` | Lista os contatos conhecidos pelo dispositivo vinculado à sessão. | `v1.3.0` |
| `POST` | `/sessions/{name}/numbers/check` | Consulta se um número internacional está cadastrado no WhatsApp. | `v1.3.0` |
| `GET` | `/sessions/{name}/chats` | Lista as conversas observadas pela sessão. | `v1.3.0` |
| `GET` | `/sessions/{name}/chats/{jid}/messages` | Consulta os textos recebidos de uma conversa, com paginação por cursor. | `v1.3.0` |
| `POST` | `/sessions/{name}/chats/disappearing` | Define ou desativa o prazo das mensagens temporárias. | `v1.3.0` |
| `GET` | `/sessions/{name}/chats/{jid}/polls/{id}` | Consulta a apuração local de uma enquete. | `v1.3.0` |
| `POST` | `/sessions/{name}/chats/{jid}/polls/{id}/close-tally` | Encerra a apuração local agora ou em horário programado. | `v1.3.0` |
| `GET` | `/sessions/{name}/groups` | Lista os grupos de que a sessão participa, só com JID e nome. | `v1.3.0` |
| `POST` | `/sessions/{name}/groups` | Cria um grupo com um participante inicial. | `v1.3.0` |
| `GET` | `/sessions/{name}/groups/{jid}` | Consulta detalhes de um grupo de que a sessão participa. | `v1.3.0` |
| `GET` | `/sessions/{name}/groups/{jid}/participants` | Lista os JIDs e os indicadores de administrador dos participantes. | `v1.3.0` |
| `GET` | `/sessions/{name}/groups/{jid}/invite` | Consulta o link atual de convite do grupo. | `v1.3.0` |
| `POST` | `/sessions/{name}/groups/{jid}/invite/revoke` | Revoga o convite atual e devolve um link novo. | `v1.3.0` |
| `POST` | `/sessions/{name}/groups/{jid}/participants` | Adiciona um participante pelo JID individual. | `v1.3.0` |
| `PATCH` | `/sessions/{name}/groups/{jid}/participants/{participant}` | Altera o papel de administrador de um participante. | `v1.3.0` |
| `DELETE` | `/sessions/{name}/groups/{jid}/participants/{participant}` | Remove um participante pelo JID individual. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/text` | Envia texto pela sessão `WORKING`. Na v1.4.0 também aceita a sessão Cloud configurada. | `v1.2.9` para QR |
| `POST` | `/sessions/{name}/messages/template` | Envia `hello_world` pela sessão Cloud de teste. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/edit` | Edita texto enviado pela sessão `WORKING` no privado ou em grupo. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/revoke` | Apaga para todos uma mensagem própria no privado ou em grupo pela sessão `WORKING`. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/reaction` | Reage a uma mensagem recebida no privado ou em grupo pela sessão `WORKING`. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/location` | Envia um ponto fixo no mapa. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/contact` | Envia um vCard com `name` e `phone`, ou vários vCards com `contacts`. Cada telefone inclui o DDI. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/poll` | Cria uma enquete de texto. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/poll/vote` | Registra, substitui ou retira o voto da sessão. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/read` | Envia recibo de leitura. Em grupo, informe também o autor da mensagem. | `v1.3.0` |
| `POST` | `/sessions/{name}/presence` | Atualiza digitação ou gravação no privado ou em grupo. | `v1.3.0` |
| `POST` | `/sessions/{name}/chats/archive` | Arquiva ou desarquiva conversas privadas e grupos. | `v1.3.0` |
| `POST` | `/sessions/{name}/messages/media` | Envia imagem, áudio, vídeo, documento, figurinha ou pacote. | `v1.2.9` |
| `POST` | `/sessions/{name}/messages/album` | Envia de 2 a 10 imagens ou vídeos em um álbum. | `v1.3.0` |
| `GET` | `/sessions/{name}/media/{id}` | Baixa um anexo recebido. | `v1.2.9` |
| `DELETE` | `/sessions/{name}/media/{id}` | Apaga um anexo recebido depois de buscado. | `v1.2.9` |
| `GET` | `/sessions/{name}/statuses` | Lista os Status recebidos ainda disponíveis sem marcar visualização. | `v1.3.0` |
| `GET` | `/sessions/{name}/statuses/audience` | Consulta a configuração de audiência de Status. | `v1.3.0` |
| `POST` | `/sessions/{name}/statuses/{id}/view` | Envia um recibo de visualização. | `v1.3.0` |
| `POST` | `/sessions/{name}/statuses/{id}/reply` | Responde ao autor do Status em conversa privada. | `v1.3.0` |
| `POST` | `/sessions/{name}/statuses/{id}/reaction` | Envia ou retira uma reação em privado. | `v1.3.0` |

Se o destino não tiver conta no WhatsApp, as rotas de envio retornam
`422 recipient_not_on_whatsapp`. Isso acontece com celular brasileiro
cadastrado antes do nono dígito: envie o número sem o `9` (12 dígitos com o
DDI). Até a `v1.2.9`, esse caso retornava `500 internal_error`.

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

Após uma confirmação de envio, o Zylpher tenta salvar a atividade em
um SQLite separado por sessão, com sufixo `.pending.db`, antes de responder
à API. A fila guarda o vínculo do dispositivo, a conversa e o horário mais
recente, sem conteúdo da mensagem. Inclua esse banco no backup da sessão.

O Zylpher espera até 1 segundo pela conexão da fila. A gravação mantém
a sincronização completa em disco (`synchronous=FULL`) e pode demorar mais.
Quando a gravação da atividade na fila leva mais de 100 ms, o motor emite
o aviso `slow WhatsApp chat queue write` com a duração em `duration`.
A medição inclui a sincronização em disco e começa depois de obter a
conexão com a fila. O aviso não contém identificadores nem interrompe a gravação.

Assim que a fila grava a atividade, a sessão pode prosseguir. O catálogo é
atualizado em segundo plano, inclusive ao reabrir a sessão, sem reenviar
a mensagem. A listagem combina pendências e registros do catálogo, com
uma linha por conversa e o horário mais recente. A leitura ainda precisa
de acesso aos dois bancos. Desvincular ou excluir a sessão limpa a fila.

O catálogo processa até 16 pendências por lote. Depois de concluir um
lote menor, aguarda 32 ms antes da próxima leitura. Se um horário estiver
ilegível, salva as atividades válidas anteriores e mantém o restante na
fila. As tentativas continuam mesmo sem outro envio.

Se a fila não confirmar a gravação, o Zylpher registra um aviso e tenta
atualizar o catálogo diretamente. A resposta do próprio envio aguarda o
fim dessa tentativa de emergência, inclusive uma eventual repetição local.
Se os dois bancos falharem ou o processo cair antes de salvar a atividade,
ela pode faltar no catálogo. O envio já confirmado continua válido.
O Zylpher não reenvia a mensagem.

### Histórico opcional

A [extensão opcional do histórico](docs/historico.md) permite busca por trecho,
exportação por página e pedido de mensagens anteriores ao celular.
Com `ZYLPHER_HISTORY_EXTENDED=true`, o histórico ativo inclui mensagens
próprias, tipos de anexos, edições e revogações observadas. O valor padrão
mantém o comportamento abaixo.

Com `ZYLPHER_HISTORY_ENABLED=true`, o SQLite da sessão guarda textos
recebidos e a [apuração das enquetes](#apuração-local-de-enquetes) observadas
em conversas individuais e grupos, inclusive com webhooks desativados.
Cada registro de texto guarda o ID da mensagem, o JID da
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
o Zylpher remove do SQLite os textos e as enquetes anteriores a
`agora - TTL`. Para enquetes, vale o horário de criação e a remoção inclui
os votos. Registros exatamente no limite são mantidos. A limpeza roda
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

### Mensagens temporárias

Em `POST /sessions/{name}/chats/disappearing`, envie `chat` com o JID
individual ou do grupo e `seconds` com `86400` (24 horas), `604800` (7 dias),
`7776000` (90 dias) ou `0` para desativar. A alteração depende das permissões
da conta e retorna `204` em caso de sucesso. O Zylpher mantém o prazo no
SQLite da sessão para novos envios compatíveis.

Se o SQLite retornar `SQLITE_BUSY` ao consultar o prazo antes do envio,
o Zylpher repete a consulta uma vez, com até 500 ms adicionais, respeitando
o prazo da requisição. Se a consulta continuar falhando, o envio é suspenso.

**Em conversa individual, o prazo anterior não é consultável.** O Zylpher
só aplica um prazo observado ou configurado. Importa mudanças com prazo e
horário explícitos de todos os lotes de sincronização, mesmo sem histórico.
Em grupos, consulta o WhatsApp se ainda desconhecer a configuração.
Na resposta do grupo, `ephemeral` com `expiration="0"` ou a ausência de
`ephemeral` indica prazo desligado. Se o elemento vier repetido, sem
`expiration` ou com valor inválido, a consulta falha com `502` e a mensagem
que depende dela fica bloqueada. O motivo aparece no log local.

Sem indício de prazo no privado, o Zylpher envia normalmente e registra um aviso
local sem identificadores uma vez por instância. Se a expiração for
obrigatória, configure o prazo antes de enviar. Uma mensagem temporária
recebida sem duração, em conversa sem prazo ativo conhecido, bloqueia os
próximos envios com `409 conflict` até que o prazo seja observado ou configurado.

Ao reconhecer uma mensagem temporária, o Zylpher emite apenas metadados
com `disappearing: true` e `expires_at` quando disponível. O conteúdo fica
fora do histórico, da apuração e da fila de webhooks. O anexo não é baixado.
Mudar o prazo não apaga dados anteriores nem cópias já entregues.

### Ações na conversa

`POST /sessions/{name}/chats/archive` requer uma sessão `WORKING`.
Envie o JID individual ou de grupo em `chat` e o booleano obrigatório `archived`
com `true` para arquivar ou `false` para desarquivar. O estado é atualizado
no WhatsApp. Arquivar também desafixa a conversa. A rota retorna `204`
sem corpo, `400` para entrada inválida, `409` para sessão parada e
`502` para falha na atualização. No cliente Go, use `SetChatArchived`.

`POST /sessions/{name}/messages/read` requer uma sessão `WORKING`.
Em grupo, use `payload.group_jid` em `chat`, `payload.from` em `sender` e `payload.id` em `id`.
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

Uma enquete recebida fornece a chave para votar. Sem a chave no dispositivo,
o voto retorna `404`. A criação rejeita campos JSON desconhecidos com `400`.

### Apuração local de enquetes

Com `ZYLPHER_HISTORY_ENABLED=true`, o Zylpher guarda no SQLite a pergunta,
as opções e a última seleção por eleitor, identificado por um hash próprio
da enquete. Trocar a seleção substitui o voto e `options: []` o retira.
O total cobre apenas os eventos observados. Até 256 votos que chegarem
antes da criação aguardam até 30 segundos em memória. O reinício descarta
essa espera e preserva a apuração já gravada.

Use o JID da conversa e o ID de criação da enquete nas duas rotas abaixo.
Elas exigem sessão `WORKING` e histórico ativo (`409` caso contrário).
Enquete ausente retorna `404`. Ambas rejeitam parâmetros de consulta.

- `GET /sessions/{name}/chats/{jid}/polls/{id}` retorna `counts` na ordem
  de `options`, `voters` com o total de eleitores com seleção válida,
  `closed` e, quando definido, `close_at`.
- `POST /sessions/{name}/chats/{jid}/polls/{id}/close-tally` aceita `{}`
  para encerrar agora ou `close_at` com horário futuro em RFC 3339, fuso
  explícito e até três casas fracionárias. O corte é local. Um voto anterior
  ao corte pode atualizar a contagem se chegar atrasado. A votação continua
  disponível no WhatsApp conforme as regras do canal.

A apuração pode refletir edições do autor e opções adicionais recebidas
quando o canal permitir. `allow_add_option`, `hide_participant_name` e
`end_time` são informações do canal. A API não edita a enquete, não inclui
novas opções nem ativa anonimato ou encerramento remoto.

O Zylpher omite o webhook individual de voto quando os nomes estão ocultos
ou a visibilidade é desconhecida. Se uma edição do autor não puder ser
interpretada, essa proteção vale mesmo após o corte local. Com histórico
ativo, a proteção persiste após reiniciar. Em enquetes públicas, `poll_vote.poll_id`
aponta para a criação. Compare `option_hashes` com o SHA-256 hexadecimal dos
rótulos em UTF-8 e use `poll_vote.timestamp_ms` para ordenar as seleções.

### Presença, texto e grupos

`POST /sessions/{name}/presence` requer uma sessão `WORKING`. Envie
o JID individual ou de grupo em `chat` e use `state: "composing"` para exibir
“digitando…”, `state: "recording"` para gravação ou `state: "paused"` para limpar o indicador. Cada chamada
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

### Status

Com a sessão `WORKING`, `GET /sessions/{name}/statuses` lista Status de
texto, imagem, vídeo e áudio recebidos pelo dispositivo, sem marcar
visualização. Cada sessão mantém até 256 registros em memória. Eles expiram
24 horas após a publicação ou antes, se o canal informar prazo menor.
Uma revogação observada oculta o Status. O reinício esvazia a lista.
`text` pode conter o texto ou a legenda. O Zylpher não baixa a mídia.

Use o `id` na rota e o `from` do mesmo registro no corpo JSON. Só é possível
interagir com o autor observado naquela sessão. A ação aceita retorna `204`.
A API retorna `404` se o Status estiver ausente, expirado ou revogado,
ou se o autor divergir.

- `POST /sessions/{name}/statuses/{id}/view` envia o recibo de visualização
  explícito, sujeito às configurações de privacidade do WhatsApp.
- `POST /sessions/{name}/statuses/{id}/reply` responde em privado com `text`.
- `POST /sessions/{name}/statuses/{id}/reaction` envia `emoji` em privado.
  Uma string vazia retira a reação.

`GET /sessions/{name}/statuses/audience` consulta `mode` e `listed_count`.
A contagem indica o tamanho da lista explícita, que pode ser de exclusão.
Ela não mede o alcance. A API não altera a audiência nem publica Status de
texto ou mídia.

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

Na v1.4.0, `POST /sessions/cloud-teste/messages/text` usa a mesma
configuração quando o nome coincide exatamente com `ZYLPHER_CLOUD_SESSION`.
Envie `to` com DDI e sinal `+` opcional e `text` com até 4.096 caracteres.
Esse canal aceita apenas mensagens individuais sem `context`. Em caso de
falha, a requisição termina sem tentar o canal QR.

O HTTP `200` e o evento `message.sent` informam o aceite com o ID
`wamid.…`, o estado `sent` e o horário do aceite registrado pelo motor
em UTC. A entrega ao aparelho ainda precisa de confirmação. A prova de
texto usou uma API Graph simulada.

Para outro template aprovado, use `POST /sessions/{name}/messages/template/custom`
com `to`, `name`, `language` e, quando necessário, `parameters` como lista
ordenada de textos para o corpo. A rota original continua enviando apenas
`hello_world`. No cliente Go, use `SendTemplate` para a nova rota.

Para mídia, a rota normal faz primeiro o upload e depois envia pelo ID
devolvido pela Meta. Em caso de falha após o upload, o objeto pode continuar
na Meta. Uma falha de confirmação não autoriza repetir automaticamente o envio.
Acompanhe os recibos pelo [callback da Cloud](docs/cloud-entrada.md).

### Cliente Go gerado

O pacote [`github.com/victor1mor/Zylpher/client`](client) oferece as 100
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

`SendMedia` recebe um `io.Reader` e o `Content-Type` do arquivo. `SendAlbum`
recebe o corpo multipart e o `Content-Type` com o `boundary`. Leia e feche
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

Para instalar a v1.5.0 pública, remova a diretiva local `replace` caso
tenha configurado uma e execute o comando abaixo.

```bash
go get github.com/victor1mor/Zylpher/client@v1.5.0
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

## Mídia

Na sessão vinculada por QR, `ZYLPHER_MEDIA_MAX_BYTES` limita os anexos
nos dois sentidos. O padrão é 16 MiB e o máximo configurável é 100 MiB.
O WhatsApp pode aplicar limites próprios. Na sessão Cloud configurada, o
motor aceita JPEG ou PNG até 5 MiB, áudio e vídeo até 16 MiB, documentos
compatíveis até 100 MiB e figurinhas WebP sob os limites da rota. Vale
sempre o menor limite entre a configuração local e o tipo de arquivo.
Nesse canal, use número individual e reserve `file_name` para documentos.
Visualização única, voz, GIF, vídeo circular, HD e pacote de figurinhas
não estão disponíveis para envio na Cloud.

### Recebimento

Com ao menos um [destino de eventos](docs/destinos.md) ativo, o Zylpher baixa anexos comuns. Por padrão, usa
`<ZYLPHER_DATA_DIR>/media/<sessao>/` (pasta `0700`, arquivos `0600`).
O webhook `message.received` traz a legenda em `text` e os dados em `media`.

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
`media.animated` identifica uma figurinha animada e `media.gif` identifica
um MP4 reproduzido como GIF. Quando disponíveis, `width`, `height`,
`duration_seconds` e `hd_parent_id` trazem as dimensões em pixels, a
duração e o ID da versão de resolução padrão (SD) vinculada à mídia HD.

Baixe com `GET /sessions/{name}/media/{id}`, confira `X-Zylpher-SHA256`
e apague com `DELETE`. O `GET` preserva o arquivo. A limpeza ocorre ao
iniciar e a cada hora e remove anexos que atingiram `ZYLPHER_MEDIA_TTL`.
Com o webhook desativado, o Zylpher deixa de baixar novos anexos e mantém
o envio pela API disponível.

Se o anexo não puder ser guardado, o evento segue sem `media` e traz
`too_large`, `download_failed` ou `no_store` em `media_error`. Há até dois
downloads simultâneos no processo. Com ambos ocupados, até dez itens de
álbum podem aguardar vaga. Os demais seguem com `download_failed`.

### Envio

Em `POST /sessions/{name}/messages/media`, envie os bytes do arquivo no
corpo e os parâmetros na URL. `to` aceita os mesmos destinos do envio de
texto. Codifique os valores para a URL. **A validação agora é estrita.**
Parâmetros desconhecidos, repetidos ou malformados retornam `400`.
Booleanos aceitam apenas `true` ou `false`.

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
| `image` | `image/jpeg`, `image/png`, `image/webp` | `caption`, `view_once=true` ou `hd=true` (só JPEG) |
| `audio` | `audio/ogg`, `audio/mpeg`, `audio/mp4`, `audio/aac`, `audio/amr` | `voice=true` para OGG/Opus. Só voz aceita `view_once=true`. |
| `video` | `video/mp4`, `video/3gpp` | `caption` e `view_once=true` para vídeo comum. `gif=true` ou `hd=true` para MP4 curto compatível. Para vídeo circular, use MP4 quadrado com `video_note=true` e `duration_seconds` de 1 a 60. |
| `document` | qualquer | `file_name`, `caption` |
| `sticker` | `image/webp` de 512 × 512 e até 100 KiB se estático, ou 500 KiB se animado. Também aceita `image/png` e `image/jpeg` para conversão estática. | Detecção automática. |
| `sticker_pack` | `application/zip` | `pack_name` obrigatório e `caption` opcional para a descrição. |

Acima de `ZYLPHER_MEDIA_MAX_BYTES` a resposta é `413`. A legenda de imagem,
vídeo comum, GIF ou documento tem até 1024 caracteres. `file_name` aceita
até 255 caracteres, sem caminho. Vídeo circular usa apenas o MP4 e a sua
duração real.

**Visualização única.** Use `view_once=true` em imagem, vídeo comum ou
mensagem de voz. A API recusa combinações com HD, GIF, vídeo circular
ou nome de arquivo. No recebimento, `view_once: true` acompanha apenas
metadados. O Zylpher não baixa nem armazena o arquivo ou sua legenda.

**JPEG em HD.** Use `kind=image&hd=true` com `Content-Type: image/jpeg`
sem parâmetros e sem `file_name`. O lado maior deve ter de 1280 a 4096
pixels e o menor pelo menos 720. Cada versão respeita o menor limite entre
16 MiB e `ZYLPHER_MEDIA_MAX_BYTES`. O Zylpher gera uma cópia SD proporcional
com 640 pixels no lado maior e vincula o JPEG original sem recodificá-lo.
O vínculo não garante selo HD nem agrupamento na interface do WhatsApp.

**MP4 em HD.** Use `kind=video&hd=true` com `Content-Type: video/mp4` puro.
O perfil aceito é MP4 `isom` com `faststart`, sem fragmentação, uma única
trilha H.264 de 1280 × 720 sem áudio, até 10 segundos e 300 quadros.
O FFmpeg com `libx264` gera uma prévia de 640 × 360. A falta do conversor
ou o esgotamento do seu prazo retorna `503 video_encoder_unavailable`.
Aplicam-se os mesmos limites de bytes do JPEG HD. Não combine HD com
GIF, vídeo circular, visualização única ou `file_name`.

Confira `status` mesmo com HTTP `200`. Em `sent`, `id` identifica o arquivo
original e `hd_parent_id` identifica a cópia SD. Em `partial`, apenas a SD
foi confirmada, os dois campos apontam para ela e não há evento
`message.sent`. Evite repetir a solicitação automaticamente.

### Figurinhas e pacotes

Para converter PNG ou JPEG, o processo precisa encontrar `ffmpeg` com
`libwebp` no PATH. A imagem pode ter até 4096 pixels por lado. A conversão
preserva a proporção e usa margens transparentes. Se o encoder estiver
indisponível, a API responde `503 sticker_encoder_unavailable`.

O ZIP de um pacote leva `tray.png` (252 × 252, até 50 KiB) e de 3 a 30
figurinhas WebP de 512 × 512 na raiz. Use nomes como `azul.webp` e
`circulo-verde.webp`. Aplicam-se os mesmos limites de tamanho de cada
figurinha e o limite geral do upload.

### Álbuns

Em `POST /sessions/{name}/messages/album`, use apenas `to` na URL e
`multipart/form-data` com 2 a 10 partes chamadas `media`, na ordem desejada.
Cada parte leva bytes de uma imagem ou vídeo comum, o `Content-Type` da
tabela e, opcionalmente, `X-Zylpher-Caption` em uma linha UTF-8 com até
1024 caracteres. A soma dos arquivos respeita `ZYLPHER_MEDIA_MAX_BYTES`.
O limite do corpo completo inclui mais 64 KiB para o formato multipart.
Exceder o limite de bytes dos arquivos ou do corpo retorna `413`.

O HTTP `200` traz `album_id`, `status` e apenas os `items` confirmados.
`sent` indica envio completo. `partial` indica que o WhatsApp aceitou a
abertura do álbum, mas faltou confirmar um ou mais itens. Confira `items`
antes de repetir para evitar duplicações. Cada item confirmado gera um
`message.sent`.

No recebimento, agrupe por `payload.album.id`. A abertura pode trazer
`expected_images` e `expected_videos`. Os itens podem chegar fora de ordem.
Use `album.index` quando disponível. O Zylpher numera a partir de zero.

## Webhooks

A [fila de destinos](docs/destinos.md) também permite Socket.IO, RabbitMQ,
SQS e Kafka, com métricas por destino. O armazenamento padrão de mídia pode
ser substituído por [S3 ou MinIO](docs/armazenamento.md) ao iniciar o motor.
Os [recibos e estados de chamada](docs/conversas.md) do vínculo são opcionais.
O [receptor local](docs/integracoes.md) só encaminha mensagens quando uma
integração está configurada.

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
| `message.sent` | ID, sessão, destino, estado, horário e, em mídia HD, `hd_parent_id`. |
| `message.received` | ID, sessão, remetente, destinatário, horário e `group_jid` em grupo. Conteúdo e metadados dependem do tipo de mensagem. |
| `status.received` | Apenas `id`, `from`, `kind`, `timestamp` e `expires_at`. A fila não recebe texto, legenda ou arquivo do Status. |
| `session.status` | Sessão completa depois de cada mudança de estado persistida. |

Em `message.received`, `text` fica vazio para `location`, `contacts`, `poll`,
`poll_vote` e `reaction`. Votos com visibilidade oculta ou desconhecida
não geram evento individual. Figurinhas usam `media.kind=sticker` e pacotes
trazem nome e itens em `sticker_pack`. Vídeos circulares trazem
`video_note.duration_seconds`. `album` identifica os itens do mesmo álbum.
`view_once` e `disappearing` indicam conteúdo protegido. Nesses casos,
somente metadados entram na fila.

Nas reações recebidas, `payload.reaction.message_id` aponta para a mensagem
original. O `id` do evento identifica a reação recebida e `payload.from`
identifica quem reagiu. Em grupos, `payload.group_jid` identifica a conversa.
`payload.reaction.emoji` contém o emoji atual na adição ou troca e uma
string vazia na remoção.

Em sessões por QR, `POST /sessions/{name}/messages/text` aceita `context` opcional. O webhook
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

No Debian, o diretório de dados é restrito a `0700` e os bancos SQLite a
`0600`. No Windows, `os.Chmod` não substitui ACLs NTFS. Mantenha os dados em
um perfil privado e configure ACLs se outros usuários tiverem acesso ao host.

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

- O cliente WhatsApp não é oficial. Mudanças de protocolo podem interromper
  o funcionamento ou causar restrições na conta.
- A API não publica Status nem altera sua audiência. O vínculo pode observar eventos e [recusar uma chamada individual](docs/conversas.md). Voz e vídeo ao vivo continuam fora da API.
- O envio de localização cobre um ponto fixo. O evento inicial de localização
  ao vivo não comprova atualizações, expiração ou encerramento na sessão
  vinculada. A transcrição nativa não chegou ao dispositivo vinculado nos
  testes. A avaliação de um transcritor local fica no item 8 do roteiro.
- No modo padrão, os anexos ficam em claro no disco até a exclusão pela API ou pela limpeza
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
| Formatos do item 6 | A `main` inclui apuração de enquetes, temporárias, visualização única, álbuns, mídia HD e interações com Status. Consulte as [provas e restrições](docs/cobertura.md#lote-do-item-6). |
| WhatsApp Business Cloud API | Texto, mídia, templates e callback na v1.4.0. A Meta aceitou `hello_world` na última prova registrada. A confirmação da entrega está pendente. |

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
confere a versão no README da tag. A validação inclui os testes do painel
com Node.js 24, os scripts de comparação e as consultas simuladas dos
aparelhos. Depois dos testes em Debian, Windows e macOS,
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
