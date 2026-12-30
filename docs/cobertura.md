# Cobertura dos testes e paridade funcional

O [contrato local](../openapi.json) tem **106 operações** em 91 caminhos.
A [v1.4.0 publicada](https://github.com/victor1mor/Zylpher/releases/tag/v1.4.0)
tem **100 operações** em 86 caminhos. Uma operação corresponde a um par
de método HTTP e caminho. Todos os pares publicados preservaram o
`operationId` no código local. O [cliente Go](../client/client.gen.go)
tem um método para cada um dos 106 identificadores.

| Contrato principal | Caminhos | Operações | Acréscimo |
| --- | ---: | ---: | --- |
| v1.3.1 | 41 | 47 | Base anterior à entrega integrada |
| [v1.4.0](entrega-local.md) | 86 | 100 | 53 operações |
| [v1.5.0](provas/validacao-local.md) | 91 | 106 | 6 operações, incluindo PATCH em um caminho que já tinha GET |

O [callback da Meta](cloud-webhook.openapi.json) tem autenticação e
contrato próprios. Em `/cloud/webhook`, GET verifica o cadastro
(`verifyMetaCallback`) e POST recebe notificações (`receiveMetaNotifications`).
Essas duas operações ficam fora da contagem acima.

O [roadmap](../ROADMAP.md#matriz-de-paridade-com-o-whatsapp) acompanha
fluxos de usuário. A linha de base de 53 fluxos de dezembro e as 53
operações acrescentadas na v1.4.0 têm escopos diferentes. A quantidade de
rotas não mede o percentual concluído. As [medições](desempenho.md)
identificam versões e condições de cada comparação.

## Inventário do que já está construído

### As 47 operações da v1.3.1

| Área | Operações do OpenAPI | Situação e prova a registrar |
| --- | --- | --- |
| Observabilidade | `getHealth`, `getMetrics` | Publicadas. [Sondas medidas no Zylpher pareado](benchmarks/2026-12-07-health-metrics-wsl2.json), com autenticação e formato Prometheus verificados. Medir os contadores com tráfego em uma instância com webhooks configurados e comparar sondas que chequem os mesmos componentes. |
| Sessões | `listSessions`, `getSession`, `createSession`, `startSession`, `getSessionQR`, `stopSession`, `logoutSession`, `deleteSession` | Publicadas. Listagem medida nos três motores com [instâncias vazias](benchmarks/2026-12-07-sessions-wsl2.json) e [uma sessão pareada](benchmarks/2026-12-07-sessions-paired-wsl2.json). [Consulta individual do estado](benchmarks/2026-12-07-session-status-wsl2.json) medida com os três vínculos ativos. [Criação, início, QR e exclusão](benchmarks/2026-12-07-session-qr-wsl2.json) confirmados em sessões novas, com parada no Zylpher e no WAHA. Restam as medidas da leitura humana, da sessão pronta e da desvinculação em contas descartáveis. |
| Diretório e conversas | `listContacts`, `checkNumber`, `listChats` | Publicadas. [Cadastro do próprio número de teste](benchmarks/2026-12-07-number-check-wsl2.json) medido nos três motores. [Leitura de 409 contatos e três conversas em comum](benchmarks/2026-12-08-contacts-chats-wsl2.json) medida nos três, com carga controlada em uma Evolution API descartável. |
| Estado da conversa | `markRead`, `sendChatPresence`, `setChatArchived` | Publicadas. [Recibo do Zylpher confirmado no celular, respostas de presença nos três motores e resultado de arquivamento por motor](benchmarks/2026-12-07-direct-chat-state-wsl2.json). [Nove chamadas de recibo para mensagens distintas](benchmarks/2026-12-08-media-parity-final-wsl2.json) mediram a resposta HTTP dos três motores. A observação dos tiques nos demais motores, do indicador no celular e do arquivamento pela Evolution API fica como prova funcional específica. |
| Grupos | `listGroups`, `createGroup`, `getGroup`, `listGroupParticipants`, `setGroupAdmin`, `addGroupParticipant`, `removeGroupParticipant`, `getGroupInviteLink`, `revokeGroupInviteLink` | Publicadas. [Provas do item 4](#provas-do-item-4-grupos). |
| Mensagens | `sendText`, `sendMedia`, `editText`, `revokeMessage` | Publicadas. O [lote de fechamento](benchmarks/2026-12-08-media-parity-final-wsl2.json) mediu texto, imagem, vídeo e nota de voz nos três motores, e áudio comum em Zylpher e Evolution API. A rota testada no WAHA enviou o MP3 como documento. [Documento](benchmarks/2026-12-08-group-document-wsl2.json) teve SHA-256 íntegro nos três motores. [Três edições e revogações](benchmarks/2026-12-07-direct-messages-wsl2.json) foram confirmadas no celular. |
| Reações | `sendReaction` | Adição, troca e remoção confirmadas no envio e no webhook assinado, no privado e no grupo de duas contas. [Prova do item 6](#reação-a-uma-mensagem-recebida). |
| Localização, cartões de contato, figurinhas e enquetes | `sendLocation`, `sendContact`, `sendPoll`, `sendPollVote` | A figurinha usa o envio de mídia com `kind=sticker`. Envios e votos validados em privado e grupo. O webhook assinado recebeu localização e cartão no privado, criação de enquete no grupo e figurinha nos dois destinos. [Prova do item 6](#localização-cartões-de-contato-figurinhas-e-enquetes). |
| Anexos recebidos | `downloadMedia`, `deleteMedia` | Publicadas. [Download, SHA-256 e exclusão](benchmarks/2026-12-07-webhook-zylpher-wsl2.json) confirmados no Zylpher para documento e JPEG. O [lote de fechamento](benchmarks/2026-12-08-media-parity-final-wsl2.json) também confirmou download de áudio, nota de voz e vídeo no receptor Zylpher. A remoção local nos concorrentes depende de um fluxo de armazenamento equivalente. |
| Histórico | `listTextHistory` | [Consulta, paginação e filtros](#consulta-paginada-de-textos-recebidos). |
| Enquetes comuns | `getPollTally`, `closePollTally` | [Apuração e corte local de votos](#enquetes-comuns-e-apuração). |
| Temporárias | `setDisappearingTimer` | O detalhe do grupo informa o prazo. [Prazo e privacidade](#mensagens-temporárias-e-armazenamento). |
| Álbuns | `sendAlbum` | [Visualização única, HD e álbuns](#mídia-álbuns-e-envio-protegido). |
| Status | `listStatuses`, `getStatusAudience`, `viewStatus`, `replyToStatus`, `reactToStatus` | [Recebimento, audiência e ações](#status-no-vínculo). Publicação indisponível. |
| Canal oficial | `sendHelloWorld` | Template de teste. A confirmação de entrega pela Cloud API continua pendente. |

### As 53 operações acrescentadas na v1.4.0

| Área | Operações do OpenAPI | Alcance e prova restante |
| --- | --- | --- |
| Administração de grupos | `setGroupName`, `setGroupDescription`, `setGroupPhoto`, `removeGroupPhoto`, `getGroupPermissions`, `setGroupPermission` | [Alterações e permissões](grupos.md). Verificar efeito e recusa em cada papel. |
| Entrada e saída | `previewGroupInvite`, `joinGroup`, `listGroupJoinRequests`, `decideGroupJoinRequest`, `leaveGroup` | [Convites](grupos.md#convites). Conferir a participação efetiva depois de aprovação ou recusa. |
| Contatos | `searchContacts`, `getContact`, `getContactProfile`, `getContactAvatar`, `resolveContactQR` | [Contatos](contatos-privacidade.md). Conferir visibilidade com duas contas. Gravação sincronizada da agenda indisponível. |
| Perfil e privacidade | `getOwnProfile`, `getOwnAvatar`, `setOwnProfileName`, `setOwnProfileAbout`, `getContactQR`, `getPrivacySettings` | [Perfil da sessão](contatos-privacidade.md#perfil-da-sessão). Confirmar nome e recado no segundo aparelho. Alterar a foto própria permanece no cliente oficial. |
| Canais | `listChannels`, `getChannel`, `previewChannel`, `createChannel`, `followChannel`, `unfollowChannel`, `setChannelMute` | [Canais](canais-comunidades.md#canais). Verificar papéis e acesso. Diretório, gestão de papéis, assinatura e promoção permanecem restritos. |
| Publicações em canais | `listChannelMessages`, `listChannelUpdates`, `postChannelText`, `editChannelText`, `revokeChannelMessage`, `reactToChannelMessage`, `viewChannelMessage` | Conferir alcance, leitura, edição, reação e remoção em canal de teste. Sem publicação nativa de mídia ou enquete. |
| Comunidades | `listCommunities`, `getCommunity`, `createCommunity`, `createCommunityGroup`, `linkCommunityGroup`, `unlinkCommunityGroup` | [Comunidades](canais-comunidades.md#comunidades). Conferir permissões, vínculos e respostas aos anúncios. |
| Business | `listBusinessLabels`, `renameBusinessLabel`, `setChatBusinessLabel`, `setMessageBusinessLabel` | [Rótulos observados no vínculo](rotulos.md). Validar em conta comercial. |
| Envio protegido contra troca de sessão | `sendConditionalText`, `sendConditionalMedia`, `sendVerifiedText` | [Condição de envio e titular do vínculo](conversas.md#envio-condicionado). Conferir retorno real do painel e das integrações. |
| Cloud | `sendTemplate` | Template com parâmetros de texto posicionais. Texto livre e mídia usam as rotas anteriores. Falta confirmar o ciclo de entrega e [entrada autenticada](cloud-entrada.md) com a Meta. |
| Conversas, histórico e chamadas | `changeChat`, `requestHistory`, `rejectCall` | [Controles e chamada individual](conversas.md) e [pedido de mensagens anteriores](historico.md#pedir-mensagens-anteriores). O aceite HTTP ainda exige confirmação do efeito no aparelho. |

### As seis operações da v1.5.0

| Método e caminho | Identificador | Limite |
| --- | --- | --- |
| `GET /sessions/{name}/contacts/{jid}/blocked` | `isContactBlocked` | Consulta um contato sem expor o restante da lista. Conferir ida e reversão do bloqueio em contas de teste. |
| `POST /sessions/{name}/profile/qr/revoke` | `revokeContactQR` | Invalida o link de contato e confirma o novo por releitura. O pareamento é preservado. Exige autorização para invalidar o link anterior. |
| `PATCH /sessions/{name}/privacy` | `setPrivacySetting` | Altera uma opção por vez e confirma por releitura. Recusa listas, exceções e valores atuais desconhecidos. Verificar a visibilidade em outra conta. |
| `GET /sessions/{name}/contacts/{jid}/business` | `getContactBusinessProfile` | Consulta o perfil comercial visível do contato. A conta da resposta deve coincidir com o pedido. |
| `GET /sessions/{name}/profile/business` | `getBusinessProfile` | Consulta o perfil comercial do próprio vínculo, com horários e categorias quando informados. |
| `POST /sessions/{name}/contacts/business/resolve` | `resolveBusinessLink` | Resolve um link comercial. O texto sugerido fica como rascunho, sem envio. |

A revogação de QR e a alteração de privacidade exigem a versão original da sessão em `If-Match`.
Veja [contatos e privacidade](contatos-privacidade.md).

## Provas da v1.5.0 e limites

- **Conversas e histórico.** As [preferências locais](conversas.md#preferências-locais-da-zylpher) acrescentam favoritos, listas, alertas, contagem de não lidas e fixação de mensagens ao contrato existente. A contagem e a fixação dependem do histórico. Esses estados ficam na Zylpher. A [consulta de histórico](historico.md#consultar-e-exportar) permite filtrar itens fixados e associar mídia recebida salva ao seu SHA-256.
- **Painel.** O [guia](painel.md#limites-e-validação) registra filtros, busca em todo o histórico local, teclado, foco e mídia com API simulada. Faltam pareamento, retorno entre aparelhos, notificação do sistema e leitor de tela.
- **Integrações.** O [roteiro de integrações](provas/integracoes.md) separa os testes locais da confirmação de retorno, recuperação e reconciliação em cada serviço autorizado.
- **Destinos e armazenamento.** A [prova de infraestrutura](provas/infra-destinos.md) exercitou RabbitMQ e Kafka reais em ambiente isolado e SQS e S3 em HTTPS local. Faltam a [fila SQS](destinos.md#fila-de-teste-na-aws) e o [bucket S3](armazenamento.md#bucket-de-teste-na-aws) em conta AWS de teste.
- **Aparelhos.** O [roteiro das 19 linhas](provas/aparelhos.md) separa ações manuais de leituras opcionais. Inclui temporárias e Status na virada de 24 horas. A [validação local](provas/validacao-local.md) e as provas históricas abaixo têm escopos próprios.

### Medições anteriores dos webhooks

O receptor isolado armazenou [`session.status`, `message.sent` e `message.received` assinados](benchmarks/2026-12-07-webhook-zylpher-wsl2.json).
Na imagem enviada pela segunda conta, a prova confirmou o grupo e o
autor separadamente. Para eventos de envio, a prova
[mediu latência e confirmou retentativa no Zylpher e na Evolution API](benchmarks/2026-12-07-webhook-delivery-recovery-wsl2.json).
O [WAHA GOWS isolado](benchmarks/2026-12-08-webhook-waha-wsl2.json)
também teve a latência medida e repetiu a entrega após HTTP 503.

Para cada cenário, registrar motor e versão, dados preparados, sucesso ou
falha e detalhes que alterem a interpretação. Quando faltar uma operação
equivalente, registrar o resultado funcional de cada motor e deixar a
comparação de velocidade pendente para esse cenário.

## Provas do item 4 (grupos)

| Fluxo | Resultado confirmado | Registro |
| --- | --- | --- |
| Texto e imagem | Uma mensagem de texto e uma imagem de cada motor chegaram ao grupo e foram confirmadas no celular de teste. | [Texto](benchmarks/2026-12-07-group-text-wsl2.json) · [Imagem](benchmarks/2026-12-07-group-image-wsl2.json) |
| Webhook de recebimento | O `message.received` assinado do Zylpher identificou o grupo em `group_jid` e o autor em campo próprio. | [Webhook](benchmarks/2026-12-07-webhook-zylpher-wsl2.json) |
| Listagem e detalhes | Os três motores listaram o grupo de teste. A consulta individual confirmou o mesmo grupo e dois participantes nas três APIs. | [Listagem](benchmarks/2026-12-07-groups-wsl2.json) · [Detalhes](benchmarks/2026-12-07-group-detail-wsl2.json) |
| Criação | Cada motor criou um grupo com as mesmas duas contas de teste. | [Criação](benchmarks/2026-12-08-group-create-wsl2.json) |
| Listagem de participantes | Os dois JIDs e os indicadores de administrador e superadministrador do Zylpher conferiram com o WAHA GOWS. | [Participantes](benchmarks/2026-12-08-group-participants-wsl2.json) |
| Promoção e rebaixamento | O `PATCH` nativo do Zylpher retornou `204` nas duas chamadas. As duas contas confirmaram a sequência `false → true → false`. | [Papéis](benchmarks/2026-12-08-group-admin-wsl2.json) |
| Adição e remoção | A remoção retornou `204` e a adição retornou `200 added`, um JID por chamada. As duas contas confirmaram `2 → 1 → 2` membros. O retorno `invite_required` foi confirmado nos testes locais. | [Adição e remoção](benchmarks/2026-12-08-group-membership-wsl2.json) |
| Convites | Duas consultas nativas retornaram `200` e o mesmo convite. A revogação retornou `200`. O WhatsApp rejeitou o convite anterior e resolveu o novo para o mesmo grupo. Os registros guardam os resultados das comparações. | [Consulta](benchmarks/2026-12-08-group-invite-wsl2.json) · [Revogação](benchmarks/2026-12-08-group-invite-revoke-wsl2.json) |

Em 8 de dezembro de 2026, às 17h24 no horário de Fortaleza, o adaptador
nativo do Zylpher respondeu `200` ao `GET /sessions/{name}/groups/{jid}`.
O JID e o nome conferiram com a listagem, a contagem foi de dois participantes
e `only_admins_can_send` conferiu com o WAHA GOWS. A rota retornou `401` sem
Bearer, `400` para JID individual e `404` para sessão ausente. Todas as
chamadas da rodada foram de leitura, com os mesmos estados de conexão antes
e depois.

## Edição e exclusão de mensagens próprias em grupo

Em 14 de dezembro de 2026, uma sessão dedicada enviou um texto sintético ao
grupo de teste de duas contas. O envio retornou `200` e forneceu o ID
usado nas chamadas de edição e de apagar para todos. As duas chamadas
retornaram `204`. No WhatsApp Web da segunda conta, o texto atualizado
apareceu no balão original e, em seguida, o aviso **Mensagem apagada**
ocupou a mesma linha. A sessão do Zylpher estava `WORKING` ao final da prova.

## Gravação opcional de textos recebidos

Em 8 de dezembro de 2026, `TestReceivedTextHistory` injetou eventos
sintéticos no adaptador WhatsApp com webhooks desativados e bancos SQLite
temporários. Com a configuração padrão, a tabela de histórico ficou
ausente. Com `ZYLPHER_HISTORY_ENABLED=true`, um texto privado e um de
grupo ficaram disponíveis após reabrir o banco, com JID do dispositivo,
conversa, remetente, ID, horário e conteúdo conferidos. Repetir o evento
do grupo manteve uma única linha. A outra sessão manteve seus próprios
registros, inclusive após a remoção do dispositivo de teste da primeira.

O teste também confirmou que desligar o recurso preservou os registros
anteriores e impediu novas gravações. Mensagens próprias, antigas, edições
e legendas de mídia ficaram fora do histórico. A validação usou somente
bancos temporários, sem atuar nas sessões conectadas.
[Teste no adaptador](../internal/engine/whatsapp_history_test.go).

No Windows, passaram `go test -count=1 ./...`, `go test -race ./...` e
a compilação de `./cmd/zylpher`.

## Consulta paginada de textos recebidos

Em 9 de dezembro de 2026, o teste de SQLite temporário abriu um banco com
o esquema anterior e confirmou a criação do índice de leitura. Com 53
textos de grupo, a consulta devolveu 50 na primeira página e três na
segunda, com desempate por remetente e ID. Um texto mais novo gravado
entre as leituras ficou na primeira página da próxima consulta.
A conversa individual e a segunda sessão devolveram apenas seus próprios
textos. Uma conversa vazia devolveu uma lista vazia.
[Teste no SQLite](../internal/engine/whatsapp_history_test.go).

O teste HTTP usou o cliente Go gerado e um adaptador simulado. Confirmou
que a última página omite `next_cursor`, que a resposta usa
`Cache-Control: no-store` e que o mesmo cursor é rejeitado em outra sessão
ou conversa. Também cobriu autenticação, JID inválido, sessão ausente,
sessão fora de `WORKING` e histórico desativado.
[Teste da rota](../internal/api/history_test.go).

## Filtro por período no histórico

Em 9 de dezembro de 2026, o teste em SQLite temporário confirmou que
o intervalo inclui mensagens no instante de `from` e exclui mensagens
no instante de `to`. As 52 mensagens dentro da faixa foram entregues em
páginas de 50 e duas, com desempate por remetente e ID. Consultas com um
só limite também devolveram os registros esperados. O filtro reutiliza a
tabela e o índice atuais do histórico.
[Teste no SQLite](../internal/engine/whatsapp_history_test.go).

O teste HTTP usou o cliente Go gerado e um adaptador simulado. Confirmou
os limites enviados ao adaptador, a continuação da paginação com fusos
equivalentes e o uso de um cursor do formato anterior em uma consulta
sem período. Retornou `400` para datas inválidas, limites vazios,
repetidos, iguais ou invertidos, alteração ou omissão do período
do cursor e inclusão de um período em cursor emitido sem filtro.
[Teste da rota](../internal/api/history_test.go).

## Retenção configurável do histórico

Em 9 de dezembro de 2026, `TestTextHistoryRetention` usou três bancos
SQLite temporários. A retenção desligada preservou todos os registros.
Ao reabrir dois bancos com retenção de uma hora, cada banco perdeu um
texto vencido e manteve os demais.

A rotina da limpeza horária foi chamada com horários controlados. A
primeira rodada removeu dois textos, um por banco, e manteve os textos
exatamente no limite. A repetição com o mesmo horário removeu zero.
Avançar um milissegundo removeu os dois textos que haviam ficado no
limite. Os textos recentes, o catálogo de conversas e o registro de
outro dispositivo foram preservados. O terceiro banco conservou o
histórico até ser aberto com retenção ativada.
[Teste em SQLite temporário](../internal/engine/whatsapp_history_test.go).

## Sincronização inicial de textos recebidos

Em 9 de dezembro de 2026, `TestInitialTextHistorySync` injetou lotes
sintéticos `INITIAL_BOOTSTRAP` e `RECENT` no adaptador WhatsApp com SQLite
temporário. Após reabrir o banco, a consulta confirmou um texto privado,
um de grupo com remetente e horário conferidos, e 101 textos de uma
terceira conversa, gravados em mais de uma transação.

A repetição dos lotes preservou uma linha por mensagem e manteve o texto
que já havia sido gravado ao vivo. A prova confirmou a exclusão de textos
vencidos, mensagens próprias, mídias, edições, um texto em envelope
temporário e lotes fora do recorte. A importação exigiu as duas opções de
histórico ativadas.
O único webhook registrado foi o da mensagem recebida ao vivo usada como
controle. O teste usou eventos sintéticos em todo o fluxo do adaptador.
[Teste em SQLite temporário](../internal/engine/whatsapp_history_sync_test.go).

Na preparação da prova com lote real em 9 de dezembro de 2026, uma
instância isolada no Windows, derivada de `39f3ad4`, passou no teste
sintético com o diagnóstico de contagens. A API local confirmou a
sessão de teste em `STOPPED`, sem banco de credenciais e com zero lotes
observados. O pareamento ficou pendente porque nenhuma das contas de
teste tinha vaga em Aparelhos conectados. Os vínculos existentes foram
preservados.

### Prova com lotes reais

Depois que o operador liberou uma vaga na segunda conta de teste, a
instância isolada foi pareada e chegou a `WORKING`. O binário de prova
partiu do commit `39f3ad4` e acrescentou apenas contadores de diagnóstico.
A retenção de `168h` foi aplicada ao banco novo da prova.

| Tipo de lote | Lotes processados | Entradas recebidas | Textos elegíveis | Textos gravados |
| --- | ---: | ---: | ---: | ---: |
| `INITIAL_BOOTSTRAP` | 1 | 807 | 169 | 169 |
| `RECENT` | 12 | 56.539 | 6.854 | 6.686 |
| Total observado | 13 | 57.346 | 7.023 | 6.855 |

A deduplicação evitou 168 inserções. O SQLite mostrou 6.854 textos
anteriores ao início do pareamento, em 68 conversas. A API respondeu
`200` à consulta por período e devolveu um registro histórico com o
mesmo ID, remetente e horário do SQLite. O registro da prova contém
somente dados agregados. A sessão isolada permaneceu conectada.

## Reação a uma mensagem recebida

Em 9 de dezembro de 2026, os testes do OpenAPI com o adaptador simulado
confirmaram `204` para `👍` e para um emoji composto, `400` para grupo,
ID inválido, reação vazia, texto e dois emojis separados, `401` sem Bearer
e `409` para sessão parada. O teste do cliente Go chamou `SendReaction`.
No Windows passaram `go test -count=1 ./...`, `go test -race ./...` e a
compilação isolada de `./cmd/zylpher`.

Após renovar o QR, a instância isolada alcançou `WORKING` com a segunda
conta de teste. A primeira conta enviou um texto sintético na conversa
privada. A consulta ao histórico retornou `200` e confirmou a mensagem
recebida no SQLite da própria instância. Com o JID e o ID da mensagem,
`POST /sessions/{name}/messages/reaction` enviou `👍` e retornou `204`.
No celular da primeira conta, o operador confirmou o `👍` no balão do
texto original. A instância isolada e a sessão de histórico existente
continuaram `WORKING`.

Em 14 de dezembro de 2026, duas contas distintas acessaram o mesmo grupo
de teste de dois membros. Uma enviou um texto sintético e a outra recebeu
o ID, o JID do grupo e o autor no webhook assinado. A rota respondeu `204`
ao reagir com esses dados, `400` sem o autor e `401` sem Bearer. A sonda da
conta autora ficou sem evento durante a janela observada. Victor confirmou
o `👍` no balão da mensagem original pelo WhatsApp da conta autora.

Na prova de troca e remoção, Victor enviou um texto de teste no privado e
outro no grupo. O Zylpher recebeu os dois pelo webhook assinado e reagiu
pela outra conta. Em cada balão original, o WhatsApp Web mostrou `👍`,
depois `❤️` e por fim a mensagem sem reação. As seis chamadas retornaram
`204`. A ausência de `emoji` e o valor `null` retornaram `400` nos dois
cenários. As duas sessões estavam `WORKING` ao final da prova.

Na prova de entrada, uma conta reagiu pelo WhatsApp Web e o Zylpher
recebeu os eventos pela segunda conta. O receptor validou a assinatura HMAC
dos três `message.received` no privado e dos três no grupo. Confirmou o
remetente, a conversa e o ID da mensagem original em `reaction.message_id`.
Em cada conversa, o ID do evento mudou a cada reação e `reaction.emoji`
trouxe `👍`, depois `❤️` e por fim uma string vazia.

## Contexto de mensagens de texto

Em 14 de dezembro de 2026, duas contas confirmaram os cinco fluxos de texto.
O WhatsApp Web exibiu citações clicáveis no privado e no grupo, o rótulo
**Encaminhada**, a prévia textual com o destino esperado, a menção a um
participante e o marcador coletivo `@all`.

Na direção de volta, o receptor da primeira conta confirmou a assinatura de
seis eventos `message.received`. Os dois de resposta trouxeram a mensagem
citada no privado e no grupo. Os demais trouxeram a contagem de
encaminhamentos, a URL com título e descrição, o JID mencionado e
`mention_all: true`. A sonda da segunda conta também registrou a prévia e
as duas menções. As citações e o encaminhamento nessa direção foram
confirmados no WhatsApp Web. As duas sessões estavam `WORKING` ao fim
da rodada.

## Localização, cartões de contato, figurinhas e enquetes

Os testes de contrato cobriram localização no ponto zero, campos
obrigatórios e limites de coordenadas. Também conferiram envio de cartão,
rejeição de quebras de linha no nome, opções duplicadas, presença da
seleção no voto e retirada do voto com array vazio. O cliente Go exercitou
as quatro novas rotas JSON no servidor simulado.

O adaptador reconheceu localização fixa, vCard recebido, enquete e
figurinha WebP. Um teste criptografou o voto de um participante de grupo e
outro cliente o decifrou com a chave da mesma enquete. A seleção veio como
hash SHA-256 e a retirada voltou como array vazio. O teste de figurinha
conferiu um WebP de 512 × 512, rejeitou a versão truncada e verificou o tipo
WhatsApp montado para upload e recebimento.

No Windows passaram `go test -count=1 ./...`, `go test -race ./...`,
`go vet ./...` e o build da instância isolada.

Na prova real, a instância isolada foi pareada com a primeira conta. A
conversa privada foi conferida com a prova anterior do 👍. A listagem de
participantes confirmou que o grupo escolhido tinha apenas as mesmas duas
contas de teste. A API retornou `200` para os quatro formatos e para um voto
na opção B em cada destino. O operador confirmou os oito envios no
WhatsApp, quatro no privado e quatro no grupo. Pelo celular, votou na opção
A nas duas enquetes. O receptor confirmou um webhook assinado por enquete,
com o ID correspondente e o SHA-256 da opção A. O recebimento estruturado
de localização, contato, figurinha e criação de enquete foi exercitado nos
testes do adaptador. As sessões isolada, de reação e de histórico
continuaram `WORKING`.

### Recebimento real pelo webhook assinado

Em 9 de dezembro de 2026, a mesma instância isolada recebeu cinco eventos
`message.received` da segunda conta de teste. O receptor aceitou a
assinatura HMAC-SHA256 dos cinco eventos. Em uma sonda separada, devolveu
`204` para o corpo assinado e `401` quando o corpo foi alterado com a
mesma assinatura.

| Formato | Destino observado | Campos confirmados |
| --- | --- | --- |
| Localização fixa | Privado | `location` com o nome e as coordenadas do ponto sintético. |
| Cartão de contato | Privado | Um cartão em `contacts`, com nome e telefone de teste no vCard. |
| Figurinha WebP estática | Privado e grupo de teste | `media.kind=sticker` e `mime_type=image/webp`. O evento de grupo das 16h13min54s (Fortaleza) trouxe o `group_jid` esperado. Nos dois destinos o download retornou `200`, com bytes e SHA-256 iguais aos da figurinha original. |
| Criação de enquete | Grupo de teste | `poll` com a pergunta `ZYL-FMT`, opções `A` e `B` e `max_selections=0`. O `group_jid` e o remetente conferiram separadamente. |

O binário em execução foi reaproveitado da prova de envio, com base em
`41b59c7`. Os fontes do recebimento e da entrega por webhook no snapshot
usado para publicação conferiram com `447457f`. As sessões de formatos,
reações e histórico estavam `WORKING` antes e depois da prova.

## Localização ao vivo em sessão vinculada

Em 14/12/2026, uma conta iniciou no celular principal um compartilhamento
privado com posição simulada. A sonda da sessão vinculada estava `WORKING`
e observou um evento de localização ao vivo no início. A primeira janela
durou 210 segundos. Numa segunda janela de 210 segundos, a sessão seguiu
`WORKING` e não recebeu outro evento do tipo observado. A sonda contou tipos
de evento sem registrar coordenadas.

O menu de anexos do WhatsApp Web não ofereceu localização. No chat do
remetente, a mensagem apareceu como “Localização em tempo real indisponível”.
O documento técnico do WhatsApp descreve o envio e o recebimento do fluxo em
tempo real pelos aparelhos principais. A chegada de um evento no início não
comprova atualização de posição, expiração ou encerramento. A posição
simulada ficou fixa. As janelas também não confirmaram
expiração ou encerramento no celular enquanto a sonda estava ativa.
[WhatsApp Encryption Overview, versão 9, p. 22](https://codigocero.com/wp-content/uploads/2016/04/WhatsApp-Security-Whitepaper-64b.pdf#page=22)

## Quatro formatos no privado e em grupo

Em 14/12/2026, duas contas enviaram os quatro formatos em ambos os sentidos,
no privado e no grupo de teste de dois participantes. A API retornou HTTP 200
em 16 envios. Cada conta confirmou os IDs recebidos pelo `message.received`
com HMAC-SHA256 válido.

| Formato | Evidência nas duas contas |
| --- | --- |
| Múltiplos contatos | Uma mensagem por destino com dois cartões vCard na ordem enviada. No privado, o WhatsApp Web ofereceu “Ver todos”. |
| Figurinha WebP animada | Webhook com `media.animated: true`. Os bytes baixados e o SHA-256 conferiram com o WebP original. A figurinha apareceu no WhatsApp Web. |
| GIF nativo | Webhook com `media.gif: true` e a legenda. Os bytes e o SHA-256 conferiram com o MP4 enviado. O comando “Reproduzir GIF” iniciou a reprodução no privado. |
| Vídeo circular | Webhook com `video_note.duration_seconds: 2`. O WhatsApp Web apresentou “Recado de vídeo” e reproduziu o vídeo recebido no privado e no grupo. |

## Criação de figurinhas, pacotes e visualização única

Prova de 14/12/2026 com duas contas, no privado e no grupo de teste.

| Fluxo | Resultado |
| --- | --- |
| Criar figurinha | PNG e JPEG viraram WebP estáticos pela rota de mídia. Os quatro envios retornaram 200 e chegaram pelo webhook assinado. O SHA-256 conferiu no download. |
| Receber pacote | Os webhooks assinados trouxeram nome e três itens em cada destino, inclusive após encaminhamento pelo WhatsApp Web. |
| Enviar pacote nativo | A rota final `kind=sticker_pack` retornou 200. O destinatário recebeu dois webhooks com os três nomes de arquivo esperados e abriu os três itens no WhatsApp Web nos dois destinos. Na prova inicial, o operador confirmou a adição do pacote encaminhado à coleção no celular. |
| Transcrição de voz | Uma conta recebeu duas notas em português, antes e depois da ativação da função, sem gerar transcrição. No sentido inverso, o operador obteve uma transcrição no celular, e a sessão vinculada registrou a nota de voz com texto vazio. A transcrição local segue no item 8. [Como o WhatsApp gera transcrições](https://blog.whatsapp.com/introducing-voice-message-transcripts?lang=en) |
| Mídia de visualização única | Foto e vídeo em cada destino geraram quatro eventos assinados com `view_once: true`. O download retornou 404 em todos os casos. O WhatsApp Web indicou abertura apenas no celular. As duas imagens comuns usadas como controle continuaram baixáveis, com bytes idênticos aos enviados. |

## Lote do item 6

Em 14/12/2026 o lote local partiu de `ed87705`. As provas usaram duas contas autorizadas, uma conversa privada e um grupo com os mesmos dois participantes. As instâncias trabalharam com cópias isoladas dos vínculos. As mensagens e os arquivos de teste eram sintéticos. Os webhooks foram validados por HMAC-SHA256 sobre o corpo bruto. A revogação de Status foi observada diretamente no adaptador. As sessões terminaram em `WORKING` antes de parar as cópias. Em algumas execuções o receptor Python registrou uma conexão reiniciada pelo cliente durante o desligamento, após a conferência dos eventos.

### Enquetes comuns e apuração

**Concluído.** A criação chegou nos dois destinos. Em cada um, dois eleitores votaram na primeira opção, o segundo mudou para a outra opção e depois retirou o voto. Os oito eventos assinados conferiram com o ID da enquete e os hashes das escolhas. As leituras da apuração devolveram, em ordem, `[1,0]`, `[2,0]`, `[1,1]` e `[1,0]`, com 1, 2, 2 e 1 eleitores. O WhatsApp Web também mostrou o resultado final da enquete privada.

O corte local foi imediato no privado. No grupo a consulta passou de aberta para encerrada após o prazo de três segundos. A sessão continua livre para votar no WhatsApp. Com histórico ativo, o SQLite guarda a última seleção por eleitor identificado por hash no escopo da enquete. A consulta expõe totais. A retenção segue a idade da enquete. Os testes cobrem reabertura, duplicatas, troca, retirada, voto atrasado anterior ao corte, limite exato e voto posterior. Na ausência de relógio confiável do remetente usa-se o horário do evento. Votos sem criação conhecida aguardam em memória por até 30 segundos, no máximo 256 pendências por sessão. Uma reinicialização ou o fim dessa janela descarta a pendência para não persistir votos de uma possível enquete temporária.

**Restrito.** A [Meta descreve edição, privacidade e fechamento](https://about.fb.com/news/2026/08/were-upgrading-your-whatsapp-group-chats/). O editor Web observado só ofereceu a escolha de múltiplas respostas. Uma sonda separada entregou os campos de ocultação de nomes e adição de opções ao segundo vínculo, mas o Web permaneceu em “Aguardando mensagem”. Isso comprova transporte dos campos e deixa o efeito no aplicativo sem confirmação. A API rejeita opções de criação sem suporte. Preserva os campos nativos quando recebidos e trata alterações decifráveis. Os testes locais cobrem a atualização do resultado e a proteção dos votos com identidade oculta ou privacidade desconhecida. Esses votos não geram eventos individuais. Sem histórico, a sessão reconhece em memória até 4.096 enquetes públicas. Edição, encerramento imediato ou agendado, anonimato e adição de opções pelo remetente no WhatsApp permanecem fora da API.

**Duas escolhas por eleitor.** Em uma única enquete comum no grupo, o webhook de criação confirmou o autor, as três opções e `max_selections=2`. Um eleitor marcou as duas primeiras opções. O webhook trouxe os dois hashes esperados e a consulta retornou `[1,1,0]` com um eleitor.

**Voto depois do fechamento local.** Só a conta criadora encerrou a apuração. O mesmo eleitor mudou a seleção para a terceira opção. O horário do segundo voto assinado ficou pelo menos dois segundos após o corte. A resposta completa da consulta fechada permaneceu idêntica, com `[1,1,0]`. A consulta ainda aberta da outra conta mostrou `[0,0,1]`. Ambas contaram um eleitor. O WhatsApp continuou aceitando votos.

**Limite observado no Web.** Na conta que votou pelo Zylpher às 13h56, o cartão oferecia múltipla escolha e mostrava zero votos nas três opções, mesmo após reabrir a conversa e recarregar o Web. O botão de consulta dos votos ficou desabilitado. Em um controle com papéis invertidos, a criação chegou assinada à destinatária e o Web da autora exibiu “Aguardando mensagem”. Nenhum voto foi enviado nesse controle.

**Controle com criação nativa.** Às 14h12, no horário de Fortaleza, a autora criou uma enquete de três opções no Web com várias respostas habilitadas. A destinatária recebeu a criação assinada com `max_selections=0`. Um voto pela API nas duas primeiras opções gerou `[1,1,0]` com um eleitor na sessão votante. A sessão vinculada da autora recebeu o voto por webhook assinado com o ID da enquete e os dois hashes esperados. O cartão do Web da autora continuou em `[0,0,0]` com “Mostrar votos” desabilitado. A divergência ficou restrita ao que foi observado no grupo com cópias isoladas dos vínculos. A prova não determinou a causa nem o placar no celular.

**Privacidade após edição.** Um teste local reproduziu a liberação indevida do evento individual quando uma edição do autor não pôde ser decifrada. A correção preserva a contagem encerrada e bloqueia a identificação do eleitor mesmo após reabrir o banco. Sem histórico, repetir a criação pública não desfaz uma restrição ainda em memória. O teste usa uma edição sintética e não comprova edição nativa no aplicativo.

### Mídia, álbuns e envio protegido

| Fluxo | Resultado no canal vinculado |
| --- | --- |
| Visualização única | JPEG, MP4 e voz OGG Opus no privado e no grupo. Seis envios aceitos, seis eventos assinados apenas com metadados, seis downloads com 404. O Web indicou abertura no celular. A proteção de entrada anterior continua coberta. |
| Álbum | Cada destino recebeu o evento de abertura e três itens com o mesmo ID de álbum, índices 0, 1 e 2, legendas e SHA-256 conferidos. O Web agrupou duas fotos e um vídeo de dois segundos. O JPEG tinha 1920 × 1080 e o PNG 420 × 240. O MP4 comum chegou sem dimensões. Metadados ausentes são omitidos. |
| JPEG HD | A sonda privada e a rota final no grupo entregaram uma prévia 640 × 360 e o original 1920 × 1080 com a associação nativa `hd_parent_id`. Os quatro eventos assinados, as legendas e os hashes conferiram. No privado o Web exibiu um único balão sem selo visível. Não se garante o selo. |
| MP4 HD | O envio pelo contrato final no grupo retornou 200 e `sent`. Dois eventos assinados confirmaram a prévia SD de 640 × 360 e o original de 1280 × 720 com `hd_parent_id`, legenda e hashes. A inspeção dos dois arquivos confirmou as dimensões e dois segundos de duração em cada um. O Web mostrou um único vídeo de 0:02. O selo não foi comprovado. |
| Falha parcial | Testes locais interrompem o álbum após a abertura ou um item, e o par HD após a prévia. `partial` identifica a parte confirmada e evita sugerir reenvio integral. Uma falha antes da abertura ou da prévia retorna erro. |

**Limites por canal.** A API vinculada aplica `ZYLPHER_MEDIA_MAX_BYTES` de 1 byte a 100 MiB, com 16 MiB por padrão. Para álbum de 2 a 10 itens o limite vale para a soma, com margem de 64 KiB no corpo multipart. Para JPEG HD aplica-se também teto de 16 MiB, lado maior de 1280 a 4096 px e menor de pelo menos 720 px. MP4 HD tem o mesmo teto em bytes e requer H.264 em uma trilha de 1280 × 720 sem áudio, contêiner isom com faststart, até 10 segundos e 300 quadros. O FFmpeg local com libx264 gera apenas a prévia. Os testes recusam formato inválido, duração excedida e trilha de áudio, e verificam a indisponibilidade do conversor. Permanecem as regras específicas de figurinhas e pacotes. Os testes exercitam o limite configurado e um byte a mais. São limites locais, sujeitos a rejeição adicional pelo WhatsApp. Na data deste lote, a Cloud ainda não tinha rota de mídia. Desde a v1.4.0, a sessão Cloud aceita imagem, documento, áudio, vídeo e figurinha pela rota de envio de mídia. O [item 3](cloud-entrada.md) exige prova própria de ida e volta.

### Mensagens temporárias e armazenamento

**Concluído.** A API ajustou o prazo para 24 horas e o restaurou em conversa privada e no grupo. No grupo, as duas contas confirmaram o prazo nas consultas. O texto não apareceu no histórico e o download da imagem retornou 404. O Web marcou as mensagens como temporárias. Os dois vínculos confirmaram o retorno a zero.

Na primeira prova privada, o texto sintético de retorno chegou sem marca de expiração e entrou no histórico da instância descartável. O teste reproduziu a falha. O recebimento passou a consultar também o prazo ativo da conversa antes de processar conteúdo. A prova corrigida confirmou a ativação nos dois vínculos antes dos envios. Nos dois sentidos o webhook trouxe apenas metadados com `disappearing` e `expires_at`. Nenhum dos dois textos foi gravado. O prazo voltou a zero nas duas sessões, o Web registrou a desativação e o controle comum voltou ao histórico.

Os testes exercitam reinício, atraso de uma configuração antiga, grupo sem configuração local, sincronização sem histórico ativo, citação protegida e descarte de mensagem já vencida. A fila foi reaberta e o receptor respondeu 503 na primeira entrega. A nova tentativa manteve o evento sem legenda ou arquivo. A proteção cobre o histórico, a apuração, os anexos e o corpo que o Zylpher grava na fila. O catálogo de conversas e os dados de protocolo do dispositivo continuam existindo. Não há limpeza retroativa de conteúdo anterior à atualização.

**Restrito.** No grupo sem registro local, a primeira mensagem comum exige consultar o WhatsApp. Falha da consulta interrompe o envio. Em conversas individuais, o vínculo aprende o prazo pelo controle, sincronização ou mensagem temporária. Sem duração conhecida após evidência de proteção, o envio retorna 409. Sem qualquer indício, preserva o envio comum e emite aviso local uma vez por instância. Para exigir expiração em uma conversa individual já existente, configure o prazo antes de enviar. [Durações nativas](https://about.fb.com/news/2021/12/whatsapp-default-disappearing-messages-multiple-durations/).

**Pendente na virada de 24 horas.** A prova sintética confirmou o descarte local. Na conferência de 28/12, as temporárias da rodada corrigida já não apareciam no WhatsApp Web. Permaneceram os controles privados e um texto da primeira tentativa. Falta [observar os dois aparelhos antes e depois do vencimento](provas/aparelhos.md#virada-de-24-horas).

### Status no vínculo

**Concluído.** As duas contas consultaram a lista e o resumo de audiência com HTTP 200. No WhatsApp Web da conta autora, o editor permitiu selecionar apenas a outra conta. O compartilhamento com Story estava desligado. Foram publicados pelo cliente oficial um texto sintético e a foto encaminhada do grupo de teste, cada um com um contato incluído. A segunda sessão entregou dois eventos `status.received` assinados sem texto ou legenda. A consulta autenticada retornou o texto e a legenda corretos, com intervalo de 24 horas. As duas visualizações, a resposta e a reação pela API retornaram 204. O download do arquivo do Status retornou 404. A autora recebeu resposta e reação privadas assinadas, com referência ao Status na reação. O editor voltou à seleção original “Meus contatos”, confirmada após fechar e reabrir. A lista da API retrata a configuração lida do canal e não comprova a audiência de uma publicação específica.

O Status fica em memória por sessão, com até 256 registros. A consulta usa `no-store` e não confirma leitura. A aplicação aceita ações somente para o ID e autor observados enquanto o Status estiver válido. Testes automatizados cobrem mídia sem download, privacidade da legenda, autor incorreto, duplicação, revogação, expiração e saída da conta. Reiniciar descarta a lista. O prazo local é o menor entre 24 horas a partir do envio e uma duração positiva menor recebida no protocolo. [Recursos de Status descritos pela Meta](https://about.fb.com/news/2023/02/new-whatsapp-status-features/).

**Restrito.** A versão `189ca997a8a8` do whatsmeow [resolve os destinatários ao enviar](https://github.com/tulir/whatsmeow/blob/189ca997a8a8/broadcast.go#L47-L104), inclusive com a possibilidade de usar os contatos, e [não fixa uma lista no pedido de envio](https://github.com/tulir/whatsmeow/blob/189ca997a8a8/send.go#L146-L165). O Zylpher não expõe publicação de texto ou mídia nem alteração de audiência por esse caminho. O editor Web de texto não exibiu ação de menção. A configuração de compartilhamento com outros aplicativos remeteu à Conta Meta no celular. Nenhum compartilhamento externo foi feito.

**Recibos confirmados no WhatsApp.** Em 14/12, a conta autora abriu separadamente as listas de visualizações do texto das 12h33 e da foto das 13h16, no horário de Fortaleza. Cada publicação mostrava uma única visualização pela conta destinatária autorizada. Com o vínculo receptor reiniciado, `GET /sessions/{name}/statuses` retornou 200 sem os dois itens de teste ainda disponíveis na conta autora. Isso confirma que a lista é volátil.

**Revogação confirmada no canal.** No WhatsApp Web a autora apagou somente a foto das 13h16. O texto das 12h33 permaneceu como única publicação. Os dois vínculos observaram o evento de protocolo `REVOKE` com o mesmo ID de destino. A destinatária identificou a autora e registrou o marcador que impede a reapresentação da foto. A observação usou instrumentação local sem registrar o ID em claro. Não há webhook de revogação de Status.

**Remoção da lista.** Na prova real a lista da destinatária já estava vazia após o reinício. A transição de dois itens para um foi verificada em `TestStatusUpdates` com eventos sintéticos na mesma sessão. O teste mantém o texto, rejeita visualização, resposta e reação à foto revogada, impede que a repetição do evento restaure a foto e retira o texto ao atingir 24 horas no relógio do teste.

**Pendente na virada de 24 horas.** O texto já não aparecia no WhatsApp Web em 28/12. A conferência tardia não estabelece o instante da expiração. A foto revogada ficou fora dessa prova. O [roteiro de observação](provas/aparelhos.md#virada-de-24-horas) exige manter o vínculo receptor sem reinício nessa janela.

### Validações do lote

No lote do item 6, o contrato e o cliente Go cobriam 47 operações. A verificação preservou os 38 pares de método e caminho de `ed87705` com os respectivos identificadores. O teste do cliente exercita as nove operações adicionais contra a API local, incluindo os erros esperados para histórico desativado e Status ausente. As validações no Windows incluem `go generate ./client`, `go test -count=1 -p 2 ./...`, `go test -race -count=1 -p 2 ./...`, `go vet ./...`, `go build ./cmd/...` e `git diff --check`. A prova da Cloud ficou separada.

## Paridade funcional e gratuidade

A meta do Zylpher é cobrir os fluxos equivalentes das versões de referência
do WAHA e da Evolution API, com implementação própria, auto-hospedagem e
sem assinatura, taxa por mensagem ou plano de recursos cobrados pelo
Zylpher. O repositório adota a [Apache-2.0](../LICENSE).

O WAHA tornou públicos os recursos anteriormente incluídos no Plus a
partir da versão 2026.6.1. A Evolution API publica condições adicionais
na licença do seu repositório. A Cloud API segue as tarifas da Meta, e
o custo da infraestrutura depende de onde o operador hospeda o serviço.
[WAHA Community](https://waha.devlike.pro/blog/waha-2026-6/) ·
[Licença da Evolution API 2.3.8](https://github.com/evolution-foundation/evolution-api/blob/2.3.8/LICENSE) ·
[Preços da Plataforma do WhatsApp Business](https://whatsappbusiness.com/products/platform-pricing/)

O comparativo de envios está encerrado para esta rodada. O grupo de teste
confirmou a adição e remoção de participantes e a consulta e revogação de
convites. As operações de entrada e aprovação acrescentadas na v1.4.0
ainda exigem confirmação entre aparelhos. A entrega pela Cloud API e a
desvinculação em conta descartável seguem os critérios do roadmap.
