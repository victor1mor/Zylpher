# Desempenho do Zylpher, WAHA e Evolution API

## Comparação real de sessões vazias

Em 7 de dezembro de 2026, os três serviços rodaram em contêineres Linux
amd64 no mesmo Ubuntu 24.04.5 LTS sob WSL 2, com Intel Core Ultra 7 155U
e 14 CPUs lógicas. O ambiente usou Docker 29.9.3, armazenamento ext4 com
overlay2 e portas publicadas em loopback. A Evolution API usou
PostgreSQL 15.18 e Redis 7.4.8. Antes da medição, as três APIs retornaram
HTTP 200 com zero sessões e exigiram autenticação.

| Motor | Versão | Requisições | p50 (ms) | p95 (ms) | p99 (ms) |
| --- | --- | ---: | ---: | ---: | ---: |
| Zylpher | `e506263` | 2.700 | 0,4127 | 0,6770 | 0,7970 |
| WAHA GOWS CORE | `2026.11.1` | 2.700 | 2,6732 | 4,5023 | 6,0857 |
| Evolution API Baileys | `2.3.8` | 2.700 | 6,2979 | 9,3168 | 12,5920 |

Cada coluna mostra a mediana do percentil em três execuções de 900
requisições, com o primeiro motor alternado entre execuções. O p95 do
Zylpher ficou **85,0% abaixo do WAHA GOWS** e **92,7% abaixo da Evolution
API** neste cenário. O Zylpher teve o menor p95 nas três execuções.
A listagem com grupos reais e os tempos de entrega de mensagens seguem
como medições separadas.
[Saídas das execuções e digests das imagens](benchmarks/2026-12-07-sessions-wsl2.json)

## Comparação com uma sessão pareada

O mesmo ambiente executou mais três séries de 900 chamadas por motor,
com uma sessão de teste ativa em cada um. O script conferiu o nome da
sessão e os estados `WORKING` no Zylpher e no WAHA e `open` na Evolution
API em cada resposta.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 2.700 | 0,4110 | 0,6413 | 0,7585 | 132 |
| WAHA GOWS `2026.11.1` | 2.700 | 3,2791 | 5,0057 | 7,3578 | 429 |
| Evolution API Baileys `2.3.8` | 2.700 | 9,3082 | 12,2794 | 15,1097 | 931 |

O p95 mediano do Zylpher foi **87,2% menor que o do WAHA** e **94,8% menor
que o da Evolution API**. A medição inclui os corpos completos do endpoint de
cada motor, que retornam quantidades diferentes de metadados.
[Dados das três execuções](benchmarks/2026-12-07-sessions-paired-wsl2.json)

Na checagem de carga das outras listagens, Zylpher, WAHA e Evolution API
retornaram 407, 407 e 1 contatos e 0, 2 e 3 conversas, respectivamente.
As contagens registram o que cada integração havia sincronizado ou
observado naquele momento.

