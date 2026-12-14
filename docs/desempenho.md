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

## Prova de envio de documento ao grupo

Em 8 de dezembro, cada motor enviou o mesmo arquivo de texto sintético
de 7.040 bytes ao grupo usado na prova de imagem. A segunda conta foi
observada em uma sessão independente do WAHA GOWS. O tempo até observar
o anexo começa no pedido HTTP e termina quando a API receptora retorna
o mesmo identificador. Entre consultas houve uma pausa de 250 ms quando
o anexo ainda estava indisponível.

| Motor | HTTP de envio | Resposta da API (ms) | Até observar na segunda conta (ms) |
| --- | ---: | ---: | ---: |
| Zylpher `e506263` | 200 | 1.152,37 | 1.424,80 |
| WAHA GOWS `2026.11.1` | 201 | 1.071,17 | 1.083,62 |
| Evolution API Baileys `2.3.8` | 201 | 1.030,88 | 1.305,05 |

O receptor baixou os três arquivos, conferiu o nome e confirmou os
bytes exatos e o mesmo SHA-256. Foi um envio por motor. Os cinco
pareamentos permaneceram ativos.
[Dados dos envios e downloads](benchmarks/2026-12-08-group-document-wsl2.json)

### Série de latência para o mesmo documento

Em 8 de dezembro, foram feitos 12 envios por motor com o mesmo arquivo
e grupo. A ordem do primeiro motor alternou a cada rodada. A segunda
conta começou a consultar o histórico antes do POST, com pausas de
50 ms entre consultas sem resultado. Cada chegada foi confirmada pelo
ID do WhatsApp. O maior tempo observado em cada série de 12 amostras
corresponde ao p95 pelo método de posto mais próximo.

| Motor | API p50 (ms) | API p95 (ms) | Observação p50 (ms) | Observação p95 (ms) |
| --- | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 424,44 | 1.029,12 | 490,35 | 1.094,14 |
| WAHA GOWS `2026.11.1` | 386,28 | 695,54 | 416,61 | 713,46 |
| Evolution API Baileys `2.3.8` | 580,00 | 808,86 | 732,98 | 1.220,90 |

O WAHA obteve o menor tempo nos quatro indicadores. A diferença mais
alta entre Zylpher e WAHA foi de 380,68 ms no p95 até a observação. Para
medir a contribuição de cada etapa do Zylpher, o rastreamento separa
leitura do corpo, espera pelo bloqueio, upload, confirmação do WhatsApp,
gravação da conversa e despacho do webhook.
[Amostras da série](benchmarks/2026-12-08-group-document-latency-wsl2.json)

### Texto no privado durante upload para o grupo

Na versão publicada `e506263`, quatro pares de testes alternaram entre
texto no privado sozinho e texto iniciado cerca de 50 ms depois de um
upload do mesmo documento para o grupo. A mediana do texto passou de
203,87 ms para 624,67 ms. A prova usa as mesmas duas contas de teste e
mede a resposta completa da API.
[Amostras da contenção](benchmarks/2026-12-08-group-media-contention-wsl2.json)

A versão experimental deixou o upload de grupo avançar em paralelo com
o texto no privado. Foram feitos seis pares iniciais e uma confirmação
com oito pares alternados, ambos no mesmo pareamento de diagnóstico.
Na confirmação, a consulta ao receptor iniciou antes do POST, com
pausas de 10 ms entre consultas sem resultado. O tempo do webhook de
documento inclui o download no receptor.

| Métrica na confirmação | Serial p50 / p95 (ms) | Experimental p50 / p95 (ms) |
| --- | ---: | ---: |
| API do texto no privado | 648,56 / 745,15 | 218,59 / 264,06 |
| Webhook do texto no privado | 779,53 / 930,22 | 350,80 / 437,08 |
| API do documento no grupo | 431,68 / 486,86 | 521,06 / 674,75 |
| Webhook do documento no grupo | 692,82 / 926,76 | 743,86 / 1.865,85 |

Os 16 documentos da confirmação chegaram com o SHA-256 esperado, e os
16 textos foram correlacionados por ID. O rastreamento da série inicial
mostrou até 134,01 ms de espera do documento pelo bloqueio de envio
depois do upload. O comportamento serial foi mantido devido à regressão
do documento. As marcações de rastreamento permitem medir novamente o
upload, a confirmação do WhatsApp e a gravação da conversa sem mudar a
resposta da API. Com oito amostras por condição, o p95 é o maior valor
observado.
[Resultados e etapas do A/B](benchmarks/2026-12-08-group-media-ab-wsl2.json)

### SQLite e latência do envio de documento

