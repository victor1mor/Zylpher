# Integrações do receptor

O `zylpher-webhook-receiver` usa o mesmo webhook assinado e o mesmo
`events.db` do [receptor local](../README.md). Sem `ZYLPHER_INTEGRATION`,
o receptor apenas registra os eventos. A ativação não exporta o histórico.

Cada instância atende **uma conversa privada e um serviço**. Use uma
conversa dedicada, com autorização para compartilhar o conteúdo. A API de
destino pode cobrar por mensagem, processamento ou áudio.

## Configuração

Mantenha a chave do webhook em `ZYLPHER_WEBHOOK_SECRET`. Configure o destino
do motor para `http://127.0.0.1:7361/webhook`. No ambiente do receptor,
defina as variáveis da tabela com o prefixo `ZYLPHER_INTEGRATION_`.
A variável que escolhe o serviço é **`ZYLPHER_INTEGRATION`**, sem sufixo.

| Sufixo | Valor |
| --- | --- |
| `SESSION` | Nome da sessão no motor. |
| `PEER` | Valor exato de `payload.from` do remetente autorizado. |
| `OWNER` | Valor exato de `payload.to` da conta vinculada, inclusive o dispositivo, quando presente. |
| `SINCE` | Início permitido em RFC 3339, com fuso horário. |
| `URL` | Origem HTTPS do serviço, sem caminho, credenciais, consulta ou fragmento. HTTP só para `127.0.0.1` ou `[::1]`. |
| `TOKEN` | Token Bearer exclusivo do provedor. Opcional no Typebot público. |
| `REPLY` | `false` por padrão. Só `true` permite responder ao remetente pelo WhatsApp. |
| `PORT` | Porta do motor em `127.0.0.1`. Padrão `7360`. |

Para respostas ou transcrição, forneça também `ZYLPHER_API_KEY`, a chave
do motor. Guarde os valores reais em ambiente privado. Proteja `events.db`
e seus backups. Os eventos contêm dados pessoais. Com o retorno desligado,
a tabela `integration_jobs` guarda o texto ou transcrição em `answer` para
consulta local. Com retorno ativo, o receptor limpa `answer` após confirmar
o envio. Não há expurgo automático desta base independente do motor.

O receptor seleciona apenas novos eventos `message.received` com a
codificação exata do motor. Bloqueia grupos, mensagens temporárias, mídia
de visualização única, respostas citadas na entrada, contexto extra e
anexos diferentes dos áudios habilitados. A resposta usa apenas
`POST /sessions/{name}/messages/text/verified`. O motor confere a conta
na operação de envio. Uma troca de vínculo ou uma versão antiga impede
o retorno. Nunca há segunda tentativa pela rota comum.

### Whisper local

Selecione `ZYLPHER_INTEGRATION=whisper`. Deixe `URL` e `TOKEN` vazios. Configure `TRANSCRIPTION_MODEL` com o caminho absoluto local do modelo `.bin`. Use nome simples com letras ASCII, números, ponto, hífen ou sublinhado. O FFmpeg no PATH deve incluir o filtro Whisper. Veja a [prova de voz](provas/integracoes.md).

O receptor baixa somente o áudio autorizado do motor local e confere tamanho e SHA-256. O FFmpeg recebe o conteúdo pela entrada padrão, com limite de 90 segundos e CPU. A fila conserva a tarefa se o processamento falhar. Uma execução bem-sucedida sem texto encerra a tarefa sem responder. Textos não entram nessa rota. Mantenha `REPLY=false` para conferir a transcrição sem envio ao WhatsApp.

### Chatwoot

Escolha `chatwoot`. Informe `ACCOUNT` e `CONVERSATION` com os IDs positivos
da conta e da conversa já criada na caixa de API. Confira diretamente se
a conversa pertence ao contato autorizado. Com `REPLY=true`, informe
também `AGENT` com o ID do atendente.

