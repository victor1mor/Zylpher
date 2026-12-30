# Conversas, recibos e chamadas no vínculo por QR

Os caminhos abaixo começam com `/sessions/{name}`. Use a sessão do evento e o token Bearer. Controles que afetam contatos ou grupos atuam na conta vinculada.

## Lista e sincronização

`GET /chats` continua incluindo a atividade recente da fila e do catálogo. A consulta informa `pinned`, `archived` e `muted` quando positivos, conforme o cache do vínculo. O sufixo `@g.us` identifica um grupo.

Com o histórico e a sincronização ativados, também entram conversas com identificador e horário válidos dos lotes iniciais ou recentes. `unread_at_sync` e `marked_unread_at_sync` são dados da última sincronização disponível. Uma contagem ausente é desconhecida. O cache local de configurações tem preferência sobre o estado importado. A lista pode estar incompleta. A importação não significa leitura das mensagens.

Consulte o [histórico](historico.md) para filtros, exportação, retenção e limites. Os horários do catálogo e a contagem importada são metadados da conversa e não seguem o TTL do corpo dos textos. A exclusão dos dados da sessão remove o catálogo correspondente.

## Ações

| Rota POST | Corpo e efeito |
| --- | --- |
| `/chats/archive` | `chat` individual ou de grupo e `archived` booleano. |
| `/messages/read` | `id` e `chat`. Em grupo, use `payload.group_jid` em `chat` e `payload.from` em `sender`. |
| `/presence` | `chat` e `state`. Use `composing` para digitar, `recording` para gravar ou `paused` para limpar. |
| `/chats/settings` | `chat`, `action` e `enabled` obrigatório. Ative com `true` e desfaça com `false`. |

Em configurações, `pin` fixa a conversa, `mute` silencia sem prazo e `unread` altera a marca de não lida. `block` altera o bloqueio de um contato individual. `star` marca uma mensagem recebida e exige o `id` original e, no grupo, o `sender`. Uma marca local de não lida não desfaz o recibo já enviado.

## Envio condicionado

As rotas `POST /messages/text/conditional` e `POST /messages/media/conditional` usam o mesmo corpo e parâmetros do envio comum pelo vínculo. Passe o valor textual de `updated_at` da sessão em `If-Match`, preservando as frações de segundo e incluindo aspas duplas. O motor confere a versão ao reservar o envio. Uma troca de sessão devolve 412. Confira a conversa de novo. Nunca repita pela rota sem proteção.

Nas rotas comuns de texto e mídia por QR, o cabeçalho `If-Match` é opcional. Se fornecido, precisa conter uma única versão entre aspas. Um valor inválido resulta em HTTP 400 e uma versão desatualizada em HTTP 412.

Para respostas automáticas, a rota `POST /messages/text/verified` exige `owner` igual ao campo `to` do evento original, com o identificador completo do aparelho. Divergência devolve 409. Somente conversas privadas.

## Eventos opcionais

`ZYLPHER_ACTIVITY_EVENTS=true` habilita os eventos abaixo quando existe ao menos um [destino](destinos.md). Use `payload.id` para localizar a mensagem ou chamada. O campo `id` externo identifica o evento.

- `message.receipt` registra `delivered`, `read` ou `played` recebidos de terceiros, por mensagem e remetente. Não inclui confirmação privada enviada pelos outros aparelhos da própria conta.
- `call.status` registra oferta, aviso de grupo, aceite, recusa ou término observados. Os estados são `offered`, `notice`, `accepted`, `rejected` e `ended`. O conteúdo de áudio, vídeo e negociação de rede fica fora do evento.

Para recusar uma chamada individual, use `POST /calls/reject` com os campos `id` e `from` da oferta. O código 204 confirma o envio da recusa ao vínculo. Não há cliente de voz ou vídeo, compartilhamento de tela ou garantia de que o outro aparelho recebeu o comando.