Em 8 de dezembro, o mesmo pareamento de diagnóstico foi usado em três
rodadas no WSL 2. Cada rodada mediu 12 documentos de 7.040 bytes no
grupo e 12 textos no privado, enviados em sequência e com primeira
operação alternada. Um envio de cada tipo aqueceu a sessão antes da
coleta. A primeira conta recebeu as mensagens da instância de
diagnóstico. Após a resposta HTTP, a sonda consultou o registro do
webhook assinado, com pausas de 20 ms entre consultas sem resultado.

| Métrica (ms) | Journal padrão p50 / p95 | WAL p50 / p95 | Repetição WAL p50 / p95 |
| --- | ---: | ---: | ---: |
| API do documento | 333,17 / 358,51 | 323,64 / 369,99 | 331,61 / 396,82 |
| Webhook do documento | 442,74 / 461,51 | 452,82 / 1.496,40 | 479,41 / 1.356,08 |
| API do texto | 154,64 / 167,90 | 124,62 / 145,14 | 124,84 / 145,69 |
| Webhook do texto | 208,26 / 230,46 | 211,84 / 1.201,89 | 202,84 / 269,49 |

Os 36 documentos chegaram com SHA-256 íntegro. A etapa de gravação da
conversa caiu de 12,22 ms para 4,73 e 4,49 ms na mediana dos rastros.
O rastreamento registrou zero aberturas TLS pelo transporte HTTP durante
40 uploads capturados em sessão aquecida. O p95 é o máximo de cada
série de 12 medições pelo método de posto mais próximo.

O journal padrão segue no produto porque o p95 do documento subiu nas
duas séries WAL. A instância de diagnóstico continuou
pareada com WAL. A tentativa de voltar ao journal padrão com o banco
aberto retornou `database is locked`, o que impediu alternar os modos na
mesma sessão. Os seis pareamentos continuaram ativos. O código registra
reutilização da conexão, envio do POST e primeiro byte da resposta no
rastreamento de upload. O rastreamento de recepção separa download e
gravação do anexo.
[Amostras e etapas da comparação](benchmarks/2026-12-08-group-document-journal-wsl2.json)

### Rastreamento do documento até o webhook

Em 8 de dezembro, o Zylpher de diagnóstico enviou o arquivo de 7.040
bytes da segunda conta ao grupo. O Zylpher da primeira conta baixou e
salvou o documento, enviou o webhook assinado ao receptor e recebeu
HTTP 204 após a gravação no SQLite. O ID de envio foi conferido no
webhook, e o SHA-256 foi conferido no anexo e no arquivo salvo. A coleta
usou eventos de arquivo e tempos de pacotes na rede da instância que
recebeu a mensagem. O artefato registra tempos, contagens e a
conferência de integridade.

| Etapa em conexão aquecida (ms) | p50 | p95 |
| --- | ---: | ---: |
| Início da chamada até resposta da API de envio | 341,40 | 510,99 |
| Resposta da API até o primeiro tráfego HTTPS associado ao download | 100,91 | 130,72 |
| Do primeiro pacote até o último payload HTTPS associado ao download | 3,93 | 5,38 |
| Gravação do binário e dos metadados do anexo | 0,34 | 1,02 |
| Metadados salvos até o POST do webhook | 26,28 | 75,69 |
| POST até o HTTP 204 do receptor | 29,83 | 44,73 |
| Início da chamada até o HTTP 204 do webhook | 503,40 | 620,44 |

Foram 12 envios. O p95 é o maior valor observado em cada etapa pelo
método de posto mais próximo. O fluxo HTTPS foi associado ao anexo pelo
volume recebido, pela proximidade da gravação do arquivo e pela
separação do socket persistente do WhatsApp.

Uma série adicional de seis envios observou **quatro transações SQLite
antes do download em todas as amostras**. Da última atividade de entrada
observada no socket do WhatsApp até o início do fluxo HTTPS, a mediana
foi de 60,82 ms. Os arquivos de journal do banco `whatsapp.db` ficaram
abertos por 54,64 ms nessa janela, na mediana da soma por amostra. A
mediana da proporção por amostra foi de 90%. Houve ainda uma transação
de enfileiramento do webhook com mediana de 16,51 ms e uma transação no
receptor com mediana de 18,21 ms.

Após 100 s sem envios, uma amostra abriu outra conexão TCP. O fluxo
HTTPS levou 15,42 ms, e o webhook respondeu em 574,11 ms desde o início
do envio. Os quatro journals anteriores ao download somaram 61,40 ms
naquela amostra.