Depois dos envios de teste, as três APIs retornaram HTTP 200 e incluíram
o contato, a conversa individual e o grupo usados nas provas. As listas
tinham 409, 409 e 3 contatos e 3, 3 e 5 conversas no Zylpher, WAHA e
Evolution API, respectivamente. As contagens motivaram a
[rodada com catálogos equivalentes](#contatos-e-conversas-com-carga-equivalente).

## Consulta do estado de uma sessão ativa

No mesmo ambiente, três séries de 900 chamadas autenticadas por motor
consultaram uma única sessão pelo nome. Cada resposta retornou HTTP 200,
o nome esperado e o estado ativo (`WORKING` ou `open`). Os três
pareamentos continuaram ativos ao final da medição.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 2.700 | 0,3690 | 0,6339 | 0,7530 | 130 |
| WAHA GOWS `2026.11.1` | 2.700 | 2,9396 | 5,1919 | 6,7201 | 530 |
| Evolution API Baileys `2.3.8` | 2.700 | 4,5054 | 6,7966 | 9,5142 | 54 |

Cada percentil é a mediana das três séries. O Zylpher teve p95
**87,8% menor que o WAHA** e **90,7% menor que a Evolution API**.
A medição inclui os metadados adicionais retornados por cada API.
[Dados das três execuções](benchmarks/2026-12-07-session-status-wsl2.json)

## Preparação de sessão descartável até o QR

A prova usou contêineres novos e uma rede Docker própria no mesmo host,
com as mesmas versões. O tempo até o QR começou antes de criar a sessão
e terminou ao validar o PNG. Entre consultas, a espera foi de 250 ms
quando o QR ainda estava indisponível. O Zylpher entregou o código
textual, renderizado localmente. O WAHA e a Evolution API entregaram PNG
binário e em Base64, respectivamente.

| Motor | Criação (ms) | Resposta de início (ms) | Até o QR (ms) | Parada (ms) | Exclusão (ms) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 2,6 | 513,8 | 1.048,8 | 344,1 | 1,8 |
| WAHA GOWS `2026.11.1` | 47,7 | 563,3 | 1.155,2 | 345,9 | 8,1 |
| Evolution API Baileys `2.3.8` | 63,8 | incluída na consulta | 2.299,4 | — | 85,2 |

O Zylpher e o WAHA confirmaram `STOPPED` após uma chamada própria de
parada. A Evolution API seguiu da consulta do QR para a exclusão. A
listagem ficou vazia nos três contêineres descartáveis. Cada motor teve
uma amostra e os QRs ficaram sem leitura. As três sessões originais
continuaram pareadas.
[Dados por etapa](benchmarks/2026-12-07-session-qr-wsl2.json) ·
[Sessões do WAHA](https://waha.devlike.pro/docs/how-to/sessions/) ·
[Conexão na Evolution API](https://doc.evolution-api.com/v2/api-reference/instance-controller/instance-connect)

## Consulta de cadastro de um número

Os três motores confirmaram o cadastro da própria conta pareada de
teste em todas as respostas. Foram três rodadas de dez medições por
motor, com uma chamada de aquecimento por rodada e intervalo de 500 ms.
O número e os identificadores pessoais foram omitidos do registro.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 30 | 93,2546 | 94,4429 | 97,8578 | 20 |
| WAHA GOWS `2026.11.1` | 30 | 96,7162 | 99,4143 | 99,6423 | 76 |
| Evolution API Baileys `2.3.8` | 30 | 9,5330 | 12,7193 | 15,1730 | 77 |

A Evolution API teve o menor p95 neste cenário de consultas repetidas
ao mesmo número conhecido. A prova inclui os corpos completos das APIs.
[Dados por rodada](benchmarks/2026-12-07-number-check-wsl2.json) ·
[Consulta de contatos no WAHA](https://waha.devlike.pro/docs/how-to/contacts/) ·
[Consulta de números na Evolution API](https://skmtc.dev/evolution-foundation/apis/evolution-api-3/docs/chat/whatsappNumbers/%3Ainstance/post)

## Contatos e conversas com carga equivalente

Em 8 de dezembro, cada motor respondeu a 120 requisições por operação,
em três rodadas de 40 com cinco chamadas de aquecimento por motor em
cada rodada. O script conferiu os identificadores e a quantidade de
registros em toda resposta antes de aceitar a amostra. O tempo vai do
pedido HTTP até a leitura completa do corpo.

Zylpher e WAHA já continham os mesmos 409 identificadores de contato.
A Evolution API ativa tinha sete registros. A consulta da Evolution
usou um catálogo descartável em memória com os mesmos identificadores,
nomes sintéticos e uma mensagem de teste por conversa. O teste mede a
leitura após a preparação dos catálogos.

Nas conversas, as APIs devolveram as mesmas duas conversas individuais
e um grupo. O Zylpher retornou quatro linhas porque a segunda conta
aparece com o JID de telefone e o LID. O WAHA usou a rota de visão geral
filtrada pelos três identificadores, e a Evolution retornou três linhas
da sua base de teste. Cada rota devolveu os seus metadados completos.

| Operação | Motor | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | --- | ---: | ---: | ---: | ---: |
| Contatos | Zylpher | 2,8490 | 4,3998 | 5,5316 | 24.582 |
| Contatos | WAHA GOWS | 11,2974 | 20,7768 | 44,1807 | 25.862 |
| Contatos | Evolution API | 21,1607 | 27,6908 | 36,9141 | 118.494 |
| Conversas | Zylpher | 0,7447 | 1,2179 | 1,4764 | 297 |
| Conversas | WAHA GOWS | 16,4245 | 20,6438 | 32,4493 | 16.949 |
| Conversas | Evolution API | 9,7833 | 15,3457 | 21,6231 | 2.025 |

Os cinco pareamentos permaneceram ativos. A base temporária da
Evolution API foi descartada depois da coleta.
[Dados por rodada, versões e rotas](benchmarks/2026-12-08-contacts-chats-wsl2.json)

## Comparação com um grupo real

Os três motores retornaram o mesmo JID e nome do grupo de teste em
Ubuntu/WSL 2, com a conta pareada. Uma execução alternou a ordem dos
motores em três rodadas de dez medições por motor, com dois aquecimentos
por rodada e um segundo de pausa entre chamadas.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 30 | 98,6810 | 107,3959 | 112,5283 | 51 |
| WAHA GOWS `2026.11.1` | 30 | 4,6426 | 28,0099 | 48,4860 | 861 |
| Evolution API Baileys `2.3.8` | 30 | 550,8692 | 603,4853 | 610,1508 | 273 |

O WAHA teve o menor p95, 28,010 ms. O Zylpher ficou em segundo, com
p95 82,2% menor que o da Evolution API. Nesta amostra o p99 é o maior
valor observado. O Zylpher consulta o WhatsApp a cada listagem,
o WAHA GOWS pode manter os grupos em armazenamento local e a Evolution API
consulta também a foto dos grupos. A prova mede a latência dos endpoints
públicos com estas configurações. Uma rodada controlada de cache e consulta
remota pode isolar o custo de cada estratégia.
[Dados da execução](benchmarks/2026-12-07-groups-wsl2.json) ·
[Consulta do Zylpher](../internal/engine/whatsapp.go) ·
[Armazenamento do WAHA GOWS](https://waha.devlike.pro/docs/how-to/sessions/) ·
[Consulta da Evolution API](https://github.com/evolution-foundation/evolution-api/blob/2.3.8/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts)

## Consulta individual de um grupo

Três rodadas de dez medições autenticadas por motor consultaram o mesmo
grupo pelo identificador, após duas chamadas de aquecimento por rodada.
Cada resposta confirmou o JID, o nome e dois participantes. O Zylpher
rodou o binário da cópia de trabalho na instância isolada com webhooks
configurados. Os outros motores usaram as mesmas versões da listagem.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher local | 30 | 165,7714 | 167,0068 | 167,5901 | 100 |
| WAHA GOWS `2026.11.1` | 30 | 4,8785 | 6,2171 | 6,5072 | 1.342 |
| Evolution API Baileys `2.3.8` | 30 | 521,2725 | 550,7735 | 569,5081 | 467 |

O WAHA teve o menor p95. O p95 do Zylpher foi 69,7% menor que o da
Evolution API. Os tempos incluem as respostas completas de cada API,
com quantidades diferentes de metadados.
[Dados por rodada e versões](benchmarks/2026-12-07-group-detail-wsl2.json)

## Prova de criação de grupos

Em 8 de dezembro, cada motor criou um grupo descartável. A mesma conta
criou os três grupos, com a mesma segunda conta como participante
inicial. As APIs retornaram HTTP 201 e um JID de grupo. O WAHA isolado
confirmou o grupo na listagem da segunda conta e as duas identidades no
detalhe. Os cinco pareamentos continuaram ativos.

| Motor | Resposta HTTP (ms) | Até observar na segunda conta (ms) |
| --- | ---: | ---: |
| Zylpher `e506263` | 874,27 | 2.196,21 |
| WAHA GOWS `2026.11.1` | 1.362,72 | 1.505,50 |
| Evolution API Baileys `2.3.8` | 1.000,66 | 1.108,56 |

O segundo tempo começa junto com o pedido de criação. Após a resposta
da API, a prova consulta a listagem da segunda conta em uma sessão
independente, com intervalo de um segundo quando precisa consultar de
novo. É o tempo até a primeira observação pela listagem. A prova
registra uma criação por motor.
[Dados da prova de criação](benchmarks/2026-12-08-group-create-wsl2.json)

## Prova de envio de texto ao grupo

Uma mensagem de teste por motor foi enviada ao mesmo grupo, com os três
pareamentos ativos. A medição termina na leitura da resposta HTTP.

| Motor | HTTP | Tempo de resposta (ms) | ID retornado |
| --- | ---: | ---: | --- |
| Zylpher `e506263` | 200 | 781,0 | Sim |
| WAHA GOWS `2026.11.1` | 201 | 454,8 | Sim |
| Evolution API Baileys `2.3.8` | 201 | 1.098,7 | Sim |

As três mensagens apareceram no histórico do grupo consultado pelo WAHA,
e o operador confirmou as três no celular de teste. A prova tem uma
amostra por motor, com tempo de resposta HTTP e confirmação funcional
no destino. O tempo até a entrega permanece sem medição.
[Dados dos três envios](benchmarks/2026-12-07-group-text-wsl2.json)

## Prova de envio de imagem ao grupo

Cada motor enviou uma cópia do mesmo PNG sintético de 616 bytes, com
256 × 192 pixels e legenda identificando o motor. O Zylpher recebeu o
arquivo no corpo da requisição. O WAHA e a Evolution API receberam os
mesmos bytes em Base64 dentro do JSON.

| Motor | HTTP | Tempo de resposta (ms) | ID retornado |
| --- | ---: | ---: | --- |
| Zylpher `e506263` | 200 | 554,5 | Sim |
| WAHA GOWS `2026.11.1` | 201 | 640,1 | Sim |
| Evolution API Baileys `2.3.8` | 201 | 1.593,4 | Sim |

O histórico do grupo mostrou as três mensagens como imagens. O operador
confirmou que as três abriram no celular. Os tempos são de uma resposta
HTTP por motor. O tempo até abrir a imagem no aparelho permanece sem medição.
[Dados dos três envios](benchmarks/2026-12-07-group-image-wsl2.json) ·
[Envio de imagem no WAHA](https://waha.devlike.pro/docs/how-to/send-messages/) ·
[Envio de mídia na Evolution API](https://doc.evolution-api.com/v2/api-reference/message-controller/send-media)

## Prova de edição e revogação em conversa individual

Cada motor enviou um texto de teste para a única outra conta do
grupo. O operador viu a edição das três mensagens no celular. Em seguida,
os motores revogaram as mesmas mensagens, e o operador confirmou o
efeito nas três.

| Motor | Envio, HTTP / ms | Edição, HTTP / ms | Revogação, HTTP / ms |
| --- | ---: | ---: | ---: |
| Zylpher `e506263` | 200 / 241,2 | 204 / 189,8 | 204 / 198,5 |
| WAHA GOWS `2026.11.1` | 201 / 115,7 | 200 / 103,5 | 200 / 110,2 |
| Evolution API Baileys `2.3.8` | 201 / 540,8 | 200 / 544,2 | 201 / 525,2 |

A primeira consulta ao histórico do WAHA após as edições ainda mostrou
os três textos originais. Após as revogações, a consulta retornou zero
textos da prova. Os tempos registram uma resposta HTTP por operação
e motor.
[Dados por operação](benchmarks/2026-12-07-direct-messages-wsl2.json)

## Estado da conversa individual

O Zylpher enviou o recibo de uma mensagem recebida na conversa de teste
com HTTP 204 em 342,0 ms. A conta remetente mostrou os dois tiques azuis.
Só o Zylpher enviou o recibo desta mensagem para atribuir o efeito ao
motor. O tempo de exibição no aparelho ficou sem medição.

| Motor | Indicador de digitação, HTTP / ms | Encerramento, HTTP / ms |
| --- | ---: | ---: |
| Zylpher | 204 / 24,9 | 204 / 1,9 |
| WAHA GOWS | 201 / 8,6 | 201 / 6,0 |
| Evolution API Baileys | 201 / 2.018,0 | incluído após espera de 2 s |

O ciclo de presença enviou os estados ao mesmo contato. As respostas
medem uma chamada por estado. A aparição do indicador ficou sem observação
no celular. A resposta da Evolution API inclui a espera configurada.

O Zylpher arquivou e desarquivou a conversa com HTTP 204 e confirmou
as duas mudanças no cache local. A Evolution API aceitou as duas chamadas
com HTTP 201. A etapa de arquivar pela Evolution API ficou sem confirmação
no cache do Zylpher. O estado final observado voltou ao original, com a
conversa desarquivada e sem fixação. A matriz do WAHA GOWS indica que as
rotas de arquivar e desarquivar estão indisponíveis nesse motor.
[Dados por etapa](benchmarks/2026-12-07-direct-chat-state-wsl2.json) ·
[Matriz de chats do WAHA](https://waha.devlike.pro/docs/how-to/chats/#features) ·
[Presença na Evolution API 2.3.8](https://raw.githubusercontent.com/evolution-foundation/evolution-api/2.3.8/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts)

## Sondas do Zylpher no WSL 2

Com uma sessão ativa e o dispatcher de webhooks desativado, cada rota
teve 100 chamadas autenticadas. As duas retornaram HTTP 401 no controle
sem chave. `/health` respondeu `ok`, e `/metrics` expôs as quatro séries
da fila de webhooks no formato Prometheus.

| Rota | p50 (ms) | p95 (ms) |
| --- | ---: | ---: |
| `/health` | 0,4922 | 0,7380 |
| `/metrics` | 0,4931 | 0,7100 |

[Dados das sondas no WSL 2](benchmarks/2026-12-07-health-metrics-wsl2.json)

## Receptor de webhooks isolado do Zylpher

O receptor local persistiu eventos assinados de `session.status`,
incluindo a transição para `WORKING` na instância extra. Também armazenou
`message.sent` com a sessão, o ID e o destino do envio de teste. A fila
ficou vazia após a primeira transição para `STARTING`, e o receptor
respondeu HTTP 401 a um POST sem assinatura. Os três motores de
comparação permaneceram pareados.

O evento assinado `message.received` identificou o grupo em dois casos.
Um documento sintético de 80 bytes foi sincronizado entre dois aparelhos
da conta principal. Uma imagem JPEG de 97.683 bytes chegou da segunda
conta, com remetente e ID conferidos pelo histórico independente do WAHA.
Nos dois casos, o download retornou HTTP 200 e o SHA-256 calculado
conferiu com o evento e o cabeçalho da API. A exclusão local retornou
HTTP 204, seguida de HTTP 404 ao tentar baixar novamente. A prova foi
funcional e usou um arquivo de cada tipo.
[Dados do receptor de teste](benchmarks/2026-12-07-webhook-zylpher-wsl2.json)

## Latência e recuperação dos webhooks

Em 12 envios de texto para a própria conta de teste, o Zylpher registrou
o webhook `message.sent` assinado em **329,43 ms no p50** e **514,37 ms no
p95**, a partir do início da requisição de envio. A resposta da API teve
p50 de 250,37 ms e p95 de 459,39 ms. O receptor guardou os eventos em
SQLite, consultado em modo somente leitura a cada 2 ms. A série usou
dois aquecimentos e 650 ms de pausa entre envios. O p95 foi a maior
observação desta amostra.

Na Evolution API Baileys `2.3.8`, o evento `SEND_MESSAGE` teve **p50 de
499,91 ms** e **p95 de 511,63 ms** em 12 envios para a própria conta,
com o mesmo aquecimento e intervalo. A resposta HTTP teve p50 de
472,97 ms e p95 de 480,59 ms. O receptor da Evolution API usou a ponte
Docker e registrou a chegada após gravar em SQLite. O Zylpher usou seu
receptor com verificação HMAC no mesmo espaço de rede. As duas medições
incluem caminhos diferentes de recepção.

Em uma prova separada, somente o processo receptor ficou pausado por
6,26 s. A API de envio retornou HTTP 200. A fila mostrou uma pendência e
uma falha, com zero registros do evento no receptor durante a pausa.
Após iniciar a retomada, o receptor registrou o mesmo ID uma única vez
em 551,24 ms. A fila zerou e registrou uma retentativa. Os três motores
originais e a instância extra continuaram ativos durante a prova.

Na prova da Evolution API, o receptor devolveu HTTP 503 na primeira
tentativa e HTTP 204 na segunda para o mesmo ID, **5,30 s** depois.
A sessão continuou ativa e a configuração original de webhook foi
restaurada. Os cenários de falha foram diferentes nos dois motores.
[Implementação de webhooks da Evolution API 2.3.8](https://github.com/evolution-foundation/evolution-api/blob/2.3.8/src/api/integrations/event/webhook/webhook.controller.ts)

A rodada preliminar foi descartada após interferência da instrumentação
de escrita na fila do OverlayFS. A fila recuperou a integridade, o evento
pendente já constava no receptor e a coleta repetida usou apenas leitura.
[Amostras, métricas e recuperação](benchmarks/2026-12-07-webhook-delivery-recovery-wsl2.json)

Em 8 de dezembro, o WAHA GOWS `2026.11.1` foi medido em uma instância
isolada, com o webhook configurado antes do pareamento da segunda conta
de teste. Em 12 envios para a própria conta, o p50 e o p95 até a
observação do registro no SQLite foram **170,65 ms** e **255,59 ms**.
O receptor marcou a inserção em 149,23 ms no p50 e 175,65 ms no p95.
A marca de inserção antecede a confirmação da transação. A leitura
começou após a resposta da API, que teve p50 de 143,55 ms e p95 de
170,11 ms. A série usou dois aquecimentos e pausas de 650 ms.

O receptor conferiu HMAC-SHA512 e devolveu HTTP 503 ao primeiro envio
do evento de teste. O WAHA apresentou o mesmo identificador **2,01 s**
depois e recebeu HTTP 204. A retentativa estava configurada com intervalo
constante de 2 s. Os três motores originais e as duas instâncias isoladas
continuaram conectados. Os receptores, as contas e os pontos de leitura
variaram entre as séries.
[Amostras e retentativa do WAHA](benchmarks/2026-12-08-webhook-waha-wsl2.json)

## Linha de base no Windows

As medições de 7 de dezembro de 2026 usaram o binário Zylpher `e506263`
em Windows 11 (build 26300), Intel Core Ultra 7 155U, com a API autenticada
em loopback, conexão HTTP persistente e zero sessões cadastradas. Cada
linha inclui 900 requisições em três rodadas após aquecimento.

| Série | Operação | p50 (ms) | p95 (ms) | p99 (ms) |
| --- | --- | ---: | ---: | ---: |
| Prova inicial | `GET /health` | 0,3810 | 0,6631 | 1,1174 |
| Prova inicial | `GET /sessions` | 0,3327 | 0,4561 | 0,6304 |
| Script, 18:07 UTC | `GET /sessions` | 0,3507 | 0,7669 | 2,3495 |
| Script, 18:09 UTC | `GET /sessions` | 0,2577 | 0,4029 | 0,4919 |

O `/health` serve como controle da API local. As séries de `/sessions`
mostram a variação entre execuções. A comparação entre os três motores
usa os dados do Ubuntu/WSL 2.

## Operações do comparativo

| Cenário | Zylpher | WAHA GOWS | Evolution API Baileys |
| --- | --- | --- | --- |
| Listar sessões com instâncias vazias ou uma sessão ativa | `GET /sessions` | `GET /api/sessions?all=true` | `GET /instance/fetchInstances` |
| Consultar o estado de uma sessão ativa | `GET /sessions/{session}` | `GET /api/sessions/{session}` | `GET /instance/connectionState/{session}` |
| Listar os mesmos grupos de teste | `GET /sessions/{session}/groups` | `GET /api/{session}/groups?exclude=participants` | `GET /group/fetchAllGroups/{session}?getParticipants=false` |

As rotas de grupos podem buscar, armazenar e serializar metadados diferentes.
Por exemplo, o GOWS consulta seu motor de grupos e a implementação Baileys
da Evolution API também resolve fotos dos grupos. O comparativo mede a
operação pública inteira, incluindo esse trabalho. O script exige os mesmos
JIDs e nomes em todas as respostas e registra o tamanho mediano dos corpos.
[Sessões do WAHA](https://waha.devlike.pro/docs/how-to/sessions/) ·
[Grupos do WAHA](https://waha.devlike.pro/docs/how-to/groups/) ·
[Listagem do GOWS](https://github.com/devlikeapro/waha/blob/core/src/core/engines/gows/session.gows.core.ts) ·
[Instâncias da Evolution API](https://github.com/evolution-foundation/evolution-api/blob/main/src/api/routes/instance.router.ts) ·
[Listagem de grupos da Evolution API](https://github.com/evolution-foundation/evolution-api/blob/main/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts)

## Como reproduzir

1. Inicie instâncias de teste dos três produtos no mesmo host, com o mesmo
   protocolo e portas distintas. Anote CPU, memória, sistema, versão ou
   digest de cada produto, motor ativo e configuração de armazenamento e
   cache. Para sessões, use uma lista vazia ou uma única sessão ativa com o
   mesmo nome nos três motores. Para grupos, use uma conta dedicada
   pareada em cada motor, com o mesmo nome de sessão e um conjunto pequeno
   e estável de grupos.
2. Configure `ZYLPHER_API_KEY`, `WAHA_API_KEY` e `EVOLUTION_API_KEY` no
   ambiente do cliente. Para o WAHA, forneça a chave original se o servidor
   estiver configurado com um hash. [Autenticação do WAHA](https://waha.devlike.pro/docs/how-to/security/)
3. Execute o script com Python 3 e as versões usadas. As portas abaixo são
   exemplos. Para sessões ativas, acrescente `--paired --session default`
   com o nome comum. Use `session-status --session default` para consultar
   o estado individual ou `groups --session default` para listar grupos.

```sh
python scripts/benchmark.py sessions \
  --target zylpher http://127.0.0.1:7360 e506263 \
  --target waha-gows http://127.0.0.1:3000 VERSAO_WAHA \
  --target evolution-baileys http://127.0.0.1:8080 VERSAO_EVOLUTION
```

Com um alvo, a saída é uma linha de base. Com os três, é um comparativo.
O [script](../scripts/benchmark.py) roda três rodadas, alterna a ordem dos
motores e mede uma requisição de cada vez até a leitura do corpo HTTP.
Para sessões, usa 30 requisições de aquecimento e 300 medições por motor
em cada rodada. Para grupos, usa duas de aquecimento e dez medições por
rodada, com uma pausa de um segundo entre as chamadas. Nesse cenário,
o p99 corresponde à maior das 30 observações e indica a cauda da amostra.
HTTP diferente de 200, formato inválido, estado inesperado ou grupos
divergentes interrompem a rodada. A saída JSON inclui versões, operação, amostras, percentis e
tamanhos de resposta. Chaves, JIDs, nomes e corpos ficam fora do relatório.

## Como registrar novas provas

Registre no roadmap o que foi entregue, o commit, os testes, a prova real,
as pendências e o próximo passo. Atualize o resumo do README quando uma
entrega for publicada ou uma comparação reproduzível estiver disponível.
Para cada resultado de desempenho, mantenha a data, o ambiente, as versões,
o cenário, o número de amostras, os percentis e incidentes da rodada.

Quando o Zylpher for mais rápido, informe em qual operação, sob quais
condições e qual foi a redução percentual de p95 frente a cada concorrente.
Resultados inferiores orientam a próxima otimização e uma nova rodada.
Para mensagens, registre em séries distintas a resposta HTTP, a entrega
no destinatário e a chegada do webhook.
