# Cobertura dos testes e paridade funcional

O inventário reúne as operações do OpenAPI e registra as implementações locais.
A matriz mostra o que está construído e como verificar cada operação. Uma prova funcional confirma o efeito esperado.
Um benchmark comparativo acrescenta as latências dos três motores com carga
equivalente. [Contrato OpenAPI](../openapi.json) · [Medições](desempenho.md)

## Inventário do que já está construído

| Área | Operações do OpenAPI | Situação e prova a registrar |
| --- | --- | --- |
| Observabilidade | `getHealth`, `getMetrics` | Publicadas. [Sondas medidas no Zylpher pareado](benchmarks/2026-12-07-health-metrics-wsl2.json), com autenticação e formato Prometheus verificados. Medir os contadores com tráfego em uma instância com webhooks configurados e comparar sondas que chequem os mesmos componentes. |
| Sessões | `listSessions`, `getSession`, `createSession`, `startSession`, `getSessionQR`, `stopSession`, `logoutSession`, `deleteSession` | Publicadas. Listagem medida nos três motores com [instâncias vazias](benchmarks/2026-12-07-sessions-wsl2.json) e [uma sessão pareada](benchmarks/2026-12-07-sessions-paired-wsl2.json). [Consulta individual do estado](benchmarks/2026-12-07-session-status-wsl2.json) medida com os três vínculos ativos. [Criação, início, QR e exclusão](benchmarks/2026-12-07-session-qr-wsl2.json) confirmados em sessões novas, com parada no Zylpher e no WAHA. Restam as medidas da leitura humana, da sessão pronta e da desvinculação em contas descartáveis. |
| Diretório e conversas | `listContacts`, `checkNumber`, `listChats` | Publicadas. [Cadastro do próprio número de teste](benchmarks/2026-12-07-number-check-wsl2.json) medido nos três motores. [Leitura de 409 contatos e três conversas em comum](benchmarks/2026-12-08-contacts-chats-wsl2.json) medida nos três, com carga controlada em uma Evolution API descartável. |
| Estado da conversa | `markRead`, `sendChatPresence`, `setChatArchived` | Publicadas. [Recibo do Zylpher confirmado no celular, respostas de presença nos três motores e resultado de arquivamento por motor](benchmarks/2026-12-07-direct-chat-state-wsl2.json). Restam recibos com mensagens distintas por motor, observação do indicador no celular e observação independente do arquivamento pela Evolution API. |
| Grupos | `listGroups`, `createGroup`, `getGroup`, `listGroupParticipants`, `setGroupAdmin`, `addGroupParticipant`, `removeGroupParticipant`, `getGroupInviteLink`, `revokeGroupInviteLink` | Publicadas. [Provas do item 4](#provas-do-item-4-grupos). |
| Mensagens | `sendText`, `sendMedia`, `editText`, `revokeMessage` | Publicadas. Uma mensagem de [texto](benchmarks/2026-12-07-group-text-wsl2.json) e uma [imagem](benchmarks/2026-12-07-group-image-wsl2.json) de cada motor confirmadas no celular de teste. [Três edições e revogações](benchmarks/2026-12-07-direct-messages-wsl2.json) confirmadas no celular em conversa individual. Medir a entrega e a chegada do webhook e exercitar os demais tipos de mídia. |
| Reações | `sendReaction` | Implementada localmente. Um `👍` em texto recebido em conversa individual foi confirmado no WhatsApp. [Prova do item 6](#reação-a-uma-mensagem-recebida). |
| Localização, cartões de contato, figurinhas e enquetes | `sendLocation`, `sendContact`, `sendMedia` (`kind=sticker`), `sendPoll`, `sendPollVote` | Publicadas. Envios e votos validados em privado e grupo. O webhook assinado recebeu localização e cartão no privado, criação de enquete no grupo e figurinha nos dois destinos. [Prova do item 6](#recebimento-real-pelo-webhook-assinado). |
| Anexos recebidos | `downloadMedia`, `deleteMedia` | Publicadas. [Download, SHA-256 e exclusão](benchmarks/2026-12-07-webhook-zylpher-wsl2.json) confirmados no Zylpher para documento e JPEG. Para comparar os motores, exercitar o mesmo fluxo de armazenamento, download e remoção local, quando disponível. |
| Canal oficial | `sendHelloWorld` | Implementada localmente. A entrega continua pendente na prova registrada. Medir em uma rodada própria com a Cloud API. |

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

Depois de medir o que existe, cruzar os fluxos do WAHA GOWS e da Evolution
API Baileys com este inventário. Registrar separadamente as capacidades de
outros motores, integrações e da Cloud API. Cada lacuna que entrar no
roadmap deve ter um fluxo de uso definido e uma prova de aceite.