O código grava a atividade da conversa antes de começar o download. O
banco monitorado também recebe gravações feitas pela biblioteca WhatsApp.
A captura de arquivo localiza as quatro transações, sem atribuir um
comando SQL específico a cada uma. O foco para a próxima comparação é
o SQLite do Zylpher que **recebe** a mensagem, onde se concentrou a
espera antes do download.
[Tempos, integridade e estado dos pareamentos](benchmarks/2026-12-08-group-document-webhook-stages-wsl2.json)

### WAL no Zylpher que recebe o documento

No mesmo processo e pareamento, foram medidos 20 documentos de 7.040 bytes
no grupo e 20 textos no privado por série. A linha de base usou `DELETE`.
As duas séries seguintes usaram WAL apenas no `whatsapp.db` do Zylpher
que recebeu as mensagens. O emissor, a fila de webhooks e o banco que
registra o POST conservaram suas configurações. Cada série alternou a
ordem de documento e texto. O mesmo ID foi conferido no evento assinado,
com HTTP 204 após a gravação no receptor.

| Medida (ms) | DELETE p50 / p95 | WAL p50 / p95 | WAL repetição p50 / p95 |
| --- | ---: | ---: | ---: |
| Início do envio até webhook do documento | 421,13 / 481,93 | 400,84 / 519,01 | 407,81 / 446,63 |
| Resposta da API até webhook do documento | 88,85 / 100,36 | 51,15 / 60,32 | 45,96 / 61,21 |
| Última entrada do socket WhatsApp até início do HTTPS | 64,21 / 76,57 | 23,66 / 30,43 | 22,32 / 33,83 |
| POST até HTTP 204 do webhook do documento | 17,40 / 20,81 | 23,97 / 30,52 | 19,85 / 27,31 |
| Início do envio até webhook do texto | 186,17 / 197,98 | 172,03 / 188,01 | 166,21 / 181,08 |

O intervalo entre a resposta da API e o webhook do documento caiu 42,4%
e 48,3% na mediana. A espera antes do download caiu nas duas séries WAL.
Na primeira, o p95 de ponta a ponta subiu junto com o p95 da API de
envio, de 393,27 para 468,85 ms. Na repetição, a API teve p95 de 398,68 ms
e o p95 total caiu para 446,63 ms. Os percentis usam o posto mais próximo.
Cada p95 corresponde ao 19º valor de uma série de 20 amostras.

Os 60 documentos tiveram SHA-256 conferido, os 60 textos foram
correlacionados por ID e todos os 120 webhooks responderam com HTTP 204.
Os seis pareamentos continuaram ativos. O SQLite retornou
`database is locked` na tentativa de voltar a `DELETE` com o banco em uso.
O WAL permaneceu restrito à instância de teste, com `quick_check` válido.
A comparação foi sequencial, com uma linha de base seguida de duas
séries WAL. A configuração padrão do produto continua em `DELETE`.
[Amostras, percentis e estado final](benchmarks/2026-12-08-receiver-wal-webhook-wsl2.json)

### Confirmação do p95 com DELETE e WAL alternados

O Zylpher da primeira conta enviou o documento de 7.040 bytes ao grupo
e o texto de controle ao privado da segunda conta. A nova instância
isolada da segunda conta recebeu todas as mensagens. O mesmo processo,
pareamento e socket do WhatsApp foram usados nas 12 rodadas, com troca
entre `DELETE` e WAL no `whatsapp.db` a cada rodada. A troca fechou
conexões ociosas do SQLite, preservou a sincronização `FULL` e incluiu
uma verificação de integridade. O aquecimento ficou fora das amostras.

| Medida (ms) | DELETE p50 / p95 | WAL p50 / p95 |
| --- | ---: | ---: |
| Início do envio até webhook do documento | 527,15 / 625,45 | 505,92 / 554,31 |
| Resposta da API até webhook do documento | 99,21 / 116,83 | 55,08 / 73,32 |
| Última entrada no socket do WhatsApp até início do HTTPS | 101,75 / 116,11 | 39,44 / 52,93 |
| POST até HTTP 204 do webhook do documento | 11,15 / 13,56 | 21,23 / 25,48 |
| Início do envio até webhook do texto | 267,55 / 285,25 | 236,73 / 257,41 |

O p95 de ponta a ponta caiu 11,4% para o documento e 9,8% para o texto.
A etapa de maior ganho foi antes do início do download. O p95 do POST
até o 204 do receptor do webhook subiu nesta rodada. Esse banco manteve
sua configuração durante o teste. Cada tipo teve 24 amostras por modo.
O p95 corresponde ao 23º valor ordenado pelo método do posto mais próximo.