O receptor cria uma [mensagem recebida](https://developers.chatwoot.com/api-reference/messages/create-new-message)
e exige que o recibo devolva o mesmo `source_id`, conta e conversa.
Se o recibo omitir a conta, o receptor exige a caixa e grava em SQLite
os identificadores da mensagem e da caixa antes de consultar a conversa.
O estado `checking` permite repetir só essa consulta, inclusive após
reiniciar. A conta, a conversa e a caixa precisam coincidir antes de
autorizar respostas. O agente pode vir no objeto `sender`. Identificações
conflitantes bloqueiam o retorno. Recibos que indicam mensagem privada,
pendente ou de saída também são recusados.

Se o processo parar antes de gravar o recibo, o envio continua incerto.
Confira o destino antes de qualquer reenvio. A atualização não recupera
identificadores que versões anteriores deixaram de registrar.

Ele [consulta mensagens posteriores](https://developers.chatwoot.com/api-reference/messages/get-messages)
a cada dez segundos, até 100 por consulta, a partir do primeiro recibo.
Para responder, o atendente selecionado precisa citar a mensagem original.
A ponte relê a resposta e a origem em até duas páginas. Cada página sem identificação da conta exige uma consulta adicional da conversa.
Confere o ID do recibo, o `source_id` e as duas referências da citação.
Se o Chatwoot devolver a origem como pendente, falha, privada ou de saída,
o receptor bloqueia o retorno mesmo que já tenha confirmado o recibo inicial.
Só aceita texto público de agente com estado `sent`, sem anexos ou atributos
extras. Versões que omitam esses campos podem impedir o retorno.

Se uma resposta elegível estiver em `pending` ou citar uma entrada em
`checking`, o cursor permanece antes dela. O receptor consulta a mesma página até a mudança de estado. Quando
a resposta chega a `sent`, ele a processa em ordem, inclusive após reinício.

Novas respostas usam uma chave por servidor, conta, conversa e ID.
Uma fila antiga mantém a chave original e o comprovante de entrega.
Assim, dois servidores podem usar os mesmos IDs sem confundir respostas.

### Typebot

Escolha `typebot` e defina `TYPEBOT_ID` com o ID público. O fluxo deve
aceitar texto na [primeira mensagem](https://docs.typebot.com/api-reference/chat/start-chat).
O receptor junta os parágrafos de texto simples e persiste a sessão enquanto
o fluxo espera uma entrada. O próximo turno usa
[continueChat](https://docs.typebot.com/api-reference/chat/continue-chat).
Fluxos com botões, ações externas ou conteúdo multimídia exigem validação
própria. Use um fluxo somente de texto.

### Dify

Escolha `dify` e forneça o token da aplicação. O receptor chama
[chat-messages](https://github.com/langgenius/dify-docs/blob/main/en/api-reference/openapi_service.json)
em modo `blocking`, com `inputs` vazio. O usuário vem de um resumo da
configuração da rota. O receptor persiste `conversation_id` entre turnos e
recusa a troca inesperada de conversa. Use uma aplicação de chat que
aceite esses parâmetros.

### OpenAI e transcrição

Escolha `openai`. Habilite um ou ambos os modelos.

- `MODEL` processa texto via [Responses](https://developers.openai.com/api/reference/resources/responses/methods/create).
  Cada chamada usa `store=false` e somente o texto recebido. Não há histórico
  remoto encadeado nem execução de ferramentas.
- `TRANSCRIPTION_MODEL` habilita [transcrição](https://developers.openai.com/api/reference/resources/audio/subresources/transcriptions/methods/create).
  O retorno é a própria transcrição. O áudio não passa pelo modelo de texto.
  O receptor baixa o arquivo autenticado do motor. Confere o ID igual ao
  da mensagem, o tamanho e o SHA-256 do evento antes do POST multipart.
  Aceita OGG, MP3, M4A, WAV, WebM e FLAC até 24.000.000 bytes. O áudio
  precisa permanecer disponível no motor até o processamento.

Para um transcritor local compatível, use a origem de loopback e um token
dedicado. A chamada segue o mesmo contrato. O provedor escolhido controla
a retenção e o custo no respectivo serviço.

## Falha e recuperação

O SQLite grava evento e trabalho na mesma transação antes do HTTP 204.
Um único consumidor preserva a ordem. O envio ao serviço e o retorno ao
motor são etapas distintas. Uma falha no retorno não repete uma resposta
de IA já gravada. O receptor não segue redirecionamentos.

A leitura de mídia e consultas ao Chatwoot podem ser repetidas. A rejeição
do provedor com 401, 403 ou 429 permite nova tentativa após 30 segundos.
No retorno, só o 401 `unauthorized` do motor permite repetição automática.
Se a resposta se perder, uma cobrança ou envio pode já ter ocorrido.
A fila para na pendência em vez de reenviar. Não há garantia de entrega
única entre serviços independentes.

Pare a instância e execute no diretório de `events.db`, com o mesmo ambiente.

1. `zylpher-webhook-receiver -pending` lista a chave, a etapa e o estado do envio.
2. Para `checking`, o Chatwoot já aceitou o envio. O receptor tenta a leitura novamente após 30 segundos. A opção `-retry-absent` é recusada nesse estado. Se a divergência persistir, confira conta, conversa, caixa e permissões.
   Nos demais casos, confira no destino se a operação ocorreu. Para erro de chave, corrija o
   token sem trocar de conta, aplicação ou conversa.
3. Somente após confirmar a ausência, use
   `zylpher-webhook-receiver -retry-absent CHAVE`.
4. Para descartar uma pendência, use `zylpher-webhook-receiver -skip CHAVE`.
   O descarte perde a resposta pendente e não desfaz uma ação já aceita.
   Uma mensagem descartada sem recibo não autoriza resposta futura.
5. Reinicie o receptor. Não inicie duas cópias sobre a mesma base.

A rota inclui serviço, origem, sessão, participantes, início, modelos e
opções de resposta. Mudar esses dados isola o trabalho antigo. Restaure a
configuração original para ver as pendências correspondentes. As credenciais
podem ser renovadas para a mesma conta. Para outra conta ou aplicação, use
outra base e uma nova configuração.

## Prova local

Execute `go test -count=1 ./cmd/zylpher-webhook-receiver`. Os testes usam
servidores HTTP de loopback, eventos assinados, SQLite reaberto e dados
fictícios. Cobrem indisponibilidade, retorno verificado, recusa de credenciais,
repetição e integridade do áudio. Os testes não confirmam o recebimento em
contas comerciais ou aparelhos reais.