Os 96 webhooks responderam com HTTP 204. Os 48 documentos foram
conferidos por SHA-256, e os 48 textos foram correlacionados por ID. Ao
final, a instância do teste voltou para `DELETE` e os sete pareamentos
continuaram ativos. O controle de journal foi compilado apenas para o
receptor isolado do ensaio.
[Rodadas, amostras e verificação final](benchmarks/2026-12-08-receiver-wal-alternating-wsl2.json)

## Lote de fechamento do comparativo de envios

Em 8 de dezembro, as mesmas duas contas e o mesmo grupo foram usados
para medir Zylpher `e506263`, WAHA GOWS `2026.11.1` e Evolution API
Baileys `2.3.8` no WSL 2. A ordem dos motores alternou a cada rodada.
Foram oito envios por operação e motor com formato equivalente. A
latência até o webhook termina no HTTP 204 do mesmo receptor Zylpher
da segunda conta. Cada ID foi conferido no evento persistido. O p95
pelo método de posto mais próximo é o maior valor das oito amostras.

| Formato | Motor | API p50 / p95 (ms) | Webhook p50 / p95 (ms) |
| --- | --- | ---: | ---: |
| Texto | Zylpher | 213,14 / 232,58 | 314,17 / 343,54 |
| Texto | WAHA GOWS | 169,29 / 632,76 | 340,64 / 850,95 |
| Texto | Evolution API | 330,45 / 642,08 | 480,40 / 846,83 |
| Imagem JPEG | Zylpher | 582,09 / 721,89 | 868,48 / 1.203,16 |
| Imagem JPEG | WAHA GOWS | 519,25 / 768,20 | 767,35 / 996,43 |
| Imagem JPEG | Evolution API | 689,54 / 1.183,03 | 1.118,22 / 1.454,42 |
| Vídeo MP4 | Zylpher | 471,37 / 528,44 | 563,28 / 627,27 |
| Vídeo MP4 | WAHA GOWS | 523,53 / 1.638,82 | 686,58 / 1.786,39 |
| Vídeo MP4 | Evolution API | 624,58 / 1.002,26 | 763,74 / 1.147,09 |
| Nota de voz | Zylpher | 450,79 / 476,86 | 545,81 / 557,88 |
| Nota de voz | WAHA GOWS | 431,79 / 550,19 | 582,89 / 690,11 |
| Nota de voz | Evolution API | 566,06 / 758,85 | 711,18 / 912,95 |
| Áudio MP3 | Zylpher | 417,76 / 440,11 | 516,56 / 529,60 |
| Áudio MP3 | WAHA GOWS | Entregue como documento | Fora da comparação de áudio |
| Áudio MP3 | Evolution API | 565,06 / 602,06 | 704,35 / 759,08 |

Os 113 envios tiveram HTTP 204 no webhook. Em 112, o formato recebido
correspondeu ao cenário. A rota `/api/sendFile` do WAHA entregou o
MP3 como documento. Os outros dois motores entregaram áudio comum.
Na imagem, a Evolution API recodificou a entrada JPEG de 7.320 bytes
para 6.247 bytes. O SHA-256 conferiu com o arquivo armazenado pelo
receptor em todos os anexos. Zylpher e WAHA preservaram os bytes da
imagem, e os três preservaram vídeo e nota de voz.
[Envio de arquivos no WAHA](https://waha.devlike.pro/docs/how-to/send-messages/#send-file) ·
[Preparação de mídia da Evolution API 2.3.8](https://raw.githubusercontent.com/evolution-foundation/evolution-api/2.3.8/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts#L2523-L2551)

Também foram exercitados o download de áudio, nota de voz e vídeo pela
API pública do Zylpher receptor, com HTTP 200 e SHA-256 correspondente
ao arquivo original. Em nove chamadas de recibo de leitura, com três
mensagens distintas por motor, as APIs aceitaram todas as operações.
As medianas foram 1,58 ms no Zylpher, 4,75 ms no WAHA e 6,26 ms na
Evolution API. A prova do recibo termina na resposta da API. A
exibição dos tiques no aparelho ficou pendente neste lote.

O lote encerra a rodada de benchmarks de envios com os três motores.
As provas de desvinculação descartável e da Cloud API seguem na matriz
de cobertura, com critérios próprios. O WAHA principal participou de
todas as operações previstas. A instância auxiliar já reportava
`FAILED` antes do lote. Os seis pareamentos que estavam ativos
continuaram ativos até o fim.
[Amostras dos envios, recibos e downloads](benchmarks/2026-12-08-media-parity-final-wsl2.json)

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
